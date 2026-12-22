package gate

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/vulns"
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

// PolicyEvidence dà a Discovery la politica delle vulnerabilità in vigore, con i valori di prodotto
// per il confronto quando l'organizzazione li ha cambiati.
type PolicyEvidence struct {
	Default  bool          `json:"using_default"`
	Current  PolicyValues  `json:"effective"`
	Baseline *PolicyValues `json:"product_default,omitempty"`
	Updated  *time.Time    `json:"updated_at,omitempty"`
}

// GateEvidence riassume il cancello di un ambiente: modalità, regole attive e quelle che
// restano di solo avviso (in modalità block una regola di livello warn non blocca).
type GateEvidence struct {
	Environment string   `json:"environment"`
	Mode        string   `json:"mode"`
	Enabled     []string `json:"enabled_rules"`
	WarningOnly []string `json:"warning_only_rules,omitempty"`
	Override    bool     `json:"override_allowed"`
}

// DiscoverySettings sono le impostazioni di sicurezza e rilascio che Discovery cita come fonte:
// politica delle vulnerabilità e, al più, i primi cinque cancelli con il totale configurato.
type DiscoverySettings struct {
	Policy    *PolicyEvidence `json:"vulnerabilities,omitempty"`
	Gates     []GateEvidence  `json:"release_gates,omitempty"`
	GateCount *int            `json:"configured_gates,omitempty"`
}

func decisionValues(p vulns.VulnPolicy) PolicyValues {
	return PolicyValues{p.Matrix, p.DoraPercent, p.ExposedPercent, p.SoonDays, p.AutoAssign, p.MaxExceptionDays}
}

// ReadDiscoverySettings legge solo le parti richieste (vulnerabilità, cancelli); senza permesso di
// lettura o senza parti richieste restituisce nil, cioè nessuna impostazione da citare.
func ReadDiscoverySettings(ctx context.Context, tx pgx.Tx, a engine.Actor, vulnerabilities, gates bool) (*DiscoverySettings, error) {
	if !a.Has(core.PermRead) || (!vulnerabilities && !gates) {
		return nil, nil
	}
	out := &DiscoverySettings{}
	if vulnerabilities {
		p, err := vulns.LoadVulnPolicy(ctx, tx)
		if err != nil {
			return nil, err
		}
		out.Policy = &PolicyEvidence{Default: p.Default, Current: decisionValues(p), Updated: p.UpdatedAt}
		if !p.Default {
			base := decisionValues(vulns.DefaultVulnPolicy())
			out.Policy.Baseline = &base
		}
	}
	if gates {
		ps, err := LoadPolicies(ctx, tx)
		if err != nil {
			return nil, err
		}
		n := len(ps)
		out.GateCount = &n
		for _, p := range ps[:min(5, n)] {
			out.Gates = append(out.Gates, gateEvidence(p))
		}
	}
	return out, nil
}

// Il livello di una regola può solo ridurre il blocco fissato per l'ambiente.
func gateEvidence(p GatePolicy) GateEvidence {
	g := GateEvidence{Environment: p.Environment, Mode: p.Mode, Override: p.OverrideEnabled, Enabled: []string{}}
	if p.Mode == "off" {
		return g
	}
	for _, r := range p.Rules {
		if !r.Enabled {
			continue
		}
		if p.Mode == "block" && r.Level == "warn" {
			g.WarningOnly = append(g.WarningOnly, r.Kind)
		} else {
			g.Enabled = append(g.Enabled, r.Kind)
		}
	}
	// Due controlli dello stesso tipo possono avere livelli distinti.
	// La parte finale dell'elenco contiene quelli di solo avviso.
	g.Enabled = append(g.Enabled, g.WarningOnly...)
	return g
}
