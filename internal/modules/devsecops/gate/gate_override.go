package gate

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/grc"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Override del gate: una decisione fail si supera solo con una motivazione e l'approvazione
// di chi è indicato nella politica "@gate_override" (Configurazione → Gate di rilascio). Chi
// chiede l'override non lo approva (separazione dei compiti). Approvato, vale per la stessa
// applicazione e lo stesso ambiente (e versione) fino alla scadenza.

// SetGate collega al modulo il motore delle approvazioni (override) e la conformità
// (evidenze automatiche). Entrambi facoltativi.
func (s *Service) SetGate(g *grc.Service, ap *approval.Service) {
	s.GRC, s.Ap = g, ap
	if ap != nil {
		ap.OnClose(gateOverrideSubject, s.closeOverride)
		ap.SeparateRequester(gateOverrideSubject)
	}
}

// activeOverride: l'override approvato e non scaduto che copre la domanda.
func (s *Service) activeOverride(ctx context.Context, tx pgx.Tx, g *GateCtx) (*OverrideRef, error) {
	if g.policy == nil || !g.policy.OverrideEnabled || g.overrideScope == "" {
		return nil, nil
	}
	row, err := gatesql.New(tx).ActiveOverride(ctx, gatesql.ActiveOverrideParams{Scope: g.overrideScope, AppID: g.AppID, Env: g.env, Now: &g.now,
		Version: g.in.Version, RequestID: sqlval.OptionalString(g.reqID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &OverrideRef{ID: row.ID, Status: row.Status, Reason: row.Reason, ExpiresAt: row.ExpiresAt, RequestedBy: row.RequestedBy,
		ApprovedBy: row.ApprovedBy, DecidedAt: row.DecidedAt}, nil
}

// Dati della storia dell'applicazione e della richiesta per le tre mosse di un override: le chiavi sono lette dalla
// timeline, quindi non cambiano.
type gateOverrideRequestActivity struct {
	Override    string `json:"override"`
	Environment string `json:"environment"`
	Decision    string `json:"decision"`
	Reason      string `json:"reason"`
}

type gateOverrideDecisionActivity struct {
	Override    string `json:"override"`
	Environment string `json:"environment"`
	Comment     string `json:"comment"`
}

type gateOverrideRevokeActivity struct {
	Override string `json:"override"`
	Reason   string `json:"reason"`
}

// OverrideView è un override con i suoi dati.
type OverrideView struct {
	ID          string     `json:"id"`
	DecisionID  string     `json:"decision_id"`
	Application GateRef    `json:"application"`
	Request     *GateRef   `json:"request,omitempty"`
	Environment string     `json:"environment"`
	Version     string     `json:"version,omitempty"`
	Reason      string     `json:"reason"`
	Hours       int        `json:"hours"`
	Status      string     `json:"status"` // pending | approved | rejected | revoked | expired
	RequestedBy string     `json:"requested_by"`
	RequestedAt time.Time  `json:"requested_at"`
	DecidedAt   *time.Time `json:"decided_at,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	ApprovalID  *string    `json:"approval_request_id,omitempty"`
}

// loadOverrides resta testuale: il filtro (where) lo scrive il chiamante per applicazione, richiesta, change o
// decisione, e la pagina si compone con page.window.
func (s *Service) loadOverrides(ctx context.Context, tx pgx.Tx, page *core.HistoryPage, where string, args ...any) ([]OverrideView, error) {
	rows, err := tx.Query(ctx, `select o.id::text, o.decision_id::text, o.application_element_id::text, o.request_element_id::text, o.environment, coalesce(o.version, ''),
		o.reason, o.hours, o.status, coalesce(m.display_name, ''), o.requested_at, o.decided_at, o.expires_at, o.approval_request_id::text
		from gate_overrides o left join members m on m.tenant_id = o.tenant_id and m.id = o.requested_by
		where `+where+` order by o.requested_at desc,o.id desc`+page.Window(""), args...)
	if err != nil {
		return nil, err
	}
	type raw struct {
		v        OverrideView
		app, req string
		hasReq   bool
	}
	var list []raw
	for rows.Next() {
		var r raw
		var req *string
		if err := rows.Scan(&r.v.ID, &r.v.DecisionID, &r.app, &req, &r.v.Environment, &r.v.Version, &r.v.Reason, &r.v.Hours, &r.v.Status,
			&r.v.RequestedBy, &r.v.RequestedAt, &r.v.DecidedAt, &r.v.ExpiresAt, &r.v.ApprovalID); err != nil {
			rows.Close()
			return nil, err
		}
		if req != nil {
			r.req, r.hasReq = *req, true
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]OverrideView, 0, len(list))
	now := s.NowUTC()
	for _, r := range list {
		if r.v.Application, err = s.elementRefByID(ctx, tx, r.app); err != nil {
			return nil, err
		}
		if r.hasReq {
			ref, err := s.elementRefByID(ctx, tx, r.req)
			if err != nil {
				return nil, err
			}
			r.v.Request = &ref
		}
		if r.v.Status == "approved" && r.v.ExpiresAt != nil && !r.v.ExpiresAt.After(now) {
			r.v.Status = "expired"
		}
		out = append(out, r.v)
	}
	return out, nil
}

// RequestOverrideFor chiede l'override partendo da una simulazione del pannello: registra la decisione di quella
// domanda (come farebbe la pipeline) e chiede di superarla. Come per RequestOverride serve poter scrivere sugli elementi:
// chi non può non lascia nemmeno la decisione.
func (s *Service) RequestOverrideFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, in GateInput, reason string, hours int) (*OverrideView, error) {
	if !actor.Has("element.write") {
		return nil, engine.ErrForbidden
	}
	out, err := s.Decide(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	return s.RequestOverride(ctx, tx, actor, out.DecisionID, reason, hours)
}

// RequestOverride chiede di superare una decisione fail.
func (s *Service) RequestOverride(ctx context.Context, tx pgx.Tx, actor engine.Actor, decisionID, reason string, hours int) (*OverrideView, error) {
	if !actor.Has("element.write") {
		return nil, engine.ErrForbidden
	}
	reason, err := s.validateOverrideRequest(reason)
	if err != nil {
		return nil, err
	}
	gq := gatesql.New(tx)
	dec, err := gq.DecisionForOverride(ctx, decisionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	appID, env, version, reqID := dec.ApplicationElementID, dec.Environment, dec.Version, dec.RequestElementID
	if err := core.AppReadable(ctx, tx, appID); err != nil {
		return nil, err
	}
	if err := s.checkOverrideDecision(ctx, tx, actor, dec); err != nil {
		return nil, err
	}
	hours, err = overrideHours(ctx, tx, env, hours)
	if err != nil {
		return nil, err
	}
	app, err := s.Eng.Get(ctx, tx, actor, appID)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/gate/"+appID); err != nil {
		return nil, err
	}
	pending, err := gq.PendingOverrideForDecision(ctx, gatesql.PendingOverrideForDecisionParams{AppID: appID, Env: env, DecisionID: decisionID})
	if err != nil {
		return nil, err
	}
	if pending {
		return nil, engine.Duplicate("decision", "c'è già un override in attesa di approvazione per %s in %s", app.Key, env)
	}
	id := db.NewID()
	if err := gq.InsertOverride(ctx, gatesql.InsertOverrideParams{ID: id, DecisionID: decisionID, ApplicationID: appID, RequestID: reqID, Environment: env,
		Version: sqlval.OptionalString(strings.TrimSpace(version)), Reason: reason, Hours: int32(hours), RequestedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID))}); err != nil {
		return nil, err
	}
	rq, err := s.openOverrideApproval(ctx, tx, actor, gq, app, id)
	if err != nil {
		return nil, err
	}
	payload := gateOverrideRequestActivity{Override: id, Environment: env, Decision: decisionID, Reason: reason}
	if err := engine.AddActivity(ctx, tx, appID, actor.MemberID, "gate", "override_requested", payload, nil); err != nil {
		return nil, err
	}
	if err := gateAuditPayload(ctx, tx, actor, "devsecops.gate_override_request", "gate_override", id,
		GateOverrideRequestAudit{Application: appID, Environment: env, Decision: decisionID, Hours: hours, Approval: rq}); err != nil {
		return nil, err
	}
	list, err := s.loadOverrides(ctx, tx, nil, "o.id::text = $1", id)
	if err != nil || len(list) == 0 {
		return nil, errors.Join(err, engine.ErrNotFound)
	}
	return &list[0], nil
}

// validateOverrideRequest controlla la motivazione e la disponibilità del motore delle approvazioni.
func (s *Service) validateOverrideRequest(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "", engine.Required("reason", "scrivi la motivazione dell'override")
	}
	if len(reason) > 4000 {
		return "", engine.InvalidCode("validation.devsecops.override_reason_too_long", "reason", "la motivazione è troppo lunga")
	}
	if s.Ap == nil {
		return "", engine.InvalidCode("validation.devsecops.approval_unavailable", "approval", "motore delle approvazioni non disponibile")
	}
	return reason, nil
}

// checkOverrideDecision verifica che la decisione sia delimitata, leggibile dall'attore e con esito fail.
func (s *Service) checkOverrideDecision(ctx context.Context, tx pgx.Tx, actor engine.Actor, dec gatesql.DecisionForOverrideRow) error {
	if !dec.Scoped {
		return engine.InvalidValue("decision", "ripeti il gate per confermare il perimetro della deroga")
	}
	if dec.RequestElementID != nil {
		if _, err := s.Eng.Get(ctx, tx, actor, *dec.RequestElementID); err != nil {
			return err
		}
	}
	if dec.Outcome != "fail" {
		return engine.InvalidCode("validation.devsecops.override_only_fail", "decision", "si supera solo una decisione con esito fail")
	}
	return nil
}

// overrideHours verifica che l'ambiente consenta gli override e dà la durata richiesta (o quella massima se 0).
func overrideHours(ctx context.Context, tx pgx.Tx, env string, hours int) (int, error) {
	policies, err := LoadPolicies(ctx, tx)
	if err != nil {
		return 0, err
	}
	pol := policyFor(policies, env)
	if pol == nil || !pol.OverrideEnabled {
		return 0, engine.InvalidParams("validation.devsecops.override_not_allowed", "decision", map[string]any{"env": env}, "per l'ambiente %s gli override non sono consentiti", env)
	}
	if hours == 0 {
		hours = pol.OverrideHours
	}
	if hours < 1 || hours > pol.OverrideHours {
		return 0, engine.InvalidParams("validation.devsecops.override_hours_range", "hours", map[string]any{"max": pol.OverrideHours}, "la durata va da 1 a %d ore (il massimo dell'ambiente)", pol.OverrideHours)
	}
	return hours, nil
}

// openOverrideApproval apre l'approvazione dell'override e la collega; restituisce l'id della richiesta.
func (s *Service) openOverrideApproval(ctx context.Context, tx pgx.Tx, actor engine.Actor, gq *gatesql.Queries, app *engine.Element, id string) (string, error) {
	rq, err := s.Ap.OpenSubjectWith(ctx, tx, actor, app, gateOverrideSubject, gateOverrideStage, "Override del gate", approval.Facts{})
	if err != nil {
		return "", err
	}
	if rq == "" {
		return "", engine.InvalidCode("validation.devsecops.override_no_approvers", "approval", "nessun approvatore degli override: configurali in Configurazione → Gate di rilascio")
	}
	if err := gq.SetOverrideApproval(ctx, gatesql.SetOverrideApprovalParams{ID: id, ApprovalRequestID: &rq}); err != nil {
		return "", err
	}
	return rq, nil
}

// closeOverride applica l'esito dell'approvazione.
func (s *Service) closeOverride(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	gq := gatesql.New(tx)
	ov, err := gq.OverrideByApproval(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	id, appID, env, reqID := ov.ID, ov.ApplicationElementID, ov.Environment, ov.RequestElementID
	status, field := "rejected", "override_rejected"
	var exp *time.Time
	if outcome == "approved" || outcome == "approved_with_conditions" {
		status, field = "approved", "override_approved"
		at := s.NowUTC().Add(time.Duration(ov.Hours) * time.Hour)
		exp = &at
	}
	if err := gq.DecideOverride(ctx, gatesql.DecideOverrideParams{ID: id, Status: status, ExpiresAt: exp}); err != nil {
		return err
	}
	payload := gateOverrideDecisionActivity{Override: id, Environment: env, Comment: comment}
	els := []string{appID}
	if reqID != nil {
		els = append(els, *reqID)
	}
	for _, el := range els {
		if err := engine.AddActivity(ctx, tx, el, actor.MemberID, "gate", field, payload, nil); err != nil {
			return err
		}
	}
	return gateAuditPayload(ctx, tx, actor, "devsecops.gate_"+field, "gate_override", id, gateOverrideDecisionAudit{Application: appID, Environment: env, Outcome: outcome})
}

// RevokeOverride ritira un override in attesa o approvato (chi configura il modulo).
func (s *Service) RevokeOverride(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reason string) error {
	if !core.CanConfigure(actor) {
		return engine.ErrForbidden
	}
	gq := gatesql.New(tx)
	ov, err := gq.OverrideForRevoke(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	appID, status, rq := ov.ApplicationElementID, ov.Status, ov.ApprovalRequestID
	if err := core.AppReadable(ctx, tx, appID); err != nil {
		return err
	}
	if status != "pending" && status != "approved" {
		return engine.InvalidCode("validation.devsecops.override_closed", "override", "l'override è già chiuso")
	}
	reason = core.Clip(reason, 1000)
	if reason == "" {
		return engine.Required("reason", "spiega perché lo ritiri")
	}
	if err := gq.RevokeOverrideRow(ctx, id); err != nil {
		return err
	}
	if status == "pending" && rq != nil {
		if err := gq.CancelApprovalRequest(ctx, *rq); err != nil {
			return err
		}
		if err := gq.SkipPendingApprovalSteps(ctx, *rq); err != nil {
			return err
		}
		if err := gq.RefreshApprovalAssignees(ctx, *rq); err != nil {
			return err
		}
	}
	if err := engine.AddActivity(ctx, tx, appID, actor.MemberID, "gate", "override_revoked", gateOverrideRevokeActivity{Override: id, Reason: reason}, nil); err != nil {
		return err
	}
	return gateAuditPayload(ctx, tx, actor, "devsecops.gate_override_revoke", "gate_override", id, gateOverrideRevokeAudit{Application: appID, Reason: reason})
}

// gateAuditPayload scrive nel registro un'azione del gate con i dati in una struct: auditEvent, condiviso con il
// resto del modulo, accetta solo mappe. Le chiavi dei dati restano quelle lette dal registro.
func gateAuditPayload(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entityType, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// GateDecisionAudit è il dettaglio scritto nel registro quando il cancello decide su una versione:
// esito calcolato (RawResult), esito applicato (Result) e se una deroga lo ha cambiato.
type GateDecisionAudit struct {
	Application string `json:"application"`
	Request     string `json:"request"`
	Environment string `json:"environment"`
	Version     string `json:"version"`
	Commit      string `json:"commit"`
	Change      string `json:"change"`
	Result      string `json:"result"`
	RawResult   string `json:"raw_result"`
	Mode        string `json:"mode"`
	Overridden  bool   `json:"overridden"`
	Reasons     int    `json:"reasons"`
}

// GateOverrideRequestAudit è il dettaglio scritto nel registro alla richiesta di una deroga:
// ambiente, durata in ore e approvazione collegata.
type GateOverrideRequestAudit struct {
	Application string `json:"application"`
	Environment string `json:"environment"`
	Decision    string `json:"decision"`
	Hours       int    `json:"hours"`
	Approval    string `json:"approval"`
}

type gateOverrideDecisionAudit struct {
	Application string `json:"application"`
	Environment string `json:"environment"`
	Outcome     string `json:"outcome"`
}

type gateOverrideRevokeAudit struct {
	Application string `json:"application"`
	Reason      string `json:"reason"`
}

// GatePolicyAudit è il dettaglio scritto nel registro quando si salva la politica di un ambiente:
// modo, numero di regole e se la deroga è consentita.
type GatePolicyAudit struct {
	Environment string `json:"environment"`
	Mode        string `json:"mode"`
	Rules       int    `json:"rules"`
	Override    bool   `json:"override"`
}

type gatePolicyDeleteAudit struct {
	Environment string `json:"environment"`
}

type gateApproversAudit struct {
	Steps int `json:"steps"`
}

type gateEvidenceMapAudit struct {
	Items int `json:"items"`
}
