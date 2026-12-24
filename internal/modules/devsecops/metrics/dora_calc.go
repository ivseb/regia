package metrics

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/internal/metricssql"
	"regia/internal/platform/sqlval"
)

// Scope dei punti: il soggetto a cui si riferisce un valore.
const (
	ScopeTenant      = "tenant"
	ScopeTeam        = "team"
	ScopeApplication = "application"
	ScopeAsset       = "asset"
	ScopeService     = "service"
)

var scopes = []string{ScopeTenant, ScopeTeam, ScopeApplication, ScopeAsset, ScopeService}

// Periodi di calendario (UTC): settimana dal lunedì, mese, trimestre.
const (
	PeriodWeek    = "week"
	PeriodMonth   = "month"
	PeriodQuarter = "quarter"
)

var periods = []string{PeriodWeek, PeriodMonth, PeriodQuarter}

func validPeriod(p string) bool { return slices.Contains(periods, p) }
func validScope(s string) bool  { return slices.Contains(scopes, s) }

// bucketStart: inizio del periodo di calendario che contiene t.
func bucketStart(t time.Time, period string) time.Time {
	t = t.UTC()
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	switch period {
	case PeriodWeek:
		return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
	case PeriodQuarter:
		return time.Date(t.Year(), time.Month((int(t.Month())-1)/3*3+1), 1, 0, 0, 0, 0, time.UTC)
	}
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func bucketEnd(start time.Time, period string) time.Time {
	switch period {
	case PeriodWeek:
		return start.AddDate(0, 0, 7)
	case PeriodQuarter:
		return start.AddDate(0, 3, 0)
	}
	return start.AddDate(0, 1, 0)
}

// windowBuckets: quanti periodi si ricalcolano e si mostrano per ognuno.
var windowBuckets = map[string]int{PeriodWeek: 26, PeriodMonth: 12, PeriodQuarter: 8}

// windowFrom: inizio del primo periodo della finestra completa; quello della finestra
// breve (il job orario) copre il periodo in corso e il precedente.
func windowFrom(now time.Time, period string, full bool) time.Time {
	n := windowBuckets[period]
	if !full {
		n = 2
	}
	s := bucketStart(now, period)
	for i := 1; i < n; i++ {
		s = prevBucket(s, period)
	}
	return s
}

func prevBucket(start time.Time, period string) time.Time {
	switch period {
	case PeriodWeek:
		return start.AddDate(0, 0, -7)
	case PeriodQuarter:
		return start.AddDate(0, -3, 0)
	}
	return start.AddDate(0, -1, 0)
}

// ---------------------------------------------------------------------------
// Dati

// FailReason spiega perché un deploy è contato come fallito.
type FailReason struct {
	Kind string `json:"kind"` // status | incident | rollback | hotfix | linked
	Text string `json:"text"`
	Ref  string `json:"ref,omitempty"` // chiave dell'incidente, versione del rollback o dell'hotfix
}

// DeployRow è un deploy di produzione con ciò che serve alle metriche.
type DeployRow struct {
	ID          string       `json:"id"`
	ServiceID   string       `json:"service_id"`
	Service     string       `json:"service"`
	AppID       *string      `json:"application_id"`
	Version     string       `json:"version"`
	At          time.Time    `json:"at"`
	Status      string       `json:"status"`
	ReleaseID   *string      `json:"release_id"`
	Commit      *string      `json:"commit"`
	Change      *string      `json:"change"`
	ReleaseURL  *string      `json:"release_url"`
	LeadStart   *time.Time   `json:"lead_start"`
	LeadSource  string       `json:"lead_source,omitempty"` // commit | check_run | change | request
	LeadDays    *float64     `json:"lead_days"`
	Failed      bool         `json:"failed"`
	Reasons     []FailReason `json:"reasons"`
	title, pr   string
	source      string
	linkedIncID string
	app         *appInfo
	cand        [4]*time.Time // inizio del lead time: controlli, change, richiesta, primo commit
}

// IncidentRow è un incidente collegato ad applicazioni o asset.
type IncidentRow struct {
	ID         string     `json:"id"`
	Key        string     `json:"key"`
	Title      string     `json:"title"`
	DetectedAt time.Time  `json:"detected_at"`
	ResolvedAt *time.Time `json:"resolved_at"`
	Hours      *float64   `json:"hours"`
	Apps       []string   `json:"applications"`
	// Source e URL: un incidente letto da un sistema esterno (servicenow) ha il link al
	// record; quelli di Regia hanno la scheda (/e/{key}).
	Source string   `json:"source,omitempty"`
	URL    string   `json:"url,omitempty"`
	apps   []string // id delle applicazioni toccate (dirette e degli asset)
	assets []string // id degli asset toccati (diretti e di cui fanno parte le applicazioni)
}

type appInfo struct {
	team   string
	assets []string
}

type doraData struct {
	deploys   []*DeployRow // ordinati per istante
	incidents []*IncidentRow
	apps      map[string]*appInfo
	appNames  map[string]string
}

// loadDora legge i deploy di produzione e gli incidenti nell'intervallo [from, to). Se appID
// non è vuoto, solo quelli dell'applicazione.
func loadDora(ctx context.Context, tx pgx.Tx, from, to time.Time, appID string) (*doraData, error) {
	d, err := loadDoraRows(ctx, tx, from, to, appID)
	if err != nil {
		return nil, err
	}
	// Deploy dei connettori e dei rilasci per la stessa versione: si conta una volta.
	d.deploys = dedupeDeploys(d.deploys)
	return d, nil
}

// loadDoraRows è loadDora con i deploy così come sono registrati, doppioni compresi.
func loadDoraRows(ctx context.Context, tx pgx.Tx, from, to time.Time, appID string) (*doraData, error) {
	d := &doraData{apps: map[string]*appInfo{}, appNames: map[string]string{}}
	// Applicazioni: team owner e asset che le compongono.
	q := metricssql.New(tx)
	apps, err := q.DoraApplications(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range apps {
		d.apps[a.ElementID] = &appInfo{team: a.Team}
		d.appNames[a.ElementID] = a.Name
	}
	links, err := q.DoraAssetLinks(ctx, metricssql.DoraAssetLinksParams{ComposedOf: architecture.RelComposedOf, Uses: architecture.RelUses})
	if err != nil {
		return nil, err
	}
	assetApps := map[string][]string{}
	for _, l := range links {
		asset, app := l.SourceID, l.TargetID
		if a := d.apps[app]; a != nil && !slices.Contains(a.assets, asset) {
			a.assets = append(a.assets, asset)
		}
		assetApps[asset] = append(assetApps[asset], app)
	}

	deploys, err := q.DoraDeploys(ctx, metricssql.DoraDeploysParams{FromAt: from, ToAt: to, ApplicationID: sqlval.OptionalString(appID)})
	if err != nil {
		return nil, err
	}
	for _, r := range deploys {
		d.deploys = append(d.deploys, doraDeployRow(r, d.apps))
	}
	// Incidenti collegati ad applicazioni o asset.
	incidents, err := q.DoraIncidents(ctx, metricssql.DoraIncidentsParams{AppType: architecture.AppType, AssetType: architecture.AssetType,
		RelImpacts: doraRelImpacts, FromAt: from.Add(-90 * 24 * time.Hour), ToAt: to})
	if err != nil {
		return nil, err
	}
	for _, r := range incidents {
		d.addLinkedIncident(r, assetApps, appID)
	}
	if err := d.loadExternalIncidents(ctx, tx, from.Add(-90*24*time.Hour), to, appID); err != nil {
		return nil, err
	}
	slices.SortStableFunc(d.incidents, func(a, b *IncidentRow) int { return a.DetectedAt.Compare(b.DetectedAt) })
	return d, nil
}

// addLinkedIncident aggiunge un incidente di Regia con le applicazioni e gli asset che tocca, direttamente o
// attraverso gli asset; l'incidente senza perimetro, o fuori dall'applicazione richiesta, si scarta.
func (d *doraData) addLinkedIncident(r metricssql.DoraIncidentsRow, assetApps map[string][]string, appID string) {
	j := IncidentRow{ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, DetectedAt: r.DetectedAt.UTC(), ResolvedAt: r.ResolvedAt}
	directApps, directAssets := r.Apps, r.Assets
	apps := slices.Clone(directApps)
	assets := slices.Clone(directAssets)
	for _, a := range directAssets {
		for _, ap := range assetApps[a] {
			if !slices.Contains(apps, ap) {
				apps = append(apps, ap)
			}
		}
	}
	for _, ap := range directApps {
		if info := d.apps[ap]; info != nil {
			for _, a := range info.assets {
				if !slices.Contains(assets, a) {
					assets = append(assets, a)
				}
			}
		}
	}
	if len(apps) == 0 && len(assets) == 0 {
		return
	}
	if appID != "" && !slices.Contains(apps, appID) {
		return
	}
	j.apps, j.assets = apps, assets
	j.Apps = []string{}
	for _, ap := range apps {
		if n := d.appNames[ap]; n != "" {
			j.Apps = append(j.Apps, n)
		}
	}
	if j.ResolvedAt != nil {
		t := j.ResolvedAt.UTC()
		j.ResolvedAt = &t
		if h := t.Sub(j.DetectedAt).Hours(); h >= 0 {
			j.Hours = &h
		}
	}
	d.incidents = append(d.incidents, &j)
}

// loadExternalIncidents aggiunge gli incidenti letti da ServiceNow (connettore in sola
// lettura) delle applicazioni associate. Contano se una persona li ha confermati o se
// l'integrazione dice «contano da soli»; mai quelli annullati, esclusi o già diventati un
// incidente di Regia (conta quello, una volta sola).
func (d *doraData) loadExternalIncidents(ctx context.Context, tx pgx.Tx, from, to time.Time, appID string) error {
	rows, err := metricssql.New(tx).DoraExternalIncidents(ctx, metricssql.DoraExternalIncidentsParams{FromAt: from, ToAt: to, ApplicationID: sqlval.OptionalString(appID)})
	if err != nil {
		return err
	}
	for _, r := range rows {
		in := IncidentRow{ID: r.ID, Key: r.Number, Title: r.ShortDescription, DetectedAt: r.OpenedAt.UTC(), ResolvedAt: r.ResolvedAt, URL: r.Url,
			Source: "servicenow", apps: []string{r.ApplicationID}}
		if info := d.apps[r.ApplicationID]; info != nil {
			in.assets = slices.Clone(info.assets)
		}
		in.Apps = []string{}
		if n := d.appNames[r.ApplicationID]; n != "" {
			in.Apps = append(in.Apps, n)
		}
		if in.ResolvedAt != nil {
			t := in.ResolvedAt.UTC()
			in.ResolvedAt = &t
			if h := t.Sub(in.DetectedAt).Hours(); h >= 0 {
				in.Hours = &h
			}
		}
		d.incidents = append(d.incidents, &in)
	}
	return nil
}

func dedupeDeploys(in []*DeployRow) []*DeployRow {
	type k struct{ svc, ver string }
	rel := map[k][]time.Time{}
	for _, d := range in {
		if d.source == "release" {
			key := k{d.ServiceID, strings.ToLower(d.Version)}
			rel[key] = append(rel[key], d.At)
		}
	}
	out := in[:0:0]
	for _, d := range in {
		if d.source != "release" && d.ReleaseID == nil {
			dup := false
			for _, t := range rel[k{d.ServiceID, strings.ToLower(d.Version)}] {
				if d.At.Sub(t).Abs() <= 12*time.Hour {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
		}
		out = append(out, d)
	}
	return out
}
