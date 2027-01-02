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
	"regia/internal/modules/testmgmt"
	"regia/internal/modules/todo"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/modules"
	"regia/internal/platform/rbac"
)

const todoLimit = 100

// bodyModules sono i moduli che portano decisioni agli organi: sedute e agende restano finché uno è acceso.
var bodyModules = []string{modules.Demand, modules.Projects, modules.Devsecops, modules.GRC}

type (
	todoDecision   = todo.Decision
	todoImpact     = todo.Impact
	todoTransition = todo.Transition
	todoWeek       = todo.Week
	todoReport     = todo.Report
	todoMeeting    = todo.Meeting
	todoItem       = todo.Item
)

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

// projectWaiting elenca i SAL dichiarati e i deliverable consegnati dai fornitori che aspettano di essere accettati o respinti in un progetto.
// Gli importi li vede chi pianifica; decide il PM o il PMO.
func (s *Server) projectWaiting(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.WaitingOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return waitingOut(items), err
	})
}

// todo restituisce il «Da fare» della persona che chiama: tutto ciò che le chiede un'azione, con i conteggi per sezione.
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

	// Un modulo spento non chiede più niente a nessuno: le sue voci porterebbero a pagine che non rispondono.
	off, err := s.ModulesOff(ctx, p.TenantID)
	if err != nil {
		return nil, err
	}
	more, err := s.collectInbox(r, p, tx, actor, off, out, full)
	if err != nil {
		return nil, err
	}
	if err := s.collectPersonal(ctx, tx, p, actor, off, out, full); err != nil {
		return nil, err
	}

	// Le altre sezioni: richieste, progetti, test, sicurezza, scadenze,
	// auditor, controlli e prese visione.
	smore, err := s.collectSections(ctx, tx, off, actor, out, full)
	if err != nil {
		return nil, err
	}
	cmore, err := s.todoConditions(ctx, tx, actor, out, full)
	if err != nil {
		return nil, err
	}
	smore = smore || cmore
	if modules.AnyOn(off, bodyModules...) {
		if err := s.todoAgenda(ctx, tx, actor, out, full); err != nil {
			return nil, err
		}
	}

	c := &out.Counts
	c.More = more || smore
	c.Total = c.Decisions + c.Reviews + c.Verifications + c.Impacts + c.Time + c.Reports + c.Mentions + c.ConfigChanges +
		c.Requests + c.Projects + c.Tests + c.Security + c.Deadlines + c.Audit + c.Checks + c.Readings + c.Conditions + c.Risks + c.Meetings + c.Agenda
	if full {
		if err := s.collectFullExtras(ctx, tx, p, actor, off, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// collectInbox conta (e, se full, elenca) decisioni, valutazioni e verifiche; restituisce se ce ne sono altre oltre il limite.
func (s *Server) collectInbox(r *http.Request, p *auth.Principal, tx pgx.Tx, actor engine.Actor, off map[string]bool, out *todoResponse, full bool) (bool, error) {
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

	// Valutazioni e verifiche dei requisiti servono sia alla domanda sia ai progetti.
	if !modules.AnyOn(off, modules.Demand, modules.Projects) {
		return more, nil
	}
	rmore, err := s.collectReviews(ctx, tx, actor, out, full)
	return more || rmore, err
}

// collectReviews conta (e, se full, elenca) le valutazioni da compilare o da esaminare e i requisiti da verificare.
func (s *Server) collectReviews(ctx context.Context, tx pgx.Tx, actor engine.Actor, out *todoResponse, full bool) (bool, error) {
	rin, err := s.Reviews.InboxN(ctx, tx, actor, todoLimit)
	if err != nil {
		return false, err
	}
	out.Counts.Reviews = len(rin.Compile) + len(rin.Team) + len(rin.Dispute)
	more := rin.More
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
func (s *Server) collectPersonal(ctx context.Context, tx pgx.Tx, p *auth.Principal, actor engine.Actor, off map[string]bool, out *todoResponse, full bool) error {
	// Impatti del team dell'attore.
	if !off[modules.Demand] {
		imp, err := s.teamImpacts(ctx, tx, actor, full)
		if err != nil {
			return err
		}
		out.Counts.Impacts = len(imp)
		if full {
			out.Impacts = imp
		}
	}

	// Timesheet da inviare o da approvare, status report da scrivere.
	weeks := []todoWeek{}
	if !off[modules.Timesheet] {
		var err error
		if weeks, err = s.timeWeeks(ctx, tx, actor); err != nil {
			return err
		}
	}
	out.Counts.Time = len(weeks)
	reps := []todoReport{}
	if modules.AnyOn(off, modules.Demand, modules.Projects) {
		var err error
		if reps, err = todo.DueReports(ctx, tx, p.MemberID); err != nil {
			return err
		}
	}
	out.Counts.Reports = len(reps)
	if full {
		out.Time, out.Reports = weeks, reps
		out.CanTime = !off[modules.Timesheet] && actor.Has("element.write")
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
func (s *Server) collectFullExtras(ctx context.Context, tx pgx.Tx, p *auth.Principal, actor engine.Actor, off map[string]bool, out *todoResponse) error {
	var err error
	if modules.AnyOn(off, bodyModules...) {
		if out.NextMeeting, err = todo.NextMeeting(ctx, tx, p.MemberID, actor.Has(rbac.ElementRead)); err != nil {
			return err
		}
	}
	if out.Silenced, err = notify.Silenced(ctx, tx, p.MemberID); err != nil {
		return err
	}
	if !off[modules.Projects] {
		if out.Stalled, err = s.todoStalled(ctx, tx, actor); err != nil {
			return err
		}
	}
	if out.Stalled == nil {
		out.Stalled = []todoItem{}
	}
	if !off[modules.Devsecops] {
		if out.Releases, err = s.todoReleaseSummary(ctx, tx, actor); err != nil {
			return err
		}
		if out.ToDecide, err = s.todoToDecide(ctx, tx, actor); err != nil {
			return err
		}
	}
	if s.DevSecOps != nil && !off[modules.Devsecops] {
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
	// La firma dei test si può aprire su una richiesta, ma non decide se finanziarla: niente valutazioni né graduatoria.
	if m.Subject == testmgmt.SubjectAcceptance {
		return d
	}
	if gp != nil {
		d.ReviewsOpen, d.ReviewsMandatoryOpen, d.RequirementsToAccept = gp.Open, gp.Mandatory, gp.Requirements
	}
	if ri := byID[it.ElementID]; ri != nil && rk != nil {
		pos := ri.Position
		d.Score, d.Position, d.RankTotal, d.Mandatory = ri.Score, &pos, len(rk.Items), ri.IsMandatory
		// La graduatoria somma le stime sul budget dell'anno: di chi ha già un budget, in firma o approvato, direbbe altro.
		if it.ApprovalSubject != "budget" && !ri.BudgetApproved {
			cum := ri.CumulativeCents
			d.Funded, d.CumulativeCents, d.BudgetCents = ri.Funded, &cum, rk.BudgetCents
		}
		d.Race = decisionRace(rk.Campaign, ri.Race)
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

// listSilenced elenca gli elementi di cui la persona ha silenziato le notifiche.
func (s *Server) listSilenced(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[string], error) {
		ids, err := notify.Silenced(r.Context(), tx, p.MemberID)
		return itemsOut[string]{Items: ids}, err
	})
}

// silenceElement silenzia le notifiche di un elemento per la persona che chiama; serve poter leggere l'elemento.
func (s *Server) silenceElement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.setSilence(w, r, p, true)
}

// unsilenceElement riattiva le notifiche di un elemento che la persona aveva silenziato.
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

// decisionRace: niente se la richiesta non è in gara, o la paga qualcun altro.
func decisionRace(c *portfolio.Campaign, r *portfolio.Race) *todo.DecisionRace {
	if c == nil || r == nil || r.Outcome == portfolio.RacePaid {
		return nil
	}
	return &todo.DecisionRace{Campaign: c.Title, Open: c.Status == "open", Inside: r.Inside, AmountCents: r.AmountCents, AskedCents: r.AskedCents, Note: r.Note}
}
