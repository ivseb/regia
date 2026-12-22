package gate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/pipeline"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Registrazione della decisione

// GateDecisionActivity è il dato della storia dell'applicazione e della richiesta per una decisione del gate.
type GateDecisionActivity struct {
	Environment string `json:"environment"`
	Result      string `json:"result"`
	RawResult   string `json:"raw_result"`
	Version     string `json:"version"`
	Decision    string `json:"decision"`
	Mode        string `json:"mode"`
	Override    string `json:"override,omitempty"`
}

// Decide valuta il gate e registra la decisione: esito, motivi, audit e storia dell'applicazione
// e della richiesta. Le chiamate identiche entro cinque minuti valgono una sola decisione.
func (s *Service) Decide(ctx context.Context, tx pgx.Tx, actor engine.Actor, in GateInput) (*GateOutcome, error) {
	policies, err := LoadPolicies(ctx, tx)
	if err != nil {
		return nil, err
	}
	g, err := s.resolve(ctx, tx, actor, in, policies)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/gate/"+g.AppID); err != nil {
		return nil, err
	}
	out, err := s.evaluate(ctx, tx, actor, g)
	if err != nil {
		return nil, err
	}
	reasons, _ := json.Marshal(out.Reasons)
	reqID := ""
	if g.req != nil {
		reqID = g.req.ID
	}
	digest := decisionDigest(g, out, reqID, reasons)
	gq := gatesql.New(tx)
	existing, err := gq.RecentDecision(ctx, gatesql.RecentDecisionParams{ApplicationElementID: g.AppID, Digest: digest})
	if err == nil {
		out.DecisionID = existing
		return out, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	id := db.NewID()
	var overrideID *string
	if out.Override != nil {
		overrideID = &out.Override.ID
	}
	var svc *string
	if len(g.svcIDs) == 1 {
		svc = &g.svcIDs[0]
	}
	if err := gq.InsertDecision(ctx, gatesql.InsertDecisionParams{ID: id, ApplicationID: g.AppID, RequestID: sqlval.OptionalString(reqID), ServiceID: svc,
		Environment: g.env, Version: sqlval.OptionalString(g.in.Version), Commit: sqlval.OptionalString(g.in.Commit), ChangeNumber: sqlval.OptionalString(plan.NormChange(g.in.Change)),
		Outcome: out.Result, RawOutcome: out.RawResult, Mode: out.Mode, Overridden: out.Overridden, OverrideID: overrideID, Reasons: reasons, Digest: digest,
		ActorMemberID: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)), ArtifactDigest: sqlval.OptionalString(g.in.Digest), OverrideScope: sqlval.OptionalString(g.overrideScope)}); err != nil {
		return nil, err
	}
	out.DecisionID = id
	if err := s.recordDecisionTrail(ctx, tx, actor, g, out, id, reqID); err != nil {
		return nil, err
	}
	// Una decisione superata davvero (non per override) è un'evidenza dei controlli mappati.
	if out.Result == "pass" && !out.Overridden && (out.Mode == "block" || out.Mode == "warn") {
		if err := s.gateEvidence(ctx, tx, actor, g, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// decisionDigest è l'impronta che fa valere una sola decisione per chiamate identiche.
func decisionDigest(g *GateCtx, out *GateOutcome, reqID string, reasons []byte) string {
	h := sha256.Sum256([]byte(strings.Join([]string{g.AppID, strings.Join(g.svcIDs, ","), g.in.Digest, g.overrideScope, g.env, g.in.Version, g.in.Commit, plan.NormChange(g.in.Change), reqID, out.Result, out.RawResult, string(reasons)}, "\x00")))
	return hex.EncodeToString(h[:])
}

// recordDecisionTrail scrive la storia dell'applicazione e della richiesta e il registro di audit.
func (s *Service) recordDecisionTrail(ctx context.Context, tx pgx.Tx, actor engine.Actor, g *GateCtx, out *GateOutcome, id, reqID string) error {
	payload := GateDecisionActivity{Environment: g.env, Result: out.Result, RawResult: out.RawResult, Version: g.in.Version, Decision: id, Mode: out.Mode}
	if out.Overridden {
		payload.Override = out.Override.ID
	}
	for _, el := range []string{g.AppID, reqID} {
		if el == "" {
			continue
		}
		if err := engine.AddActivity(ctx, tx, el, actor.MemberID, "gate", out.Result, payload, nil); err != nil {
			return err
		}
	}
	auditPayload := GateDecisionAudit{Application: g.AppID, Request: reqID, Environment: g.env, Version: g.in.Version, Commit: g.in.Commit,
		Change: g.in.Change, Result: out.Result, RawResult: out.RawResult, Mode: out.Mode, Overridden: out.Overridden, Reasons: len(out.Reasons)}
	if err := gateAuditPayload(ctx, tx, actor, "devsecops.gate", "gate_decision", id, auditPayload); err != nil {
		return err
	}
	return nil
}

// controlNames dà, per ogni chiave e alias dei controlli della pipeline, il nome leggibile: dalla politica
// salvata dell'organizzazione, altrimenti da quella di partenza. Un controllo che non c'è resta com'è.
func controlNames(ctx context.Context, tx pgx.Tx, lang string) (func([]string) []string, error) {
	def, _, err := pipeline.LoadPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	if def == nil {
		d := pipeline.DefaultPolicyIn(lang)
		def = &d
	}
	byKey := map[string]string{}
	for _, c := range def.Controls {
		if c.Name == "" {
			continue
		}
		byKey[strings.ToLower(c.Key)] = c.Name
		for _, a := range c.Aliases {
			byKey[strings.ToLower(a)] = c.Name
		}
	}
	return func(in []string) []string {
		out := make([]string, len(in))
		for i, n := range in {
			if v, ok := byKey[strings.ToLower(n)]; ok {
				out[i] = v
			} else {
				out[i] = n
			}
		}
		return out
	}, nil
}
