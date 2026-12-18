package risk

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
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
	irows, err := tx.Query(ctx, `select e.id::text, e.ref, e.title, coalesce(o.name, ''), coalesce(o.category, ''), x.detected_at, x.is_major
				from relations r
				join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $2
				join ext_incident x on x.tenant_id = r.tenant_id and x.element_id = r.source_id
				join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
				join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
				left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
				where r.target_id = $1 order by x.detected_at desc limit 40`, applicationID, RelImpacts)
	if err != nil {
		return nil, err
	}
	var incs []ApplicationIncidentRow
	for irows.Next() {
		var ir ApplicationIncidentRow
		x := &ir.Incident
		if err := irows.Scan(&ir.ID, &x.Key, &x.Title, &x.State, &x.StateCategory, &x.DetectedAt, &x.Major); err != nil {
			irows.Close()
			return nil, err
		}
		incs = append(incs, ir)
	}
	irows.Close()
	return incs, irows.Err()
}
