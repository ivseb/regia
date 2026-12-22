package config

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/providers"
	"regia/internal/platform/strictjson"
)

// ---------------------------------------------------------------------------
// Pacchetto di configurazione

// Package è la configurazione in JSON (pacchetto di partenza, export e import).
type Package struct {
	Format           string              `json:"format"`
	Name             string              `json:"name,omitempty"`
	Description      string              `json:"description,omitempty"`
	ExportedAt       string              `json:"exported_at,omitempty"`
	Matrices         []Matrix            `json:"matrices"`
	Settings         *providers.Settings `json:"settings,omitempty"`
	AcceptancePolicy []approval.Rule     `json:"acceptance_policy,omitempty"`
	Schemes          []Scheme            `json:"schemes"`
}

// ParsePackage legge un pacchetto rifiutando i campi sconosciuti.
func ParsePackage(raw []byte) (*Package, error) {
	p := &Package{}
	if err := strictjson.Unmarshal(raw, p); err != nil {
		return nil, engine.InvalidValue("package", "JSON non valido: %v", err)
	}
	if p.Format != PackageFormat {
		return nil, engine.InvalidValue("format", "formato %q non riconosciuto (atteso %s)", p.Format, PackageFormat)
	}
	return p, nil
}

// ImportResult riassume un import.
type ImportResult struct {
	Matrices []string `json:"matrices"`
	Schemes  []string `json:"schemes"`
	Settings bool     `json:"settings"`
	Policy   bool     `json:"policy"`
}

// Import porta un pacchetto nel tenant (risk.admin): ogni matrice e schema per chiave,
// impostazioni e politica se presenti.
func (s *Service) Import(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *Package) (*ImportResult, error) {
	if err := core.RequireAdmin(actor); err != nil {
		return nil, err
	}
	res := &ImportResult{Matrices: []string{}, Schemes: []string{}}
	for _, m := range p.Matrices {
		if _, err := s.SaveMatrix(ctx, tx, actor, m); err != nil {
			return nil, fmt.Errorf("matrice %s: %w", m.Key, err)
		}
		res.Matrices = append(res.Matrices, m.Key)
	}
	if p.Settings != nil {
		if _, err := s.UpdateSettings(ctx, tx, actor, *p.Settings); err != nil {
			return nil, fmt.Errorf("impostazioni: %w", err)
		}
		res.Settings = true
	}
	if len(p.AcceptancePolicy) > 0 {
		if _, err := s.UpdatePolicy(ctx, tx, actor, p.AcceptancePolicy); err != nil {
			return nil, fmt.Errorf("politica di accettazione: %w", err)
		}
		res.Policy = true
	}
	for _, sc := range p.Schemes {
		if _, err := s.SaveScheme(ctx, tx, actor, sc); err != nil {
			return nil, fmt.Errorf("schema %s: %w", sc.Key, err)
		}
		res.Schemes = append(res.Schemes, sc.Key)
	}
	return res, core.AuditedValue(ctx, tx, actor, "risk_config.import", "risk_config", "", *res)
}

// Export restituisce la configurazione corrente come pacchetto (risk.admin).
func (s *Service) Export(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Package, error) {
	if err := core.RequireAdmin(actor); err != nil {
		return nil, err
	}
	ms, err := s.Matrices(ctx, tx)
	if err != nil {
		return nil, err
	}
	st, err := providers.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	pol, err := s.GetPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	scs, err := s.Schemes(ctx, tx, false)
	if err != nil {
		return nil, err
	}
	p := &Package{Format: PackageFormat, ExportedAt: s.NowUTC().Format(time.RFC3339), Settings: st, AcceptancePolicy: pol.Rules, Matrices: []Matrix{}, Schemes: []Scheme{}}
	for _, m := range ms {
		x := *m
		x.ID = ""
		p.Matrices = append(p.Matrices, x)
	}
	for _, sc := range scs {
		sc.ID = ""
		p.Schemes = append(p.Schemes, sc)
	}
	return p, nil
}

// Config è la pagina di configurazione.
type Config struct {
	Matrices      []*Matrix              `json:"matrices"`
	Settings      *providers.Settings    `json:"settings"`
	Policy        *Policy                `json:"policy"`
	Schemes       []Scheme               `json:"schemes"`
	Columns       []providers.ColumnInfo `json:"column_catalog"`
	Tones         []string               `json:"tones"`
	CanEdit       bool                   `json:"can_edit"`
	CanEditScheme bool                   `json:"can_edit_schemes"`
}

// GetConfig restituisce la configurazione (lettura per chi legge gli elementi).
func (s *Service) GetConfig(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Config, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	ms, err := s.Matrices(ctx, tx)
	if err != nil {
		return nil, err
	}
	st, err := providers.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	pol, err := s.GetPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	scs, err := s.Schemes(ctx, tx, false)
	if err != nil {
		return nil, err
	}
	return &Config{Matrices: ms, Settings: st, Policy: pol, Schemes: scs, Columns: providers.ColumnCatalog(), Tones: tones,
		CanEdit: actor.Has(core.PermAdmin), CanEditScheme: CanConfigureSchemes(actor)}, nil
}

// CurrentSettings: le impostazioni in vigore, per il ripristino dal registro (config_restore.go).
func (s *Service) CurrentSettings(ctx context.Context, tx pgx.Tx) (*providers.Settings, error) {
	return providers.LoadSettings(ctx, tx)
}
