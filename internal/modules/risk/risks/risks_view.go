package risks

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/risksql"
)

// RiskView è la vista del rischio.
type RiskView struct {
	Route         *approval.Route `json:"route,omitempty"`
	Element       *engine.Element `json:"element"`
	Key           string          `json:"key"`
	Matrix        *config.Matrix  `json:"matrix"`
	Category      string          `json:"category"`
	Inherent      *Score          `json:"inherent"`
	Residual      *Score          `json:"residual"`
	Treatment     *string         `json:"treatment"`
	TreatmentName string          `json:"treatment_name"`
	TreatmentPlan string          `json:"treatment_plan"`
	TreatmentDue  *string         `json:"treatment_due"`
	ReviewDue     *string         `json:"review_due"`
	Acceptance    string          `json:"acceptance"`
	AcceptanceNm  string          `json:"acceptance_name"`
	AcceptedAt    *time.Time      `json:"accepted_at"`
	AcceptedUntil *string         `json:"accepted_until"`
	OwnerID       *string         `json:"owner_id"`
	Owner         *string         `json:"owner"`
	Targets       []core.Ref      `json:"targets"`
	Controls      []core.Ref      `json:"controls"`
	Incidents     []core.Ref      `json:"incidents"`
	Can           map[string]bool `json:"can"`
}

func (s *Service) viewOf(ctx context.Context, tx pgx.Tx, r *riskRow, m *config.Matrix) (*RiskView, error) {
	v := &RiskView{Key: r.Key, Matrix: m, Category: r.Category, Inherent: scoreOf(m, r.IL, r.II), Residual: scoreOf(m, r.RL, r.RI),
		Treatment: r.Treatment, TreatmentPlan: r.Plan, TreatmentDue: core.DateStr(r.TreatmentDue), ReviewDue: core.DateStr(r.ReviewDue),
		Acceptance: r.Acceptance, AcceptanceNm: AcceptanceNames[r.Acceptance], AcceptedAt: r.AcceptedAt, AcceptedUntil: core.DateStr(r.AcceptedUntil)}
	if r.Treatment != nil {
		v.TreatmentName = Treatments[*r.Treatment]
	}
	var err error
	if v.OwnerID, v.Owner, err = core.HolderName(ctx, tx, r.ID, core.RoleRiskOwner); err != nil {
		return nil, err
	}
	return v, nil
}

// RiskView restituisce il rischio con valutazioni, collegamenti e permessi.
func (s *Service) RiskView(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*RiskView, error) {
	el, err := s.ResolveTyped(ctx, tx, actor, ref, core.RiskType)
	if err != nil {
		return nil, err
	}
	r, err := loadRisk(ctx, tx, el.ID, false)
	if err != nil {
		return nil, err
	}
	m, err := config.MatrixByID(ctx, tx, r.MatrixID)
	if err != nil {
		return nil, err
	}
	v, err := s.viewOf(ctx, tx, r, m)
	if err != nil {
		return nil, err
	}
	v.Element = el
	if s.Ap != nil && v.Residual != nil && r.Acceptance != "pending" {
		v.Route, err = s.Ap.PreviewRisk(ctx, tx, actor, el, core.PolicyAcceptance, v.Residual.Score)
		if err != nil {
			return nil, err
		}
	}
	if v.Targets, err = core.TargetsOf(ctx, tx, core.RelRiskOf, el.ID, true); err != nil {
		return nil, err
	}
	if v.Controls, err = core.TargetsOf(ctx, tx, core.RelMitigates, el.ID, false); err != nil {
		return nil, err
	}
	if v.Incidents, err = core.TargetsOf(ctx, tx, core.RelMaterializes, el.ID, false); err != nil {
		return nil, err
	}
	owner, err := canEditRisk(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	v.Can = map[string]bool{"edit": actor.Has(core.PermAdmin), "treat": owner && r.Acceptance != "pending",
		"request_acceptance": owner && r.Acceptance != "pending" && r.Treatment != nil && *r.Treatment == "accept" && v.Residual != nil}
	return v, nil
}

// RiskFacts calcola i fatti del rischio per le regole.
func (s *Service) RiskFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	r, err := loadRisk(ctx, tx, el.ID, false)
	if errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	m, err := config.MatrixByID(ctx, tx, r.MatrixID)
	if err != nil {
		return err
	}
	if sc := scoreOf(m, r.IL, r.II); sc != nil {
		f.Set("inherent_score", sc.Score)
		f.Set("inherent_level", sc.Band, sc.BandName)
	}
	if sc := scoreOf(m, r.RL, r.RI); sc != nil {
		f.Set("residual_score", sc.Score)
		f.Set("residual_level", sc.Band, sc.BandName)
		f.Set("over_threshold", sc.Over)
	} else {
		f.Set("over_threshold", false)
	}
	if r.Treatment != nil {
		f.Set("treatment", *r.Treatment, Treatments[*r.Treatment])
	}
	if r.Plan != "" {
		f.Set("treatment_plan", true)
	}
	f.Set("treatment_due", r.TreatmentDue)
	f.Set("review", r.ReviewDue)
	if r.Category != "" {
		f.Set("category", r.Category)
	}
	f.Set("acceptance", r.Acceptance, AcceptanceNames[r.Acceptance])
	var apps, providers []any
	counts, err := risksql.New(tx).RiskLinkCounts(ctx, risksql.RiskLinkCountsParams{ElementID: el.ID, MitigatesKey: core.RelMitigates,
		MaterializesKey: core.RelMaterializes, RiskOfKey: core.RelRiskOf})
	if err != nil {
		return err
	}
	targets, err := core.TargetsOf(ctx, tx, core.RelRiskOf, el.ID, true)
	if err != nil {
		return err
	}
	for _, t := range targets {
		switch t.Type {
		case core.AppType:
			apps = append(apps, t.Title, t.Key)
		case core.ProviderType:
			providers = append(providers, t.Title, t.Key)
		}
	}
	f.Set("controls", int(counts.Controls))
	f.Set("incidents", int(counts.Incidents))
	f.Set("critical_function", counts.Critical)
	f.Set("applications", apps...)
	f.Set("suppliers", providers...)
	return nil
}
