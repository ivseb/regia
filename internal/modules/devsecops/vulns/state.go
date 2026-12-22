package vulns

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
)

// Stato dei servizi a un istante: versione in produzione, il suo rilascio, l'ultimo rilascio
// in produzione e le CVE dell'ultimo report (per scanner) di quella versione. Si calcola
// dalla storia, così lo stesso codice dà "oggi" e "sette giorni fa" senza fotografie.

// CVECounts sono le vulnerabilità di una versione.
type CVECounts struct {
	Critical        int        `json:"critical"`
	High            int        `json:"high"`
	Medium          int        `json:"medium"`
	Low             int        `json:"low"`
	FixableCritical int        `json:"fixable_critical"`
	FixableHigh     int        `json:"fixable_high"`
	FixableMedium   int        `json:"fixable_medium"`
	Image           Pair       `json:"image"`
	App             Pair       `json:"app"`
	ScannedAt       *time.Time `json:"scanned_at,omitempty"`
	Scanners        []string   `json:"scanners,omitempty"`
	// Declared: numeri dichiarati dal rilascio (senza dettaglio per strato).
	Declared bool `json:"declared,omitempty"`
}

// Pair: critiche e alte di uno strato (immagine o applicazione).
type Pair struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
}

type state struct {
	ProdVersion     string
	ProdSince       *time.Time
	ReleaseID       string
	LastProdRelease *time.Time
	CVE             *CVECounts
	Checks          []contract.CheckResult
}

// StatesAt calcola lo stato dei servizi all'istante at.
func StatesAt(ctx context.Context, tx pgx.Tx, ids []string, at time.Time, current bool) (map[string]*state, error) {
	out := make(map[string]*state, len(ids))
	for _, id := range ids {
		out[id] = &state{}
	}
	if len(ids) == 0 {
		return out, nil
	}
	q := vulnsql.New(tx)
	deployed, err := q.ProductionDeployments(ctx, vulnsql.ProductionDeploymentsParams{ServiceIds: ids, At: at})
	if err != nil {
		return nil, err
	}
	var relIDs, verSvc, verVer []string
	for _, d := range deployed {
		st := out[d.ServiceID]
		since := d.StartedAt
		st.ProdVersion, st.ProdSince, st.ReleaseID = d.Version, &since, d.ReleaseID
		if d.ReleaseID != "" {
			relIDs = append(relIDs, d.ReleaseID)
		}
		verSvc, verVer = append(verSvc, d.ServiceID), append(verVer, d.Version)
	}
	arrivals, err := q.LastProductionArrivals(ctx, vulnsql.LastProductionArrivalsParams{ServiceIds: ids, At: at})
	if err != nil {
		return nil, err
	}
	for _, a := range arrivals {
		last := a.LastAt
		out[a.ServiceID].LastProdRelease = &last
	}
	if len(relIDs) > 0 {
		checks, err := q.ReleaseChecks(ctx, relIDs)
		if err != nil {
			return nil, err
		}
		for _, c := range checks {
			if err := json.Unmarshal(c.Checks, &out[c.ServiceID].Checks); err != nil {
				return nil, err
			}
		}
	}
	stages := allStages
	if current {
		stages = openOnly
	}
	counts, err := CveCounts(ctx, tx, verSvc, verVer, at, false, stages)
	if err != nil {
		return nil, err
	}
	for id, c := range counts {
		out[id].CVE = c
	}
	return out, nil
}

// cveStages dice quali stadi dei rilievi conta cveCounts.
type cveStages int

const (
	allStages cveStages = iota // tutti (le date passate: lo stadio è di oggi)
	openOnly                   // ancora da correggere oggi: la produzione
	// NotDecided: tutti tranne quelli decisi da una persona (eccezione, falso positivo, non
	// interessata). È il gate: una versione candidata non è quella seguita, quindi le CVE che
	// ha solo lei risultano «chiuse» dal tracciamento, ma sono proprio quelle che porterebbe in
	// produzione.
	NotDecided
)

func (c cveStages) sql() string {
	switch c {
	case openOnly:
		return "and f.stage in " + OpenStages
	case NotDecided:
		return "and f.stage not in ('exception', 'false_positive', 'not_affected')"
	}
	return ""
}

// DEFINIZIONE UNICA di «CVE critiche (o alte) in produzione»: le vulnerabilità di quella
// gravità, ancora da correggere (non in eccezione, non falsi positivi, non chiuse), presenti
// nell'ultimo report di ogni scanner sulla VERSIONE in produzione di ogni servizio. Questa
// funzione è l'unica fonte per i fatti dei processi, il pannello DevSecOps, la scheda
// dell'applicazione, i gate e il KPI «in produzione» della pagina Vulnerabilità; l'elenco
// delle critiche (criticalInProd) usa gli stessi criteri. Una versione mai scansionata non ha
// riga nel risultato: la vista lo dice, non mostra «0».
//
// CveCounts conta le vulnerabilità delle versioni indicate (servizio i, versione i): l'ultimo
// report per scanner fino all'istante at (first = il primo report invece dell'ultimo, per le
// CVE "al rilascio" quando il rilascio non le dichiara). stages = quali stadi contano
// (lo stadio è attuale: per le date passate non si può applicare): allStages, openOnly (solo
// quelle ancora da correggere oggi) o notDecided (tutte tranne quelle decise da una persona).
func CveCounts(ctx context.Context, tx pgx.Tx, svcs, versions []string, at time.Time, first bool, stages cveStages) (map[string]*CVECounts, error) {
	out := map[string]*CVECounts{}
	if len(svcs) == 0 {
		return out, nil
	}
	order := "r.scanned_at desc"
	if first {
		order = "r.scanned_at asc"
	}
	// SQL testuale: l'ordine dei report (primo o ultimo) e le condizioni sugli stadi (cveStages) sono frammenti scelti dal chiamante.
	rows, err := tx.Query(ctx, `
		with cur as (select * from unnest($1::uuid[], $2::text[]) c(sid, v)),
		rep as (
			select distinct on (r.service_id, r.scanner) r.id, r.service_id, r.scanner, r.scanned_at
			from vuln_reports r join cur on cur.sid = r.service_id and lower(r.version) = lower(cur.v)
			where r.scanned_at <= $3 order by r.service_id, r.scanner, `+order+`
		),
		meta as (select service_id, max(scanned_at) at, array_agg(scanner order by scanner) scanners from rep group by 1)
		select m.service_id::text, m.at, m.scanners,
		       `+CountSev("critical", "")+`, `+CountSev("high", "")+`, `+CountSev("medium", "")+`, `+CountSev("low", "")+`,
		       `+CountSev("critical", "coalesce(f.fixed_in, '') <> ''")+`, `+CountSev("high", "coalesce(f.fixed_in, '') <> ''")+`,
		       `+CountSev("medium", "coalesce(f.fixed_in, '') <> ''")+`,
		       `+CountSev("critical", "f.layer = 'image'")+`, `+CountSev("high", "f.layer = 'image'")+`,
		       `+CountSev("critical", "coalesce(f.layer, 'app') = 'app'")+`, `+CountSev("high", "coalesce(f.layer, 'app') = 'app'")+`
		from meta m join rep on rep.service_id = m.service_id
		left join vuln_report_findings l on l.tenant_id = app_tenant() and l.report_id = rep.id
		left join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id and f.status not in ('accepted', 'false_positive')
			`+stages.sql()+`
		group by 1, 2, 3`, svcs, versions, at)
	if err != nil {
		return nil, err
	}
	var sid string
	var c CVECounts
	var scanned time.Time
	_, err = pgx.ForEachRow(rows, []any{&sid, &scanned, &c.Scanners, &c.Critical, &c.High, &c.Medium, &c.Low, &c.FixableCritical, &c.FixableHigh, &c.FixableMedium,
		&c.Image.Critical, &c.Image.High, &c.App.Critical, &c.App.High}, func() error {
		x := c
		t := scanned
		x.ScannedAt = &t
		out[sid] = &x
		return nil
	})
	return out, err
}

// checksStatus riassume i controlli: failed (un controllo bloccante fallito), exception
// (bloccante fallito o saltato con un'eccezione), warn (un avviso fallito), ok, none.
func checksStatus(cs []contract.CheckResult) string {
	if len(cs) == 0 {
		return "none"
	}
	st := "ok"
	for _, c := range cs {
		switch {
		case c.Mode == "block" && c.Outcome == "failed" && c.Skip == nil:
			return "failed"
		case c.Mode == "block" && (c.Skip != nil || c.Outcome == "skipped" || c.Outcome == "not_run"):
			st = "exception"
		case c.Mode == "warn" && c.Outcome == "failed" && st == "ok":
			st = "warn"
		}
	}
	return st
}

// Blocking dice se un controllo bloccante non è passato: fallito, oppure saltato, non eseguito
// o in deroga (stato failed o exception). Una deroga non lo fa passare: resta da mostrare.
func Blocking(cs []contract.CheckResult) bool {
	s := checksStatus(cs)
	return s == "failed" || s == "exception"
}

// Stale: l'ultimo rilascio in produzione è più vecchio di days giorni all'istante at.
func Stale(st *state, at time.Time, days int) bool {
	return st.LastProdRelease != nil && at.Sub(*st.LastProdRelease) > time.Duration(days)*24*time.Hour
}

// ---------------------------------------------------------------------------
// Runtime

// RuntimeView è un runtime trovato nella SBOM della versione in produzione.
type RuntimeView struct {
	Name         string  `json:"name"`
	Version      string  `json:"version"`
	EndOfSupport *string `json:"end_of_support"`
	Unsupported  bool    `json:"unsupported"`
}

var runtimeAliases = map[string][]string{
	"node":   {"nodejs", "node.js"},
	"python": {"python3", "cpython"},
	"dotnet": {"dotnet-runtime", "microsoft.netcore.app", "aspnetcore-runtime"},
	"php":    {"php-cli", "php-fpm"},
	"java":   {"openjdk", "jre", "jdk"},
}

func runtimeOf(name string, known map[string]bool) string {
	n := strings.ToLower(name)
	if known[n] {
		return n
	}
	for rt, als := range runtimeAliases {
		if known[rt] && slices.Contains(als, n) {
			return rt
		}
	}
	return ""
}

// Runtimes cerca i runtime nelle SBOM delle versioni (servizio i, versione i).
func Runtimes(ctx context.Context, tx pgx.Tx, svcs, versions []string, st core.Settings, today time.Time) (map[string][]RuntimeView, error) {
	out := map[string][]RuntimeView{}
	if len(svcs) == 0 || len(st.Runtimes) == 0 {
		return out, nil
	}
	known := map[string]bool{}
	names := []string{}
	for _, r := range st.Runtimes {
		if !known[r.Name] {
			known[r.Name] = true
			names = append(names, r.Name)
			names = append(names, runtimeAliases[r.Name]...)
		}
	}
	comps, err := vulnsql.New(tx).RuntimeComponents(ctx, vulnsql.RuntimeComponentsParams{ServiceIds: svcs, Versions: versions, Names: names})
	if err != nil {
		return nil, err
	}
	for _, c := range comps {
		sid, name, ver := c.ServiceID, c.Name, c.Version
		rt := runtimeOf(name, known)
		if rt == "" {
			continue
		}
		v := RuntimeView{Name: rt, Version: ver}
		best := ""
		for _, r := range st.Runtimes {
			if r.Name == rt && (ver == r.Version || strings.HasPrefix(ver, r.Version+".")) && len(r.Version) > len(best) {
				best = r.Version
				eos := r.EndOfSupport
				v.EndOfSupport = &eos
				if d, err := time.Parse(time.DateOnly, eos); err == nil {
					v.Unsupported = !today.Before(d.AddDate(0, 0, 1))
				}
			}
		}
		if slices.ContainsFunc(out[sid], func(x RuntimeView) bool { return x.Name == v.Name && x.Version == v.Version }) {
			continue
		}
		out[sid] = append(out[sid], v)
	}
	return out, nil
}
