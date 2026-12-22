package risk

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Dashboard è il cruscotto "Rischi e incidenti": heatmap della matrice predefinita, rischi
// oltre la soglia, fornitori critici e contratti in scadenza, incidenti aperti con le
// notifiche normative in scadenza.
type Dashboard struct {
	Heatmap       *Heatmap        `json:"heatmap"`
	OverThreshold []RiskItem      `json:"over_threshold"`
	Overdue       []RiskItem      `json:"overdue"`
	OpenRisks     int             `json:"open_risks"`
	Critical      []Provider      `json:"critical_providers"`
	Providers     int             `json:"providers"`
	Expiring      []Contract      `json:"expiring_contracts"`
	Incidents     []IncidentItem  `json:"open_incidents"`
	Notifications []Notification  `json:"open_notifications"`
	Settings      *Settings       `json:"settings"`
	Can           map[string]bool `json:"can"`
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
		if d.Incidents, err = s.Incidents(ctx, tx, actor, "", true, false); err != nil {
			return err
		}
		if d.Notifications, err = s.OpenNotifications(ctx, tx); err != nil {
			return err
		}
	}
	return nil
}

// DashboardView calcola il cruscotto (element.read): ogni riquadro con la lettura del suo modulo.
func (s *Service) DashboardView(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Dashboard, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	d := &Dashboard{OverThreshold: []RiskItem{}, Overdue: []RiskItem{}, Can: map[string]bool{
		"risk": actor.Has(PermAdmin), "incident": canReport(actor), "manage_incidents": actor.Has(PermIncident),
		// report_risk: «Segnala un rischio» anche dal cruscotto.
		"report_risk": canReportRisk(actor)},
		Critical: []Provider{}, Expiring: []Contract{}, Incidents: []IncidentItem{}, Notifications: []Notification{},
		Sees: map[string]bool{"risks": seesAll(actor, RiskType), "incidents": seesAll(actor, IncidentType), "providers": seesAll(actor, ProviderType)}}
	var err error
	if d.Settings, err = loadSettings(ctx, tx); err != nil {
		return nil, err
	}
	ms, err := s.Matrices(ctx, tx)
	if err != nil {
		return nil, err
	}
	if len(ms) > 0 && d.Sees["risks"] {
		if d.Heatmap, err = s.HeatmapOf(ctx, tx, ms[0]); err != nil {
			return nil, err
		}
	}
	reg := &RiskRegister{}
	if d.Sees["risks"] {
		if reg, err = s.Risks(ctx, tx, actor, RiskFilter{Phase: PhaseOpen}); err != nil {
			return nil, err
		}
	}
	d.OpenRisks = len(reg.Items)
	for _, it := range reg.Items {
		if score, _ := it.currentScore(); score != nil && score.Over {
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
