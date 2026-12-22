package todo

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	pgx "github.com/jackc/pgx/v5"

	portfoliohttp "regia/internal/api/portfolio"
	profilehttp "regia/internal/api/profile"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/governance"
	"regia/internal/modules/portfolio"
	"regia/internal/modules/reviews"
	"regia/internal/modules/todo"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

const todoLimit = 100

type (
	todoDecision   = todo.Decision
	todoImpact     = todo.Impact
	todoTransition = todo.Transition
	todoWeek       = todo.Week
	todoReport     = todo.Report
	todoMeeting    = todo.Meeting
	todoItem       = todo.Item
)

// preAcceptance sono le fasi dell'impatto in cui il team deve ancora fare qualcosa (processo di partenza
// «impact_standard»): stimare, accettare il perimetro o rimandarlo all'analisi.
var preAcceptance = []string{"Da analizzare", "In analisi", "Stimato"}

type todoReview struct {
	ID              string  `json:"id"`
	Key             string  `json:"key"`
	Title           string  `json:"title"`
	Role            string  `json:"role"` // compile | team
	TypeName        string  `json:"type_name"`
	Team            string  `json:"team"`
	RequestKey      string  `json:"request_key"`
	RequestTitle    string  `json:"request_title"`
	Application     *string `json:"application"`
	Stage           string  `json:"stage"`
	Mandatory       bool    `json:"mandatory"`
	Due             *string `json:"due_on"`
	LateDays        int     `json:"late_days"`
	RequiredTotal   int     `json:"required_total"`
	RequiredMissing int     `json:"required_missing"`
}

type todoVerify struct {
	RequirementKey string    `json:"requirement_key"`
	RequirementID  string    `json:"requirement_id"`
	Title          string    `json:"title"`
	Category       string    `json:"category"`
	ImpactKey      string    `json:"impact_key"`
	Application    string    `json:"application"`
	Team           string    `json:"team"`
	RequestKey     string    `json:"request_key"`
	RequestTitle   string    `json:"request_title"`
	ImplementedBy  *string   `json:"implemented_by"`
	Since          time.Time `json:"since"`
}

type todoCounts struct {
	Decisions     int `json:"decisions"`
	Reviews       int `json:"reviews"`
	Verifications int `json:"verifications"`
	Impacts       int `json:"impacts"`
	Time          int `json:"time"`
	Reports       int `json:"reports"`
	Mentions      int `json:"mentions"`
	// ConfigChanges: modifiche alla configurazione che aspettano la tua approvazione (quattro occhi).
	ConfigChanges int `json:"config_changes"`
	// Altre sezioni (todo_sections.go).
	Requests  int `json:"requests"`
	Projects  int `json:"projects"`
	Tests     int `json:"tests"`
	Security  int `json:"security"`
	Deadlines int `json:"deadlines"`
	Audit     int `json:"audit"`
	Checks    int `json:"checks"`
	Readings  int `json:"readings"`
	// Altri compiti (todo_tasks.go). AuditWatch è in sola lettura: non entra nel totale.
	Risks      int `json:"risks"`
	Meetings   int `json:"meetings"`
	AuditWatch int `json:"audit_watch"`
	// Waiting: firme e approvazioni chieste da me che aspettano altri (todo_waiting.go); non entra nel totale.
	Waiting int  `json:"waiting"`
	Total   int  `json:"total"`
	More    bool `json:"more"`

	// Conditions: condizioni delle approvazioni da soddisfare (todo_conditions.go).
	Conditions int `json:"conditions"`
	// Agenda: date da promettere ed esiti da consegnare degli organi che presiedi (todo_agenda.go).
	Agenda int `json:"agenda"`
}

type todoResponse struct {
	Counts        todoCounts     `json:"counts"`
	Decisions     []todoDecision `json:"decisions"`
	Reviews       []todoReview   `json:"reviews"`
	Verifications []todoVerify   `json:"verifications"`
	Impacts       []todoImpact   `json:"impacts"`
	Time          []todoWeek     `json:"time"`
	Reports       []todoReport   `json:"reports"`
	Mentions      []notify.Item  `json:"mentions"`
	// ConfigProposals: le proposte di modifica sensibile che puoi approvare (docs/development/four-eyes.md).
	ConfigProposals []engine.Proposal `json:"config_proposals"`
	// Altre sezioni (todo_sections.go).
	Requests    []todoItem   `json:"requests"`
	Projects    []todoItem   `json:"projects"`
	Tests       []todoItem   `json:"tests"`
	Security    []todoItem   `json:"security"`
	Deadlines   []todoItem   `json:"deadlines"`
	Audit       []todoItem   `json:"audit"`
	Checks      []todoItem   `json:"checks"`
	Readings    []todoItem   `json:"readings"`
	Risks       []todoItem   `json:"risks"`
	Meetings    []todoItem   `json:"meetings"`
	AuditWatch  []todoItem   `json:"audit_watch"`
	Waiting     []todoItem   `json:"waiting"`
	NextMeeting *todoMeeting `json:"next_meeting"`
	// QuietWindows: finestre di seduta pubblicate, senza prenotazioni e ancora lontane: una riga sola.
	QuietWindows int `json:"quiet_windows"`
	// Stalled: approvazioni ferme sui miei progetti, in sola lettura. Releases: rilasci pianificati.
	Stalled  []todoItem    `json:"stalled"`
	Releases *todoReleases `json:"releases"`
	// ToDecide: le cose da decidere del DevSecOps, per chi gestisce i rilasci o il DevSecOps.
	ToDecide *todoDecide `json:"to_decide"`
	// UnownedVulns: vulnerabilità da correggere senza assegnatario, per chi decide da sicurezza.
	// Non entrano nei conteggi: non sono «tue», ma «Hai finito» non deve nasconderle.
	UnownedVulns *devsecops.UnownedVulns `json:"unowned_vulns"`
	Silenced     []string                `json:"silenced"`
	CanTime      bool                    `json:"can_time"`

	// Conditions: condizioni delle approvazioni da soddisfare (todo_conditions.go).
	Conditions []approval.ConditionTodo `json:"conditions"`
	// Agenda: l'agenda prenotabile degli organi (todo_agenda.go).
	Agenda []governance.BookingTodo `json:"agenda"`
}

func (s *Server) todoRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/todo", shared.InTenant(s.todo))
	mux.HandleFunc("GET /api/v1/todo/count", shared.InTenant(s.todoCount))
	mux.HandleFunc("GET /api/v1/me/profile", shared.InTenant((&profilehttp.Server{State: s.State}).MyProfile)) // «Chi sei per Regia» (roles.go)
	mux.HandleFunc("GET /api/v1/me/silenced", shared.InTenant(s.listSilenced))
	mux.HandleFunc("PUT /api/v1/me/silenced/{id}", shared.InTenant(s.silenceElement))
	mux.HandleFunc("DELETE /api/v1/me/silenced/{id}", shared.InTenant(s.unsilenceElement))
	// SAL e deliverable in attesa del progetto, per la Panoramica.
	mux.HandleFunc("GET /api/v1/projects/{ref}/supplier-waiting", shared.InTenant(s.projectWaiting))
	// «Chiedi il budget alla finanza» dalla richiesta ferma per il budget (todo_budget.go).
	mux.HandleFunc("POST /api/v1/elements/{ref}/budget-ask", shared.InTenant(s.askBudget))
	// Gli epic nati da un work package accettato (todo_tasks.go).
	mux.HandleFunc("GET /api/v1/todo/born-epics/{ref}", shared.InTenant(s.bornEpics))
}

func (s *Server) projectWaiting(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.WaitingOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return waitingOut(items), err
	})
}

func (s *Server) todo(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out *todoResponse
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true, Finance: p.Can(rbac.FinanceRead), Member: p.MemberID}, func(tx pgx.Tx) error {
		var err error
		out, err = s.collectTodo(r, p, tx, true)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// todoCount dà i numeri per il menu e per il campanello: solo ciò che chiede un'azione.
func (s *Server) todoCount(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out *todoResponse
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true, Member: p.MemberID}, func(tx pgx.Tx) error {
		var err error
		out, err = s.collectTodo(r, p, tx, false)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out.Counts)
}

func (s *Server) collectTodo(r *http.Request, p *auth.Principal, tx pgx.Tx, full bool) (*todoResponse, error) {
	ctx := r.Context()
	actor := shared.ActorOf(r, p)
	out := &todoResponse{Decisions: []todoDecision{}, Reviews: []todoReview{}, Verifications: []todoVerify{}, Impacts: []todoImpact{},
		Time: []todoWeek{}, Reports: []todoReport{}, Mentions: []notify.Item{}, Silenced: []string{}, ConfigProposals: []engine.Proposal{}}

	more, err := s.collectInbox(r, p, tx, actor, out, full)
	if err != nil {
		return nil, err
	}
	if err := s.collectPersonal(ctx, tx, p, actor, out, full); err != nil {
		return nil, err
	}

	// Le altre sezioni: richieste, progetti, test, sicurezza, scadenze,
	// auditor, controlli e prese visione.
	smore, err := s.collectSections(ctx, tx, p.TenantID, actor, out, full)
	if err != nil {
		return nil, err
	}
	cmore, err := s.todoConditions(ctx, tx, actor, out, full)
	if err != nil {
		return nil, err
	}
	smore = smore || cmore
	if err := s.todoAgenda(ctx, tx, actor, out, full); err != nil {
		return nil, err
	}

	c := &out.Counts
	c.More = more || smore
	c.Total = c.Decisions + c.Reviews + c.Verifications + c.Impacts + c.Time + c.Reports + c.Mentions + c.ConfigChanges +
		c.Requests + c.Projects + c.Tests + c.Security + c.Deadlines + c.Audit + c.Checks + c.Readings + c.Conditions + c.Risks + c.Meetings + c.Agenda
	if full {
		if err := s.collectFullExtras(ctx, tx, p, actor, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// collectInbox conta (e, se full, elenca) decisioni, valutazioni e verifiche; restituisce se ce ne sono altre oltre il limite.
func (s *Server) collectInbox(r *http.Request, p *auth.Principal, tx pgx.Tx, actor engine.Actor, out *todoResponse, full bool) (bool, error) {
	ctx := r.Context()
	more := false
	// Decisioni: i passi che l'attore può decidere.
	items, err := s.Approvals.Inbox(ctx, tx, actor)
	if err != nil {
		return false, err
	}
	// Le settimane di timesheet hanno la loro sezione («Tempo»): non si contano anche tra le decisioni.
	items = slices.DeleteFunc(items, func(it approval.InboxItem) bool { return it.ApprovalSubject == "timesheet" })
	out.Counts.Decisions = len(items)
	if len(items) > todoLimit {
		items, more = items[:todoLimit], true
	}
	if full {
		if out.Decisions, err = s.decisionContext(r, p, tx, items); err != nil {
			return false, err
		}
	}

	// Valutazioni da compilare o da esaminare.
	rin, err := s.Reviews.InboxN(ctx, tx, actor, todoLimit)
	if err != nil {
		return false, err
	}
	out.Counts.Reviews = len(rin.Compile) + len(rin.Team) + len(rin.Dispute)
	more = more || rin.More
	if full {
		for _, group := range [][]reviews.Summary{rin.Dispute, rin.Compile, rin.Team} {
			for _, x := range group {
				out.Reviews = append(out.Reviews, todoReview{ID: x.ID, Key: x.Key, Title: x.Title, Role: x.Role, TypeName: x.TypeName, Team: x.Team,
					RequestKey: x.RequestKey, RequestTitle: x.RequestTitle, Application: x.Application, Stage: x.Stage, Mandatory: x.Mandatory,
					Due: x.Due, LateDays: x.LateDays, RequiredTotal: x.RequiredTotal, RequiredMissing: x.RequiredMissing})
			}
		}
	}

	// Verifiche: celle da verificare.
	ver, vmore, err := s.Requirements.InboxN(ctx, tx, actor, todoLimit)
	if err != nil {
		return false, err
	}
	out.Counts.Verifications = len(ver)
	more = more || vmore
	if full {
		for _, v := range ver {
			out.Verifications = append(out.Verifications, todoVerify{RequirementKey: v.RequirementKey, RequirementID: v.RequirementID, Title: v.Title, Category: v.Category,
				ImpactKey: v.ImpactKey, Application: v.Application, Team: v.Team, RequestKey: v.RequestKey, RequestTitle: v.RequestTitle,
				ImplementedBy: v.ImplementedBy, Since: v.Since})
		}
	}

	return more, nil
}

// collectPersonal conta (e, se full, elenca) impatti, tempo, status report, menzioni e modifiche di configurazione.
func (s *Server) collectPersonal(ctx context.Context, tx pgx.Tx, p *auth.Principal, actor engine.Actor, out *todoResponse, full bool) error {
	// Impatti del team dell'attore.
	imp, err := s.teamImpacts(ctx, tx, actor, full)
	if err != nil {
		return err
	}
	out.Counts.Impacts = len(imp)
	if full {
		out.Impacts = imp
	}

	// Timesheet da inviare o da approvare, status report da scrivere.
	weeks, err := s.timeWeeks(ctx, tx, actor)
	if err != nil {
		return err
	}
	out.Counts.Time = len(weeks)
	reps, err := todo.DueReports(ctx, tx, p.MemberID)
	if err != nil {
		return err
	}
	out.Counts.Reports = len(reps)
	if full {
		out.Time, out.Reports = weeks, reps
		out.CanTime = actor.Has("element.write")
	}

	// Menzioni non lette (le sole notifiche che chiedono una risposta).
	men, err := unreadMentions(ctx, tx, p.MemberID)
	if err != nil {
		return err
	}
	out.Counts.Mentions = len(men)
	if full {
		out.Mentions = men
	}

	// Modifiche alla configurazione da approvare (quattro occhi): quelle che l'attore può decidere.
	props, err := s.FourEyes.Proposals(ctx, tx, actor, engine.ProposalFilter{ToDo: true, Limit: todoLimit})
	if err != nil {
		return err
	}
	out.Counts.ConfigChanges = len(props)
	if full {
		out.ConfigProposals = props
	}
	return nil
}

// collectFullExtras carica le parti che compaiono solo nella pagina completa: prossima riunione, silenziate, ferme, rilasci e vulnerabilità senza responsabile.
func (s *Server) collectFullExtras(ctx context.Context, tx pgx.Tx, p *auth.Principal, actor engine.Actor, out *todoResponse) error {
	var err error
	if out.NextMeeting, err = todo.NextMeeting(ctx, tx, p.MemberID, actor.Has(rbac.ElementRead)); err != nil {
		return err
	}
	if out.Silenced, err = notify.Silenced(ctx, tx, p.MemberID); err != nil {
		return err
	}
	if out.Stalled, err = s.todoStalled(ctx, tx, actor); err != nil {
		return err
	}
	if out.Stalled == nil {
		out.Stalled = []todoItem{}
	}
	if off, err := s.ModulesOff(ctx, p.TenantID); err != nil {
		return err
	} else if !off["devsecops"] {
		if out.Releases, err = s.todoReleaseSummary(ctx, tx, actor); err != nil {
			return err
		}
		if out.ToDecide, err = s.todoToDecide(ctx, tx, actor); err != nil {
			return err
		}
	}
	if s.DevSecOps != nil {
		if out.UnownedVulns, err = s.DevSecOps.Unowned(ctx, tx, actor); err != nil {
			return err
		}
	}
	return nil
}

// decisionContext arricchisce i passi con tipo, organo e, per le richieste, punteggio, posizione in
// graduatoria, budget e cosa manca (valutazioni obbligatorie aperte, requisiti da accettare).
func (s *Server) decisionContext(r *http.Request, p *auth.Principal, tx pgx.Tx, items []approval.InboxItem) ([]todoDecision, error) {
	ctx := r.Context()
	out := make([]todoDecision, 0, len(items))
	if len(items) == 0 {
		return out, nil
	}
	stepIDs := make([]string, len(items))
	for i, it := range items {
		stepIDs[i] = it.StepID
	}
	metas, err := todo.DecisionMetas(ctx, tx, stepIDs)
	if err != nil {
		return nil, err
	}

	// Valutazioni obbligatorie aperte e requisiti da accettare, per richiesta.
	elIDs := make([]string, len(items))
	for i, it := range items {
		elIDs[i] = it.ElementID
	}
	gap, err := todo.DecisionGaps(ctx, tx, elIDs)
	if err != nil {
		return nil, err
	}

	rk, byID := s.decisionRanking(r, p, tx, items, metas)
	for _, it := range items {
		out = append(out, newTodoDecision(it, metas[it.StepID], gap[it.ElementID], rk, byID))
	}
	if err := fillDecisionSummaries(ctx, tx, out); err != nil {
		return nil, err
	}
	if err := todo.FillDecisionContext(ctx, tx, out); err != nil {
		return nil, err
	}
	if err := todo.FillVulnExceptions(ctx, tx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// decisionRanking legge la graduatoria una volta sola, e solo se c'è almeno una richiesta tra le decisioni.
func (s *Server) decisionRanking(r *http.Request, p *auth.Principal, tx pgx.Tx, items []approval.InboxItem, metas map[string]todo.DecisionMeta) (*portfolio.Ranking, map[string]*portfolio.Item) {
	var rk *portfolio.Ranking
	var err error
	byID := map[string]*portfolio.Item{}
	for _, it := range items {
		if metas[it.StepID].Type == "business_request" {
			if rk, err = (&portfoliohttp.Server{State: s.State}).RankingScoped(r, p, tx, nil); err != nil {
				rk = nil // senza i permessi sulla graduatoria la riga resta senza posizione
			}
			break
		}
	}
	if rk != nil {
		for _, it := range rk.Items {
			byID[it.ID] = it
		}
	}
	return rk, byID
}

// newTodoDecision compone la riga di una decisione con tipo, esiti, lacune e posizione in graduatoria.
func newTodoDecision(it approval.InboxItem, m todo.DecisionMeta, gp *todo.DecisionGap, rk *portfolio.Ranking, byID map[string]*portfolio.Item) todoDecision {
	d := todoDecision{InboxItem: it, Subject: m.Subject, Type: m.Type, Body: m.Body, IsRequest: m.Type == "business_request"}
	if m.Subject == "stage_gate" && len(m.Rules) > 0 {
		var pol approval.Policy
		if json.Unmarshal(m.Rules, &pol) == nil {
			d.ToApprove, d.ToReject, d.ToDefer = pol.Outcomes.Approve, pol.Outcomes.Reject, pol.Outcomes.Defer
		}
	}
	if gp != nil {
		d.ReviewsOpen, d.ReviewsMandatoryOpen, d.RequirementsToAccept = gp.Open, gp.Mandatory, gp.Requirements
	}
	if ri := byID[it.ElementID]; ri != nil && rk != nil {
		pos := ri.Position
		cum := ri.CumulativeCents
		d.Score, d.Position, d.RankTotal, d.Funded, d.CumulativeCents, d.BudgetCents, d.Mandatory = ri.Score, &pos, len(rk.Items), ri.Funded, &cum, rk.BudgetCents, ri.IsMandatory
	}
	return d
}

// fillDecisionSummaries aggiunge alle richieste le prime righe della descrizione e alle change request che cosa cambiano, per decidere senza aprire il progetto.
func fillDecisionSummaries(ctx context.Context, tx pgx.Tx, out []todoDecision) error {
	// Di cosa si tratta: le prime righe della descrizione delle richieste.
	var reqIDs []string
	for _, d := range out {
		if d.IsRequest && d.ElementID != "" {
			reqIDs = append(reqIDs, d.ElementID)
		}
	}
	if len(reqIDs) > 0 {
		sums, err := todo.RequestSummaries(ctx, tx, reqIDs)
		if err != nil {
			return err
		}
		for i := range out {
			out[i].Summary = sums[out[i].ElementID]
		}
	}
	// Change request: chi decide legge il motivo e che cosa cambia senza aprire il progetto.
	var crs []string
	for _, d := range out {
		if d.ApprovalSubject == approval.AreaChangeRequest && d.ElementID != "" {
			crs = append(crs, d.ElementID)
		}
	}
	if len(crs) > 0 {
		changes, err := todo.PendingChanges(ctx, tx, crs)
		if err != nil {
			return err
		}
		for i := range out {
			if out[i].ApprovalSubject == approval.AreaChangeRequest {
				out[i].Change = changes[out[i].ElementID]
			}
		}
	}
	return nil
}

// teamImpacts: gli impatti di cui l'attore è referente del team (sull'impatto, del team o membro del team)
// e che aspettano una stima o una decisione del team. Con full anche passaggi disponibili e capacità.
func (s *Server) teamImpacts(ctx context.Context, tx pgx.Tx, actor engine.Actor, full bool) ([]todoImpact, error) {
	involved, err := todo.MemberHasImpacts(ctx, tx, actor.MemberID)
	if err != nil || !involved {
		return []todoImpact{}, err
	}
	out, err := todo.TeamImpactRows(ctx, tx, actor.MemberID, preAcceptance)
	if err != nil || !full || len(out) == 0 {
		return out, err
	}
	if err := s.fillImpactTransitions(ctx, tx, actor, out); err != nil {
		return nil, err
	}
	s.fillImpactCapacity(ctx, tx, actor, out)
	return out, nil
}

// fillImpactTransitions aggiunge a ogni impatto i passaggi disponibili e chi può correggere la stima.
func (s *Server) fillImpactTransitions(ctx context.Context, tx pgx.Tx, actor engine.Actor, out []todoImpact) error {
	// Passaggi disponibili, e chi può correggere la stima.
	for i := range out {
		el, err := s.Engine.Get(ctx, tx, actor, out[i].ID)
		if err != nil {
			continue
		}
		tr, err := s.Engine.Available(ctx, tx, actor, el)
		if err != nil {
			return err
		}
		for _, t := range tr {
			out[i].Transitions = append(out[i].Transitions, todoTransition{To: t.To, Label: t.Label, Forward: t.Forward, CommentRequired: t.CommentRequired, Blocked: t.Blocked})
		}
		ok := actor.Has("element.write")
		if !ok {
			if ok, err = engine.HasRole(ctx, tx, out[i].ID, actor.MemberID, []string{"team_lead", "technical_analyst"}); err != nil {
				return err
			}
		}
		out[i].CanEstimate = ok
	}
	return nil
}

// fillImpactCapacity aggiunge la capacità libera del team nelle settimane dell'impatto; se il piano non si legge le righe restano senza.
func (s *Server) fillImpactCapacity(ctx context.Context, tx pgx.Tx, actor engine.Actor, out []todoImpact) {
	// Capacità libera del team nelle settimane dell'impatto.
	if actor.Has("element.read") {
		today := time.Now().UTC()
		from, to := today.Format(time.DateOnly), today.AddDate(0, 0, 28).Format(time.DateOnly)
		for _, i := range out {
			if i.From != nil && *i.From < from {
				from = *i.From
			}
			if i.To != nil && *i.To > to {
				to = *i.To
			}
		}
		if to > time.Now().UTC().AddDate(2, 0, 0).Format(time.DateOnly) {
			to = time.Now().UTC().AddDate(2, 0, 0).Format(time.DateOnly)
		}
		loads, err := s.Planning.Load(ctx, tx, actor, from, to)
		if err == nil {
			byTeam := map[string][]struct {
				week      string
				cap, load float64
			}{}
			for _, tl := range loads {
				for _, wk := range tl.Weeks {
					byTeam[tl.ID] = append(byTeam[tl.ID], struct {
						week      string
						cap, load float64
					}{wk.Week, wk.Capacity, wk.Load})
				}
			}
			for k := range out {
				i := &out[k]
				if i.TeamID == nil {
					continue
				}
				a, b := today.Format(time.DateOnly), today.AddDate(0, 0, 28).Format(time.DateOnly)
				if i.From != nil {
					a = *i.From
				}
				if i.To != nil {
					b = *i.To
				}
				var capD, loadD float64
				n := 0
				for _, wk := range byTeam[*i.TeamID] {
					// La settimana (lunedì) tocca l'intervallo [a, b]?
					wkEnd := weekEnd(wk.week)
					if wkEnd < a || wk.week > b {
						continue
					}
					capD += wk.cap
					loadD += wk.load
					n++
				}
				if n > 0 {
					free := capD - loadD
					i.CapacityDays, i.LoadDays, i.FreeDays, i.Weeks = &capD, &loadD, &free, n
				}
			}
		}
	}
}

// weekEnd è la domenica della settimana che inizia il lunedì indicato (AAAA-MM-GG).
func weekEnd(monday string) string {
	t, err := time.Parse(time.DateOnly, monday)
	if err != nil {
		return monday
	}
	return t.AddDate(0, 0, 6).Format(time.DateOnly)
}

// timeWeeks: le settimane da inviare (con ore registrate e non ancora inviate; la corrente dal venerdì)
// e quelle inviate da altri che l'attore deve approvare.
func (s *Server) timeWeeks(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoWeek, error) {
	out := []todoWeek{}
	st, err := s.Work.TimeSettings(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	if st.RequireApproval && actor.MemberID != "" {
		now := time.Now()
		monday := now.AddDate(0, 0, -((int(now.Weekday()) + 6) % 7)).Format(time.DateOnly)
		weeks, err := todo.UnsubmittedWeeks(ctx, tx, actor.MemberID, monday)
		if err != nil {
			return nil, err
		}
		for _, w := range weeks {
			// La settimana in corso si invia dal venerdì.
			if w.Week == monday && now.Weekday() != time.Friday && now.Weekday() != time.Saturday && now.Weekday() != time.Sunday {
				continue
			}
			w.Kind = "submit"
			out = append(out, w)
		}
	}
	pend, err := s.Work.PendingWeeks(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for _, pw := range pend {
		days, err := todo.WeekDayMinutes(ctx, tx, pw.MemberID, pw.Week)
		if err != nil {
			return nil, err
		}
		w := todoWeek{Kind: "approve", Week: pw.Week, Minutes: pw.Minutes, MemberID: pw.MemberID, Member: pw.Member, Days: days}
		if pw.Correction != nil {
			w.Kind, w.Reason = "correction", *pw.Correction
		}
		out = append(out, w)
	}
	return out, nil
}

func unreadMentions(ctx context.Context, tx pgx.Tx, memberID string) ([]notify.Item, error) {
	out := []notify.Item{}
	var cursor string
	// Le notifiche arrivano per data: si leggono finché non bastano cento menzioni (o finiscono).
	for page := 0; page < 5 && len(out) < todoLimit; page++ {
		pg, err := notify.List(ctx, tx, memberID, true, 200, cursor)
		if err != nil {
			return nil, err
		}
		for _, it := range pg.Items {
			if it.Kind == notify.KindMention {
				out = append(out, it)
			}
		}
		if pg.Next == "" {
			break
		}
		cursor = pg.Next
	}
	return out, nil
}

func (s *Server) listSilenced(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[string], error) {
		ids, err := notify.Silenced(r.Context(), tx, p.MemberID)
		return itemsOut[string]{Items: ids}, err
	})
}

func (s *Server) silenceElement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.setSilence(w, r, p, true)
}

func (s *Server) unsilenceElement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.setSilence(w, r, p, false)
}

func (s *Server) setSilence(w http.ResponseWriter, r *http.Request, p *auth.Principal, on bool) {
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		el, err := s.Engine.Get(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		if err != nil {
			return err
		}
		return notify.Silence(r.Context(), tx, p.MemberID, el.ID, on)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
