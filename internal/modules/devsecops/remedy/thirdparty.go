package remedy

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/rbac"
)

// La scheda per il software di terze parti (Frigate, Gitea… installati da un repository
// infrastrutturale): «sono aggiornato?», «cosa risolvo aggiornando?», «cosa resta e dove sta?».
// I numeri usano la stessa nozione di «da correggere» del cruscotto delle vulnerabilità
// (VulnFilter.where con openCond: stadi aperti, gravità diversa da info, servizi non archiviati),
// ristretta all'applicazione: coincidono con la pagina Vulnerabilità filtrata per quell'applicazione.

// ThirdPartyRunning è la versione che gira in un ambiente.
type ThirdPartyRunning struct {
	Environment string    `json:"environment"`
	Production  bool      `json:"production"`
	Version     string    `json:"version"`
	Since       time.Time `json:"since"`
}

// ThirdPartyService è un servizio dell'applicazione con le versioni che girano.
type ThirdPartyService struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	Running    []ThirdPartyRunning `json:"running"`
	AnalyzedAt *time.Time          `json:"analyzed_at"` // l'ultima analisi di una versione che gira
}

// ThirdPartyUpdate è un aggiornamento in attesa secondo Renovate.
type ThirdPartyUpdate struct {
	ID         string                `json:"id"`
	Service    string                `json:"service"`
	Title      string                `json:"title"`
	URL        *string               `json:"url"`
	State      string                `json:"state"` // open | pending_approval
	UpdateType string                `json:"update_type"`
	Packages   []devboard.DepPackage `json:"packages"`
	// Impact: il confronto con l'immagine proposta, se la pipeline l'ha mandato.
	Impact   *devboard.UpdateImpact `json:"impact"`
	OpenedAt time.Time              `json:"opened_at"`
	SeenAt   time.Time              `json:"seen_at"`
}

// ThirdPartyFix: quante vulnerabilità da correggere hanno una correzione a monte e quante no.
type ThirdPartyFix struct {
	WithFix    devboard.SevSplit `json:"with_fix"`
	WithoutFix devboard.SevSplit `json:"without_fix"`
}

// ThirdPartyTotals sono le vulnerabilità da correggere per gravità.
type ThirdPartyTotals struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
	Medium   int `json:"medium"`
	Low      int `json:"low"`
	KEV      int `json:"kev"`
}

// ThirdPartyPackage è un pacchetto di un gruppo, con le sue vulnerabilità aggregate.
type ThirdPartyPackage struct {
	Name     string  `json:"name"`
	Version  *string `json:"installed_version"`
	FixedIn  *string `json:"fixed_in"` // una qualsiasi tra quelle indicate, la più alta in ordine di testo
	Critical int     `json:"critical"`
	High     int     `json:"high"`
	KEV      int     `json:"kev"`
	Count    int     `json:"count"`
}

// ThirdPartyGroup è un gruppo «dove sta»: product, bundled, os o libraries (con il sottotipo: pypi, golang…).
type ThirdPartyGroup struct {
	Key      string              `json:"key"`
	Subtype  string              `json:"subtype,omitempty"`
	Critical int                 `json:"critical"`
	High     int                 `json:"high"`
	Other    int                 `json:"other"`
	KEV      int                 `json:"kev"`
	WithFix  int                 `json:"with_fix"`
	Packages []ThirdPartyPackage `json:"packages"`
	More     int                 `json:"more"` // i pacchetti oltre quelli elencati
}

// ThirdPartyHighlight è una vulnerabilità da guardare per prima: una riga per CVE e pacchetto, con i
// servizi che ce l'hanno (lo stesso prodotto installato in più posti non la ripete).
type ThirdPartyHighlight struct {
	ID       string   `json:"id"`
	CVE      string   `json:"cve"`
	Severity string   `json:"severity"`
	Package  *string  `json:"package"`
	Version  *string  `json:"installed_version"`
	FixedIn  *string  `json:"fixed_in"`
	KEV      bool     `json:"kev"`
	Services []string `json:"services"`
}

// ThirdPartySheet è la risposta della scheda.
type ThirdPartySheet struct {
	Services   []ThirdPartyService   `json:"services"`
	CanJoin    bool                  `json:"can_join"` // può riunire qui altre applicazioni (JoinProduct)
	Updates    []ThirdPartyUpdate    `json:"updates"`
	Fix        ThirdPartyFix         `json:"fix"`
	Totals     ThirdPartyTotals      `json:"totals"`
	Groups     []ThirdPartyGroup     `json:"groups"`
	Highlights []ThirdPartyHighlight `json:"highlights"`
}

const (
	tpPackagesPerGroup = 10
	tpHighlights       = 20
)

// tpType è il tipo del purl del componente (pkg:<tipo>/…), minuscolo; nullo senza purl.
const tpType = `lower(substring(c.purl from '^pkg:([^/@?#]+)'))`

// tpKind è il «dove sta»: product (il prodotto stesso, cioè i componenti dichiarati), bundled
// (programmi inclusi nell'immagine: ffmpeg, nginx…), os (pacchetti del sistema dentro l'immagine)
// o libraries (librerie incluse). Senza purl decide il livello dello scanner; lo stesso vale per
// pkg:generic, il purl che Regia inventa quando lo scanner non ne dà uno (vulns.go, genericPURL):
// un programma trovato nell'immagine non è «il prodotto».
const tpKind = `case
	when ` + tpType + ` in ('github','docker','oci') then 'product'
	when ` + tpType + ` in ('deb','apk','rpm') then 'os'
	when ` + tpType + ` is null or ` + tpType + ` = 'generic' then case when f.layer = 'image' then 'os' else 'bundled' end
	else 'libraries' end`

// tpSub è il sottotipo delle librerie; vuoto per gli altri gruppi.
const tpSub = `case when ` + tpType + ` is null or ` + tpType + ` in ('github','docker','oci','generic','deb','apk','rpm') then ''
	when ` + tpType + ` in ('pypi','golang','npm','maven','gem','cargo','nuget','composer') then ` + tpType + ` else 'other' end`

const tpFrom = vulns.VulnFrom + `
	left join components c on c.tenant_id = f.tenant_id and c.id = f.component_id`

const tpFixed = `(f.fixed_in is not null and f.fixed_in <> '')`

// ThirdPartySheet compone la scheda dell'applicazione. Vale per qualunque applicazione: è la
// pagina a decidere dove mostrarla.
func (s *Service) ThirdPartySheet(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ThirdPartySheet, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	id, _, _, typ, err := vulns.ElementRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if typ != architecture.AppType {
		return nil, engine.InvalidCode("validation.devsecops.pipeline_ref_scope", "ref", "il pannello è di un asset logico o di un'applicazione")
	}
	out := &ThirdPartySheet{CanJoin: core.CanConfigure(actor), Services: []ThirdPartyService{}, Updates: []ThirdPartyUpdate{}, Groups: []ThirdPartyGroup{}, Highlights: []ThirdPartyHighlight{}}

	if err := out.loadServices(ctx, tx, s, id); err != nil {
		return nil, err
	}

	// Le vulnerabilità da correggere dell'applicazione (stessa condizione del cruscotto).
	fl := vulns.VulnFilter{Scoped: true, Apps: []string{id}}
	where, args := fl.Where(1, "", true, s.NowUTC(), 0)
	where += " and " + fl.OpenCond()

	if err := out.loadTotals(ctx, tx, where, args); err != nil {
		return nil, err
	}
	gAt, err := out.loadGroups(ctx, tx, where, args)
	if err != nil {
		return nil, err
	}
	// Pacchetti e codici li legge chi legge le vulnerabilità; agli altri restano versioni in uso e conteggi.
	if !actor.Has(rbac.VulnRead) && !actor.Has(rbac.TenantAdmin) {
		return out, nil
	}
	if err := out.loadPackages(ctx, tx, where, args, gAt); err != nil {
		return nil, err
	}
	if err := out.loadHighlights(ctx, tx, where, args); err != nil {
		return nil, err
	}
	return out, nil
}

// loadServices legge i servizi dell'applicazione, la versione che gira in ogni ambiente e gli aggiornamenti aperti.
func (out *ThirdPartySheet) loadServices(ctx context.Context, tx pgx.Tx, s *Service, id string) error {
	// I servizi dell'applicazione e la versione che gira in ogni ambiente.
	q := remedysql.New(tx)
	svcs, err := q.ApplicationServices(ctx, id)
	if err != nil {
		return err
	}
	var svcIDs []string
	at := map[string]int{}
	for _, r := range svcs {
		at[r.ID] = len(out.Services)
		svcIDs = append(svcIDs, r.ID)
		out.Services = append(out.Services, ThirdPartyService{ID: r.ID, Name: r.Name, Running: []ThirdPartyRunning{}})
	}
	if len(svcIDs) > 0 {
		running, err := q.ServicesRunning(ctx, svcIDs)
		if err != nil {
			return err
		}
		for _, r := range running {
			i := at[r.ServiceID]
			out.Services[i].Running = append(out.Services[i].Running, ThirdPartyRunning{Environment: r.Name, Production: r.IsProduction, Version: r.Version, Since: r.StartedAt})
		}
		analyzed, err := q.ServicesLastAnalysis(ctx, svcIDs)
		if err != nil {
			return err
		}
		for _, r := range analyzed {
			w := r.AnalyzedAt
			out.Services[at[r.ServiceID]].AnalyzedAt = &w
		}

		ups, err := s.OpenUpdates(ctx, tx, svcIDs)
		if err != nil {
			return err
		}
		for _, u := range ups { // già dal più vecchio
			out.Updates = append(out.Updates, ThirdPartyUpdate{ID: u.ID, Service: u.Service, Title: u.Title, URL: u.URL, State: u.State,
				UpdateType: u.UpdateType, Packages: u.Packages, Impact: u.Impact, OpenedAt: u.OpenedAt, SeenAt: u.SeenAt})
		}
	}
	return nil
}

// loadTotals legge le vulnerabilità da correggere per gravità, con e senza correzione disponibile.
func (out *ThirdPartySheet) loadTotals(ctx context.Context, tx pgx.Tx, where string, args []any) error {
	// Testuale: la condizione viene da VulnFilter.where e le colonne dai frammenti countSev, countVulns e tp* condivisi.
	if err := tx.QueryRow(ctx, `select
		`+vulns.CountSev("critical", "")+`, `+vulns.CountSev("high", "")+`,
		`+vulns.CountSev("medium", "")+`, `+vulns.CountSev("low", "")+`, `+vulns.CountVulns("f.kev")+`,
		`+vulns.CountSev("critical", tpFixed)+`, `+vulns.CountSev("high", tpFixed)+`,
		`+vulns.CountSev("other", tpFixed)+`,
		greatest(0, `+vulns.CountSev("critical", "")+` - `+vulns.CountSev("critical", tpFixed)+`), greatest(0, `+vulns.CountSev("high", "")+` - `+vulns.CountSev("high", tpFixed)+`),
		greatest(0, `+vulns.CountSev("other", "")+` - `+vulns.CountSev("other", tpFixed)+`)
		`+vulns.VulnFrom+` where `+where, args...).
		Scan(&out.Totals.Critical, &out.Totals.High, &out.Totals.Medium, &out.Totals.Low, &out.Totals.KEV,
			&out.Fix.WithFix.Critical, &out.Fix.WithFix.High, &out.Fix.WithFix.Other,
			&out.Fix.WithoutFix.Critical, &out.Fix.WithoutFix.High, &out.Fix.WithoutFix.Other); err != nil {
		return err
	}
	return nil
}

// loadGroups legge i gruppi «dove sta», nell'ordine di presentazione, e dice dove sta ciascuno.
func (out *ThirdPartySheet) loadGroups(ctx context.Context, tx pgx.Tx, where string, args []any) (map[string]int, error) {
	// I gruppi «dove sta».
	// Testuale: stessa condizione composta a runtime e frammenti tp*.
	rows, err := tx.Query(ctx, `select `+tpKind+`, `+tpSub+`,
		`+vulns.CountSev("critical", "")+`, `+vulns.CountSev("high", "")+`,
		`+vulns.CountSev("other", "")+`, `+vulns.CountVulns("f.kev")+`, `+vulns.CountVulns(tpFixed)+`
		`+tpFrom+` where `+where+` group by 1, 2`, args...)
	if err != nil {
		return nil, err
	}
	gAt := map[string]int{}
	for rows.Next() {
		var g ThirdPartyGroup
		if err := rows.Scan(&g.Key, &g.Subtype, &g.Critical, &g.High, &g.Other, &g.KEV, &g.WithFix); err != nil {
			rows.Close()
			return nil, err
		}
		g.Packages = []ThirdPartyPackage{}
		out.Groups = append(out.Groups, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rank := map[string]int{"product": 0, "bundled": 1, "os": 2, "libraries": 3}
	slices.SortFunc(out.Groups, func(a, b ThirdPartyGroup) int {
		if rank[a.Key] != rank[b.Key] {
			return rank[a.Key] - rank[b.Key]
		}
		if a.KEV != b.KEV {
			return b.KEV - a.KEV
		}
		if a.Critical != b.Critical {
			return b.Critical - a.Critical
		}
		if a.High != b.High {
			return b.High - a.High
		}
		if a.Subtype < b.Subtype {
			return -1
		}
		if a.Subtype > b.Subtype {
			return 1
		}
		return 0
	})
	for i, g := range out.Groups {
		gAt[g.Key+"|"+g.Subtype] = i
	}
	return gAt, nil
}

// loadPackages legge i pacchetti di ogni gruppo.
func (out *ThirdPartySheet) loadPackages(ctx context.Context, tx pgx.Tx, where string, args []any, gAt map[string]int) error {
	// I pacchetti di ogni gruppo, aggregati: i primi tpPackagesPerGroup per sfruttate, critiche, alte.
	// Testuale: stessa condizione composta a runtime e frammenti tp*.
	rows, err := tx.Query(ctx, `with base as (
			select `+tpKind+` as kind, `+tpSub+` as sub, coalesce(nullif(f.package, ''), c.name, '') as pkg, f.installed_version as ver,
				max(f.fixed_in) filter (where `+tpFixed+`) as fixed, count(*) as cnt,
				count(*) filter (where f.severity = 'critical') as crit, count(*) filter (where f.severity = 'high') as high, count(*) filter (where f.kev) as kev
			`+tpFrom+` where `+where+` group by 1, 2, 3, 4
		), ranked as (
			select *, row_number() over (partition by kind, sub order by kev desc, crit desc, high desc, cnt desc, pkg, ver) as rn,
				count(*) over (partition by kind, sub) as n from base
		)
		select kind, sub, pkg, ver, fixed, crit, high, kev, cnt, n from ranked where rn <= `+core.Itoa(tpPackagesPerGroup)+` order by kind, sub, rn`, args...)
	if err != nil {
		return err
	}
	var kind, sub string
	var n int
	var p ThirdPartyPackage
	if _, err = pgx.ForEachRow(rows, []any{&kind, &sub, &p.Name, &p.Version, &p.FixedIn, &p.Critical, &p.High, &p.KEV, &p.Count, &n}, func() error {
		i := gAt[kind+"|"+sub]
		out.Groups[i].Packages = append(out.Groups[i].Packages, p)
		out.Groups[i].More = n - len(out.Groups[i].Packages)
		return nil
	}); err != nil {
		return err
	}
	return nil
}

// loadHighlights legge le vulnerabilità da guardare per prime.
func (out *ThirdPartySheet) loadHighlights(ctx context.Context, tx pgx.Tx, where string, args []any) error {
	// Da guardare per prime: tutte le sfruttate, poi critiche e alte del prodotto stesso.
	const sev = "case f.severity when 'critical' then 4 when 'high' then 3 when 'medium' then 2 else 1 end"
	// Testuale: stessa condizione composta a runtime e frammenti tp*.
	rows, err := tx.Query(ctx, `select min(f.id::text), f.cve, (array_agg(f.severity order by `+sev+` desc))[1], f.package, f.installed_version,
			max(f.fixed_in), bool_or(f.kev), coalesce(array_agg(distinct sv.name) filter (where sv.name is not null), '{}')
		`+tpFrom+` where `+where+` and (f.kev or (f.severity in ('critical','high') and `+tpKind+` = 'product'))
		group by f.cve, f.package, f.installed_version
		order by bool_or(f.kev) desc, max(`+sev+`) desc, f.cve, f.package
		limit `+core.Itoa(tpHighlights), args...)
	if err != nil {
		return err
	}
	var h ThirdPartyHighlight
	if _, err = pgx.ForEachRow(rows, []any{&h.ID, &h.CVE, &h.Severity, &h.Package, &h.Version, &h.FixedIn, &h.KEV, &h.Services}, func() error {
		out.Highlights = append(out.Highlights, h)
		return nil
	}); err != nil {
		return err
	}
	return nil
}
