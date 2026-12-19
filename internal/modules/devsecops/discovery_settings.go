package devsecops

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
)

// Si espongono i parametri delle decisioni, senza destinatari, nomi liberi,
// formule personalizzate o dettagli dei connettori.
type PolicyValues struct {
	Matrix       map[string]map[string]*int `json:"days_by_severity_and_criticality"`
	Dora         int                        `json:"dora_percent"`
	Exposed      int                        `json:"internet_percent"`
	Warning      int                        `json:"warning_days"`
	AutoAssign   bool                       `json:"auto_assign"`
	MaxException int                        `json:"max_exception_days"`
}
type PolicyEvidence struct {
	Default  bool          `json:"using_default"`
	Current  PolicyValues  `json:"effective"`
	Baseline *PolicyValues `json:"product_default,omitempty"`
	Updated  *time.Time    `json:"updated_at,omitempty"`
}
type GateEvidence struct {
	Environment string   `json:"environment"`
	Mode        string   `json:"mode"`
	Enabled     []string `json:"enabled_rules"`
	Override    bool     `json:"override_allowed"`
}
type DiscoverySettings struct {
	Policy    *PolicyEvidence `json:"vulnerabilities,omitempty"`
	Gates     []GateEvidence  `json:"release_gates,omitempty"`
	GateCount *int            `json:"configured_gates,omitempty"`
}

func decisionValues(p VulnPolicy) PolicyValues {
	return PolicyValues{p.Matrix, p.DoraPercent, p.ExposedPercent, p.SoonDays, p.AutoAssign, p.MaxExceptionDays}
}

func ReadDiscoverySettings(ctx context.Context, tx pgx.Tx, a engine.Actor, vulnerabilities, gates bool) (*DiscoverySettings, error) {
	if !a.Has(PermRead) || (!vulnerabilities && !gates) {
		return nil, nil
	}
	out := &DiscoverySettings{}
	if vulnerabilities {
		p, err := loadVulnPolicy(ctx, tx)
		if err != nil {
			return nil, err
		}
		out.Policy = &PolicyEvidence{Default: p.Default, Current: decisionValues(p), Updated: p.UpdatedAt}
		if !p.Default {
			base := decisionValues(DefaultVulnPolicy())
			out.Policy.Baseline = &base
		}
	}
	if gates {
		ps, err := loadPolicies(ctx, tx)
		if err != nil {
			return nil, err
		}
		n := len(ps)
		out.GateCount = &n
		for _, p := range ps[:min(5, n)] {
			g := GateEvidence{Environment: p.Environment, Mode: p.Mode, Override: p.OverrideEnabled, Enabled: []string{}}
			for _, r := range p.Rules {
				if r.Enabled {
					g.Enabled = append(g.Enabled, r.Kind)
				}
			}
			out.Gates = append(out.Gates, g)
		}
	}
	return out, nil
}
