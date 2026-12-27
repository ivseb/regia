package devboard

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/rbac"
)

// IntOr legge un intero opzionale: nil vale 0.
func IntOr(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// TemporaryEnv è un ambiente temporaneo: nasce da un ramo e si spegne. Non conta nei numeri degli ambienti.
type TemporaryEnv struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	ServiceID string     `json:"service_id"`
	Service   string     `json:"service"`
	AppRef    *string    `json:"application_ref"`
	Version   string     `json:"version"`
	Branch    string     `json:"branch"`
	BranchEnd string     `json:"branch_state"` // open, merged, closed, deleted; vuoto: non si sa
	LastAt    time.Time  `json:"last_at"`
	ExpiresAt *time.Time `json:"expires_at"`
	// Forgotten: perché non serve più (branch: il ramo è chiuso; expired: la scadenza è passata); vuoto se serve.
	Forgotten string `json:"forgotten"`
}

// Overview compone il quadro d'insieme delle vulnerabilità per asset: indicatori, vulnerabilità
// critiche in produzione e riepiloghi per asset. Conta solo i servizi non archiviati; i tre numeri
// in testa riguardano quelli nostri, l'elenco delle critiche e i riepiloghi tutti. Richiede il
// permesso di lettura.
func (s *Service) Overview(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*vulns.Overview, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := s.ServiceRows(ctx, tx, "s.archived_at is null", st)
	if err != nil {
		return nil, err
	}
	// I servizi delle applicazioni riservate che chi legge non vede non entrano nei numeri.
	if rows, err = visibleServiceRows(ctx, tx, rows); err != nil {
		return nil, err
	}
	o := &vulns.Overview{CanPlan: plan.CanManageReleases(actor), Assets: []vulns.AssetSummary{}, Unassigned: vulns.AssetSummary{Name: unassignedName(ctx)}}
	ours, ids, tpCritical, err := overviewOurs(ctx, tx, rows)
	if err != nil {
		return nil, err
	}
	if o.KPIs, err = s.Kpis(ctx, tx, ids, ours, st); err != nil {
		return nil, err
	}
	o.KPIs.ThirdPartyCritical = tpCritical
	if err := overviewAssets(ctx, tx, rows, o); err != nil {
		return nil, err
	}
	// Vulnerabilità critiche in produzione, le applicazioni DORA prima: di tutti i servizi non
	// archiviati, come i riepiloghi per asset. Le critiche del software di terze parti stanno
	// quindi nell'elenco e nel suo contatore a parte (third_party_critical), mai nel numero in testa.
	var verSvc, verVer []string
	for _, r := range rows {
		if r.ProdVersion != "" {
			verSvc, verVer = append(verSvc, r.ID), append(verVer, r.ProdVersion)
		}
	}
	// I codici e i pacchetti li legge chi legge le vulnerabilità; agli altri restano i conteggi.
	o.Critical = []vulns.VulnRow{}
	if actor.Has(rbac.VulnRead) || actor.Has(rbac.TenantAdmin) {
		if o.Critical, err = vulns.CriticalInProd(ctx, tx, verSvc, verVer); err != nil {
			return nil, err
		}
	}
	if o.Releases, err = vulns.LoadReleases(ctx, tx, "true order by r.released_at desc limit 25"); err != nil {
		return nil, err
	}
	hidden, err := core.HiddenServices(ctx, tx, releaseServiceIDs(o.Releases))
	if err != nil {
		return nil, err
	}
	o.Releases = slices.DeleteFunc(o.Releases, func(r vulns.ReleaseView) bool { return hidden[r.ServiceID] })
	return o, nil
}

// visibleServiceRows toglie i servizi delle applicazioni riservate che chi legge non vede.
func visibleServiceRows(ctx context.Context, tx pgx.Tx, rows []vulns.ServiceRow) ([]vulns.ServiceRow, error) {
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	hidden, err := core.HiddenServices(ctx, tx, ids)
	if err != nil || len(hidden) == 0 {
		return rows, err
	}
	return slices.DeleteFunc(rows, func(r vulns.ServiceRow) bool { return hidden[r.ID] }), nil
}

func releaseServiceIDs(list []vulns.ReleaseView) []string {
	ids := make([]string, len(list))
	for i, r := range list {
		ids[i] = r.ServiceID
	}
	return ids
}

// overviewOurs separa i servizi del codice che scriviamo noi da quelli del software di terze parti e
// conta le critiche di questi ultimi.
func overviewOurs(ctx context.Context, tx pgx.Tx, rows []vulns.ServiceRow) (ours []vulns.ServiceRow, ids []string, tpCritical int, err error) {
	// I tre numeri in testa contano i servizi del codice che scriviamo noi: il software di terze
	// parti (le sue CVE si correggono aggiornando il prodotto) si legge a parte.
	tpApps := map[string]bool{}
	var appIDs []string
	for _, r := range rows {
		if r.ApplicationID != nil {
			appIDs = append(appIDs, *r.ApplicationID)
		}
	}
	if len(appIDs) > 0 {
		thirdIDs, err := vulnsql.New(tx).ThirdPartyApplicationIDs(ctx, appIDs)
		if err != nil {
			return nil, nil, 0, err
		}
		for _, id := range thirdIDs {
			tpApps[id] = true
		}
	}
	ids = []string{}
	for _, r := range rows {
		if r.ApplicationID != nil && tpApps[*r.ApplicationID] {
			if r.CVEToday != nil {
				tpCritical += r.CVEToday.Critical
			}
			continue
		}
		ours = append(ours, r)
		ids = append(ids, r.ID)
	}
	return ours, ids, tpCritical, nil
}

// assetApps è un asset con gli identificativi delle sue applicazioni.
type assetApps struct {
	sum  vulns.AssetSummary
	apps []string
}

// overviewAssets riempie il riepilogo per asset, i servizi senza asset e il numero di quelli senza applicazione.
func overviewAssets(ctx context.Context, tx pgx.Tx, rows []vulns.ServiceRow, o *vulns.Overview) error {
	arows, err := vulnsql.New(tx).AssetsWithApplications(ctx, vulns.AssetRelationKeys())
	if err != nil {
		return err
	}
	assets := make([]assetApps, 0, len(arows))
	for _, r := range arows {
		assets = append(assets, assetApps{sum: vulns.AssetSummary{ID: r.ID, Key: r.Key, Name: r.Name, Applications: len(r.Applications), DORA: r.Dora}, apps: r.Applications})
	}
	inAsset := map[string]bool{}
	for _, as := range assets {
		for _, ap := range as.apps {
			inAsset[ap] = true
		}
	}
	for _, as := range assets {
		sum := as.sum
		for _, r := range rows {
			if r.ApplicationID != nil && slices.Contains(as.apps, *r.ApplicationID) {
				addToAssetSummary(&sum, r)
			}
		}
		o.Assets = append(o.Assets, sum)
	}
	for _, r := range rows {
		if r.ApplicationID == nil {
			o.Pending++
		}
		if r.ApplicationID == nil || !inAsset[*r.ApplicationID] {
			addToAssetSummary(&o.Unassigned, r)
		}
	}
	return nil
}

// addToAssetSummary somma un servizio ai numeri del riepilogo di un asset.
func addToAssetSummary(sum *vulns.AssetSummary, r vulns.ServiceRow) {
	sum.Services++
	if r.OnPipeline {
		sum.OnPipeline++
	}
	if r.CVEToday != nil {
		sum.Critical += r.CVEToday.Critical
		sum.High += r.CVEToday.High
	}
	if r.Release != nil && vulns.Blocking(r.Release.Checks) {
		sum.Blocking++
	}
	if r.Stale {
		sum.Stale++
	}
	for _, rt := range r.Runtimes {
		if rt.Unsupported {
			sum.Unsupported++
			break
		}
	}
	if r.Release != nil && (sum.LastRelease == nil || r.Release.At.After(*sum.LastRelease)) {
		t := r.Release.At
		sum.LastRelease = &t
	}
}
