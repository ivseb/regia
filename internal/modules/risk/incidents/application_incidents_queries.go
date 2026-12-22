package incidents

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/incidentsql"
)

// ApplicationIncident è un incidente che tocca un'applicazione, com'è mostrato nella sua scheda.
type ApplicationIncident struct {
	Key           string    `json:"key"`
	Title         string    `json:"title"`
	State         string    `json:"state"`
	StateCategory string    `json:"state_category"`
	DetectedAt    time.Time `json:"detected_at"`
	Major         bool      `json:"major"`
	// NoAccess: si vede in breve, ma chi guarda non può aprirlo (lettura per modulo).
	NoAccess bool `json:"no_access,omitempty"`
}

// ApplicationIncidentRow è l'incidente con l'id dell'elemento, per controllare chi lo può leggere.
type ApplicationIncidentRow struct {
	ID       string
	Incident ApplicationIncident
}

// IncidentsOnApplication elenca gli incidenti legati all'applicazione, i più recenti per primi, non oltre 40.
func IncidentsOnApplication(ctx context.Context, tx pgx.Tx, applicationID string) ([]ApplicationIncidentRow, error) {
	rows, err := incidentsql.New(tx).IncidentsOnApplication(ctx, incidentsql.IncidentsOnApplicationParams{Impacts: core.RelImpacts, ApplicationID: applicationID})
	if err != nil {
		return nil, err
	}
	var incs []ApplicationIncidentRow
	for _, r := range rows {
		incs = append(incs, ApplicationIncidentRow{ID: r.ID, Incident: ApplicationIncident{Key: r.Key, Title: r.Title, State: r.State,
			StateCategory: r.StateCategory, DetectedAt: r.DetectedAt, Major: r.Major}})
	}
	return incs, nil
}
