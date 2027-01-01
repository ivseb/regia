package governance

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	financehttp "regia/internal/api/finance"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/governance"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
)

// govJSON è tenantJSON con la visibilità di chi guarda sui numeri della finanza (stesse opzioni di budgetJSON): la
// seduta mostra a chi decide lo stanziamento residuo dell'area del budget solo se chi guarda vede quel nodo.
func govJSON[T any](s *Server, w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int, fn func(tx pgx.Tx) (T, error)) {
	if !cabPath(r) {
		financehttp.BudgetJSON(&financehttp.Server{State: s.State}, w, r, p, readOnly, status, fn)
		return
	}
	financehttp.BudgetJSON(&financehttp.Server{State: s.State}, w, r, p, readOnly, status, func(tx pgx.Tx) (T, error) {
		var zero T
		if id := r.PathValue("id"); id != "" {
			if err := requireCAB(r.Context(), tx, id, strings.Contains(r.Pattern, "/bodies/")); err != nil {
				return zero, err
			}
		}
		out, err := fn(tx)
		if err != nil {
			return zero, err
		}
		if err = cabResult(out); err != nil {
			return zero, err
		}
		return out, nil
	})
}

// listBodies elenca gli organi di governo, con i tipi ammessi e i gruppi tra cui scegliere i membri; con archived=true include gli archiviati. Sul percorso del CAB restituisce solo i CAB.
func (s *Server) listBodies(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*bodiesOut, error) {
		items, err := s.GovernanceService.Bodies(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("archived") == "true")
		if err != nil {
			return nil, err
		}
		// Gruppi tra cui scegliere (con i membri effettivi di ciascuno, sottogruppi compresi).
		groups, err := admin.EffectiveGroupChoices(r.Context(), tx)
		kinds := governance.Kinds
		if cabPath(r) {
			items = slices.DeleteFunc(items, func(b governance.Body) bool { return !slices.Contains(cabKinds, b.Kind) })
			kinds = map[string]string{"cab": governance.KindName("cab"), "cab_emergency": governance.KindName("cab_emergency")}
		}
		return &bodiesOut{Items: items, Kinds: kinds, Groups: groups}, err
	})
}

// createBody crea un organo di governo.
func (s *Server) createBody(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.BodyInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*governance.Body, error) {
		return s.GovernanceService.CreateBody(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// mergeBodies: «Riunisci questi organi» (con preview = true solo l'anteprima di cosa si sposta).
func (s *Server) mergeBodies(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Into    string `json:"into"`
		Preview bool   `json:"preview"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.Preview {
		// È un'anteprima: nulla cambia, non si avvisano le pagine aperte (events.go).
		shared.Quiet(r)
	}
	govJSON(s, w, r, p, in.Preview, http.StatusOK, func(tx pgx.Tx) (*governance.MergeResult, error) {
		return s.GovernanceService.MergeBodies(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Into, in.Preview)
	})
}

// bodyUsage: dove interviene l'organo (regole di «Chi approva» che lo nominano).
func (s *Server) bodyUsage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*governance.BodyUsage, error) {
		return s.GovernanceService.Usage(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// updateBody modifica un organo di governo.
func (s *Server) updateBody(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.BodyPatch
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Body, error) {
		return s.GovernanceService.UpdateBody(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// listMeetings elenca le sedute degli organi di governo, filtrabili per periodo (from e to, AAAA-MM-GG) e per organo. Sul percorso del CAB restituisce solo le sedute dei CAB.
func (s *Server) listMeetings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	parse := func(name string) (*time.Time, bool) {
		v := q.Get(name)
		if v == "" {
			return nil, true
		}
		t, err := time.Parse(time.DateOnly, v)
		if err != nil {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", name+" deve essere una data AAAA-MM-GG")
			return nil, false
		}
		return &t, true
	}
	from, ok := parse("from")
	if !ok {
		return
	}
	to, ok := parse("to")
	if !ok {
		return
	}
	govJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[governance.Summary], error) {
		items, err := s.GovernanceService.Meetings(r.Context(), tx, shared.ActorOf(r, p), from, to, q.Get("body"))
		if cabPath(r) {
			items = slices.DeleteFunc(items, func(m governance.Summary) bool { return !slices.Contains(cabKinds, m.BodyKind) })
		}
		return itemsOut[governance.Summary]{items}, err
	})
}

// createMeeting crea una seduta di un organo di governo. Sul percorso del CAB l'organo deve essere un CAB.
func (s *Server) createMeeting(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.MeetingInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*governance.Meeting, error) {
		if cabPath(r) {
			if err := requireCAB(r.Context(), tx, in.BodyID, true); err != nil {
				return nil, err
			}
		}
		return s.GovernanceService.CreateMeeting(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// getMeeting restituisce una seduta con l'ordine del giorno, le presenze e il verbale.
func (s *Server) getMeeting(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.GovernanceService.Meeting(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// updateMeeting modifica data, luogo e dati di una seduta.
func (s *Server) updateMeeting(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.MeetingInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.GovernanceService.UpdateMeeting(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// meetingStatus cambia lo stato di una seduta; per annullarla serve la motivazione.
func (s *Server) meetingStatus(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Status string `json:"status"`
		Reason string `json:"reason"` // obbligatoria per annullare
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.GovernanceService.SetStatus(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Status, in.Reason)
	})
}

// addMeetingItem aggiunge un elemento all'ordine del giorno di una seduta, con lo scopo indicato (predefinito: decisione).
func (s *Server) addMeetingItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Element string `json:"element"`
		// Purpose: lo scopo del punto (decisione, revisione_a_posteriori, campione, informazione, revoca); vuoto = decisione.
		Purpose string `json:"purpose"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.GovernanceService.AddItemFor(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Element, in.Purpose)
	})
}

// removeMeetingItem toglie un elemento dall'ordine del giorno di una seduta. Il corpo è facoltativo: con il motivo, chi aveva prenotato il punto lo legge nell'avviso.
func (s *Server) removeMeetingItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.GovernanceService.RemoveItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("element"), in.Reason)
	})
}

// meetingAttendance imposta le presenze dei partecipanti a una seduta.
func (s *Server) meetingAttendance(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Attendance []governance.Presence `json:"attendance"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.GovernanceService.SetAttendance(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Attendance)
	})
}

// meetingDecision registra la decisione su un punto dell'ordine del giorno. Per un change si indica la versione del fascicolo esaminata (evidence_version) e, sul percorso del CAB, è obbligatoria.
func (s *Server) meetingDecision(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		governance.DecisionInput
		Evidence string `json:"evidence_version"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		if in.Evidence != "" || cabPath(r) {
			if err := s.pinCABDecision(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("element"), in.Evidence); err != nil {
				return nil, err
			}
		}
		return s.GovernanceService.Decide(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("element"), in.DecisionInput)
	})
}

// saveMinutes salva il testo del verbale di una seduta.
func (s *Server) saveMinutes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Text string `json:"text"`
		// BasedAt: il minutes_draft_at della bozza generata da cui parte il testo; assente se si ritocca un testo salvato.
		BasedAt *time.Time `json:"based_at"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.GovernanceService.SaveMinutes(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Text, in.BasedAt)
	})
}

// approveMinutes approva il verbale di una seduta.
func (s *Server) approveMinutes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.GovernanceService.ApproveMinutes(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// GovBudgets dà al pacchetto della seduta il budget in decisione e quanto resta nell'area da cui attinge,
// con le funzioni di sola lettura della finanza (le stesse della revisione del budget per chi decide).
type GovBudgets struct{ Finance *finance.Service }

// ForApproval legge i dati di bilancio disponibili per la decisione in esame.
func (g GovBudgets) ForApproval(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) (*governance.ItemBudget, error) {
	rev, err := g.Finance.BudgetForApproval(ctx, tx, actor, requestID)
	if err != nil {
		return nil, err
	}
	b := rev.Budget
	out := &governance.ItemBudget{Kind: b.Kind, Version: b.Version, FiscalYear: b.FiscalYear, TotalCents: b.TotalCents}
	if b.AllocationID == nil {
		return out, nil
	}
	out.HasNode = true
	// Chi decide ma non apre la finanza vede i numeri del nodo da cui il budget attinge, e solo quelli.
	if d, err := g.Finance.AllocationForDecision(ctx, tx, actor, b.ID); err != nil {
		return nil, err
	} else if d != nil {
		out.Known, out.AllocCents, out.AvailCents, out.OthersCents, out.PendingCents, out.Area = true, d.Allocated, d.Available, d.Others, d.Pending, d.Area
		return out, nil
	}
	res, err := g.Finance.ElementAllocations(ctx, tx, finance.ElementAllocationQuery{BudgetID: b.ID})
	if err != nil {
		return nil, err
	}
	for _, o := range res.Items {
		if o.ID != *b.AllocationID {
			continue
		}
		out.Known, out.AllocCents, out.AvailCents, out.OthersCents, out.PendingCents = true, o.Allocated, o.Available, o.Others, o.Pending
		out.Area = o.Label
		if out.Area == "" && len(o.Path) > 0 {
			out.Area = o.Path[len(o.Path)-1]
		}
	}
	return out, nil
}
