package configuration

import (
	"context"
	"encoding/json"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops"
)

// approversPayload è l'elenco proposto degli approvatori degli override del gate.
type approversPayload struct {
	Approvers []devsecops.GateApprover `json:"approvers"`
}

// evidencePayload è la mappa proposta delle evidenze del gate.
type evidencePayload struct {
	Items []devsecops.EvidenceMapItem `json:"items"`
}

// registerSensitiveGateApprovers registra gli approvatori degli override del gate.
func (s *Server) registerSensitiveGateApprovers() {
	dso := permOnly("devsecops.admin")
	s.FourEyes.Register(engine.Sensitive{
		Kind: VGateApprovers, Area: engine.AreaDevsecops, Perms: []string{"devsecops.admin"}, Default: true, Can: dso,
		Title: fixedTitle("Approvatori degli override del gate"),
		Current: func(ctx context.Context, tx pgx.Tx, _ string) (any, error) {
			return approval.StageCurrent(ctx, tx, "@gate_override")
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, _ string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			in, err := decodeRaw[approversPayload](raw)
			if err != nil {
				return nil, err
			}
			cur, err := s.DevSecOps.ApproversOf(ctx, tx)
			if err != nil {
				return nil, err
			}
			names := func(l []devsecops.GateApprover) []string {
				out := []string{}
				for _, x := range l {
					n := x.Name
					if n == "" && x.Member != "" {
						n, _ = engine.MemberDisplayName(ctx, tx, x.Member)
					}
					if n == "" && x.Role != "" {
						n, _ = engine.StakeholderRoleName(ctx, tx, x.Role)
					}
					out = append(out, n)
				}
				return out
			}
			return engine.FieldChanges(approversOut[string]{Approvers: names(cur)}, approversOut[string]{Approvers: names(in.Approvers)}), nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, _ string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[approversPayload](raw)
			if err != nil {
				return nil, err
			}
			out, err := s.DevSecOps.SaveApprovers(ctx, tx, a, in.Approvers)
			return approversOut[devsecops.GateApprover]{Approvers: out}, err
		},
	})

}

// registerSensitiveGatePolicies registra la politica del gate per ambiente e la sua cancellazione.
func (s *Server) registerSensitiveGatePolicies() {
	dso := permOnly("devsecops.admin")
	gateCurrent := func(ctx context.Context, tx pgx.Tx, env string) (any, error) {
		return s.DevSecOps.GatePolicyOf(ctx, tx, env)
	}
	s.FourEyes.Register(engine.Sensitive{
		Kind: VGatePolicy, Area: engine.AreaDevsecops, Perms: []string{"devsecops.admin"}, Default: true, Can: dso,
		Title:   func(_ context.Context, _ pgx.Tx, key string, _ json.RawMessage) string { return key },
		Current: gateCurrent,
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, key string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			in, err := decodeRaw[devsecops.GatePolicy](raw)
			if err != nil {
				return nil, err
			}
			cur, err := s.DevSecOps.GatePolicyOf(ctx, tx, key)
			if err != nil {
				return nil, err
			}
			return engine.FieldChanges(cur, in, "id", "environment"), nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[devsecops.GatePolicy](raw)
			if err != nil {
				return nil, err
			}
			return s.DevSecOps.SaveGatePolicy(ctx, tx, a, key, in)
		},
	})
	s.FourEyes.Register(engine.Sensitive{
		Kind: VGatePolicyDelete, Area: engine.AreaDevsecops, Perms: []string{"devsecops.admin"}, Default: true, Can: dso,
		Title:   func(_ context.Context, _ pgx.Tx, key string, _ json.RawMessage) string { return key },
		Current: gateCurrent,
		Changes: func(_ context.Context, _ pgx.Tx, _ engine.Actor, key string, _ json.RawMessage) ([]engine.SensitiveChange, error) {
			return []engine.SensitiveChange{{Code: "gate_policy_deleted", Params: map[string]any{"environment": key}}}, nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, _ json.RawMessage) (any, error) {
			return nil, s.DevSecOps.DeleteGatePolicy(ctx, tx, a, key)
		},
	})
}

// registerSensitiveGateEvidence registra la mappa delle evidenze del gate.
func (s *Server) registerSensitiveGateEvidence() {
	dso := permOnly("devsecops.admin")
	evidenceView := func(items []devsecops.EvidenceMapItem) itemsOut[evidenceRowOut] {
		out := []evidenceRowOut{}
		for _, it := range items {
			out = append(out, evidenceRowOut{Key: it.Source + " → " + strings.ToUpper(strings.TrimSpace(it.Control)), ValidDays: it.ValidDays, ProductionOnly: it.ProductionOnly})
		}
		return itemsOut[evidenceRowOut]{Items: out}
	}
	s.FourEyes.Register(engine.Sensitive{
		Kind: VGateEvidence, Area: engine.AreaDevsecops, Perms: []string{"devsecops.admin"}, Default: true, Can: dso,
		Title: fixedTitle("Evidenze del gate"),
		Current: func(ctx context.Context, tx pgx.Tx, _ string) (any, error) {
			items, err := s.DevSecOps.EvidenceItemsOf(ctx, tx)
			return evidenceView(items), err
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, _ string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			in, err := decodeRaw[evidencePayload](raw)
			if err != nil {
				return nil, err
			}
			cur, err := s.DevSecOps.EvidenceItemsOf(ctx, tx)
			if err != nil {
				return nil, err
			}
			return engine.FieldChanges(evidenceView(cur), evidenceView(in.Items)), nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, _ string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[evidencePayload](raw)
			if err != nil {
				return nil, err
			}
			return s.DevSecOps.SaveEvidenceMap(ctx, tx, a, in.Items)
		},
	})

}
