package approval

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/engine/approval/internal/policysql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// snapshot copia la versione in vigore delle politiche scelte in approval_policy_versions e ne
// aumenta il numero: si chiama subito prima di scrivere le regole nuove.
func snapshot(ctx context.Context, tx pgx.Tx, memberID, id string) error {
	q := policysql.New(tx)
	member := sqlval.OptionalString(memberID)
	if err := q.SnapshotPolicyByID(ctx, policysql.SnapshotPolicyByIDParams{ID: id, MemberID: member}); err != nil {
		return err
	}
	return q.BumpPolicyByID(ctx, policysql.BumpPolicyByIDParams{ID: id, MemberID: member})
}

// RecordStageVersion conserva la versione in vigore delle politiche attive con lo stage
// indicato prima che un modulo ne riscriva le regole dalle sue pagine (rischi, deroghe,
// vulnerabilità, gate), così lo storico resta completo e le richieste aperte restano con le
// regole di prima.
func RecordStageVersion(ctx context.Context, tx pgx.Tx, memberID, stage string) error {
	q := policysql.New(tx)
	member := sqlval.OptionalString(memberID)
	if err := q.SnapshotPoliciesByStage(ctx, policysql.SnapshotPoliciesByStageParams{Stage: stage, MemberID: member}); err != nil {
		return err
	}
	return q.BumpPoliciesByStage(ctx, policysql.BumpPoliciesByStageParams{Stage: stage, MemberID: member})
}

// SavePolicy salva le regole: version è quella letta (ErrPolicyChanged se nel frattempo è
// cambiata). Il «prima» va nello storico, la versione aumenta, l'audit approval.policy.update
// ha le regole di prima e di dopo.
func (s *Service) SavePolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, version int, next Policy) (*PolicyDetail, error) {
	sum, before, err := s.prepare(ctx, tx, actor, id, &next, true)
	if err != nil {
		return nil, err
	}
	if version != sum.Version {
		return nil, ErrPolicyChanged
	}
	if err := snapshot(ctx, tx, actor.MemberID, id); err != nil {
		return nil, err
	}
	if err := publicationCoverage(ctx, tx, actor, next); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(next)
	if err := policysql.New(tx).SetPolicyRules(ctx, policysql.SetPolicyRulesParams{ID: id, Rules: raw}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.policy.update", EntityType: "approval_policy", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, policyUpdateAudit{
		Stage: sum.Stage, Type: sum.Type, VersionBefore: sum.Version, Version: sum.Version + 1,
		Before: &policyRulesAudit{sum.Name, before}, After: &policyRulesAudit{sum.Name, next}}); err != nil {
		return nil, err
	}
	return s.PolicyByID(ctx, tx, actor, id)
}

// CreateStagePolicy crea la politica di un'area che nasce alla prima modifica (accettazione dei
// rischi, deroghe ai requisiti, eccezioni sulle vulnerabilità, deroghe ai gate di rilascio).
func (s *Service) CreateStagePolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, stage string, next Policy) (*PolicyDetail, error) {
	name, ok := creatableStages[stage]
	if !ok {
		return nil, engine.InvalidParams("validation.who_approves.stage_not_creatable", "stage", map[string]any{"stage": stage}, "la politica %q non si crea da qui", stage)
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	if !CanAdministerIn(scope, actor, "", stage, "", "") {
		return nil, engine.ErrForbidden
	}
	exists, err := policysql.New(tx).ActiveStagePolicyExists(ctx, stage)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrPolicyChanged
	}
	sum := &PolicySummary{Stage: stage}
	s.classify(sum, nil, actor, scope)
	normalize(&next)
	next.Outcomes = Policy{}.Outcomes
	if err := checkPolicy(ctx, tx, sum, nil, &next); err != nil {
		return nil, err
	}
	id := db.NewID()
	if err := publicationCoverage(ctx, tx, actor, next); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(next)
	if err := policysql.New(tx).InsertStagePolicy(ctx, policysql.InsertStagePolicyParams{ID: id, Name: name, Stage: stage, Rules: raw,
		UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.policy.update", EntityType: "approval_policy", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		policyCreateAudit{Stage: stage, Version: 1, After: &policyRulesAudit{name, next}}); err != nil {
		return nil, err
	}
	return s.PolicyByID(ctx, tx, actor, id)
}

// PolicyVersion è una versione nello storico.
type PolicyVersion struct {
	Version    int             `json:"version"`
	Current    bool            `json:"current"`
	By         *string         `json:"by"` // chi l'ha scritta (nullo per quella nata con il modulo)
	At         *time.Time      `json:"at"`
	ReplacedBy *string         `json:"replaced_by"`
	ReplacedAt *time.Time      `json:"replaced_at"`
	Rules      json.RawMessage `json:"rules"`
}

// PolicyHistory: la versione in vigore e quelle sostituite, dalla più recente.
func (s *Service) PolicyHistory(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) ([]PolicyVersion, error) {
	if err := requireRead(ctx, tx, actor); err != nil {
		return nil, err
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	rows, err := policysql.New(tx).PolicyHistory(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]PolicyVersion, 0, len(rows))
	for _, r := range rows {
		v := PolicyVersion{Version: int(r.Version), Current: r.Current, By: r.ByName, At: r.At, ReplacedBy: r.ReplacedByName, Rules: r.Rules}
		if r.ReplacedAt.Valid {
			t := r.ReplacedAt.Time
			v.ReplacedAt = &t
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, engine.ErrNotFound
	}
	for i := range out {
		out[i].Rules = withStepModes(out[i].Rules)
	}
	return out, nil
}

// withStepModes: le versioni scritte prima che i passi avessero un modo non lo dicono; si legge «tutti», come per la
// versione in vigore, così «Torna a questa versione» ripristina esattamente le regole che si vedono.
// Tocca solo i passi: il resto del documento resta com'è.
func withStepModes(raw json.RawMessage) json.RawMessage {
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil || doc["rules"] == nil {
		return raw
	}
	var rules []map[string]json.RawMessage
	if json.Unmarshal(doc["rules"], &rules) != nil {
		return raw
	}
	for _, r := range rules {
		var steps []map[string]json.RawMessage
		if r["steps"] == nil || json.Unmarshal(r["steps"], &steps) != nil {
			continue
		}
		for _, st := range steps {
			var m string
			_ = json.Unmarshal(st["mode"], &m)
			if m != ModeAny {
				st["mode"] = json.RawMessage(`"` + ModeAll + `"`)
			}
		}
		b, err := json.Marshal(steps)
		if err != nil {
			return raw
		}
		r["steps"] = b
	}
	b, err := json.Marshal(rules)
	if err != nil {
		return raw
	}
	doc["rules"] = b
	if b, err = json.Marshal(doc); err != nil {
		return raw
	}
	return b
}

// requestRules: le regole con cui la richiesta si è aperta. Se la politica è cambiata dopo, la
// versione della richiesta sta nello storico; altrimenti (o per le richieste nate prima delle
// versioni) valgono le regole attuali.
func requestRules(ctx context.Context, tx pgx.Tx, requestID, policyID string) ([]byte, error) {
	return policysql.New(tx).RequestRules(ctx, policysql.RequestRulesParams{RequestID: requestID, PolicyID: policyID})
}
