package api

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/governance"
	"regia/internal/platform/auth"
)

// Governance (demand.md §7; piano, passo 9): organi, sedute, ordine del giorno,
// decisioni che chiudono i passi di approvazione, presenze e verbale.

// govJSON è tenantJSON con la visibilità di chi guarda sui numeri della finanza (stesse opzioni di budgetJSON): la
// seduta mostra a chi decide lo stanziamento residuo dell'area del budget solo se chi guarda vede quel nodo.
func govJSON[T any](s *Server, w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int, fn func(tx pgx.Tx) (T, error)) {
	if !cabPath(r) {
		budgetJSON(s, w, r, p, readOnly, status, fn)
		return
	}
	budgetJSON(s, w, r, p, readOnly, status, func(tx pgx.Tx) (T, error) {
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

func (s *Server) listBodies(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.gov.Bodies(r.Context(), tx, actorOf(r, p), r.URL.Query().Get("archived") == "true")
		if err != nil {
			return nil, err
		}
		// Gruppi tra cui scegliere (con i membri effettivi di ciascuno, sottogruppi compresi).
		rows, err := tx.Query(r.Context(), `select g.id, g.name, (select count(*) from group_effective_members(g.id))::int
			from groups g where g.system_kind is null order by lower(g.name)`)
		if err != nil {
			return nil, err
		}
		groups, err := pgx.CollectRows(rows, pgx.RowToStructByPos[groupView])
		kinds := governance.Kinds
		if cabPath(r) {
			items = slices.DeleteFunc(items, func(b governance.Body) bool { return !slices.Contains(cabKinds, b.Kind) })
			kinds = map[string]string{"cab": governance.KindName("cab"), "cab_emergency": governance.KindName("cab_emergency")}
		}
		return map[string]any{"items": items, "kinds": kinds, "groups": groups}, err
	})
}

func (s *Server) createBody(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.BodyInput
	if !decodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*governance.Body, error) {
		return s.gov.CreateBody(r.Context(), tx, actorOf(r, p), in)
	})
}

// mergeBodies: «Riunisci questi organi» (con preview = true solo l'anteprima di cosa si sposta).
func (s *Server) mergeBodies(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Into    string `json:"into"`
		Preview bool   `json:"preview"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Preview {
		// È un'anteprima: nulla cambia, non si avvisano le pagine aperte (events.go).
		quiet(r)
	}
	govJSON(s, w, r, p, in.Preview, http.StatusOK, func(tx pgx.Tx) (*governance.MergeResult, error) {
		return s.gov.MergeBodies(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Into, in.Preview)
	})
}

// bodyUsage: dove interviene l'organo (regole di «Chi approva» che lo nominano).
func (s *Server) bodyUsage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*governance.BodyUsage, error) {
		return s.gov.Usage(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) updateBody(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.BodyInput
	if !decodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Body, error) {
		return s.gov.UpdateBody(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) listMeetings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	parse := func(name string) (*time.Time, bool) {
		v := q.Get(name)
		if v == "" {
			return nil, true
		}
		t, err := time.Parse(time.DateOnly, v)
		if err != nil {
			writeProblem(w, r, http.StatusBadRequest, "request.invalid_param", name+" deve essere una data AAAA-MM-GG")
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
	govJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.gov.Meetings(r.Context(), tx, actorOf(r, p), from, to, q.Get("body"))
		if cabPath(r) {
			items = slices.DeleteFunc(items, func(m governance.Summary) bool { return !slices.Contains(cabKinds, m.BodyKind) })
		}
		return map[string]any{"items": items}, err
	})
}

func (s *Server) createMeeting(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.MeetingInput
	if !decodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*governance.Meeting, error) {
		if cabPath(r) {
			if err := requireCAB(r.Context(), tx, in.BodyID, true); err != nil {
				return nil, err
			}
		}
		return s.gov.CreateMeeting(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) getMeeting(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.gov.Meeting(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) updateMeeting(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in governance.MeetingInput
	if !decodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.gov.UpdateMeeting(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) meetingStatus(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Status string `json:"status"`
		Reason string `json:"reason"` // obbligatoria per annullare (G10)
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.gov.SetStatus(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Status, in.Reason)
	})
}

func (s *Server) addMeetingItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Element string `json:"element"`
		// Purpose: lo scopo del punto (decisione, revisione_a_posteriori, campione, informazione, revoca); vuoto = decisione.
		Purpose string `json:"purpose"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.gov.AddItemFor(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Element, in.Purpose)
	})
}

func (s *Server) removeMeetingItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.gov.RemoveItem(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("element"))
	})
}

func (s *Server) meetingAttendance(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Attendance []governance.Presence `json:"attendance"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.gov.SetAttendance(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Attendance)
	})
}

func (s *Server) meetingDecision(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		governance.DecisionInput
		Evidence string `json:"evidence_version"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		if in.Evidence != "" || cabPath(r) {
			if err := s.pinCABDecision(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("element"), in.Evidence); err != nil {
				return nil, err
			}
		}
		return s.gov.Decide(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("element"), in.DecisionInput)
	})
}

func (s *Server) saveMinutes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Text string `json:"text"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.gov.SaveMinutes(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Text)
	})
}

func (s *Server) approveMinutes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.gov.ApproveMinutes(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

// govBudgets dà al pacchetto della seduta il budget in decisione e quanto resta nell'area da cui attinge,
// con le funzioni di sola lettura della finanza (le stesse della revisione del budget per chi decide).
type govBudgets struct{ fin *finance.Service }

func (g govBudgets) ForApproval(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) (*governance.ItemBudget, error) {
	rev, err := g.fin.BudgetForApproval(ctx, tx, actor, requestID)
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
	if d, err := g.fin.AllocationForDecision(ctx, tx, actor, b.ID); err != nil {
		return nil, err
	} else if d != nil {
		out.Known, out.AllocCents, out.AvailCents, out.OthersCents, out.PendingCents, out.Area = true, d.Allocated, d.Available, d.Others, d.Pending, d.Area
		return out, nil
	}
	res, err := g.fin.ElementAllocations(ctx, tx, finance.ElementAllocationQuery{BudgetID: b.ID})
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
