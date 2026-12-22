package risk

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/modules/risk/internal/risksql"
	"regia/internal/platform/rbac"
)

// ---------------------------------------------------------------------------
// Accettazione con approvazione

// RequestAcceptance chiede l'accettazione del residuo fino a una data: imposta il trattamento
// «accettare» e porta il rischio nella fase dell'azione risk_acceptance submitted.
func (s *Service) RequestAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, until, comment string) (*RiskView, error) {
	el, err := s.ResolveTyped(ctx, tx, actor, ref, RiskType)
	if err != nil {
		return nil, err
	}
	ok, err := canEditRisk(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	u, err := ParseDate("until", until)
	if err != nil {
		return nil, err
	}
	if u == nil || !u.After(s.Today()) {
		return nil, engine.Required("until", "indica fino a quando vale l'accettazione (una data futura)")
	}
	if u.After(s.Today().AddDate(3, 0, 0)) {
		return nil, engine.InvalidCode("validation.risk.acceptance_max_3y", "until", "un'accettazione dura al massimo tre anni")
	}
	if err := risksql.New(tx).RequestRiskAcceptance(ctx, risksql.RequestRiskAcceptanceParams{ElementID: el.ID, AcceptedUntil: u}); err != nil {
		return nil, err
	}
	phase, err := s.PhaseFor(ctx, tx, el, ActionAcceptance, "submitted")
	if err != nil {
		return nil, err
	}
	if phase == "" {
		return nil, engine.InvalidCode("validation.risk.process_no_acceptance_stage", "process", "il processo dei rischi non ha una fase con l'azione risk_acceptance submitted")
	}
	if _, err := s.Eng.Transition(ctx, tx, actor, el.ID, phase, comment, engine.TransitionOpts{}); err != nil {
		return nil, err
	}
	return s.RiskView(ctx, tx, actor, el.ID)
}

// acceptanceSubmitted apre la richiesta di approvazione dell'accettazione e segna il rischio in attesa.
func (s *Service) acceptanceSubmitted(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, m *Matrix, r *riskRow) (string, error) {
	res := scoreOf(m, r.RL, r.RI)
	if res == nil {
		return "", engine.InvalidCode("validation.risk.residual_first", "residual", "valuta il rischio residuo prima di chiederne l'accettazione")
	}
	if r.AcceptedUntil == nil || !r.AcceptedUntil.After(s.Today()) {
		// Passaggio fatto dal processo senza la data: un anno, poi si rivaluta.
		d := s.Today().AddDate(1, 0, 0)
		r.AcceptedUntil = &d
	}
	if s.Ap == nil {
		return "", engine.InvalidCode("validation.approval.engine_unavailable", "approval", "motore delle approvazioni non disponibile")
	}
	score := res.Score
	reqID, err := s.Ap.OpenSubjectWith(ctx, tx, actor, el, SubjectAcceptance, PolicyAcceptance, "Accettazione del rischio", approval.Facts{Risk: &score})
	if err != nil {
		return "", err
	}
	if reqID == "" {
		return "", engine.InvalidCode("validation.risk.no_acceptance_policy", "approval", "nessuna politica di accettazione attiva: configurala in Rischi e incidenti → Configurazione")
	}
	if err := risksql.New(tx).MarkAcceptancePending(ctx, risksql.MarkAcceptancePendingParams{ElementID: el.ID, ApprovalRequestID: &reqID,
		AcceptedUntil: r.AcceptedUntil}); err != nil {
		return "", err
	}
	if err := AuditedValue(ctx, tx, actor, "risk.acceptance_requested", RiskType, el.ID, AcceptanceRequested{Score: score, Until: r.AcceptedUntil.Format(time.DateOnly)}); err != nil {
		return "", err
	}
	return fmt.Sprintf("residuo %d (%s), fino al %s", score, res.BandName, r.AcceptedUntil.Format(time.DateOnly)), nil
}

// acceptanceAccepted registra l'accettazione approvata e avvisa chi segue il rischio.
func (s *Service) acceptanceAccepted(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, r *riskRow) (string, error) {
	if err := risksql.New(tx).MarkRiskAccepted(ctx, el.ID); err != nil {
		return "", err
	}
	until := ""
	if r.AcceptedUntil != nil {
		until = r.AcceptedUntil.Format(time.DateOnly)
	}
	if err := s.NotifyRisk(ctx, tx, actor, el.ID, RiskNotice{Event: "risk_accepted", Until: &until}); err != nil {
		return "", err
	}
	if err := AuditedValue(ctx, tx, actor, "risk.accepted", RiskType, el.ID, RiskAccepted{Until: until}); err != nil {
		return "", err
	}
	return "accettato fino al " + until, nil
}

// acceptanceReopened riporta l'accettazione allo stadio che le spetta (respinta, scaduta o nessuna).
func (s *Service) acceptanceReopened(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, r *riskRow) (string, error) {
	next := ""
	switch r.Acceptance {
	case "pending":
		next = "rejected"
	case "accepted":
		next = "none"
		if r.AcceptedUntil != nil && !r.AcceptedUntil.After(s.Today()) {
			next = "expired"
		}
	default:
		return "", engine.ErrNoEffect
	}
	if err := risksql.New(tx).SetAcceptanceStage(ctx, risksql.SetAcceptanceStageParams{ElementID: el.ID, AcceptanceStage: next}); err != nil {
		return "", err
	}
	if next == "rejected" {
		if err := s.NotifyRisk(ctx, tx, actor, el.ID, RiskNotice{Event: "risk_rejected"}); err != nil {
			return "", err
		}
	}
	if err := Audited(ctx, tx, actor, "risk.acceptance_"+next, RiskType, el.ID, nil); err != nil {
		return "", err
	}
	return "accettazione: " + AcceptanceNames[next], nil
}

func (s *Service) ActionAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if el.TypeKey != RiskType {
		return "risk_acceptance vale solo sui rischi", nil
	}
	r, err := loadRisk(ctx, tx, el.ID, true)
	if errors.Is(err, engine.ErrNotFound) {
		return "", engine.ErrNoEffect
	}
	if err != nil {
		return "", err
	}
	m, err := MatrixByID(ctx, tx, r.MatrixID)
	if err != nil {
		return "", err
	}
	switch a.Ref {
	case "submitted":
		return s.acceptanceSubmitted(ctx, tx, actor, el, m, r)
	case "accepted":
		return s.acceptanceAccepted(ctx, tx, actor, el, r)
	case "reopened":
		return s.acceptanceReopened(ctx, tx, actor, el, r)
	}
	return "stadio " + a.Ref + " non ammesso", nil
}

// CloseAcceptance applica l'esito dell'approvazione con un passaggio di sistema: accettato,
// oppure (respinta o rinviata) di nuovo da valutare.
func (s *Service) CloseAcceptance(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	id, err := risksql.New(tx).ApprovalRequestElement(ctx, requestID)
	if err != nil {
		return err
	}
	stage := map[string]string{"approved": "accepted", "approved_with_conditions": "accepted", "rejected": "reopened", "deferred": "reopened"}[outcome]
	if stage == "" {
		return nil
	}
	el, err := s.Eng.Get(ctx, tx, Reader(actor.MemberID), id)
	if err != nil {
		return err
	}
	phase, err := s.PhaseFor(ctx, tx, el, ActionAcceptance, stage)
	if err != nil {
		return err
	}
	if phase == "" {
		return engine.InvalidParams("validation.risk.process_no_stage", "process", map[string]any{"stage": stage}, "il processo dei rischi non ha una fase per lo stadio %s", stage)
	}
	sys := engine.Actor{AccountID: actor.AccountID, MemberID: actor.MemberID, IP: actor.IP, Permissions: []string{rbac.ElementRead}}
	_, err = s.Eng.Transition(ctx, tx, sys, id, phase, comment, engine.TransitionOpts{System: true})
	return err
}

// NotifyRisk avvisa il titolare e il comitato rischi.
func (s *Service) NotifyRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string, payload any) error {
	members, groups, err := RoleHolders(ctx, tx, elementID, RoleRiskOwner, RoleRiskCommittee)
	if err != nil {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindRisk, ElementID: elementID, ActorID: actor.MemberID,
		Members: members, Groups: groups}, payload)
	return err
}

func RoleHolders(ctx context.Context, tx pgx.Tx, elementID string, roles ...string) (members, groups []string, err error) {
	rows, err := risksql.New(tx).ElementRoleHolders(ctx, risksql.ElementRoleHoldersParams{ElementID: elementID, Roles: roles})
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rows {
		if r.MemberID != "" {
			members = append(members, r.MemberID)
		}
		if r.GroupID != "" {
			groups = append(groups, r.GroupID)
		}
	}
	return members, groups, nil
}
