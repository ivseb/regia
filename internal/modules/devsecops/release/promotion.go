package release

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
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
	ServiceID   string             `json:"service_id"`
	Service     string             `json:"service"`
	From        devboard.EnvColumn `json:"from"`
	To          devboard.EnvColumn `json:"to"`
	FromVersion string             `json:"from_version"`
	ToVersion   string             `json:"to_version"`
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
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	out := []Promotion{}
	if strings.TrimSpace(application) == "" {
		return out, nil
	}
	var args []any
	scope := devboard.EnvServiceScope("", application, "", false, "", "", &args)
	// Testuale: il perimetro dei servizi (envServiceScope) e la vista delle versioni in esercizio (envRunningSQL) sono frammenti composti a runtime.
	rows, err := tx.Query(ctx, `with run as (`+vulns.EnvRunningSQL("d.service_id in (select sv.id"+devboard.EnvServiceFrom+" where "+scope+")")+`)
		select run.service_id::text, sv.name, run.name, run.is_production, run.version
		from run join services sv on sv.id = run.service_id
		order by sv.name, run.ordinal, run.name`, args...)
	if err != nil {
		return nil, err
	}
	var list []*promoSvc
	var sid, sname, env, version string
	var prod bool
	_, err = pgx.ForEachRow(rows, []any{&sid, &sname, &env, &prod, &version}, func() error {
		if len(list) == 0 || list[len(list)-1].id != sid {
			list = append(list, &promoSvc{id: sid, name: sname})
		}
		cur := list[len(list)-1]
		cur.steps = append(cur.steps, promoStep{devboard.EnvColumn{Name: env, Production: prod}, version})
		return nil
	})
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(list))
	for i, sv := range list {
		ids[i] = sv.id
	}
	hidden, err := core.HiddenServices(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for _, sv := range list {
		if hidden[sv.id] {
			continue
		}
		for i := 0; i+1 < len(sv.steps); i++ {
			if strings.EqualFold(sv.steps[i].version, sv.steps[i+1].version) {
				continue
			}
			p, err := promotionOf(ctx, tx, sv, sv.steps[i], sv.steps[i+1])
			if err != nil {
				return nil, err
			}
			out = append(out, p)
		}
	}
	return out, nil
}

type promoStep struct {
	env     devboard.EnvColumn
	version string
}

type promoSvc struct {
	id, name string
	steps    []promoStep
}

// promotionOf confronta le due versioni consecutive di un servizio: vulnerabilità e componenti che il passaggio porta.
func promotionOf(ctx context.Context, tx pgx.Tx, sv *promoSvc, from, to promoStep) (Promotion, error) {
	p := Promotion{ServiceID: sv.id, Service: sv.name, From: from.env, To: to.env, FromVersion: from.version, ToVersion: to.version,
		Fixed: []PromoCVE{}, Introduced: []PromoCVE{}, Added: []PromoComponent{}, Removed: []PromoComponent{}, Changed: []PromoComponent{}}
	up, upOK, err := versionCVEs(ctx, tx, sv.id, from.version)
	if err != nil {
		return p, err
	}
	down, downOK, err := versionCVEs(ctx, tx, sv.id, to.version)
	if err != nil {
		return p, err
	}
	p.Analyzed = upOK && downOK
	if p.Analyzed {
		p.Fixed, p.Introduced = cveDiff(down, up), cveDiff(up, down)
	}
	upC, upHas, err := versionComponents(ctx, tx, sv.id, from.version)
	if err != nil {
		return p, err
	}
	downC, downHas, err := versionComponents(ctx, tx, sv.id, to.version)
	if err != nil {
		return p, err
	}
	p.SBOM = upHas && downHas
	if p.SBOM {
		p.Added, p.Removed, p.Changed = componentDiff(downC, upC)
	}
	return p, nil
}

// versionCVEs sono le vulnerabilità ancora da decidere nell'ultima analisi per scanner della
// versione, per CVE e pacchetto. ok falso: la versione non è mai stata analizzata.
func versionCVEs(ctx context.Context, tx pgx.Tx, serviceID, version string) (map[string]PromoCVE, bool, error) {
	q := releasesql.New(tx)
	n, err := q.VulnReportCount(ctx, releasesql.VulnReportCountParams{ServiceID: serviceID, Version: version})
	if err != nil || n == 0 {
		return nil, false, err
	}
	// Le CVE ancora aperte: stessa condizione di envOpenCond (vulnview.go).
	rows, err := q.VersionPromotionFindings(ctx, releasesql.VersionPromotionFindingsParams{ServiceID: serviceID, Version: version})
	if err != nil {
		return nil, false, err
	}
	out := map[string]PromoCVE{}
	for _, r := range rows {
		c := PromoCVE{CVE: sqlval.Deref(r.Cve), Severity: r.Severity, Package: r.Package, FixedIn: r.FixedIn, KEV: r.Kev}
		out[c.CVE+"|"+strings.ToLower(c.Package)] = c
	}
	return out, true, nil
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
		if d := vulns.SevRank[y.Severity] - vulns.SevRank[x.Severity]; d != 0 {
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
	q := releasesql.New(tx)
	id, err := q.LatestSbomID(ctx, releasesql.LatestSbomIDParams{ServiceID: serviceID, Version: version})
	if err == pgx.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	rows, err := q.SbomComponentVersions(ctx, id)
	if err != nil {
		return nil, false, err
	}
	out := map[string]string{}
	for _, r := range rows {
		out[r.Name] = r.Version
	}
	return out, true, nil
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
