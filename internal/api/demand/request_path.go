package demand

import (
	"context"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
)

func (s *Server) requestPathRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/elements/{ref}/path", shared.InTenant(s.percorso))
	// «Riprendi»: chi amministra i processi abilita, dalla richiesta, il ritorno da una fase di annullamento.
	mux.HandleFunc("POST /api/v1/elements/{ref}/resume/enable", shared.InTenant(s.enableResume))
	// «Correggi la fase»: chi amministra il processo o è responsabile dell'elemento lo riporta in una fase già attraversata.
	mux.HandleFunc("POST /api/v1/elements/{ref}/correct-phase", shared.InTenant(s.correctPhase))
	// Per ogni tipo con processo: se chi guarda può correggere la fase, e verso dove (null = no).
	mux.HandleFunc("GET /api/v1/elements/{ref}/correct-phase", shared.InTenant(s.phaseCorrection))
	// Proposte di aggiornamento del processo di partenza che servono all'elemento nella sua fase.
	mux.HandleFunc("GET /api/v1/elements/{ref}/process-proposals", shared.InTenant(s.processProposals))
	mux.HandleFunc("POST /api/v1/elements/{ref}/process-proposals/{key}", shared.InTenant(s.applyProcessProposal))
}

// processProposals elenca le proposte di aggiornamento del processo di partenza che servono all'elemento nella sua fase.
func (s *Server) processProposals(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) ([]engine.ProcessProposal, error) {
		actor := shared.ActorOf(r, p)
		el, err := s.Engine.Get(r.Context(), tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		return s.Engine.ProposalsOf(r.Context(), tx, actor, el)
	})
}

// applyProcessProposal applica una proposta di aggiornamento del processo all'elemento.
func (s *Server) applyProcessProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.ProposalResult, error) {
		return s.Engine.ApplyProposal(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("key"))
	})
}

// phaseCorrection dice se chi guarda può riportare l'elemento in una fase già attraversata e quali fasi può scegliere.
func (s *Server) phaseCorrection(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.PhaseCorrection, error) {
		actor := shared.ActorOf(r, p)
		el, err := s.Engine.Get(r.Context(), tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		return s.Engine.PhaseCorrectionOf(r.Context(), tx, actor, el)
	})
}

// correctPhase riporta l'elemento in una fase già attraversata del processo.
func (s *Server) correctPhase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.CorrectPhaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Engine.CorrectPhase(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// enableResume permette di riprendere una richiesta ritirata o annullata.
func (s *Server) enableResume(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.ResumeResult, error) {
		return s.Engine.EnableResume(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

type pcPhase struct {
	Name     string            `json:"name"`
	Labels   map[string]string `json:"labels,omitempty"`
	Category string            `json:"category"`
	OffPath  bool              `json:"off_path,omitempty"`
	// Status: done | current | next
	Status string `json:"status"`
}

type pcReview struct {
	Key       string `json:"key"`
	Title     string `json:"title"`
	Type      string `json:"type"`
	Team      string `json:"team"`
	Stage     string `json:"stage"`
	Mandatory bool   `json:"mandatory"`
	Open      bool   `json:"open"`
	Impact    string `json:"impact,omitempty"`
	Mine      bool   `json:"mine,omitempty"`
}

type pcApproval struct {
	Stage     string   `json:"stage"`
	Status    string   `json:"status"`
	Waiting   []string `json:"waiting"`
	StepsDone int      `json:"steps_done"`
	StepsAll  int      `json:"steps_all"`
	CanDecide bool     `json:"can_decide"`
	// CanNudge: chi guarda può sollecitare o ritirare la richiesta di approvazione (chi l'ha chiesta,
	// il demand manager, il PMO): anche mentre aspetta, qualcosa da fare c'è.
	CanNudge bool `json:"can_nudge"`
}

type pcImpact = demand.PathImpact

// pcNext è un passaggio possibile dalla fase attuale e ciò che lo sblocca.
type pcNext struct {
	To      string   `json:"to"`
	Label   string   `json:"label"`
	Forward bool     `json:"forward"`
	Roles   []string `json:"roles,omitempty"`
	// Mine: l'attore può eseguirlo (con i gate superati o no).
	Mine bool `json:"mine"`
	// Blocked: i motivi per cui oggi non si può (gate, campi, approvazione).
	Blocked []string `json:"blocked"`
	// Waiting: cosa si aspetta (valutazioni obbligatorie aperte, approvazioni in sospeso).
	Waiting []pcWaiting `json:"waiting"`
}

type pcWaiting struct {
	Kind  string `json:"kind"` // reviews | approval
	Count int    `json:"count,omitempty"`
	Who   string `json:"who,omitempty"`
}

// pcTrigger è una regola che scatta entrando in una fase.
type pcTrigger struct {
	Phase    string `json:"phase"`
	Rule     string `json:"rule"`
	Kind     string `json:"kind"`     // open_review | assign_role | create_epic | …
	Ref      string `json:"ref"`      // chiave dell'oggetto configurato (tipo di valutazione)
	RefName  string `json:"name"`     // nome leggibile dell'oggetto, se noto
	Role     string `json:"role"`     // per assign_role
	When     string `json:"when"`     // condizione della regola
	WhenMet  *bool  `json:"when_met"` // esito sui dati attuali (null = non valutabile qui)
	ActionIf string `json:"action_when"`
}

// pcTodo è una cosa da fare (o da aspettare) per chi guarda.
type pcTodo struct {
	// Kind: decide | compile_review | exam_review | advance | unblock | create_epic | nudge_approval |
	//       wait_approval | wait_review | wait_team | wait_work | wait_project | verify_estimate | wait_estimate | decide_estimate | wait_estimate_decision |
	//       name_estimator | answer_questions | nothing
	Kind   string `json:"kind"`
	Mine   bool   `json:"mine"`
	Key    string `json:"key,omitempty"`    // la valutazione o l'impatto
	Detail string `json:"detail,omitempty"` // nome della fase, del tipo, della fase di approvazione
	Who    string `json:"who,omitempty"`
	Tab    string `json:"tab,omitempty"` // scheda della richiesta dove si agisce
	Count  int    `json:"count,omitempty"`
	// Link: pagina dove si agisce, se non è una scheda ("/assessments/RV-3").
	Link string `json:"link,omitempty"`
	// Missing: i controlli non superati che fermano il passaggio (unblock), per nome.
	Missing []string `json:"missing,omitempty"`
	// Role: il ruolo da assegnare sulla richiesta (name_estimator).
	Role string `json:"role,omitempty"`
}

type pcDelivery struct {
	Epics    []work.EpicView `json:"epics"`
	Progress *work.Progress  `json:"progress,omitempty"`
}

type pathOut struct {
	Key          string       `json:"key"`
	Type         string       `json:"type"` // business_request | impact
	Title        string       `json:"title"`
	RequestKey   string       `json:"request_key"`
	RequestTitle string       `json:"request_title,omitempty"`
	Current      string       `json:"current"`
	Closed       bool         `json:"closed"`
	Phases       []pcPhase    `json:"phases"`
	Process      string       `json:"process,omitempty"`
	Reviews      []pcReview   `json:"reviews"`
	Approvals    []pcApproval `json:"approvals"`
	Impacts      []pcImpact   `json:"impacts"`
	Delivery     *pcDelivery  `json:"delivery"`
	Next         []pcNext     `json:"next"`
	Triggers     []pcTrigger  `json:"triggers"`
	// FactNames: i nomi leggibili dei fatti citati dalle condizioni delle regole (chiave → nome), per
	// mostrarle a parole; i codici restano nelle regole, per chi li vuole leggere.
	FactNames map[string]string `json:"fact_names"`
	// ValueNames: i nomi leggibili dei valori che sono codici, per gli stessi fatti (fatto → valore → nome).
	ValueNames map[string]map[string]string `json:"value_names"`
	Todo       []pcTodo                     `json:"todo"`
	// Guide: i riferimenti allegati al processo (phase null) e alla fase attuale, per chi lavora sulla richiesta.
	Guides []engine.Guide `json:"guides"`
	// VersionNotice: la richiesta è su una versione del processo sostituita da una più nuova (null = in vigore).
	VersionNotice *engine.VersionNotice `json:"version_notice"`
	// ResumeOffer: la richiesta è ritirata (o annullata) e il processo non permette di riprenderla (null = niente da offrire).
	ResumeOffer *engine.ResumeOffer `json:"resume_offer"`
	// PhaseCorrection: chi guarda può riportare la richiesta in una fase già attraversata (null = no).
	PhaseCorrection *engine.PhaseCorrection `json:"phase_correction"`
}

// percorso restituisce il percorso della richiesta o dell'impatto: le fasi del processo, dove si trova e che cosa si può fare.
func (s *Server) percorso(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*pathOut, error) {
		return s.buildPath(r.Context(), tx, p, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// pathGuides aggiunge le guide della fase e del processo e, se la richiesta è aperta, l'avviso di versione deprecata, l'offerta di ripresa e la correzione di fase.
func (s *Server) pathGuides(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, proc *engine.ProcessRef, out *pathOut) {
	if proc != nil {
		if g, err := s.Engine.GuidesFor(ctx, tx, proc.ID, el.State); err == nil {
			out.Guides = g
		}
		if !out.Closed {
			if n, err := s.Engine.VersionNoticeOf(ctx, tx, actor, el); err == nil {
				out.VersionNotice = n
			}
		}
		if o, err := s.Engine.ResumeOfferOf(ctx, tx, actor, el); err == nil {
			out.ResumeOffer = o
		}
		if c, err := s.Engine.PhaseCorrectionOf(ctx, tx, actor, el); err == nil {
			out.PhaseCorrection = c
		}
	}
}

// pathReviews aggiunge i pareri della richiesta (se l'area richieste è attiva) e segna quali sono da compilare per chi guarda.
func (s *Server) pathReviews(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, off map[string]bool, out *pathOut) error {
	var inbox map[string]string // chiave valutazione → compile | team, per chi guarda
	if !off["demand"] {
		inbox = map[string]string{}
		if er, err := s.Reviews.ForElement(ctx, tx, actor, el.ID); err != nil {
			if _, err2 := soft(err); err2 != nil {
				return err2
			}
		} else {
			if ib, err := s.Reviews.Inbox(ctx, tx, actor); err == nil {
				for _, it := range ib.Compile {
					inbox[it.Key] = "compile"
				}
				for _, it := range ib.Team {
					if _, ok := inbox[it.Key]; !ok {
						inbox[it.Key] = "team"
					}
				}
			}
			for _, it := range er.Items {
				if it.Superseded {
					continue
				}
				open := !(it.StateCategory == "done" || it.StateCategory == "cancelled" || it.Stage == "concluded" || it.Stage == "cancelled")
				rv := pcReview{Key: it.Key, Title: it.Title, Type: it.TypeName, Team: it.Team, Stage: it.Stage, Mandatory: it.Mandatory, Open: open}
				if it.Application != nil {
					rv.Impact = *it.Application
				}
				_, rv.Mine = inbox[it.Key]
				out.Reviews = append(out.Reviews, rv)
			}
		}
	}
	return nil
}

// pathApprovals aggiunge le approvazioni in corso: passi fatti, chi si aspetta e se chi guarda può decidere o sollecitare.
func (s *Server) pathApprovals(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, out *pathOut) error {
	apr, err := s.Approvals.ForElement(ctx, tx, actor, el.ID)
	if err != nil {
		return err
	}
	for _, ar := range apr {
		if ar.Status != "pending" {
			continue
		}
		a := pcApproval{Stage: ar.Stage, Status: ar.Status, Waiting: []string{}, StepsAll: len(ar.Steps), CanNudge: ar.CanWithdraw || ar.CanRemind}
		for _, st := range ar.Steps {
			if st.Decision != "pending" && st.Decision != "" {
				a.StepsDone++
				continue
			}
			a.Waiting = append(a.Waiting, st.Approver)
			if st.Yours() {
				a.CanDecide = true
			}
		}
		out.Approvals = append(out.Approvals, a)
	}
	return nil
}

// pathFactNames dà i nomi leggibili dei fatti e dei valori citati dalle condizioni delle regole di ingresso: quelle della regola sono sui fatti della richiesta, quelle delle azioni sui fatti degli impatti.
func (s *Server) pathFactNames(ctx context.Context, tx pgx.Tx, el *engine.Element, out *pathOut) {
	out.FactNames, out.ValueNames = map[string]string{}, map[string]map[string]string{}
	if len(out.Triggers) > 0 {
		if names, values, err := s.Engine.FactAndValueNames(ctx, tx, el.TypeKey, "impact"); err == nil {
			for _, tr := range out.Triggers {
				for _, src := range []string{tr.When, tr.ActionIf} {
					c, err := engine.ParseCondition(src)
					if err != nil {
						continue
					}
					for _, k := range c.Keys() {
						if n, ok := names[k]; ok {
							out.FactNames[k] = n
						}
						if v, ok := values[k]; ok {
							out.ValueNames[k] = v
						}
					}
				}
			}
		}
	}
}

func (s *Server) buildPath(ctx context.Context, tx pgx.Tx, p *auth.Principal, actor engine.Actor, ref string) (*pathOut, error) {
	el, err := s.Engine.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != "business_request" && el.TypeKey != "impact" {
		return nil, engine.InvalidCode("validation.request_path.of_request", "ref", "il percorso è di una richiesta o di un impatto")
	}
	off, err := s.ModulesOff(ctx, p.TenantID)
	if err != nil {
		return nil, err
	}
	out := &pathOut{Key: el.Key, Type: el.TypeKey, Title: el.Title, Current: el.State, RequestKey: el.Key,
		Closed: el.StateCategory == "done" || el.StateCategory == "cancelled",
		Phases: []pcPhase{}, Reviews: []pcReview{}, Approvals: []pcApproval{}, Impacts: []pcImpact{},
		Next: []pcNext{}, Triggers: []pcTrigger{}, Todo: []pcTodo{}, Guides: []engine.Guide{}}
	if el.TypeKey == "impact" && el.ParentID != nil {
		if req, err := s.Engine.Get(ctx, tx, engine.Actor{MemberID: actor.MemberID, Permissions: []string{"element.read"}}, *el.ParentID); err == nil {
			out.RequestKey, out.RequestTitle = req.Key, req.Title
		}
	}

	// Fasi: la linea del processo.
	states, proc, err := s.Engine.Phases(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	out.Phases = phaseLine(states, el.State)
	if proc != nil {
		out.Process = proc.Name
	}

	s.pathGuides(ctx, tx, actor, el, proc, out)

	if err := s.pathReviews(ctx, tx, actor, el, off, out); err != nil {
		return nil, err
	}

	if err := s.pathApprovals(ctx, tx, actor, el, out); err != nil {
		return nil, err
	}

	// Impatti per team.
	if list, err := demand.PathImpacts(ctx, tx, el.ID, el.TypeKey == "business_request"); err == nil {
		out.Impacts = list
	}

	s.pathDelivery(ctx, tx, actor, el, out)

	// Cosa succede dopo: i passaggi possibili, chi li fa, cosa li blocca; le regole dell'ingresso.
	avail, err := s.Engine.Available(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	def := s.loadPcWorkflow(ctx, tx, el)
	cur, _ := stateByName(states, el.State)
	facts, _ := s.Engine.ElementFacts(ctx, tx, el)
	if !out.Closed {
		out.Next = nextSteps(def, states, cur, avail, out.Reviews, out.Approvals)
		out.Triggers = triggersFor(def, out.Next, facts)
		s.nameTriggers(ctx, tx, out.Triggers)
	}
	s.pathFactNames(ctx, tx, el, out)
	if err := s.pathTodo(ctx, tx, actor, el, out, def, states, cur, facts, avail); err != nil {
		return nil, err
	}
	return out, nil
}
