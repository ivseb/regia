package vulns

import (
	"context"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Panoramica del portafoglio

// AssetSummary è una riga del riepilogo per asset.
type AssetSummary struct {
	ID           string     `json:"id"`
	Key          string     `json:"key"`
	Name         string     `json:"name"`
	Applications int        `json:"applications"`
	Services     int        `json:"services"`
	OnPipeline   int        `json:"on_pipeline"`
	Critical     int        `json:"critical"`
	High         int        `json:"high"`
	Blocking     int        `json:"blocking"`
	Stale        int        `json:"stale"`
	Unsupported  int        `json:"unsupported_runtimes"`
	LastRelease  *time.Time `json:"last_release"`
	DORA         bool       `json:"dora"`
}

// VulnRow è una vulnerabilità in produzione.
type VulnRow struct {
	CVE              string    `json:"id"`
	Severity         string    `json:"severity"`
	Package          *string   `json:"package"`
	Version          *string   `json:"version"`
	FixedIn          *string   `json:"fixed_in"`
	Layer            *string   `json:"layer"`
	URL              *string   `json:"url"`
	FirstSeen        time.Time `json:"first_seen"`
	ServiceID        string    `json:"service_id"`
	Service          string    `json:"service"`
	ProdVersion      string    `json:"prod_version"`
	ApplicationID    *string   `json:"application_id"`
	ApplicationKey   *string   `json:"application_key"`
	Application      *string   `json:"application"`
	Criticality      *string   `json:"criticality"`
	CriticalFunction bool      `json:"supports_critical_function"`
}

// Overview è la pagina /devsecops.
type Overview struct {
	KPIs       KPIs           `json:"kpis"`
	Assets     []AssetSummary `json:"assets"`
	Unassigned AssetSummary   `json:"unassigned"` // servizi di applicazioni senza asset o non associati
	Critical   []VulnRow      `json:"critical"`
	Releases   []ReleaseView  `json:"releases"`
	Pending    int            `json:"unmapped_services"`
	// CanPlan: chi guarda può pianificare un rilascio (il pulsante si mostra solo a lui).
	CanPlan bool `json:"can_plan"`
}

// prodCriticalIDs: gli id delle vulnerabilità critiche in produzione (vedi la definizione unica
// in state.go), per contarle con gli stessi criteri nelle altre viste.
func (s *Service) prodCriticalIDs(ctx context.Context, tx pgx.Tx) ([]string, error) {
	q := vulnsql.New(tx)
	ids, err := q.LiveServiceIDs(ctx)
	if err != nil || len(ids) == 0 {
		return []string{}, err
	}
	states, err := StatesAt(ctx, tx, ids, s.NowUTC().Add(time.Minute), true)
	if err != nil {
		return nil, err
	}
	var svcs, vers []string
	for id, st := range states {
		if st.ProdVersion != "" {
			svcs, vers = append(svcs, id), append(vers, st.ProdVersion)
		}
	}
	if len(svcs) == 0 {
		return []string{}, nil
	}
	return q.CriticalInProductionIDs(ctx, vulnsql.CriticalInProductionIDsParams{ServiceIds: svcs, Versions: vers, OpenStages: vulnOpenStageList})
}

var critOrder = map[string]int{"critical": 4, "high": 3, "medium": 2, "low": 1}

// CriticalInProd elenca i rilievi aperti nelle versioni in produzione dei servizi indicati
// (svcs e versions sono in parallelo), prima quelli su funzioni critiche, poi per criticità
// dell'applicazione e anzianità; al massimo 300 righe.
func CriticalInProd(ctx context.Context, tx pgx.Tx, svcs, versions []string) ([]VulnRow, error) {
	if len(svcs) == 0 {
		return []VulnRow{}, nil
	}
	rows, err := vulnsql.New(tx).CriticalInProduction(ctx, vulnsql.CriticalInProductionParams{ServiceIds: svcs, Versions: versions, OpenStages: vulnOpenStageList})
	if err != nil {
		return nil, err
	}
	list := make([]VulnRow, len(rows))
	for i, r := range rows {
		list[i] = VulnRow{CVE: r.Cve, Severity: r.Severity, Package: r.Package, Version: r.Version, FixedIn: r.FixedIn, Layer: r.Layer, URL: r.Url,
			FirstSeen: r.FirstSeen, ServiceID: r.ServiceID, Service: r.Service, ProdVersion: r.ProdVersion, ApplicationID: r.ApplicationID,
			ApplicationKey: r.ApplicationKey, Application: r.Application, Criticality: r.Criticality, CriticalFunction: r.CriticalFunction}
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.CriticalFunction != b.CriticalFunction {
			return a.CriticalFunction
		}
		ca, cb := critOrder[sqlval.Deref(a.Criticality)], critOrder[sqlval.Deref(b.Criticality)]
		if ca != cb {
			return ca > cb
		}
		if !a.FirstSeen.Equal(b.FirstSeen) {
			return a.FirstSeen.Before(b.FirstSeen)
		}
		return a.CVE < b.CVE
	})
	if len(list) > 300 {
		list = list[:300]
	}
	return list, nil
}

// AssetRelationKeys sono le relazioni con cui un asset logico raggiunge le sue applicazioni.
func AssetRelationKeys() []string {
	return []string{architecture.RelComposedOf, architecture.RelUses}
}
