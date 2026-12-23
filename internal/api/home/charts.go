package home

import (
	"cmp"
	"context"
	"math"
	"net/http"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	devsecopshttp "regia/internal/api/devsecops"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
	"regia/internal/platform/sqlval"
)

// chartData calcola un grafico: `source` (requests, vulnerabilities), `measure` (count, budget, age) e `by` (phase,
// team, unit, month, application, severity) dicono che cosa contare, `filter` limita a un'unità o a un'applicazione,
// `pick` restringe le voci elencate a un gruppo. Conta solo ciò che chi chiede può aprire.
func (s *Server) chartData(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	spec := report.ChartSpec{Source: q.Get("source"), Measure: q.Get("measure"), By: q.Get("by"), Filter: q.Get("filter"), Pick: q.Get("pick"), Picked: q.Has("pick")}
	off, err := s.ModulesOff(r.Context(), p.TenantID)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	vulns := spec.Source == report.ChartSourceVulnerabilities
	if (vulns && off["devsecops"]) || (!vulns && off["demand"]) {
		shared.WriteProblem(w, r, http.StatusNotFound, "module.disabled", "la fonte del grafico è in un modulo spento per questa organizzazione")
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.ChartData, error) {
		if vulns {
			return s.vulnChart(r.Context(), tx, shared.ActorOf(r, p), spec, !devsecopshttp.SeesVulns(p))
		}
		return s.Report.Chart(r.Context(), tx, shared.ActorOf(r, p), spec)
	})
}

// vulnChart calcola un grafico sulle vulnerabilità da correggere. Chi non le legge tutte (followed) conta solo
// quelle che segue, come nell'elenco.
func (s *Server) vulnChart(ctx context.Context, tx pgx.Tx, actor engine.Actor, spec report.ChartSpec, followed bool) (*report.ChartData, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	c, err := s.Report.Clock(ctx, tx)
	if err != nil {
		return nil, err
	}
	apps, _, err := s.DevSecOps.GroupVulns(ctx, tx, actor, devsecops.VulnGrouping{By: report.ChartByApplication, Followed: followed})
	if err != nil {
		return nil, err
	}
	rows, total, err := s.DevSecOps.GroupVulns(ctx, tx, actor, devsecops.VulnGrouping{By: spec.By, Application: spec.Filter, Followed: followed,
		Zone: c.Loc, FirstMonth: report.ChartMonthStart(c.Today), Earlier: report.ChartEarlierMonths})
	if err != nil {
		return nil, err
	}
	d := &report.ChartData{Groups: []report.ChartGroup{}, Items: []report.ChartItem{}, Filters: []report.ChartOption{}}
	d.Total, d.Count, d.ItemCount = vulnValue(total, spec), total.Open, total.Open
	sum := 0
	for _, g := range rows {
		sum += g.Open
		d.Groups = append(d.Groups, report.ChartGroup{Key: g.ID, Label: g.Name, Value: vulnValue(g, spec), Count: g.Open})
		if spec.Picked && g.ID == spec.Pick {
			d.ItemCount = g.Open
		}
	}
	d.Overlap = sum > total.Open
	if spec.By == report.ChartByMonth {
		d.Groups = report.ChartFillMonths(d.Groups, c.Today)
	}
	for _, a := range apps {
		if a.ID != "" {
			d.Filters = append(d.Filters, report.ChartOption{Key: a.ID, Label: a.Name})
		}
	}
	fl, err := pickVulns(devsecops.VulnFilter{Followed: followed, Application: spec.Filter}, spec, c.Today, c.Loc)
	if err != nil {
		return nil, err
	}
	if d.Items, err = s.vulnItems(ctx, tx, actor, fl, spec); err != nil {
		return nil, err
	}
	return d, nil
}

func vulnValue(g devsecops.VulnGroup, spec report.ChartSpec) float64 {
	if spec.Measure == report.ChartMeasureAge {
		return float64(g.AgeDays)
	}
	return float64(g.Open)
}

// pickVulns restringe il filtro al gruppo scelto; la chiave vuota è il gruppo senza applicazione o senza team.
func pickVulns(fl devsecops.VulnFilter, spec report.ChartSpec, today time.Time, loc *time.Location) (devsecops.VulnFilter, error) {
	if !spec.Picked {
		return fl, nil
	}
	pick := spec.Pick
	if pick == "" {
		pick = "none"
	}
	var err error
	switch spec.By {
	case report.ChartByApplication:
		// Con un filtro su un'altra applicazione il gruppo scelto non esiste più: l'elenco è vuoto.
		if fl.Application != "" && fl.Application != pick {
			fl.Scoped = true
		}
		fl.Application = pick
	case report.ChartByTeam:
		fl.Team = pick
	case report.ChartBySeverity:
		fl.Severity = pick
	case report.ChartByMonth:
		fl.SeenFrom, fl.SeenTo, err = report.ChartMonthRange(spec.Pick, today, loc)
	}
	return fl, err
}

// vulnItems elenca le vulnerabilità del grafico, dalle più vecchie, con la regola del conteggio: la stessa CVE in più
// pacchetti dello stesso servizio compare una volta, su due servizi due volte (il servizio dice quale).
func (s *Server) vulnItems(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl devsecops.VulnFilter, spec report.ChartSpec) ([]report.ChartItem, error) {
	fl.Sort, fl.Limit = "age", 200
	list, err := s.DevSecOps.ListVulns(ctx, tx, actor, fl)
	if err != nil {
		return nil, err
	}
	out := []report.ChartItem{}
	seen := map[string]bool{}
	for _, v := range list.Items {
		place := v.ServiceID
		if place == nil {
			place = v.AppID
		}
		if key := sqlval.Deref(place) + "|" + v.CVE; v.CVE != "" {
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		it := report.ChartItem{ID: v.ID, Ref: v.CVE, Title: strings.TrimSpace(sqlval.Deref(v.Description)), Note: vulnPlace(v),
			Value: math.Floor(time.Since(v.FirstSeen).Hours() / 24)}
		if it.Title == "" {
			it.Title = strings.TrimSpace(sqlval.Deref(v.Package) + " " + sqlval.Deref(v.Version))
		}
		if spec.By == report.ChartByApplication {
			it.Note = v.Severity
		}
		if out = append(out, it); len(out) == report.ChartMaxItems {
			break
		}
	}
	return out, nil
}

// vulnPlace dice dove si trova una vulnerabilità: l'applicazione e, quando ha un altro nome, il servizio.
func vulnPlace(v devsecops.VulnItem) string {
	app, service := sqlval.Deref(v.App), sqlval.Deref(v.Service)
	if app == "" || service == "" || strings.EqualFold(app, service) {
		return cmp.Or(app, service)
	}
	return app + " · " + service
}
