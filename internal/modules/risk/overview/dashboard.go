package overview

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/incidents"
	"regia/internal/modules/risk/providers"
	"regia/internal/modules/risk/risks"
)

// Dashboard è il cruscotto "Rischi e incidenti": heatmap di una matrice (shownMatrix), rischi
// oltre la soglia, fornitori critici e contratti in scadenza, incidenti aperti con le
// notifiche normative in scadenza.
type Dashboard struct {
	Heatmap       *risks.Heatmap           `json:"heatmap"`
	OverThreshold []risks.RiskItem         `json:"over_threshold"`
	Overdue       []risks.RiskItem         `json:"overdue"`
	OpenRisks     int                      `json:"open_risks"`
	Critical      []providers.Provider     `json:"critical_providers"`
	Providers     int                      `json:"providers"`
	Expiring      []providers.Contract     `json:"expiring_contracts"`
	Incidents     []incidents.IncidentItem `json:"open_incidents"`
	Notifications []incidents.Notification `json:"open_notifications"`
	Settings      *providers.Settings      `json:"settings"`
	Can           map[string]bool          `json:"can"`
	// Sees: che cosa l'attore legge per permesso (risks, incidents, providers). Il resto non c'è: la
	// pagina mostra solo i riquadri di ciò che si legge.
	Sees map[string]bool `json:"sees"`
}

// dashboardProviders riempie i riquadri dei fornitori solo per chi li legge.
func (s *Service) dashboardProviders(ctx context.Context, tx pgx.Tx, actor engine.Actor, d *Dashboard) error {
	if d.Sees["providers"] {
		provs, err := s.Providers(ctx, tx, actor, "", false)
		if err != nil {
			return err
		}
		d.Providers = len(provs)
		for _, p := range provs {
			if p.Critical {
				d.Critical = append(d.Critical, p)
			}
		}
		if d.Expiring, err = s.Contracts(ctx, tx, actor, "", true); err != nil {
			return err
		}
	}
	return nil
}

// dashboardIncidents riempie i riquadri degli incidenti solo per chi li legge.
func (s *Service) dashboardIncidents(ctx context.Context, tx pgx.Tx, actor engine.Actor, d *Dashboard) error {
	var err error
	if d.Sees["incidents"] {
		if d.Incidents, _, err = s.Incidents(ctx, tx, actor, "", true, false); err != nil {
			return err
		}
		if d.Notifications, err = s.OpenNotifications(ctx, tx); err != nil {
			return err
		}
	}
	return nil
}

// shownMatrix sceglie la matrice da disegnare: la prima con rischi aperti, perché una griglia vuota accanto a rischi
// valutati con un'altra matrice farebbe credere che non ce ne siano.
func shownMatrix(ms []*config.Matrix, open []risks.RiskItem) *config.Matrix {
	for _, m := range ms {
		if slices.ContainsFunc(open, func(r risks.RiskItem) bool { return r.MatrixID == m.ID }) {
			return m
		}
	}
	if len(ms) > 0 {
		return ms[0]
	}
	return nil
}

// DashboardView calcola il cruscotto (element.read): ogni riquadro con la lettura del suo modulo.
func (s *Service) DashboardView(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Dashboard, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	d := &Dashboard{OverThreshold: []risks.RiskItem{}, Overdue: []risks.RiskItem{}, Can: map[string]bool{
		"risk": actor.Has(core.PermAdmin), "incident": incidents.CanReport(actor), "manage_incidents": actor.Has(core.PermIncident),
		// report_risk: «Segnala un rischio» anche dal cruscotto.
		"report_risk": incidents.CanReportRisk(actor)},
		Critical: []providers.Provider{}, Expiring: []providers.Contract{}, Incidents: []incidents.IncidentItem{}, Notifications: []incidents.Notification{},
		Sees: map[string]bool{"risks": core.SeesAll(actor, core.RiskType), "incidents": core.SeesAll(actor, core.IncidentType), "providers": core.SeesAll(actor, core.ProviderType)}}
	var err error
	if d.Settings, err = providers.LoadSettings(ctx, tx); err != nil {
		return nil, err
	}
	ms, err := s.Matrices(ctx, tx)
	if err != nil {
		return nil, err
	}
	reg := &risks.RiskRegister{}
	if d.Sees["risks"] {
		if reg, err = s.Risks(ctx, tx, actor, risks.RiskFilter{Phase: risks.PhaseOpen}); err != nil {
			return nil, err
		}
		if m := shownMatrix(ms, reg.Items); m != nil {
			if d.Heatmap, err = s.HeatmapOf(ctx, tx, m); err != nil {
				return nil, err
			}
		}
	}
	d.OpenRisks = len(reg.Items)
	for _, it := range reg.Items {
		if score, _ := it.CurrentScore(); score != nil && score.Over {
			d.OverThreshold = append(d.OverThreshold, it)
		}
		if it.Overdue {
			d.Overdue = append(d.Overdue, it)
		}
	}
	if err := s.dashboardProviders(ctx, tx, actor, d); err != nil {
		return nil, err
	}
	if err := s.dashboardIncidents(ctx, tx, actor, d); err != nil {
		return nil, err
	}
	return d, nil
}
