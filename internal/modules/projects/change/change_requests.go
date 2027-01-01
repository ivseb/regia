package change

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/modules/projects/numbers"
	"regia/internal/modules/projects/plan"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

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
	BudgetPct *float64       `json:"budget_pct"`
	Tolerance core.Tolerance `json:"tolerance"`
	// Scadenza e budget chiesti dal PM: ProposedEnd è la nuova scadenza del progetto, che
	// all'approvazione prende il posto della precedente (CurrentTarget, quella in vigore alla
	// nascita); ProposedBudgetCents è il nuovo importo in tutto, anni dopo compresi
	// (CurrentBudgetCents è quello in vigore alla nascita). Se cambia, la variazione si firma
	// firmando la nuova versione del budget. I budget solo a chi li vede.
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
	// importo del budget in tutto, facoltativo.
	ProposedEnd         string `json:"proposed_end"`
	ProposedBudgetCents *int64 `json:"proposed_budget_cents"`
}

// crAsk è ciò che la change request chiede oltre al piano: scadenza e budget.
type crAsk struct {
	End         *time.Time
	BudgetCents *int64
	// Removals: le voci da togliere dal piano se la variazione è approvata.
	Removals []string
}

// CrTitle è il titolo della change request automatica, secondo cosa è uscito dalla baseline.
func CrTitle(devs []Deviation) string {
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
func (s *Service) newChangeRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, p *core.Plan,
	origin, title, reason string, devs []Deviation, ask crAsk) (string, error) {
	sn := plan.SnapshotOf(p)
	var err error
	if sn.Budget, err = s.BudgetSnapshot(ctx, tx, p); err != nil {
		return "", err
	}
	var budgetPct *float64
	if p.Baseline != nil {
		budgetPct = numbers.BudgetVariance(p.Baseline.Budget, sn.Budget)
	}
	if title == "" {
		title = "Variazione del piano"
		if origin == "tolerance" {
			title = CrTitle(devs)
			if len(scopeIDs(devs)) > 0 {
				if title, err = namedScope(ctx, tx, proj.ID, title, devs); err != nil {
					return "", err
				}
			}
		}
	}
	el, err := s.Eng.Create(ctx, tx, core.SysActor(actor), engine.CreateInput{SpaceKey: core.SpaceKey, TypeKey: core.TypeChangeRequest, Title: title,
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
	current, err := s.currentBudget(ctx, tx, proj.ID, sn.Budget, ask)
	if err != nil {
		return "", err
	}
	var curTarget *time.Time
	if t, err := calendar.Parse(sqlval.Deref(p.Project.Target)); err == nil {
		curTarget = &t
	}
	if err := changesql.New(tx).CreateChange(ctx, changesql.CreateChangeParams{
		ElementID: el.ID, ProjectID: proj.ID, Origin: origin, Reason: strings.TrimSpace(reason),
		BaselineID: baselineID, Proposal: proposal, Deviations: devRaw, BudgetPct: budgetPct,
		ToleranceDays: int32(p.Tolerance.Days), ToleranceBudgetPct: p.Tolerance.BudgetPct,
		ProposedEnd: ask.End, CurrentTarget: curTarget, ProposedBudgetCents: ask.BudgetCents, CurrentBudgetCents: current,
	}); err != nil {
		return "", err
	}
	if len(ask.Removals) > 0 {
		if err := changesql.New(tx).SetRemovals(ctx, changesql.SetRemovalsParams{ElementID: el.ID, Removals: ask.Removals}); err != nil {
			return "", err
		}
	}
	if _, err := s.Eng.StartProcess(ctx, tx, core.SysActor(actor), el); err != nil {
		return "", err
	}
	activity := ChangeOpenedActivity{ChangeRequest: el.Key, Origin: origin}
	if err := engine.AddActivity(ctx, tx, proj.ID, actor.MemberID, "plan", "change_request", activity, nil); err != nil {
		return "", err
	}
	payload := ChangeOpenedAudit{ProjectID: proj.ID, Origin: origin, Deviations: len(devs)}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.change_request", EntityType: core.TypeChangeRequest, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return "", err
	}
	cr := crToSend{ID: el.ID, Key: el.Key, Origin: origin, Reason: reason, BudgetCents: ask.BudgetCents, Removals: ask.Removals}
	if err := s.submit(ctx, tx, actor, proj, cr, false); err != nil {
		return "", err
	}
	return el.ID, s.tellAsked(ctx, tx, actor, proj.ID, el.ID, devs)
}

// crToSend è la change request che va in approvazione.
type crToSend struct {
	ID, Key, Origin, Reason string
	BudgetCents             *int64
	Removals                []string
}

// submit avvia l'approvazione della change request. Con strict l'errore torna a chi l'ha
// chiesta; altrimenti (nascita automatica) la change request resta da inviare con il motivo.
func (s *Service) submit(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, cr crToSend, strict bool) error {
	if sent, err := s.submitMoney(ctx, tx, actor, proj, cr, strict); err != nil || sent {
		return err
	}
	crID, crKey := cr.ID, cr.Key
	if cr.Origin == "tolerance" && len(cr.Removals) == 0 {
		// L'ha aperta Regia, non chi ha mosso il piano o i soldi: anche lui può firmarla, se tocca a lui. Chi chiede di togliere
		// una parte invece la chiede, e la firma qualcun altro.
		actor.MemberID = ""
	}
	q := changesql.New(tx)
	block := func(b Blocker) error {
		raw, _ := json.Marshal(b.Params)
		return q.BlockChange(ctx, changesql.BlockChangeParams{ElementID: crID, BlockedCode: &b.Code, BlockedParams: raw})
	}
	if s.Ap == nil {
		if strict {
			return engine.InvalidCode("validation.projects.no_approvals", "approval", "il motore delle approvazioni non è disponibile")
		}
		return block(Blocker{Code: "validation.projects.no_approvals"})
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	reqID, err := s.Ap.OpenSubject(ctx, sp, actor, proj, core.SubjectChangeRequest, core.CRPolicyStage, core.CRPolicyStage+": "+crKey, 0)
	if err == nil && reqID == "" {
		err = engine.InvalidCode("validation.projects.cr_no_policy", "approval", "nessuna regola dice chi approva le change request: impostala in «Chi approva»")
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
	return plan.ForceState(ctx, tx, crID, core.TypeChangeRequest, "In approvazione")
}

// crProject trova la change request (id o chiave) e il suo progetto, controllando che l'attore li veda.
func (s *Service) crProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, *engine.Element, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, nil, err
	}
	if el.TypeKey != core.TypeChangeRequest {
		return nil, nil, engine.ErrNotFound
	}
	projectID, err := changesql.New(tx).ChangeProject(ctx, el.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, engine.ErrNotFound
		}
		return nil, nil, err
	}
	proj, err := s.Project(ctx, tx, actor, projectID)
	return el, proj, err
}

// CreateChangeRequest apre a mano una change request sul piano attuale (serve una baseline).
func (s *Service) CreateChangeRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ChangeRequestInput) (*ChangeRequest, error) {
	// La variazione la chiede chi pianifica il progetto o chi segue una delle sue parti; la decide chi approva.
	proj, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := core.CanPlan(ctx, tx, actor, proj.ID); err != nil {
		return nil, err
	} else if !ok {
		if ok, err := plan.FollowsAPart(ctx, tx, actor, proj.ID); err != nil || !ok {
			return nil, core.FirstErr(err, engine.ErrForbidden)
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
	p, err := s.LoadPlan(ctx, tx, proj)
	if err != nil {
		return nil, err
	}
	if p.Baseline == nil {
		return nil, engine.InvalidCode("validation.projects.baseline_missing", "baseline", "il piano non ha ancora una baseline: fissala prima di chiedere una variazione")
	}
	n := numbers.ComputeNumbers(p, plan.Today())
	id, err := s.newChangeRequest(ctx, tx, actor, proj, p, "manual", title, reason, DeviationsOf(p, &n), ask)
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
	if ok, err := core.CanPlan(ctx, tx, actor, proj.ID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	q := changesql.New(tx)
	row, err := q.LockStatus(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	if row.Status != "draft" {
		return nil, engine.InvalidCode("validation.projects.cr_status", "status", "la change request non è da inviare")
	}
	if r := strings.TrimSpace(reason); r != "" {
		if len(r) > 4000 {
			return nil, engine.TooLong("reason", 4000, "motivo troppo lungo (massimo 4000 caratteri)")
		}
		if err := q.SetReason(ctx, changesql.SetReasonParams{ElementID: el.ID, Reason: r}); err != nil {
			return nil, err
		}
		row.Reason = r
	}
	if err := s.submit(ctx, tx, actor, proj, crToSend{ID: el.ID, Key: el.Key, Origin: row.Origin, Reason: row.Reason, BudgetCents: row.ProposedBudgetCents, Removals: row.Removals}, true); err != nil {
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
	if ok, err := core.CanPlan(ctx, tx, actor, proj.ID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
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
	// La variazione con i soldi si ritira ritirando la versione del budget che la portava alla firma.
	withMoney := false
	if s.Money != nil {
		if withMoney, err = s.Money.Withdraw(ctx, tx, actor, el.ID, "Variazione ritirata"); err != nil {
			return nil, err
		}
	}
	if status == "pending" && reqID != nil && !withMoney {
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
	if err := plan.ForceState(ctx, tx, el.ID, core.TypeChangeRequest, "Ritirata"); err != nil {
		return nil, err
	}
	activity := ChangeWithdrawnActivity{ChangeRequest: el.Key, Was: status}
	if err := engine.AddActivity(ctx, tx, proj.ID, actor.MemberID, "plan", "change_request_withdrawn", activity, nil); err != nil {
		return nil, err
	}
	payload := ChangeWithdrawnAudit{ProjectID: proj.ID, Status: status, ApprovalRequestID: reqID}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.change_request.withdraw", EntityType: core.TypeChangeRequest, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return nil, err
	}
	return s.ChangeRequest(ctx, tx, actor, el.ID)
}

// ChangeRequestClosed applica l'esito dell'approvazione: approvata, il piano proposto diventa
// la nuova baseline (e se il piano è già andato oltre si riapre il controllo); respinta, la
// baseline resta; rimandata, la change request torna da inviare.
func (s *Service) ChangeRequestClosed(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	q := changesql.New(tx)
	crID, err := q.PendingChangeOf(ctx, &requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.closeChange(ctx, tx, actor, crID, outcome, comment)
}

// closedAs traduce l'esito di una firma nello stato della change request e nella sua fase.
func closedAs(outcome string) (status, state string) {
	switch outcome {
	case "approved", "approved_with_conditions":
		return "approved", "Approvata"
	case "rejected":
		return "rejected", "Respinta"
	case "withdrawn":
		return "withdrawn", "Ritirata"
	default:
		return "draft", "Da inviare"
	}
}

// closeChange applica l'esito a una change request aperta, chiunque l'abbia deciso: chi firma le variazioni o chi ha firmato i
// soldi che chiedeva.
func (s *Service) closeChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, crID, outcome, comment string) error {
	q := changesql.New(tx)
	row, err := q.LockOpenChange(ctx, crID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	projectID := row.ProjectID
	status, state := closedAs(outcome)
	var newID *string
	if status == "approved" {
		var sn plan.Snapshot
		if err := json.Unmarshal(row.Proposal, &sn); err != nil {
			return err
		}
		if err := s.approvedBudget(ctx, tx, projectID, &sn); err != nil {
			return err
		}
		// La nuova scadenza vale prima della baseline: così la nuova baseline nasce già con quella.
		if row.ProposedEnd != nil {
			payload := ChangeDeadline{Deadline: row.ProposedEnd.Format(time.DateOnly), ChangeRequest: crID}
			if err := q.SetDeadline(ctx, changesql.SetDeadlineParams{ElementID: projectID, Deadline: row.ProposedEnd}); err != nil {
				return err
			}
			if err := engine.AddActivity(ctx, tx, projectID, actor.MemberID, "project", "deadline", payload, nil); err != nil {
				return err
			}
			if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "project.deadline", EntityType: core.TypeProject, EntityID: projectID,
				ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
				return err
			}
		}
		if err := s.applyScope(ctx, tx, actor, crID, projectID, status); err != nil {
			return err
		}
		id, _, err := plan.WriteBaseline(ctx, tx, actor, projectID, crID, comment, sn)
		if err != nil {
			return err
		}
		newID = &id
	}
	if err := q.DecideChange(ctx, changesql.DecideChangeParams{ElementID: crID, Status: status, NewBaselineID: newID}); err != nil {
		return err
	}
	if err := plan.ForceState(ctx, tx, crID, core.TypeChangeRequest, state); err != nil {
		return err
	}
	if status == "rejected" {
		if err := s.applyScope(ctx, tx, actor, crID, projectID, status); err != nil {
			return err
		}
	}
	activity := ChangeClosedActivity{Outcome: outcome, Comment: comment}
	if err := engine.AddActivity(ctx, tx, projectID, actor.MemberID, "plan", "change_request_closed", activity, nil); err != nil {
		return err
	}
	if status == "approved" {
		// Il piano può essersi mosso durante l'approvazione: si confronta con la nuova baseline.
		return s.CheckTolerances(ctx, tx, core.SysActor(actor), projectID)
	}
	return nil
}

// ChangeRequests elenca le change request del progetto, dalla più recente.
func (s *Service) ChangeRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]ChangeRequest, error) {
	proj, err := s.Project(ctx, tx, actor, ref)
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
