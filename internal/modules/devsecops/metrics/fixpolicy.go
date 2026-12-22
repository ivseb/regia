package metrics

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/metricssql"
	"regia/internal/platform/sqlval"
)

// FixPolicy è la politica del verdetto. Matrix: per classe di strada e criticità
// dell'applicazione, il verdetto minimo (le applicazioni senza criticità valgono «medium»).
type FixPolicy struct {
	Matrix map[string]map[string]string `json:"matrix"`
	// MaxCoverageDrop: punti di copertura che si possono perdere; oltre è rosso.
	MaxCoverageDrop float64 `json:"max_coverage_drop"`
	// MaxCodeLinesGreen: righe di codice dell'applicazione cambiate restando verde; oltre è giallo.
	MaxCodeLinesGreen int `json:"max_code_lines_green"`
	// RequireTests: senza prove misurate prima e dopo, almeno giallo.
	RequireTests bool `json:"require_tests"`
	// Approvers: chi firma il giallo. security (chi fa sicurezza) o security_or_lead (anche il
	// referente del team owner). Il rosso lo firma sempre chi fa sicurezza.
	Approvers string `json:"approvers"`
	// RedTwoPeople: il rosso chiede due firme di persone diverse.
	RedTwoPeople bool `json:"red_two_people"`
}

// DefaultFixPolicy: aggiornare è verde; una nuova major è gialla, tranne sulle applicazioni a
// bassa criticità; un override è giallo, rosso sulle applicazioni alte e critiche.
func DefaultFixPolicy() FixPolicy {
	return FixPolicy{
		Matrix: map[string]map[string]string{
			"update":   {"low": "green", "medium": "green", "high": "green", "critical": "green"},
			"major":    {"low": "green", "medium": "yellow", "high": "yellow", "critical": "yellow"},
			"override": {"low": "yellow", "medium": "yellow", "high": "red", "critical": "red"},
		},
		MaxCoverageDrop: 2, MaxCodeLinesGreen: 50, RequireTests: true, Approvers: "security", RedTwoPeople: false,
	}
}

func (p *FixPolicy) normalize() {
	def := DefaultFixPolicy()
	if p.Matrix == nil {
		p.Matrix = def.Matrix
	}
	for _, c := range FixStrategyClasses {
		if p.Matrix[c] == nil {
			p.Matrix[c] = def.Matrix[c]
		}
		for _, k := range FixCriticalities {
			if _, ok := LevelRank[p.Matrix[c][k]]; !ok {
				p.Matrix[c][k] = def.Matrix[c][k]
			}
		}
	}
	if p.Approvers != "security_or_lead" {
		p.Approvers = "security"
	}
}

// LoadFixPolicy legge la politica delle correzioni dell'organizzazione. Il booleano restituito è true
// quando non è mai stata salvata e si usano i valori predefiniti.
func LoadFixPolicy(ctx context.Context, tx pgx.Tx) (FixPolicy, bool, error) {
	raw, err := metricssql.New(tx).FixPolicyGet(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultFixPolicy(), true, nil
	}
	if err != nil {
		return FixPolicy{}, false, err
	}
	var p FixPolicy
	if err := json.Unmarshal(raw, &p); err != nil {
		return FixPolicy{}, false, err
	}
	p.normalize()
	return p, false, nil
}

// FixPolicyView è la politica con chi può cambiarla.
type FixPolicyView struct {
	Policy       FixPolicy `json:"policy"`
	Default      bool      `json:"default"`
	CanConfigure bool      `json:"can_configure"`
	Strategies   []string  `json:"strategies"`
	Classes      []string  `json:"classes"`
	Levels       []string  `json:"criticalities"`
}

// GetFixPolicy legge la politica del verdetto.
func (s *Service) GetFixPolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*FixPolicyView, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	p, def, err := LoadFixPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	return &FixPolicyView{Policy: p, Default: def, CanConfigure: core.CanConfigure(actor), Strategies: FixStrategies, Classes: FixStrategyClasses, Levels: FixCriticalities}, nil
}

// SaveFixPolicy salva la politica e rivaluta i tentativi ancora in corso.
func (s *Service) SaveFixPolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, in FixPolicy) (*FixPolicyView, int, error) {
	if !core.CanConfigure(actor) {
		return nil, 0, engine.ErrForbidden
	}
	for _, c := range FixStrategyClasses {
		for _, k := range FixCriticalities {
			if _, ok := LevelRank[in.Matrix[c][k]]; !ok {
				return nil, 0, engine.InvalidCode("validation.devsecops.fix_matrix", "matrix", "la tabella va compilata tutta: verde, giallo o rosso per ogni strada e criticità")
			}
		}
	}
	if in.MaxCoverageDrop < 0 || in.MaxCoverageDrop > 100 {
		return nil, 0, engine.InvalidValue("max_coverage_drop", "tra 0 e 100 punti")
	}
	if in.MaxCodeLinesGreen < 0 || in.MaxCodeLinesGreen > 100000 {
		return nil, 0, engine.InvalidValue("max_code_lines_green", "tra 0 e 100000 righe")
	}
	if in.Approvers != "security" && in.Approvers != "security_or_lead" {
		return nil, 0, engine.InvalidValue("approvers", "scegli chi firma il giallo")
	}
	in.normalize()
	raw, _ := json.Marshal(in)
	if err := metricssql.New(tx).FixPolicySave(ctx, metricssql.FixPolicySaveParams{Policy: raw, UpdatedBy: sqlval.OptionalString(actor.MemberID), UpdatedAt: s.NowUTC()}); err != nil {
		return nil, 0, err
	}
	ids, err := metricssql.New(tx).FixAttemptsOpen(ctx)
	if err != nil {
		return nil, 0, err
	}
	for _, id := range ids {
		if err := s.evaluateFix(ctx, tx, id); err != nil {
			return nil, 0, err
		}
	}
	if err := core.AuditEvent(ctx, tx, actor, "devsecops.fix_policy", "fix_policy", "", map[string]any{"approvers": in.Approvers,
		"red_two_people": in.RedTwoPeople, "reevaluated": len(ids)}); err != nil {
		return nil, 0, err
	}
	v, err := s.GetFixPolicy(ctx, tx, actor)
	return v, len(ids), err
}
