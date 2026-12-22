package demand

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/projects"
	"regia/internal/modules/reviews"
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

func (s *Server) applyProcessProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.ProposalResult, error) {
		return s.Engine.ApplyProposal(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("key"))
	})
}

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

func (s *Server) correctPhase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.CorrectPhaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Engine.CorrectPhase(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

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
	//       wait_approval | wait_review | wait_team | wait_work | wait_project | nothing
	Kind   string `json:"kind"`
	Mine   bool   `json:"mine"`
	Key    string `json:"key,omitempty"`    // la valutazione o l'impatto
	Detail string `json:"detail,omitempty"` // nome della fase, del tipo, della fase di approvazione
	Who    string `json:"who,omitempty"`
	Tab    string `json:"tab,omitempty"` // scheda della richiesta dove si agisce
	Count  int    `json:"count,omitempty"`
	// Link: pagina dove si agisce, se non è una scheda ("/assessments/RV-3").
	Link string `json:"link,omitempty"`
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

// pathTodo compone le voci «Da fare» del percorso: progetto annullato, voci calcolate dallo stato della richiesta e, se
// il progetto porta avanti la richiesta, senza l'attesa dei team; le voci che aspettano solo il progetto sostituiscono quelle da sbloccare.
func (s *Server) pathTodo(ctx context.Context, tx pgx.Tx, el *engine.Element, out *pathOut, def *engine.Workflow, states []engine.State, cur engine.State, facts engine.Facts, avail []engine.TransitionView) error {
	// Progetto annullato: la richiesta è ferma fuori percorso e aspetta la scelta di chi governa la domanda (la
	// stessa voce di «Da fare», todo_canceled_project.go). I passaggi da lì non sono «in avanti»: senza questa
	// riga la pagina direbbe che non c'è niente da fare.
	if cur.OffPath && !out.Closed {
		if c, perr := engine.ParseCondition(projects.FactOpenProjects + ": <1 " + projects.FactCancelledProjects + ": >0"); perr == nil && facts != nil && c.Eval(facts) {
			if len(avail) > 0 {
				out.Todo = append(out.Todo, pcTodo{Kind: "project_cancelled", Mine: true, Key: el.Key})
			} else {
				out.Todo = append(out.Todo, pcTodo{Kind: "project_cancelled_wait", Key: el.Key})
			}
		}
	}
	for _, t := range buildTodo(el.Key, el.TypeKey, out) {
		if t.Kind == "nothing" && len(out.Todo) > 0 {
			continue
		}
		out.Todo = append(out.Todo, t)
	}
	// Quando è il progetto a portare avanti la richiesta, le aree toccate le stimano i team nel progetto (sono i
	// suoi work package): la richiesta non aspetta i team, e non ha un piano suo da aprire.
	if s.ProjectLed(ctx, tx, el) {
		out.Todo = slices.DeleteFunc(out.Todo, func(t pcTodo) bool { return t.Kind == "wait_team" })
	}
	// Il passaggio in avanti aspetta solo il progetto nato dalla richiesta: non c'è niente da sbloccare qui.
	if wp, err := s.waitsProject(ctx, tx, el, def, states, cur); err != nil {
		return err
	} else if wp != nil {
		out.Todo = slices.DeleteFunc(out.Todo, func(t pcTodo) bool { return t.Kind == "unblock" || t.Kind == "nothing" })
		out.Todo = append(out.Todo, *wp)
	}
	return nil
}

// pathDelivery aggiunge il lavoro (richiesta → impatti → epic → story, la stessa funzione della scheda «Piano») e, se chi guarda può creare epic, la voce da fare.
func (s *Server) pathDelivery(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, out *pathOut) {
	if dv, err := s.Work.DeliveryOf(ctx, tx, actor, el.ID); err == nil && dv != nil {
		if len(dv.Epics) > 0 || dv.CanCreateEpic {
			out.Delivery = &pcDelivery{Epics: dv.Epics, Progress: dv.Progress}
		}
		if dv.CanCreateEpic {
			out.Todo = append(out.Todo, pcTodo{Kind: "create_epic", Mine: true, Key: el.Key, Tab: "plan"})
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
	if err := s.pathTodo(ctx, tx, el, out, def, states, cur, facts, avail); err != nil {
		return nil, err
	}
	return out, nil
}

// phaseLine segna le fasi del percorso: fatte, attuale, prossime. Le fasi fuori percorso (sospensioni,
// esiti negativi) restano nell'elenco ma sono marcate off_path; il client le mostra solo se sono l'attuale.
func phaseLine(states []engine.State, current string) []pcPhase {
	out := []pcPhase{}
	idx := -1
	for i, st := range states {
		if strings.EqualFold(st.Name, current) {
			idx = i
		}
	}
	// Una fase fuori percorso come attuale: il resto del percorso non è «fatto» né «prossimo» con certezza.
	curOff := idx >= 0 && states[idx].OffPath
	for i, st := range states {
		ph := pcPhase{Name: st.Name, Labels: st.Labels, Category: st.Category, OffPath: st.OffPath, Status: "next"}
		switch {
		case i == idx:
			ph.Status = "current"
		case idx >= 0 && i < idx && !curOff:
			ph.Status = "done"
		}
		out = append(out, ph)
	}
	return out
}

func stateByName(states []engine.State, name string) (engine.State, bool) {
	for _, st := range states {
		if strings.EqualFold(st.Name, name) {
			return st, true
		}
	}
	return engine.State{}, false
}

// loadPcWorkflow legge la versione di processo in uso dall'elemento (stessa riga che usa il motore).
func (s *Server) loadPcWorkflow(ctx context.Context, tx pgx.Tx, el *engine.Element) *engine.Workflow {
	if el.ProcessVersionID == nil {
		return nil
	}
	raw, err := engine.ProcessVersionDefinition(ctx, tx, *el.ProcessVersionID)
	if err != nil {
		return nil
	}
	w := &engine.Workflow{}
	if json.Unmarshal(raw, w) != nil {
		return nil
	}
	return w
}

// openMandatoryReviews conta le valutazioni obbligatorie ancora aperte e i team che le devono fare, senza ripetizioni.
func openMandatoryReviews(reviews []pcReview) (int, []string) {
	mand, teams := 0, []string{}
	for _, rv := range reviews {
		if rv.Open && rv.Mandatory {
			mand++
			if rv.Team != "" && !slices.Contains(teams, rv.Team) {
				teams = append(teams, rv.Team)
			}
		}
	}
	return mand, teams
}

// forwardFirst porta in testa i passaggi in avanti, senza cambiare l'ordine degli altri.
func forwardFirst(out []pcNext) {
	slices.SortStableFunc(out, func(a, b pcNext) int {
		switch {
		case a.Forward && !b.Forward:
			return -1
		case !a.Forward && b.Forward:
			return 1
		}
		return 0
	})
}

// nextSteps elenca i passaggi che partono dalla fase attuale: quelli in avanti per primi. Per ognuno,
// i motivi che oggi lo bloccano (dal motore) e cosa si aspetta: valutazioni obbligatorie aperte e
// approvazioni in sospeso. Se il processo non è leggibile, restano i passaggi disponibili per l'attore.
func nextSteps(def *engine.Workflow, states []engine.State, cur engine.State, avail []engine.TransitionView, reviews []pcReview, approvals []pcApproval) []pcNext {
	out := []pcNext{}
	seen := map[string]bool{}
	mand, teams := openMandatoryReviews(reviews)
	add := func(to, label string, forward bool, roles []string, mine bool, blocked []string) {
		key := strings.ToLower(to)
		if seen[key] {
			return
		}
		seen[key] = true
		n := pcNext{To: to, Label: label, Forward: forward, Roles: roles, Mine: mine, Blocked: []string{}, Waiting: []pcWaiting{}}
		if blocked != nil {
			n.Blocked = blocked
		}
		if forward {
			if mand > 0 {
				n.Waiting = append(n.Waiting, pcWaiting{Kind: "reviews", Count: mand, Who: strings.Join(teams, ", ")})
			}
			for _, a := range approvals {
				n.Waiting = append(n.Waiting, pcWaiting{Kind: "approval", Who: strings.Join(a.Waiting, ", "), Count: len(a.Waiting)})
			}
		}
		out = append(out, n)
	}
	mine := map[string]pcNext{}
	for _, a := range avail {
		mine[strings.ToLower(a.To)] = pcNext{Forward: a.Forward, Blocked: a.Blocked, Label: a.Label}
	}
	if def != nil {
		for _, tr := range def.Transitions {
			if tr.System || !startsFromState(tr, cur) {
				continue
			}
			m, isMine := mine[strings.ToLower(tr.To)]
			fwd := forwardTo(states, cur, tr.To)
			label := tr.Label
			if label == "" {
				label = m.Label
			}
			add(tr.To, label, fwd, tr.Roles, isMine, m.Blocked)
		}
	}
	for _, a := range avail {
		add(a.To, a.Label, a.Forward, nil, true, a.Blocked)
	}
	forwardFirst(out)
	return out
}

// startsFromState replica la regola del motore: da una fase indicata, o da «*» se non è terminale.
func startsFromState(t engine.Transition, from engine.State) bool {
	terminal := from.Category == "done" || from.Category == "cancelled"
	if strings.EqualFold(t.To, from.Name) {
		return false
	}
	for _, f := range t.From {
		if strings.EqualFold(f, from.Name) {
			return true
		}
	}
	return slices.Contains(t.From, "*") && !terminal
}

func forwardTo(states []engine.State, from engine.State, to string) bool {
	fi, ti := -1, -1
	for i, st := range states {
		if st.ID == from.ID {
			fi = i
		}
		if strings.EqualFold(st.Name, to) {
			ti = i
			if st.OffPath {
				return false
			}
		}
	}
	return fi >= 0 && ti > fi
}

// triggersFor: le regole che scattano entrando nelle fasi di arrivo dei passaggi in avanti. Una
// condizione della regola sui fatti della richiesta si valuta qui; quella propria dell'azione (sui fatti
// di ciascun impatto) resta da leggere.
func triggersFor(def *engine.Workflow, next []pcNext, facts engine.Facts) []pcTrigger {
	out := []pcTrigger{}
	if def == nil {
		return out
	}
	targets := map[string]string{}
	for _, n := range next {
		if n.Forward {
			targets[strings.ToLower(n.To)] = n.To
		}
	}
	for _, r := range def.Rules {
		phase, ok := strings.CutPrefix(r.On, "enter:")
		if !ok {
			continue
		}
		name, ok := targets[strings.ToLower(strings.TrimSpace(phase))]
		if !ok {
			continue
		}
		var met *bool
		if r.When != "" && facts != nil {
			if c, err := engine.ParseCondition(r.When); err == nil {
				v := c.Eval(facts)
				met = &v
			}
		}
		for _, a := range r.Actions {
			out = append(out, pcTrigger{Phase: name, Rule: r.Name, Kind: a.Kind, Ref: a.Ref, Role: a.Role, When: r.When, WhenMet: met, ActionIf: a.When})
		}
	}
	return out
}

// nameTriggers dà il nome leggibile ai tipi di valutazione citati dalle regole.
func (s *Server) nameTriggers(ctx context.Context, tx pgx.Tx, ts []pcTrigger) {
	for i := range ts {
		if ts[i].Kind != "open_review" || ts[i].Ref == "" {
			continue
		}
		if name, err := reviews.TypeNameByKey(ctx, tx, ts[i].Ref); err == nil {
			ts[i].RefName = name
		}
	}
}

// waitsProject: se ogni passaggio in avanti dalla fase attuale ha un cancello non superato che dipende dal progetto
// della richiesta (rimedio «project»: che sia partito, o che sia chiuso), la voce dice che si aspetta lui.
func (s *Server) waitsProject(ctx context.Context, tx pgx.Tx, el *engine.Element, def *engine.Workflow, states []engine.State, cur engine.State) (*pcTodo, error) {
	if def == nil {
		return nil, nil
	}
	found := false
	var facts engine.Facts
	var err error
	for _, tr := range def.Transitions {
		if tr.System || !startsFromState(tr, cur) || !forwardTo(states, cur, tr.To) {
			continue
		}
		waits := false
		for _, k := range tr.Gates {
			i := slices.IndexFunc(def.Gates, func(g engine.Gate) bool { return g.Key == k })
			if i < 0 {
				continue
			}
			if r := engine.GateRemedy(def.Gates[i]); r != nil && r.Kind == "project" {
				if facts == nil {
					if facts, err = s.Engine.ElementFacts(ctx, tx, el); err != nil {
						return nil, err
					}
				}
				if c, perr := engine.ParseCondition(def.Gates[i].Condition); perr == nil && !c.Eval(facts) {
					waits = true
				}
			}
		}
		if !waits {
			return nil, nil
		}
		found = true
	}
	if !found {
		return nil, nil
	}
	first, err := s.openProjectOf(ctx, tx, el.ID)
	if err != nil || first == nil {
		return nil, err
	}
	return &pcTodo{Kind: "wait_project", Key: first.Key, Detail: first.State, Link: "/e/" + first.Key}, nil
}

// openProjectOf: il primo progetto nato dalla richiesta che non è né chiuso né annullato (nil se non c'è): è lui
// che la richiesta aspetta.
func (s *Server) openProjectOf(ctx context.Context, tx pgx.Tx, requestID string) (*engine.Element, error) {
	ids, err := projects.ProjectIDsOfRequest(ctx, tx, requestID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		p, err := s.Engine.Get(ctx, tx, engine.SystemReader, id)
		if err != nil {
			continue // progetto non leggibile: resta la voce di prima
		}
		_, cat, err := s.Engine.MeaningOfElement(ctx, tx, id)
		if err != nil || cat == "done" || cat == "cancelled" {
			continue // chiuso o annullato: non è lui che si aspetta
		}
		return p, nil
	}
	return nil, nil
}

// waitingTodos elenca ciò che si aspetta e non è di chi guarda: approvazioni, valutazioni e, per una richiesta, i team degli impatti. Chi può sollecitare o ritirare
// l'approvazione non è solo in attesa: la cosa è sua, e porta alla scheda Approvazioni.
func waitingTodos(key, typ string, o *pathOut) []pcTodo {
	out := []pcTodo{}
	for _, a := range o.Approvals {
		switch {
		case a.CanDecide:
		case a.CanNudge:
			out = append(out, pcTodo{Kind: "nudge_approval", Mine: true, Key: key, Detail: a.Stage, Who: strings.Join(a.Waiting, ", "), Tab: "approvals"})
		default:
			out = append(out, pcTodo{Kind: "wait_approval", Key: key, Detail: a.Stage, Who: strings.Join(a.Waiting, ", "), Tab: "approvals"})
		}
	}
	open, teams := 0, []string{}
	for _, rv := range o.Reviews {
		if rv.Open && !rv.Mine {
			open++
			if rv.Team != "" && !slices.Contains(teams, rv.Team) {
				teams = append(teams, rv.Team)
			}
		}
	}
	if open > 0 {
		out = append(out, pcTodo{Kind: "wait_review", Key: key, Count: open, Who: strings.Join(teams, ", "), Tab: "assessments"})
	}
	if typ == "business_request" {
		pend, tm := 0, []string{}
		for _, im := range o.Impacts {
			if im.StateCategory != "done" && im.StateCategory != "cancelled" {
				pend++
				if im.Team != "" && !slices.Contains(tm, im.Team) {
					tm = append(tm, im.Team)
				}
			}
		}
		if pend > 0 {
			out = append(out, pcTodo{Kind: "wait_team", Key: key, Count: pend, Who: strings.Join(tm, ", "), Tab: "plan"})
		}
	}
	return out
}

// buildTodo: cosa tocca a chi guarda, e se non tocca a lui, chi si aspetta. Prima ciò che è suo.
func buildTodo(key, typ string, o *pathOut) []pcTodo {
	out := []pcTodo{}
	for _, a := range o.Approvals {
		if a.CanDecide {
			out = append(out, pcTodo{Kind: "decide", Mine: true, Key: key, Detail: a.Stage, Tab: "approvals"})
		}
	}
	for _, rv := range o.Reviews {
		if !rv.Open || !rv.Mine {
			continue
		}
		kind := "exam_review"
		if rv.Stage == "compile" || rv.Stage == "clarification" {
			kind = "compile_review"
		}
		out = append(out, pcTodo{Kind: kind, Mine: true, Key: rv.Key, Detail: rv.Type, Who: rv.Team, Link: "/assessments/" + rv.Key})
	}
	for _, n := range o.Next {
		if !n.Forward || !n.Mine {
			continue
		}
		if len(n.Blocked) == 0 {
			out = append(out, pcTodo{Kind: "advance", Mine: true, Key: key, Detail: n.To, Tab: "activity"})
		} else {
			out = append(out, pcTodo{Kind: "unblock", Mine: true, Key: key, Detail: n.To, Tab: "activity"})
		}
		break
	}
	out = append(out, waitingTodos(key, typ, o)...)
	if o.Delivery != nil && o.Delivery.Progress != nil && o.Delivery.Progress.Total > 0 && o.Delivery.Progress.Done < o.Delivery.Progress.Total {
		out = append(out, pcTodo{Kind: "wait_work", Key: key, Count: o.Delivery.Progress.Total - o.Delivery.Progress.Done, Tab: "plan"})
	}
	if len(out) == 0 {
		out = append(out, pcTodo{Kind: "nothing", Key: key})
	}
	return out
}
