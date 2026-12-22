package devboard

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/vulns"
)

// EnvSecurity è la sicurezza per ambiente: team × ambiente e il riepilogo di ogni ambiente.
type EnvSecurity struct {
	Envs    []EnvColumn    `json:"envs"`
	Teams   []EnvTeamRow   `json:"teams"`
	Summary []EnvSummary   `json:"summary"`
	Never   []NeverScanned `json:"never_analyzed"`
}

// EnvTeamRow è una riga della mappa di calore. TeamID vuoto: senza team.
type EnvTeamRow struct {
	TeamID string                 `json:"team_id"`
	Team   string                 `json:"team"`
	Cells  map[string]EnvSevCount `json:"cells"`
}

// EnvSevCount sono le critiche e le alte da correggere.
type EnvSevCount struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
}

// EnvSummary riassume un ambiente: CVE da correggere, sfruttate (KEV), critiche correggibili ed
// eccezioni in vigore sulle versioni che ci girano.
type EnvSummary struct {
	Name            string `json:"name"`
	Production      bool   `json:"production"`
	Critical        int    `json:"critical"`
	High            int    `json:"high"`
	KEV             int    `json:"kev"`
	FixableCritical int    `json:"fixable_critical"`
	Exceptions      int    `json:"exceptions"`
	Versions        int    `json:"versions"`
	NeverAnalyzed   int    `json:"never_analyzed"`
}

// NeverScanned è una versione che gira senza nessuna analisi.
type NeverScanned struct {
	Environment string    `json:"environment"`
	ServiceID   string    `json:"service_id"`
	Service     string    `json:"service"`
	Version     string    `json:"version"`
	Since       time.Time `json:"since"`
}

// EnvSecurity calcola la vista «Per ambiente». Valgono i filtri del cruscotto (team,
// applicazione, gravità, testo); l'ambiente no, perché li mostra tutti.
func (s *Service) EnvSecurity(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl vulns.VulnFilter) (*EnvSecurity, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	fl.Env = ""
	where, args := fl.Where(1, actor.MemberID, true, s.NowUTC(), 0)
	out := &EnvSecurity{Envs: []EnvColumn{}, Teams: []EnvTeamRow{}, Summary: []EnvSummary{}, Never: []NeverScanned{}}
	if err := envSecurityTeams(ctx, tx, where, args, out); err != nil {
		return nil, err
	}
	// Il riepilogo per ambiente, sulle stesse vulnerabilità.
	byEnv, err := envSecuritySummary(ctx, tx, where, args)
	if err != nil {
		return nil, err
	}
	// Gli ambienti, le versioni che ci girano e quelle mai analizzate, per i servizi del filtro.
	if err := envSecurityRunning(ctx, tx, fl, byEnv, out); err != nil {
		return nil, err
	}
	for _, e := range out.Envs {
		out.Summary = append(out.Summary, byEnv[e.Name])
	}
	slices.SortFunc(out.Teams, func(a, b EnvTeamRow) int {
		if (a.TeamID == "") != (b.TeamID == "") {
			if a.TeamID == "" {
				return 1
			}
			return -1
		}
		return strings.Compare(strings.ToLower(a.Team), strings.ToLower(b.Team))
	})
	return out, nil
}

// envSecurityTeams riempie le righe per team: vulnerabilità critiche e alte di ogni ambiente.
func envSecurityTeams(ctx context.Context, tx pgx.Tx, where string, args []any, out *EnvSecurity) error {
	// Testuale: il filtro dei servizi (envServiceScope, envServiceFrom) e le condizioni sulle vulnerabilità (countSev, envOpenCond) si compongono a runtime.
	rows, err := tx.Query(ctx, `
		with er as (`+vulns.EnvReportsSQL("")+`)
		select coalesce(f.team_id::text, ''), coalesce(t.name, ''), er.name,
			`+vulns.CountSev("critical", vulns.EnvOpenCond)+`,
			`+vulns.CountSev("high", vulns.EnvOpenCond)+`
		`+vulns.VulnFrom+`
		join vuln_report_findings l on l.finding_id = f.id
		join er on er.report_id = l.report_id
		where `+where+`
		group by 1, 2, 3`, args...)
	if err != nil {
		return err
	}
	teamAt := map[string]int{}
	var tid, tname, env string
	var sc EnvSevCount
	_, err = pgx.ForEachRow(rows, []any{&tid, &tname, &env, &sc.Critical, &sc.High}, func() error {
		if sc.Critical+sc.High == 0 {
			return nil
		}
		i, ok := teamAt[tid]
		if !ok {
			out.Teams = append(out.Teams, EnvTeamRow{TeamID: tid, Team: tname, Cells: map[string]EnvSevCount{}})
			i = len(out.Teams) - 1
			teamAt[tid] = i
		}
		out.Teams[i].Cells[env] = sc
		return nil
	})
	return err
}

// envSecuritySummary conta, per ambiente, le vulnerabilità del riepilogo sulle stesse analisi delle righe per team.
func envSecuritySummary(ctx context.Context, tx pgx.Tx, where string, args []any) (map[string]EnvSummary, error) {
	var env string
	// Testuale: il filtro dei servizi (envServiceScope, envServiceFrom) e le condizioni sulle vulnerabilità (countSev, envOpenCond) si compongono a runtime.
	rows, err := tx.Query(ctx, `
		with er as (`+vulns.EnvReportsSQL("")+`)
		select er.name,
			`+vulns.CountSev("critical", vulns.EnvOpenCond)+`,
			`+vulns.CountSev("high", vulns.EnvOpenCond)+`,
			`+vulns.CountVulns(`f.kev and `+vulns.EnvOpenCond)+`,
			`+vulns.CountSev("critical", `f.fixed_in is not null and `+vulns.EnvOpenCond)+`,
			`+vulns.CountVulns(`f.stage = 'exception'`)+`
		`+vulns.VulnFrom+`
		join vuln_report_findings l on l.finding_id = f.id
		join er on er.report_id = l.report_id
		where `+where+`
		group by 1`, args...)
	if err != nil {
		return nil, err
	}
	byEnv := map[string]EnvSummary{}
	var es EnvSummary
	_, err = pgx.ForEachRow(rows, []any{&env, &es.Critical, &es.High, &es.KEV, &es.FixableCritical, &es.Exceptions}, func() error {
		byEnv[env] = es
		return nil
	})
	if err != nil {
		return nil, err
	}
	return byEnv, nil
}

// envSecurityRunning elenca gli ambienti, le versioni che ci girano e quelle mai analizzate, per i servizi del filtro.
func envSecurityRunning(ctx context.Context, tx pgx.Tx, fl vulns.VulnFilter, byEnv map[string]EnvSummary, out *EnvSecurity) error {
	var env string
	var sargs []any
	scope := EnvServiceScope(fl.Team, fl.Application, fl.Origin, false, "", "", &sargs)
	// Testuale: il filtro dei servizi (envServiceScope, envServiceFrom) e le condizioni sulle vulnerabilità (countSev, envOpenCond) si compongono a runtime.
	rows, err := tx.Query(ctx, `
		with run as (`+vulns.EnvRunningSQL("d.service_id in (select sv.id"+EnvServiceFrom+" where "+scope+")")+`)
		select run.name, run.is_production, run.service_id::text, sv.name, run.version, run.started_at,
			exists (select 1 from vuln_reports r where r.service_id = run.service_id and lower(r.version) = lower(run.version))
		from run join services sv on sv.id = run.service_id
		order by run.ordinal, run.name, sv.name`, sargs...)
	if err != nil {
		return err
	}
	var prod, analyzed bool
	var n NeverScanned
	_, err = pgx.ForEachRow(rows, []any{&env, &prod, &n.ServiceID, &n.Service, &n.Version, &n.Since, &analyzed}, func() error {
		if !slices.ContainsFunc(out.Envs, func(e EnvColumn) bool { return e.Name == env }) {
			out.Envs = append(out.Envs, EnvColumn{Name: env, Production: prod})
		}
		sum := byEnv[env]
		sum.Name, sum.Production = env, prod
		sum.Versions++
		if !analyzed {
			sum.NeverAnalyzed++
			n.Environment = env
			out.Never = append(out.Never, n)
		}
		byEnv[env] = sum
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}
