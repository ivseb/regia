package devsecops

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// «Cosa porta la promozione»: per ogni servizio di un'applicazione, tra un ambiente e il
// successivo nel percorso (int → pre, pre → prod), le CVE che la promozione toglie, quelle che
// porta e i componenti che cambiano. Si confrontano le versioni che girano adesso.

// PromoCVE è una vulnerabilità ancora da decidere della versione.
type PromoCVE struct {
	CVE      string `json:"cve"`
	Severity string `json:"severity"`
	Package  string `json:"package"`
	FixedIn  string `json:"fixed_in"`
	KEV      bool   `json:"kev"`
}

// PromoComponent è un componente dell'SBOM; From è la versione di partenza se cambia.
type PromoComponent struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	From    string `json:"from,omitempty"`
}

// Promotion è il passaggio di un servizio da un ambiente al successivo.
type Promotion struct {
	ServiceID   string    `json:"service_id"`
	Service     string    `json:"service"`
	From        EnvColumn `json:"from"`
	To          EnvColumn `json:"to"`
	FromVersion string    `json:"from_version"`
	ToVersion   string    `json:"to_version"`
	// Analyzed: entrambe le versioni hanno un'analisi; senza, i due elenchi non dicono nulla.
	Analyzed bool `json:"analyzed"`
	// Fixed: nella versione di arrivo ma non in quella che sale (la promozione le toglie).
	Fixed []PromoCVE `json:"fixed"`
	// Introduced: nella versione che sale ma non in quella di arrivo (la promozione le porta).
	Introduced []PromoCVE `json:"introduced"`
	// SBOM: entrambe le versioni hanno un'SBOM; allora valgono i tre elenchi dei componenti.
	SBOM    bool             `json:"sbom"`
	Added   []PromoComponent `json:"added"`
	Removed []PromoComponent `json:"removed"`
	Changed []PromoComponent `json:"changed"`
}

const maxPromoItems = 60

// Promotions calcola i passaggi per i servizi di un'applicazione (application: id o chiave).
func (s *Service) Promotions(ctx context.Context, tx pgx.Tx, actor engine.Actor, application string) ([]Promotion, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	out := []Promotion{}
	if strings.TrimSpace(application) == "" {
		return out, nil
	}
	var args []any
	scope := envServiceScope("", application, "", false, "", "", &args)
	rows, err := tx.Query(ctx, `with run as (`+envRunningSQL("d.service_id in (select sv.id"+envServiceFrom+" where "+scope+")")+`)
		select run.service_id::text, sv.name, run.name, run.is_production, run.version
		from run join services sv on sv.id = run.service_id
		order by sv.name, run.ordinal, run.name`, args...)
	if err != nil {
		return nil, err
	}
	type step struct {
		env     EnvColumn
		version string
	}
	type svc struct {
		id, name string
		steps    []step
	}
	var list []*svc
	var sid, sname, env, version string
	var prod bool
	_, err = pgx.ForEachRow(rows, []any{&sid, &sname, &env, &prod, &version}, func() error {
		if len(list) == 0 || list[len(list)-1].id != sid {
			list = append(list, &svc{id: sid, name: sname})
		}
		cur := list[len(list)-1]
		cur.steps = append(cur.steps, step{EnvColumn{Name: env, Production: prod}, version})
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, sv := range list {
		for i := 0; i+1 < len(sv.steps); i++ {
			from, to := sv.steps[i], sv.steps[i+1]
			if strings.EqualFold(from.version, to.version) {
				continue
			}
			p := Promotion{ServiceID: sv.id, Service: sv.name, From: from.env, To: to.env, FromVersion: from.version, ToVersion: to.version,
				Fixed: []PromoCVE{}, Introduced: []PromoCVE{}, Added: []PromoComponent{}, Removed: []PromoComponent{}, Changed: []PromoComponent{}}
			up, upOK, err := versionCVEs(ctx, tx, sv.id, from.version)
			if err != nil {
				return nil, err
			}
			down, downOK, err := versionCVEs(ctx, tx, sv.id, to.version)
			if err != nil {
				return nil, err
			}
			p.Analyzed = upOK && downOK
			if p.Analyzed {
				p.Fixed, p.Introduced = cveDiff(down, up), cveDiff(up, down)
			}
			upC, upHas, err := versionComponents(ctx, tx, sv.id, from.version)
			if err != nil {
				return nil, err
			}
			downC, downHas, err := versionComponents(ctx, tx, sv.id, to.version)
			if err != nil {
				return nil, err
			}
			p.SBOM = upHas && downHas
			if p.SBOM {
				p.Added, p.Removed, p.Changed = componentDiff(downC, upC)
			}
			out = append(out, p)
		}
	}
	return out, nil
}

// versionCVEs sono le vulnerabilità ancora da decidere nell'ultima analisi per scanner della
// versione, per CVE e pacchetto. ok falso: la versione non è mai stata analizzata.
func versionCVEs(ctx context.Context, tx pgx.Tx, serviceID, version string) (map[string]PromoCVE, bool, error) {
	var n int
	if err := tx.QueryRow(ctx, "select count(*) from vuln_reports where service_id = $1 and lower(version) = lower($2)", serviceID, version).Scan(&n); err != nil || n == 0 {
		return nil, false, err
	}
	rows, err := tx.Query(ctx, `with rep as (
			select distinct on (scanner) id from vuln_reports where service_id = $1 and lower(version) = lower($2) order by scanner, scanned_at desc
		)
		select distinct f.cve, f.severity, coalesce(f.package, ''), coalesce(f.fixed_in, ''), f.kev
		from rep join vuln_report_findings l on l.report_id = rep.id join findings f on f.id = l.finding_id
		where f.severity <> 'info' and `+envOpenCond, serviceID, version)
	if err != nil {
		return nil, false, err
	}
	out := map[string]PromoCVE{}
	var c PromoCVE
	_, err = pgx.ForEachRow(rows, []any{&c.CVE, &c.Severity, &c.Package, &c.FixedIn, &c.KEV}, func() error {
		out[c.CVE+"|"+strings.ToLower(c.Package)] = c
		return nil
	})
	return out, true, err
}

// cveDiff: le vulnerabilità di a che non sono in b, dalla più grave.
func cveDiff(a, b map[string]PromoCVE) []PromoCVE {
	out := []PromoCVE{}
	for k, c := range a {
		if _, ok := b[k]; !ok {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(x, y PromoCVE) int {
		if d := sevRank[y.Severity] - sevRank[x.Severity]; d != 0 {
			return d
		}
		return strings.Compare(x.CVE, y.CVE)
	})
	if len(out) > maxPromoItems {
		out = out[:maxPromoItems]
	}
	return out
}

// versionComponents sono i componenti dell'SBOM più recente della versione, per nome.
func versionComponents(ctx context.Context, tx pgx.Tx, serviceID, version string) (map[string]string, bool, error) {
	var id string
	err := tx.QueryRow(ctx, "select id::text from sboms where service_id = $1 and lower(version) = lower($2) order by received_at desc limit 1", serviceID, version).Scan(&id)
	if err == pgx.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	rows, err := tx.Query(ctx, `select c.name, coalesce(c.version, '') from sbom_components sc join components c on c.id = sc.component_id
		where sc.sbom_id = $1`, id)
	if err != nil {
		return nil, false, err
	}
	out := map[string]string{}
	var name, v string
	_, err = pgx.ForEachRow(rows, []any{&name, &v}, func() error {
		out[name] = v
		return nil
	})
	return out, true, err
}

// componentDiff confronta i componenti di arrivo (to) con quelli che salgono (up).
func componentDiff(to, up map[string]string) (added, removed, changed []PromoComponent) {
	added, removed, changed = []PromoComponent{}, []PromoComponent{}, []PromoComponent{}
	for n, v := range up {
		old, ok := to[n]
		switch {
		case !ok:
			added = append(added, PromoComponent{Name: n, Version: v})
		case old != v:
			changed = append(changed, PromoComponent{Name: n, Version: v, From: old})
		}
	}
	for n, v := range to {
		if _, ok := up[n]; !ok {
			removed = append(removed, PromoComponent{Name: n, Version: v})
		}
	}
	for _, l := range []*[]PromoComponent{&added, &removed, &changed} {
		slices.SortFunc(*l, func(x, y PromoComponent) int { return strings.Compare(x.Name, y.Name) })
		if len(*l) > maxPromoItems {
			*l = (*l)[:maxPromoItems]
		}
	}
	return added, removed, changed
}
