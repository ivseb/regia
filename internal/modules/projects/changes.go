package projects

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// Change request.
//
// Quando una modifica del piano porta una milestone o la fine del progetto oltre la tolleranza
// in giorni, nasce da sola una change request: un elemento di tipo change_request figlio del
// progetto, con il piano proposto (la fotografia del piano in quel momento) e gli scostamenti.
// Il PM ne può aprire una anche a mano (per esempio quando è il budget a sforare). La change
// request passa dal motore delle approvazioni, come il cancello di fase: soggetto
// change_request sul progetto, politica «Change request» (di partenza decide lo sponsor).
// Approvata, il piano proposto diventa la nuova baseline; respinta, la baseline resta e il
// piano resta fuori tolleranza finché il PM non lo riporta dentro o ne apre un'altra.
// Una sola change request aperta (da inviare o in approvazione) per progetto.
//
// Se l'approvazione non può partire (nessuna politica, manca lo sponsor), la change request
// resta «da inviare» con il motivo, e il PM la invia quando ha sistemato.

// Deviation è uno scostamento oltre le tolleranze registrato nella change request. Kind è
// milestone o project (la fine del progetto), scope_added o scope_removed (voce aggiunta
// o tolta rispetto alla baseline), budget (costo oltre la tolleranza, in Pct); i titoli
// si leggono dal piano a chi può.
type Deviation struct {
	ItemID      string   `json:"id"`
	Kind        string   `json:"kind"`
	Key         string   `json:"key"`
	Title       string   `json:"title"`
	BaselineEnd *string  `json:"baseline_end"`
	End         *string  `json:"end"`
	Days        int      `json:"days"`
	Pct         *float64 `json:"pct,omitempty"`
	Restricted  bool     `json:"restricted,omitempty"`
}

const (
	DevScopeAdded   = "scope_added"
	DevScopeRemoved = "scope_removed"
	DevBudget       = "budget"
)

// Blocker è il motivo per cui l'approvazione non è partita (codice di errore e parametri).
type Blocker struct {
	Code string `json:"code"`
	// Chiavi e tipi dipendono dalla validazione del motore delle approvazioni.
	Params map[string]any `json:"params,omitempty"`
}

// ChangeRequest è una change request del progetto.
type ChangeRequest struct {
	ID            string `json:"id"`
	Key           string `json:"key"`
	Title         string `json:"title"`
	State         string `json:"state"`
	StateCategory string `json:"state_category"`
	// Status: draft (da inviare) | pending | approved | rejected | withdrawn.
	Status            string      `json:"status"`
	Origin            string      `json:"origin"` // tolerance | manual
	Reason            string      `json:"reason"`
	Baseline          *int        `json:"baseline"`
	NewBaseline       *int        `json:"new_baseline"`
	NewBaselineID     *string     `json:"new_baseline_id"`
	ApprovalRequestID *string     `json:"approval_request_id"`
	Blocked           *Blocker    `json:"blocked"`
	Deviations        []Deviation `json:"deviations"`
	// BudgetPct: scostamento del budget alla nascita, solo a chi vede il budget.
	BudgetPct *float64  `json:"budget_pct"`
	Tolerance Tolerance `json:"tolerance"`
	// Scadenza e budget chiesti dal PM: ProposedEnd è la nuova scadenza del progetto, che
	// all'approvazione prende il posto della precedente (CurrentTarget, quella in vigore alla
	// nascita); ProposedBudgetCents è il nuovo importo, solo dichiarato (CurrentBudgetCents è
	// quello in vigore): il budget cambia con una revisione in Finanza. I budget solo a chi lo vede.
	ProposedEnd         *string `json:"proposed_end"`
	CurrentTarget       *string `json:"current_target"`
	ProposedBudgetCents *int64  `json:"proposed_budget_cents"`
	CurrentBudgetCents  *int64  `json:"current_budget_cents"`
	CreatedAt           string  `json:"created_at"`
	CreatedBy           *string `json:"created_by"`
	DecidedAt           *string `json:"decided_at"`
	CanSubmit           bool    `json:"can_submit"`
	// CanWithdraw: chi pianifica ritira la change request da inviare o in approvazione.
	CanWithdraw bool `json:"can_withdraw"`
	Restricted  bool `json:"restricted,omitempty"`
}

// ChangeRequestInput apre una change request a mano.
type ChangeRequestInput struct {
	Title  string `json:"title"`
	Reason string `json:"reason"`
	// ProposedEnd: nuova scadenza del progetto (AAAA-MM-GG), facoltativa; ProposedBudgetCents: nuovo
	// importo del budget, facoltativo e solo dichiarato.
	ProposedEnd         string `json:"proposed_end"`
	ProposedBudgetCents *int64 `json:"proposed_budget_cents"`
}

// crAsk è ciò che la change request chiede oltre al piano: scadenza e budget.
type crAsk struct {
	End         *time.Time
	BudgetCents *int64
}

// deviationsOf: milestone e fine del progetto oltre la tolleranza in giorni.
func deviationsOf(p *Plan, n *Numbers) []Deviation {
	out := []Deviation{}
	byID := map[string]*Item{}
	for i := range p.Items {
		byID[p.Items[i].ID] = &p.Items[i]
	}
	for _, r := range n.OverTolerance {
		it := byID[r.ID]
		out = append(out, Deviation{ItemID: r.ID, Kind: TypeMilestone, BaselineEnd: it.BaselineEnd, End: it.End, Days: r.DaysLate})
	}
	if n.EndOverTolerance && n.VarianceDays != nil {
		out = append(out, Deviation{ItemID: p.Project.ID, Kind: "project", BaselineEnd: n.BaselineEnd, End: n.End, Days: *n.VarianceDays})
	}
	for _, r := range n.ScopeAdded {
		it := byID[r.ID]
		out = append(out, Deviation{ItemID: r.ID, Kind: DevScopeAdded, End: it.End})
	}
	for _, r := range n.ScopeRemoved {
		out = append(out, Deviation{ItemID: r.ID, Kind: DevScopeRemoved, BaselineEnd: r.Date})
	}
	return out
}

// budgetDeviation: il costo del progetto oltre la tolleranza sul budget della baseline (nil se
// dentro, se manca un termine di confronto o se la baseline non ha budget).
func budgetDeviation(p *Plan, cur *Budget) *Deviation {
	if p.Baseline == nil {
		return nil
	}
	pct := budgetVariance(p.Baseline.budget, cur)
	if pct == nil || *pct <= p.Tolerance.BudgetPct {
		return nil
	}
	return &Deviation{ItemID: p.Project.ID, Kind: DevBudget, Pct: pct}
}

// openChangeRequest dice se il progetto ha già una change request da inviare o in approvazione.
func openChangeRequest(ctx context.Context, tx pgx.Tx, projectID string) (bool, error) {
	return changesql.New(tx).HasOpenChange(ctx, projectID)
}

// checkTolerances: dopo una modifica del piano, se una milestone o la fine del progetto sono
// oltre la tolleranza e non c'è già una change request aperta, ne apre una. Non fallisce mai
// per l'approvazione: se non parte, la change request resta da inviare.
func (s *Service) checkTolerances(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) error {
	if has, err := changesql.New(tx).HasBaseline(ctx, projectID); err != nil || !has {
		return err
	}
	if open, err := openChangeRequest(ctx, tx, projectID); err != nil || open {
		return err
	}
	proj, err := s.eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, projectID)
	if err != nil {
		return err
	}
	p, err := s.loadPlan(ctx, tx, proj)
	if err != nil {
		return err
	}
	n := computeNumbers(p, today())
	devs := deviationsOf(p, &n)
	// Il budget cambia nel modulo della finanza (BudgetChanged) ma conta come le date.
	cur, err := s.budgetSnapshot(ctx, tx, p)
	if err != nil {
		return err
	}
	if d := budgetDeviation(p, cur); d != nil {
		devs = append(devs, *d)
	}
	if len(devs) == 0 {
		return nil
	}
	_, err = s.newChangeRequest(ctx, tx, actor, proj, p, "tolerance", "", "", devs, crAsk{})
	return err
}

// BudgetChanged: il budget in vigore di un elemento è cambiato (versione approvata, previsione
// pubblicata, trasferimento). Se l'elemento è un progetto, o una richiesta confluita in un progetto,
// si ricontrollano le tolleranze di quel progetto: il budget oltre la tolleranza apre da solo la
// change request, come una milestone fuori tolleranza.
func (s *Service) BudgetChanged(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) error {
	if ok, err := installed(ctx, tx); err != nil || !ok {
		return err
	}
	ids, err := changesql.New(tx).AffectedProjects(ctx, changesql.AffectedProjectsParams{ID: elementID, Key: TypeProject})
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.checkTolerances(ctx, tx, sysActor(actor), id); err != nil {
			return err
		}
	}
	return nil
}

// crTitle è il titolo della change request automatica, secondo cosa è uscito dalla baseline.
func crTitle(devs []Deviation) string {
	var dates, scope, budget bool
	for _, d := range devs {
		switch d.Kind {
		case DevScopeAdded, DevScopeRemoved:
			scope = true
		case DevBudget:
			budget = true
		default:
			dates = true
		}
	}
	switch {
	case scope && !dates && !budget:
		return "Variazione del perimetro"
	case budget && !dates && !scope:
		return "Budget oltre la tolleranza"
	}
	return "Scostamento oltre le tolleranze"
}

// newChangeRequest crea la change request con il piano proposto e prova ad avviarne l'approvazione.
func (s *Service) newChangeRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, p *Plan,
	origin, title, reason string, devs []Deviation, ask crAsk) (string, error) {
	sn := snapshotOf(p)
	var err error
	if sn.Budget, err = s.budgetSnapshot(ctx, tx, p); err != nil {
		return "", err
	}
	var budgetPct *float64
	if p.Baseline != nil {
		budgetPct = budgetVariance(p.Baseline.budget, sn.Budget)
	}
	if title == "" {
		title = "Variazione del piano"
		if origin == "tolerance" {
			title = crTitle(devs)
		}
	}
	el, err := s.eng.Create(ctx, tx, sysActor(actor), engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeChangeRequest, Title: title,
		BodyText: reason, ParentID: proj.ID, DeferStart: true})
	if err != nil {
		return "", err
	}
	proposal, _ := json.Marshal(sn)
	for i := range devs {
		devs[i].Key, devs[i].Title = "", "" // i titoli si leggono dal piano, con i limiti di chi guarda
	}
	devRaw, _ := json.Marshal(devs)
	var baselineID *string
	if p.Baseline != nil {
		baselineID = &p.Baseline.ID
	}
	var curTarget *time.Time
	if t, err := calendar.Parse(sqlval.Deref(p.Project.Target)); err == nil {
		curTarget = &t
	}
	if err := changesql.New(tx).CreateChange(ctx, changesql.CreateChangeParams{
		ElementID: el.ID, ProjectID: proj.ID, Origin: origin, Reason: strings.TrimSpace(reason),
		BaselineID: baselineID, Proposal: proposal, Deviations: devRaw, BudgetPct: budgetPct,
		ToleranceDays: int32(p.Tolerance.Days), ToleranceBudgetPct: p.Tolerance.BudgetPct,
		ProposedEnd: ask.End, CurrentTarget: curTarget, ProposedBudgetCents: ask.BudgetCents, CurrentBudgetCents: cost(sn.Budget),
	}); err != nil {
		return "", err
	}
	if _, err := s.eng.StartProcess(ctx, tx, sysActor(actor), el); err != nil {
		return "", err
	}
	activity := changeOpenedActivity{ChangeRequest: el.Key, Origin: origin}
	if err := engine.AddActivity(ctx, tx, proj.ID, actor.MemberID, "plan", "change_request", activity, nil); err != nil {
		return "", err
	}
	payload := changeOpenedAudit{ProjectID: proj.ID, Origin: origin, Deviations: len(devs)}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.change_request", EntityType: TypeChangeRequest, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return "", err
	}
	return el.ID, s.submit(ctx, tx, actor, proj, el.ID, el.Key, false)
}

// submit avvia l'approvazione della change request. Con strict l'errore torna a chi l'ha
// chiesta; altrimenti (nascita automatica) la change request resta da inviare con il motivo.
func (s *Service) submit(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, crID, crKey string, strict bool) error {
	q := changesql.New(tx)
	block := func(b Blocker) error {
		raw, _ := json.Marshal(b.Params)
		return q.BlockChange(ctx, changesql.BlockChangeParams{ElementID: crID, BlockedCode: &b.Code, BlockedParams: raw})
	}
	if s.ap == nil {
		if strict {
			return engine.InvalidCode("validation.projects.no_approvals", "approval", "il motore delle approvazioni non è disponibile")
		}
		return block(Blocker{Code: "validation.projects.no_approvals"})
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	reqID, err := s.ap.OpenSubject(ctx, sp, actor, proj, SubjectChangeRequest, CRPolicyStage, CRPolicyStage+": "+crKey, 0)
	if err == nil && reqID == "" {
		err = engine.InvalidCode("validation.projects.cr_no_policy", "approval", "nessuna politica di approvazione per le change request: configurala in Approvazioni")
	}
	if err != nil {
		if rbErr := sp.Rollback(ctx); rbErr != nil {
			return rbErr
		}
		var ve *engine.ValidationError
		if !errors.As(err, &ve) {
			return err
		}
		if strict {
			return err
		}
		code := ve.Code
		if code == "" {
			code = "validation"
		}
		// Ogni errore di approvazione aggiunge parametri diversi al messaggio italiano.
		b := Blocker{Code: code, Params: map[string]any{"detail": ve.Msg}}
		for k, v := range ve.Params {
			b.Params[k] = v
		}
		return block(b)
	}
	if err := sp.Commit(ctx); err != nil {
		return err
	}
	if err := q.SubmitChange(ctx, changesql.SubmitChangeParams{ElementID: crID, ApprovalRequestID: &reqID}); err != nil {
		return err
	}
	return forceState(ctx, tx, crID, TypeChangeRequest, "In approvazione")
}

// crProject trova la change request (id o chiave) e il suo progetto, controllando che l'attore li veda.
func (s *Service) crProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, *engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, nil, err
	}
	if el.TypeKey != TypeChangeRequest {
		return nil, nil, engine.ErrNotFound
	}
	projectID, err := changesql.New(tx).ChangeProject(ctx, el.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, engine.ErrNotFound
		}
		return nil, nil, err
	}
	proj, err := s.project(ctx, tx, actor, projectID)
	return el, proj, err
}

// CreateChangeRequest apre a mano una change request sul piano attuale (serve una baseline).
func (s *Service) CreateChangeRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ChangeRequestInput) (*ChangeRequest, error) {
	// La variazione la chiede chi pianifica il progetto o chi segue una delle sue parti; la decide chi approva.
	proj, err := s.project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canPlan(ctx, tx, actor, proj.ID); err != nil {
		return nil, err
	} else if !ok {
		if ok, err := followsAPart(ctx, tx, actor, proj.ID); err != nil || !ok {
			return nil, firstErr(err, engine.ErrForbidden)
		}
	}
	title := strings.TrimSpace(in.Title)
	if len(title) > 500 {
		return nil, engine.TooLong("title", 500, "titolo troppo lungo (massimo 500 caratteri)")
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, engine.Required("reason", "scrivi il motivo della variazione")
	}
	if len(reason) > 4000 {
		return nil, engine.TooLong("reason", 4000, "motivo troppo lungo (massimo 4000 caratteri)")
	}
	var ask crAsk
	if e := strings.TrimSpace(in.ProposedEnd); e != "" {
		v, err := calendar.Parse(e)
		if err != nil {
			return nil, engine.DateInvalid("proposed_end", "data non valida, formato AAAA-MM-GG")
		}
		ask.End = &v
	}
	if in.ProposedBudgetCents != nil {
		if *in.ProposedBudgetCents < 0 {
			return nil, engine.InvalidCode("validation.projects.cr_budget", "proposed_budget_cents", "il nuovo budget non può essere negativo")
		}
		ask.BudgetCents = in.ProposedBudgetCents
	}
	if err := changesql.New(tx).LockProject(ctx, proj.ID); err != nil {
		return nil, err
	}
	if open, err := openChangeRequest(ctx, tx, proj.ID); err != nil {
		return nil, err
	} else if open {
		return nil, engine.InvalidCode("validation.projects.cr_open", "change_request", "il progetto ha già una change request aperta")
	}
	p, err := s.loadPlan(ctx, tx, proj)
	if err != nil {
		return nil, err
	}
	if p.Baseline == nil {
		return nil, engine.InvalidCode("validation.projects.baseline_missing", "baseline", "il piano non ha ancora una baseline: fissala prima di chiedere una variazione")
	}
	n := computeNumbers(p, today())
	id, err := s.newChangeRequest(ctx, tx, actor, proj, p, "manual", title, reason, deviationsOf(p, &n), ask)
	if err != nil {
		return nil, err
	}
	return s.ChangeRequest(ctx, tx, actor, id)
}

// SubmitChangeRequest invia all'approvazione la change request da inviare (con un motivo nuovo, se indicato).
func (s *Service) SubmitChangeRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, reason string) (*ChangeRequest, error) {
	el, proj, err := s.crProject(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canPlan(ctx, tx, actor, proj.ID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	q := changesql.New(tx)
	status, err := q.LockStatus(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	if status != "draft" {
		return nil, engine.InvalidCode("validation.projects.cr_status", "status", "la change request non è da inviare")
	}
	if r := strings.TrimSpace(reason); r != "" {
		if len(r) > 4000 {
			return nil, engine.TooLong("reason", 4000, "motivo troppo lungo (massimo 4000 caratteri)")
		}
		if err := q.SetReason(ctx, changesql.SetReasonParams{ElementID: el.ID, Reason: r}); err != nil {
			return nil, err
		}
	}
	if err := s.submit(ctx, tx, actor, proj, el.ID, el.Key, true); err != nil {
		return nil, err
	}
	return s.ChangeRequest(ctx, tx, actor, el.ID)
}

// WithdrawChangeRequest ritira la change request da inviare o in approvazione: in
// approvazione si annulla anche la richiesta nel motore delle approvazioni, e chi doveva decidere
// non la trova più in «Da approvare». La baseline resta quella in vigore.
func (s *Service) WithdrawChangeRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ChangeRequest, error) {
	el, proj, err := s.crProject(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canPlan(ctx, tx, actor, proj.ID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	q := changesql.New(tx)
	row, err := q.LockChange(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	status, reqID := row.Status, row.ApprovalRequestID
	if status != "draft" && status != "pending" {
		return nil, engine.InvalidCode("validation.projects.cr_withdraw", "status", "si ritira solo una change request da inviare o in approvazione")
	}
	if err := q.WithdrawChange(ctx, el.ID); err != nil {
		return nil, err
	}
	if status == "pending" && reqID != nil {
		count, err := q.CancelApproval(ctx, *reqID)
		if err != nil {
			return nil, err
		}
		if count > 0 {
			if err := q.SkipSteps(ctx, *reqID); err != nil {
				return nil, err
			}
			if err := q.RefreshAssignees(ctx, *reqID); err != nil {
				return nil, err
			}
		}
	}
	if err := forceState(ctx, tx, el.ID, TypeChangeRequest, "Ritirata"); err != nil {
		return nil, err
	}
	activity := changeWithdrawnActivity{ChangeRequest: el.Key, Was: status}
	if err := engine.AddActivity(ctx, tx, proj.ID, actor.MemberID, "plan", "change_request_withdrawn", activity, nil); err != nil {
		return nil, err
	}
	payload := changeWithdrawnAudit{ProjectID: proj.ID, Status: status, ApprovalRequestID: reqID}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.change_request.withdraw", EntityType: TypeChangeRequest, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return nil, err
	}
	return s.ChangeRequest(ctx, tx, actor, el.ID)
}

// changeRequestClosed applica l'esito dell'approvazione: approvata, il piano proposto diventa
// la nuova baseline (e se il piano è già andato oltre si riapre il controllo); respinta, la
// baseline resta; rimandata, la change request torna da inviare.
func (s *Service) changeRequestClosed(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	q := changesql.New(tx)
	row, err := q.LockPendingChange(ctx, &requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	crID, projectID := row.ElementID, row.ProjectID
	var status, state string
	switch outcome {
	case "approved", "approved_with_conditions":
		status, state = "approved", "Approvata"
	case "rejected":
		status, state = "rejected", "Respinta"
	default:
		status, state = "draft", "Da inviare"
	}
	var newID *string
	if status == "approved" {
		var sn snapshot
		if err := json.Unmarshal(row.Proposal, &sn); err != nil {
			return err
		}
		// La nuova scadenza vale prima della baseline: così la nuova baseline nasce già con quella.
		if row.ProposedEnd != nil {
			payload := changeDeadline{Deadline: row.ProposedEnd.Format(time.DateOnly), ChangeRequest: crID}
			if err := q.SetDeadline(ctx, changesql.SetDeadlineParams{ElementID: projectID, Deadline: row.ProposedEnd}); err != nil {
				return err
			}
			if err := engine.AddActivity(ctx, tx, projectID, actor.MemberID, "project", "deadline", payload, nil); err != nil {
				return err
			}
			if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "project.deadline", EntityType: TypeProject, EntityID: projectID,
				ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
				return err
			}
		}
		id, _, err := writeBaseline(ctx, tx, actor, projectID, crID, comment, sn)
		if err != nil {
			return err
		}
		newID = &id
	}
	if err := q.DecideChange(ctx, changesql.DecideChangeParams{ElementID: crID, Status: status, NewBaselineID: newID}); err != nil {
		return err
	}
	if err := forceState(ctx, tx, crID, TypeChangeRequest, state); err != nil {
		return err
	}
	activity := changeClosedActivity{Outcome: outcome, Comment: comment}
	if err := engine.AddActivity(ctx, tx, projectID, actor.MemberID, "plan", "change_request_closed", activity, nil); err != nil {
		return err
	}
	if status == "approved" {
		// Il piano può essersi mosso durante l'approvazione: si confronta con la nuova baseline.
		return s.checkTolerances(ctx, tx, sysActor(actor), projectID)
	}
	return nil
}

// ChangeRequests elenca le change request del progetto, dalla più recente.
func (s *Service) ChangeRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]ChangeRequest, error) {
	proj, err := s.project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	return s.changeRequests(ctx, tx, actor, proj, "")
}

// ChangeRequest restituisce una change request.
func (s *Service) ChangeRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ChangeRequest, error) {
	el, proj, err := s.crProject(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	out, err := s.changeRequests(ctx, tx, actor, proj, el.ID)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, engine.ErrNotFound
	}
	return &out[0], nil
}

// hideRestrictedDeviations completa gli scostamenti con chiave e titolo e nasconde il titolo delle voci che chi legge non può vedere.
func hideRestrictedDeviations(ctx context.Context, tx pgx.Tx, r *reader, c *ChangeRequest, items map[string]changesql.DeviationItemsRow) error {
	for i := range c.Deviations {
		d := &c.Deviations[i]
		item := items[d.ItemID]
		d.Key, d.Title = item.Ref, item.Title
		if d.Kind == TypeMilestone || d.Kind == DevScopeAdded || d.Kind == DevScopeRemoved {
			if ok, err := r.can(ctx, tx, d.ItemID); err != nil {
				return err
			} else if !ok {
				d.Restricted, d.Title = true, ""
			}
		}
	}
	return nil
}

// dropBudgetData toglie da una richiesta di variazione i numeri di budget e gli scostamenti di budget, per chi non può vederli.
func dropBudgetData(c *ChangeRequest) {
	c.BudgetPct, c.ProposedBudgetCents, c.CurrentBudgetCents = nil, nil, nil
	devs := c.Deviations[:0]
	for _, d := range c.Deviations {
		if d.Kind != DevBudget {
			devs = append(devs, d)
		}
	}
	c.Deviations = devs
}

func (s *Service) changeRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, only string) ([]ChangeRequest, error) {
	q := changesql.New(tx)
	rows, err := q.ListChanges(ctx, changesql.ListChangesParams{ProjectID: proj.ID, OnlyID: only})
	if err != nil {
		return nil, err
	}
	out := make([]ChangeRequest, len(rows))
	for i, row := range rows {
		out[i], err = changeFromRow(row)
		if err != nil {
			return nil, err
		}
	}
	// Titoli e chiavi degli scostamenti dal piano, con i limiti di visibilità dell'attore.
	r := s.reader(actor)
	items := map[string]changesql.DeviationItemsRow{}
	if len(out) > 0 {
		refs, err := q.DeviationItems(ctx, proj.ID)
		if err != nil {
			return nil, err
		}
		for _, ref := range refs {
			items[ref.ID] = ref
		}
	}
	budgetOK, err := s.budgetVisible(ctx, tx, actor, proj)
	if err != nil {
		return nil, err
	}
	canPlanIt, err := canPlan(ctx, tx, actor, proj.ID)
	if err != nil {
		return nil, err
	}
	kept := out[:0]
	for _, c := range out {
		ok, err := r.can(ctx, tx, c.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if err := hideRestrictedDeviations(ctx, tx, r, &c, items); err != nil {
			return nil, err
		}
		c.CanSubmit = canPlanIt && c.Status == "draft"
		c.CanWithdraw = canPlanIt && (c.Status == "draft" || c.Status == "pending")
		if !budgetOK {
			dropBudgetData(&c)
		}
		kept = append(kept, c)
	}
	return kept, nil
}
