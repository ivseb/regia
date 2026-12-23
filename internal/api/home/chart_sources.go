package home

import (
	"cmp"
	"context"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report"
	"regia/internal/modules/work"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// projectChart calcola un grafico sui progetti aperti, con gli stessi numeri della mappa del portafoglio.
func (s *Server) projectChart(ctx context.Context, tx pgx.Tx, actor engine.Actor, spec report.ChartSpec) (*report.ChartData, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	c, err := s.Report.Clock(ctx, tx)
	if err != nil {
		return nil, err
	}
	pf, err := s.Projects.Portfolio(ctx, tx, actor, false)
	if err != nil {
		return nil, err
	}
	rows := make([]report.ChartProject, 0, len(pf.Projects))
	for _, p := range pf.Projects {
		row := report.ChartProject{ID: p.ID, Ref: p.Key, Title: p.Title, Signal: p.Signal, Manager: report.ChartOption{Key: p.PMID, Label: sqlval.Deref(p.PM)}, End: sqlval.Deref(p.End),
			Late: p.VarianceDays, ShowsBudget: p.Signals.Budget != "hidden"}
		if p.Program != nil {
			row.Program = report.ChartOption{Key: p.Program.ID, Label: p.Program.Title}
		}
		if p.Budget != nil && p.Budget.ApprovedCents != nil {
			row.Approved, row.Spent = *p.Budget.ApprovedCents, p.Budget.SpentCents
		}
		rows = append(rows, row)
	}
	return report.ChartFromProjects(rows, spec, c.Today)
}

// releaseChart calcola un grafico sui rilasci in produzione del periodo.
func (s *Server) releaseChart(ctx context.Context, tx pgx.Tx, actor engine.Actor, spec report.ChartSpec) (*report.ChartData, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	c, err := s.Report.Clock(ctx, tx)
	if err != nil {
		return nil, err
	}
	list, err := s.DevSecOps.ProductionDeploys(ctx, tx, actor, c.StartOf(spec.PeriodStart(c.Today)))
	if err != nil {
		return nil, err
	}
	rows := make([]report.ChartRelease, 0, len(list))
	for _, d := range list {
		rows = append(rows, report.ChartRelease{ID: d.ID, Page: d.ReleaseID, Title: strings.TrimSpace(d.Service + " " + d.Version), At: d.At,
			App: report.ChartOption{Key: d.AppID, Label: d.App}, Team: report.ChartOption{Key: d.TeamID, Label: d.Team},
			Outcome: cmp.Or(d.Problem, report.ChartOutcomeGood)})
	}
	return report.ChartFromReleases(rows, spec, c.Today, c.Loc)
}

// hoursChart calcola un grafico sulle ore registrate nel periodo: le proprie, quelle dei team che si guidano o
// quelle di tutti, come nel report ore.
func (s *Server) hoursChart(ctx context.Context, tx pgx.Tx, actor engine.Actor, spec report.ChartSpec) (*report.ChartData, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	c, err := s.Report.Clock(ctx, tx)
	if err != nil {
		return nil, err
	}
	who, err := s.Work.Scope(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	scope := report.ChartHoursScope{Who: who, Cost: actor.Has(rbac.FinanceRead)}
	if spec.Measure == report.ChartMeasureCost && !scope.Cost {
		return report.ChartFromHours(nil, spec, scope, c.Today)
	}
	period := work.TimeFilter{From: spec.PeriodStart(c.Today).Format(time.DateOnly), To: c.Today.Format(time.DateOnly)}
	list, partial, err := s.Work.HoursByActivity(ctx, tx, actor, period, work.ActivityQuery{By: spec.By,
		Cost: spec.Measure == report.ChartMeasureCost, OnEstimate: spec.Measure == report.ChartMeasureEstimate})
	if err != nil {
		return nil, err
	}
	scope.Partial = partial
	rows := make([]report.ChartHours, 0, len(list))
	for _, a := range list {
		rows = append(rows, report.ChartHours{ID: a.ElementID, Ref: a.Ref, Title: a.Title, Key: a.Key, Label: a.Label, Request: a.Request,
			Team: report.ChartOption{Key: a.TeamID, Label: a.Team}, Minutes: a.Minutes, Estimate: a.Estimate, Cents: a.Cents, Unpriced: a.Unpriced})
	}
	return report.ChartFromHours(rows, spec, scope, c.Today)
}
