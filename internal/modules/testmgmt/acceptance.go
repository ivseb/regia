package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Accettazione firmata dal business (migrazione 0331, docs/test-management.md).
//
// Un ciclo di tipo «accettazione» si fa firmare da chi la politica «@test_acceptance» indica (di partenza:
// il responsabile di business del progetto). La richiesta si ancora al progetto del ciclo e si apre solo
// con i criteri di uscita soddisfatti. Se dopo la firma cambia un esito del ciclo, la firma decade.

// Stati dell'accettazione.
const (
	AcceptNone      = "none"
	AcceptRequested = "requested"
	AcceptSigned    = "signed"
	AcceptRejected  = "rejected"

	// SubjectAcceptance è il soggetto delle richieste di approvazione dell'accettazione.
	SubjectAcceptance = "test_acceptance"
	// StageAcceptance è la politica che dice chi firma (Configurazione → Chi approva).
	StageAcceptance = "@test_acceptance"

	acceptanceRole = "business_owner"
)

// SetApprovals collega il motore delle approvazioni: la reazione all'esito e la separazione dei compiti.
func (s *Service) SetApprovals(ap *approval.Service) {
	s.ap = ap
	if ap != nil {
		ap.OnClose(SubjectAcceptance, s.closeAcceptance)
		ap.SeparateRequester(SubjectAcceptance)
	}
}

// defaultAcceptancePolicy: firma il responsabile di business del progetto.
func defaultAcceptancePolicy() approval.Policy {
	return approval.Policy{Rules: []approval.Rule{{Steps: []approval.Step{{Approvers: []approval.Approver{{Role: acceptanceRole}}}}}}}
}

// cycleRefPayload identifica il ciclo nelle attività del progetto.
type cycleRefPayload struct {
	Cycle   string `json:"cycle"`
	CycleID string `json:"cycle_id"`
}

// AcceptanceView è lo stato dell'accettazione nel ciclo.
type AcceptanceView struct {
	Status    string  `json:"status"`
	SignedBy  *string `json:"signed_by"`
	SignedAt  *string `json:"signed_at"`
	Note      string  `json:"note"`
	RequestID *string `json:"request_id"`
	// CanRequest: l'attore può chiedere ora l'accettazione. Why dice perché non (project, kind, status, criteria, permission).
	CanRequest bool   `json:"can_request"`
	Why        string `json:"why,omitempty"`
	// StepID: il passo da firmare, se l'attore può deciderlo (per il pulsante «Firma» nel ciclo).
	StepID *string `json:"step_id,omitempty"`
}

// acceptanceOf compone lo stato dell'accettazione del ciclo per l'attore.
func (s *Service) acceptanceOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, v *CycleView) (*AcceptanceView, error) {
	q := testsql.New(tx)
	row, err := q.CycleAcceptance(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	a := AcceptanceView{Status: row.AcceptanceStatus, SignedBy: row.SignedBy, Note: row.AcceptanceNote, RequestID: row.AcceptanceRequestID}
	if at := row.AcceptanceSignedAt; at != nil {
		x := at.Format(time.RFC3339)
		a.SignedAt = &x
	}
	req := row.AcceptanceRequestID
	a.Why = s.whyNotRequest(ctx, tx, actor, v, a.Status)
	a.CanRequest = a.Why == ""
	if a.Status == AcceptRequested && req != nil && actor.MemberID != "" {
		step, err := q.PendingAcceptanceStep(ctx, testsql.PendingAcceptanceStepParams{RequestID: *req, MemberID: actor.MemberID, IsAdmin: engine.ActsAsAdmin(actor)})
		switch {
		case err == nil:
			a.StepID = &step
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, err
		}
	}
	return &a, nil
}

// whyNotRequest: il primo motivo per cui l'accettazione non si può chiedere adesso; vuoto se si può.
func (s *Service) whyNotRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, v *CycleView, status string) string {
	switch {
	case v.Origin != "native":
		return "imported"
	case sqlval.Deref(v.Kind) != KindAcceptance:
		return "kind"
	case v.Project == nil:
		return "project"
	case status == AcceptRequested:
		return "requested"
	case status == AcceptSigned:
		return "signed"
	case v.Counts.Planned == 0:
		return "empty"
	}
	if !actor.Has(PermWrite) {
		ok, err := engine.HasRole(ctx, tx, v.Project.ID, actor.MemberID, []string{"project_manager"})
		if err != nil || !ok {
			return "permission"
		}
	}
	return ""
}

// requestRefusal traduce il motivo per cui l'accettazione non si può chiedere nell'errore da mostrare ("" = si può).
func requestRefusal(why string) error {
	switch why {
	case "":
	case "permission":
		return engine.ErrForbidden
	case "project":
		return engine.InvalidCode("validation.testing.acceptance_project", "project", "per chiedere l'accettazione il ciclo deve appartenere a un progetto")
	case "kind":
		return engine.InvalidCode("validation.testing.acceptance_kind", "kind", "l'accettazione si chiede solo per i cicli di tipo accettazione")
	case "requested":
		return engine.Duplicate("acceptance", "l'accettazione è già stata chiesta: aspetta la decisione")
	case "signed":
		return engine.InvalidCode("validation.testing.acceptance_signed", "acceptance", "il ciclo è già firmato")
	case "empty":
		return engine.InvalidCode("validation.testing.acceptance_empty", "cycle", "il ciclo non ha nessun caso pianificato")
	default:
		return engine.InvalidCode("validation.testing.acceptance_kind", "cycle", "l'accettazione non si può chiedere per questo ciclo")
	}
	return nil
}

// RequestAcceptance chiede la firma del business sul ciclo di accettazione (testing.write o PM del progetto).
func (s *Service) RequestAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycleID string) (*CycleView, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	if s.ap == nil {
		return nil, engine.InvalidCode("validation.testing.acceptance_off", "approval", "le approvazioni non sono attive in questa organizzazione")
	}
	q := testsql.New(tx)
	if _, err := q.LockCycle(ctx, cycleID); errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("cycle", "", "ciclo inesistente")
	} else if err != nil {
		return nil, err
	}
	v, err := s.cycleRow(ctx, tx, cycleID)
	if err != nil {
		return nil, err
	}
	status, err := q.CycleAcceptanceStatus(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	if err := requestRefusal(s.whyNotRequest(ctx, tx, actor, v, status)); err != nil {
		return nil, err
	}
	exit, err := s.CycleExit(ctx, tx, v.ID)
	if err != nil {
		return nil, err
	}
	ready, err := conditionReady(ctx, tx, v.ID, exit)
	if err != nil {
		return nil, err
	}
	if !ready {
		if exit.Met {
			return nil, planError(ctx)
		}
		return nil, engine.InvalidParams("validation.testing.exit_not_met", "criteria", map[string]any{"lines": exit.UnmetText()},
			"i criteri di uscita non sono soddisfatti: %s", exit.UnmetText())
	}
	project, err := s.eng.Get(ctx, tx, actor, v.Project.ID)
	if err != nil {
		return nil, err
	}
	if _, err := approval.EnsureStagePolicy(ctx, tx, StageAcceptance, defaultAcceptancePolicy()); err != nil {
		return nil, err
	}
	label := i18n.Tc(ctx, "testing.acceptance.label", i18n.P{"cycle": v.Name})
	rq, err := s.openAcceptance(ctx, tx, actor, project, v.ID, label)
	if err != nil {
		return nil, err
	}
	if rq == "" {
		return nil, engine.InvalidCode("validation.testing.acceptance_no_approvers", "approval", "nessuno è indicato per firmare l'accettazione: configuralo in Chi approva")
	}
	if err := q.MarkAcceptanceRequested(ctx, testsql.MarkAcceptanceRequestedParams{ID: v.ID, RequestID: rq}); err != nil {
		return nil, err
	}
	if err := s.SnapshotAcceptance(ctx, tx, v.ID, rq); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, project.ID, actor.MemberID, "test", "acceptance_requested", cycleRefPayload{Cycle: v.Name, CycleID: v.ID}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.acceptance.request", EntityType: "test_cycle", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Approval string `json:"approval"`
		Project  string `json:"project"`
	}{rq, project.Key}); err != nil {
		return nil, err
	}
	return s.Cycle(ctx, tx, actor, v.ID)
}

// closeAcceptance applica l'esito dell'approvazione al ciclo.
func (s *Service) closeAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	q := testsql.New(tx)
	cycle, err := q.LockCycleOfRequest(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	id, name, projectID := cycle.ID, cycle.Name, cycle.ProjectElementID
	// Quello che c'era quando si è deciso: se la richiesta non aveva una fotografia (richieste di prima), la si prende ora,
	// prima di cambiare lo stato, così la pagina di firma dice poi «al momento della firma».
	if outcome != "cancelled" {
		has, err := q.CycleHasSnapshot(ctx, id)
		if err != nil {
			return err
		}
		if !has {
			if err := s.SnapshotAcceptance(ctx, tx, id, requestID); err != nil {
				return err
			}
		}
	}
	status, field := AcceptRejected, "acceptance_rejected"
	switch outcome {
	case "approved", "approved_with_conditions":
		status, field = AcceptSigned, "acceptance_signed"
	case "cancelled":
		status, field = AcceptNone, "acceptance_withdrawn"
	}
	if status == AcceptSigned {
		if err := s.verifyDecision(ctx, tx, id, requestID); err != nil {
			return err
		}
		err = q.SignCycle(ctx, testsql.SignCycleParams{ID: id, MemberID: sqlval.OptionalString(actor.MemberID), Note: comment})
	} else {
		err = q.SetCycleAcceptance(ctx, testsql.SetCycleAcceptanceParams{ID: id, Status: status, Note: comment})
	}
	if err != nil {
		return err
	}
	if projectID != nil {
		if err := engine.AddActivity(ctx, tx, *projectID, actor.MemberID, "test", field, struct {
			Comment string `json:"comment"`
			Cycle   string `json:"cycle"`
			CycleID string `json:"cycle_id"`
		}{comment, name, id}, nil); err != nil {
			return err
		}
	}
	action := "testing.acceptance." + map[string]string{AcceptSigned: "signed", AcceptRejected: "rejected", AcceptNone: "withdrawn"}[status]
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "test_cycle", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Outcome string `json:"outcome"`
	}{outcome})
}

// decayAcceptance: dopo la firma (o la richiesta) cambia un esito del ciclo, e la firma non vale più.
// La richiesta ancora in attesa si annulla; il ciclo torna senza accettazione.
func (s *Service) decayAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycleID, caseKey string) error {
	q := testsql.New(tx)
	lock, err := q.LockCycleForDecay(ctx, cycleID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && lock.AcceptanceStatus != AcceptRequested && lock.AcceptanceStatus != AcceptSigned) {
		return nil
	}
	if err != nil {
		return err
	}
	if rq := lock.AcceptanceRequestID; lock.AcceptanceStatus == AcceptRequested && rq != nil {
		if err := cancelAcceptanceRequest(ctx, q, *rq); err != nil {
			return err
		}
	}
	if err := q.ResetCycleAcceptance(ctx, cycleID); err != nil {
		return err
	}
	anchor, err := q.DecayAnchor(ctx, cycleID)
	if err == nil {
		if err = s.decayAcceptance(ctx, tx, actor, anchor, caseKey); err != nil {
			return err
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	// Chiavi in ordine alfabetico come nelle mappe che sostituisce.
	decayed := struct {
		Case    string `json:"case"`
		Cycle   string `json:"cycle"`
		CycleID string `json:"cycle_id"`
		Was     string `json:"was"`
	}{caseKey, lock.Name, cycleID, lock.AcceptanceStatus}
	if lock.ProjectElementID != nil {
		if err := engine.AddActivity(ctx, tx, *lock.ProjectElementID, actor.MemberID, "test", "acceptance_decayed", decayed, nil); err != nil {
			return err
		}
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.acceptance.decayed", EntityType: "test_cycle", EntityID: cycleID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Case string `json:"case"`
		Was  string `json:"was"`
	}{caseKey, lock.AcceptanceStatus})
}

// cancelAcceptanceRequest annulla la richiesta di firma ancora in attesa e salta i suoi passi.
func cancelAcceptanceRequest(ctx context.Context, q *testsql.Queries, request string) error {
	if err := q.CancelApprovalRequest(ctx, request); err != nil {
		return err
	}
	if err := q.SkipPendingApprovalSteps(ctx, request); err != nil {
		return err
	}
	return q.RefreshApprovalAssignees(ctx, request)
}

// decayItemCycle fa decadere la firma del ciclo del caso pianificato, dopo un nuovo esito.
func (s *Service) decayItemCycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemID string) error {
	it, err := testsql.New(tx).ItemCycle(ctx, itemID)
	if err != nil {
		return err
	}
	cycleID, key := it.CycleID, it.Key
	return s.decayAcceptance(ctx, tx, actor, cycleID, key)
}

// fillAcceptance aggiunge al ciclo i criteri di uscita, l'accettazione e il progetto suggerito.
func (s *Service) fillAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, v *CycleView) error {
	var err error
	if v.Exit, err = s.CycleExit(ctx, tx, v.ID); err != nil {
		return err
	}
	q := testsql.New(tx)
	raw, err := q.CycleExitCriteria(ctx, v.ID)
	if err != nil {
		return err
	}
	if len(raw) > 0 {
		v.ExitCriteria = &ExitCriteria{}
		if err := json.Unmarshal(raw, v.ExitCriteria); err != nil {
			return err
		}
	}
	if v.Acceptance, err = s.acceptanceOf(ctx, tx, actor, v); err != nil {
		return err
	}
	if v.Project == nil && v.Application != nil {
		// Se un solo progetto ha work package su quell'applicazione, lo si propone.
		rows, err := q.SuggestProjects(ctx, v.Application.ID)
		if err != nil {
			return err
		}
		found := make([]Ref, len(rows))
		for i, r := range rows {
			found[i] = Ref{ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title}
		}
		if len(found) == 1 {
			v.SuggestedProject = &found[0]
		}
	}
	return nil
}
