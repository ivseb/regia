package requirements

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Azione exception_stage e approvazione

func (s *Service) actionException(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if el.TypeKey != ExceptionType {
		return "exception_stage vale solo sulle deroghe", nil
	}
	x, err := loadException(ctx, tx, el.ID, true)
	if errors.Is(err, engine.ErrNotFound) {
		return "", engine.ErrNoEffect
	}
	if err != nil {
		return "", err
	}
	q := reqsql.New(tx)
	payload := exceptionNotice{Exception: el.Key, Requirement: x.RequirementKey}
	note := ""
	switch a.Ref {
	case "draft":
		if err := q.ResetExceptionToDraft(ctx, el.ID); err != nil {
			return "", err
		}
	case "submitted":
		note, err = s.submitException(ctx, tx, actor, el, x)
	case "approved":
		note, err = s.approveException(ctx, tx, actor, el, x, payload)
	case "rejected":
		err = s.rejectException(ctx, tx, actor, el, x, payload)
	case "expired", "revoked":
		err = s.stageClosed(ctx, tx, actor, el, x, payload, a.Ref)
	default:
		return "stadio " + a.Ref + " non ammesso", nil
	}
	if err != nil {
		return "", err
	}
	if err := audited(ctx, tx, actor, "exception."+a.Ref, ExceptionType, el.ID, exceptionStageAudit{Requirement: x.RequirementID}); err != nil {
		return "", err
	}
	if note == "" {
		return "", engine.ErrNoEffect
	}
	return note, nil
}

// submitException chiede l'approvazione della deroga: controlla scadenza, livello di rischio e sovrapposizioni, poi apre la richiesta.
func (s *Service) submitException(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, x *exceptionRow) (string, error) {
	q := reqsql.New(tx)
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return "", err
	}
	if !x.ExpiresOn.After(s.today()) {
		return "", engine.InvalidCode("validation.requirements.waiver_expired", "expires_on", "la scadenza della deroga è passata: aggiornala prima di chiedere l'approvazione")
	}
	lvl := st.level(x.RiskLevel)
	if lvl == nil {
		return "", engine.InvalidParams("validation.requirements.risk_level_gone", "risk_level", map[string]any{"level": x.RiskLevel}, "il livello di rischio %q non è più configurato: aggiornalo", x.RiskLevel)
	}
	// Il rinnovo si sovrappone di proposito alla deroga che rinnova, che vale finché lui non è deciso.
	overlap, err := q.ExceptionOverlaps(ctx, reqsql.ExceptionOverlapsParams{RequirementID: x.RequirementID, ElementID: el.ID, ImpactIds: x.ImpactIds,
		Today: s.today(), RenewalOf: x.RenewalOf})
	if err != nil {
		return "", err
	}
	if overlap {
		return "", engine.Duplicate("impacts", "c'è già una deroga in approvazione o in vigore sulle stesse celle")
	}
	if s.ap == nil {
		return "", engine.InvalidCode("validation.approval.engine_unavailable", "approval", "motore delle approvazioni non disponibile")
	}
	score := lvl.Score
	class, err := deadlines.ClassByID(ctx, tx, sqlval.Deref(x.WaiverClassID))
	if err != nil {
		return "", err
	}
	cs := deadlines.Case{Tipo: deadlines.RequirementKind, LivelloRischio: x.RiskLevel, Rinnovo: int(x.RenewalCount)}
	reqID, err := s.ap.OpenSubjectWith(ctx, tx, actor, el, SubjectException, PolicyException, "Deroga", approval.Facts{Risk: &score, Extra: cs.Extra(class)})
	if err != nil {
		return "", err
	}
	if reqID == "" {
		return "", engine.InvalidCode("validation.requirements.no_waiver_policy", "approval", "nessuna politica di approvazione delle deroghe attiva: configurala in Configurazione → Requisiti")
	}
	if err := q.SetExceptionPending(ctx, reqsql.SetExceptionPendingParams{ElementID: el.ID, RiskScore: int32(score), ApprovalRequestID: reqID}); err != nil {
		return "", err
	}
	return "rischio " + lvl.Name + ", scadenza " + x.ExpiresOn.Format(time.DateOnly), nil
}

// approveException mette in vigore la deroga: copre le celle, chiude quella che rinnova, riallinea la fase e avvisa.
func (s *Service) approveException(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, x *exceptionRow, payload exceptionNotice) (string, error) {
	q := reqsql.New(tx)
	if err := q.SetExceptionApproved(ctx, el.ID); err != nil {
		return "", err
	}
	if err := q.WaiveCells(ctx, reqsql.WaiveCellsParams{RequirementID: x.RequirementID, ExceptionID: el.ID, ImpactIds: x.ImpactIds}); err != nil {
		return "", err
	}
	if x.RenewalOf != nil {
		// La deroga rinnovata ha fatto il suo tempo: le celle sono già passate alla nuova.
		if err := q.MarkExceptionRenewed(ctx, *x.RenewalOf); err != nil {
			return "", err
		}
	}
	if err := s.syncPhase(ctx, tx, actor, x.RequirementID); err != nil {
		return "", err
	}
	payload.Event = "exception_approved"
	if err := s.notifyException(ctx, tx, actor, x, payload, false); err != nil {
		return "", err
	}
	return "in vigore fino al " + x.ExpiresOn.Format(time.DateOnly), nil
}

// rejectException segna la deroga come respinta e avvisa.
func (s *Service) rejectException(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, x *exceptionRow, payload exceptionNotice) error {
	if err := reqsql.New(tx).SetExceptionRejected(ctx, el.ID); err != nil {
		return err
	}
	payload.Event = "exception_rejected"
	return s.notifyException(ctx, tx, actor, x, payload, false)
}

// stageClosed chiude la deroga (scaduta o revocata): le celle tornano da realizzare e l'avviso va anche a verificatori e seguaci.
func (s *Service) stageClosed(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, x *exceptionRow, payload exceptionNotice, stage string) error {
	q := reqsql.New(tx)
	if err := q.CloseException(ctx, reqsql.CloseExceptionParams{ElementID: el.ID, Stage: stage}); err != nil {
		return err
	}
	// Le celle coperte tornano da realizzare: la deroga resta citata come scaduta.
	if err := q.ReopenWaivedCells(ctx, reqsql.ReopenWaivedCellsParams{RequirementID: x.RequirementID, ExceptionID: el.ID}); err != nil {
		return err
	}
	if err := s.syncPhase(ctx, tx, actor, x.RequirementID); err != nil {
		return err
	}
	payload.Event = "exception_" + stage
	return s.notifyException(ctx, tx, actor, x, payload, true)
}

// notifyException avvisa chi ha chiesto la deroga e chi realizza il requisito; con wide
// anche i verificatori e chi segue il requisito (scadenza, revoca).
func (s *Service) notifyException(ctx context.Context, tx pgx.Tx, actor engine.Actor, x *exceptionRow, payload any, wide bool) error {
	roles := []string{RoleOwner}
	if wide {
		roles = append(roles, RoleVerifier)
	}
	var members, groups []string
	members = append(members, sqlval.Deref(x.RequestedBy))
	for _, r := range roles {
		hs, err := holdersOf(ctx, tx, []string{r}, x.RequirementID)
		if err != nil {
			return err
		}
		for _, h := range hs {
			members, groups = append(append(members, h.member), h.people...), append(groups, h.group)
		}
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindRequirement, ElementID: x.ID, ActorID: actor.MemberID,
		Members: members, Groups: groups}, payload); err != nil {
		return err
	}
	if wide {
		_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindRequirement, ElementID: x.RequirementID, ActorID: actor.MemberID,
			Followers: true, Exclude: members}, payload)
		return err
	}
	return nil
}

// closeException applica l'esito dell'approvazione: in vigore, respinta o (rinviata) di
// nuovo in bozza, con un passaggio di sistema del processo della deroga.
func (s *Service) closeException(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	id, err := reqsql.New(tx).ApprovalRequestElement(ctx, requestID)
	if err != nil {
		return err
	}
	stage := map[string]string{"approved": "approved", "approved_with_conditions": "approved", "rejected": "rejected", "deferred": "draft"}[outcome]
	if stage == "" {
		return nil
	}
	el, err := s.eng.Get(ctx, tx, reader(actor.MemberID), id)
	if err != nil {
		return err
	}
	phase, err := s.phaseFor(ctx, tx, el, ActionException, stage)
	if err != nil {
		return err
	}
	if phase == "" {
		return engine.InvalidParams("validation.requirements.process_no_stage", "process", map[string]any{"stage": stage}, "il processo delle deroghe non ha una fase per lo stadio %s", stage)
	}
	sys := engine.Actor{AccountID: actor.AccountID, MemberID: actor.MemberID, IP: actor.IP, Permissions: []string{"element.read"}}
	_, err = s.eng.Transition(ctx, tx, sys, id, phase, comment, engine.TransitionOpts{System: true})
	return err
}
