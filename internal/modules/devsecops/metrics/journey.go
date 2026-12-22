package metrics

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/devboard"
)

// Il percorso di ogni servizio, e che cosa arriva a Regia dalle sue pipeline.

// JourneyStage è una tappa: un ramo, un ambiente, un'approvazione o la pubblicazione di una versione.
type JourneyStage struct {
	Kind string `json:"kind"` // branch | environment | approval | release
	Name string `json:"name"`
	// Tone: good, warn, bad; vuoto se non c'è un giudizio.
	Tone       string               `json:"tone"`
	Branch     *devboard.DevBranch  `json:"branch"`
	Cell       *devboard.MatrixCell `json:"cell"`
	Production bool                 `json:"production"`
	// Per approval e release: la versione, da quando, e se aspetta.
	Version string     `json:"version"`
	At      *time.Time `json:"at"`
	Waiting bool       `json:"waiting"`
}

// Journey è il percorso di un servizio. Declared: l'ha dichiarato la pipeline; altrimenti Regia lo ricava da
// rami, rilasci e installazioni.
type Journey struct {
	ServiceID  string               `json:"service_id"`
	Service    string               `json:"service"`
	App        *string              `json:"application"`
	Provider   string               `json:"provider"`
	Repository string               `json:"repository"`
	Team       *string              `json:"team"`
	Supplier   *string              `json:"supplier"`
	Origin     string               `json:"origin"`
	Declared   bool                 `json:"declared"`
	Stages     []JourneyStage       `json:"stages"`
	Branches   []devboard.DevBranch `json:"branches"`
}

// JourneysOf restituisce il percorso dei servizi di un'applicazione.
func (s *Service) JourneysOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, application string) ([]Journey, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	if application == "" {
		return nil, engine.InvalidValue("application", "serve un'applicazione")
	}
	fl := devboard.MatrixFilter{Application: application}
	board, _, err := s.LoadBoard(ctx, tx, actor.MemberID, fl)
	if err != nil {
		return nil, err
	}
	m, err := s.EnvMatrix(ctx, tx, actor, fl)
	if err != nil {
		return nil, err
	}
	days, err := devboard.BranchStaleDays(ctx, tx)
	if err != nil {
		return nil, err
	}
	cells := map[string]map[string]*devboard.MatrixCell{}
	for _, a := range m.Apps {
		for _, sv := range a.Services {
			cells[sv.ID] = sv.Cells
		}
	}
	out := make([]Journey, 0, len(board))
	for _, b := range board {
		rows, _, _ := b.DevBranches(s.NowUTC(), days)
		devboard.AddTemporary(b.ID, rows, m.Temporary)
		j := Journey{ServiceID: b.ID, Service: b.Name, App: b.App, Provider: b.Provider, Repository: b.Repository, Team: b.Team, Supplier: b.Supplier, Origin: b.Origin,
			Declared: len(b.Stages) > 0, Stages: []JourneyStage{}, Branches: rows}
		if j.Declared {
			j.Stages = declaredStages(b, rows, cells[b.ID])
		} else {
			j.Stages = derivedStages(b, rows, m.Envs, cells[b.ID])
		}
		out = append(out, j)
	}
	return out, nil
}

// declaredStages segue le tappe dichiarate dalla pipeline.
func declaredStages(b *devboard.BoardService, rows []devboard.DevBranch, cells map[string]*devboard.MatrixCell) []JourneyStage {
	stages := []JourneyStage{}
	for _, st := range b.Stages {
		ref := st.Ref
		if ref == "" {
			ref = st.Name
		}
		switch st.Kind {
		case "branch":
			stages = append(stages, branchStage(st.Name, ref, rows))
		case "environment":
			stages = append(stages, envStageOf(b, st.Name, ref, cells))
		default:
			stages = append(stages, gateStageOf(b, st.Kind, st.Name))
		}
	}
	return stages
}

// derivedStages ricava le tappe da rami duraturi, rilasci e ambienti dove il servizio gira.
func derivedStages(b *devboard.BoardService, rows []devboard.DevBranch, envs []devboard.EnvColumn, cells map[string]*devboard.MatrixCell) []JourneyStage {
	stages := []JourneyStage{}
	for _, r := range rows {
		if r.Lasting && r.Environment == "" {
			stages = append(stages, branchStage(r.Ref, r.Ref, rows))
		}
	}
	slices.SortStableFunc(stages, func(a, c JourneyStage) int { // dall'integrazione al principale
		d := func(x JourneyStage) int {
			if x.Branch != nil && x.Branch.Default {
				return 1
			}
			return 0
		}
		return d(a) - d(c)
	})
	if len(b.Running) == 0 && len(b.Waiting) == 0 {
		if len(b.Releases)+len(b.Candidates) > 0 {
			stages = append(stages, gateStageOf(b, "release", ""))
		}
	}
	for _, e := range envs {
		if cells[e.Name] != nil {
			stages = append(stages, envStageOf(b, e.Name, e.Name, cells))
		}
	}
	return stages
}

func branchStage(name, ref string, rows []devboard.DevBranch) JourneyStage {
	st := JourneyStage{Kind: "branch", Name: name}
	for i := range rows {
		if rows[i].Ref != ref {
			continue
		}
		st.Branch = &rows[i]
		switch rows[i].Pipeline.State {
		case devboard.PipelineFailed:
			st.Tone = "bad"
		case devboard.PipelinePassed:
			st.Tone = "good"
		}
	}
	return st
}

func envStageOf(b *devboard.BoardService, name, env string, cells map[string]*devboard.MatrixCell) JourneyStage {
	st := JourneyStage{Kind: "environment", Name: name}
	for k, c := range cells {
		if !strings.EqualFold(k, env) {
			continue
		}
		st.Cell = c
		switch {
		case c.Version == "":
		case c.ScannedAt == nil:
			st.Tone = "warn"
		case c.Critical > 0 || c.Health == "degraded":
			st.Tone = "bad"
		case c.High > 0 || c.Waiting != nil:
			st.Tone = "warn"
		default:
			st.Tone = "good"
		}
	}
	for _, r := range b.Running {
		if strings.EqualFold(r.Env, env) {
			st.Production = r.Production
		}
	}
	for _, w := range b.Waiting {
		if strings.EqualFold(w.Env, env) {
			st.Production = w.Production
		}
	}
	return st
}

// gateStageOf è un passaggio che non è un ramo né un ambiente: aspetta se c'è una versione pronta e non uscita.
func gateStageOf(b *devboard.BoardService, kind, name string) JourneyStage {
	st := JourneyStage{Kind: kind, Name: name}
	if kind == "approval" {
		for _, w := range b.Waiting {
			if w.Production {
				at := w.At.UTC()
				return JourneyStage{Kind: kind, Name: name, Tone: "warn", Version: w.Version, At: &at, Waiting: true}
			}
		}
	}
	if len(b.Candidates) > 0 {
		v := b.Candidates[0]
		at := v.At.UTC()
		st.Version, st.At, st.Waiting = v.Version, &at, v.State != "approved" || kind == "release"
		if st.Tone = "good"; st.Waiting {
			st.Tone = "warn"
		}
		return st
	}
	if r := b.LastRelease(); r != nil {
		at := r.At.UTC()
		if kind == "approval" && r.ApprovedAt != nil {
			at = r.ApprovedAt.UTC()
		}
		st.Version, st.At, st.Tone = r.Version, &at, "good"
	}
	return st
}

// Signal dice se un tipo di evento arriva: ok, missing (non arriva), none (non serve).
type Signal struct {
	State string     `json:"state"`
	At    *time.Time `json:"at"`
}

// ServiceSignals è che cosa arriva da un servizio.
type ServiceSignals struct {
	IntakeOwner   *string    `json:"intake_owner"`
	IntakeOwnerID *string    `json:"intake_owner_id"`
	First         *time.Time `json:"first_seen_at"`
	Last          *time.Time `json:"last_seen_at"`
	ServiceID     string     `json:"service_id"`
	Service       string     `json:"service"`
	Provider      string     `json:"provider"`
	Repository    string     `json:"repository"`
	AppRef        *string    `json:"application_ref"`
	App           *string    `json:"application"`
	Origin        string     `json:"origin"`
	Branches      Signal     `json:"branches"`
	Pipelines     Signal     `json:"pipelines"`
	Scans         Signal     `json:"scans"`
	Findings      Signal     `json:"findings"`
	Releases      Signal     `json:"releases"`
	Installs      Signal     `json:"installations"`
}

// SignalsOf è il quadro di ciò che arriva, per servizio. Ciò che non arriva si vede come mancante, mai come a
// posto; per il software di terze parti rami, pipeline, rilievi e rilasci non servono.
func (s *Service) SignalsOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl devboard.MatrixFilter) ([]ServiceSignals, error) {
	if !actor.Has(core.PermRead) && !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	var args []any
	scope := devboard.EnvServiceScope(fl.Team, fl.Application, fl.Origin, fl.Mine, actor.MemberID, fl.Q, &args)
	// Testuale: il perimetro (envServiceScope, envServiceFrom) si compone a runtime.
	rows, err := tx.Query(ctx, `select (select m.display_name from members m where m.id=sv.intake_owner_id and m.status='active'
      and (m.access_until is null or m.access_until>now())),sv.intake_owner_id::text,sv.first_seen_at,sv.last_seen_at, sv.id::text, sv.name, coalesce(sv.provider, ''), coalesce(sv.repository, ''), ae.ref, ae.title, coalesce(a.origin, 'internal'),
			(select max(b.received_at) from branches b where b.service_id = sv.id and b.source <> 'seen'),
			greatest((select max(c.at) from check_runs c where c.service_id = sv.id), (select max(c.at) from check_runs_active c where c.service_id = sv.id)),
			(select max(r.scanned_at) from vuln_reports r where r.service_id = sv.id),
			(select max(c.scanned_at) from code_scans c where c.service_id = sv.id),
			greatest((select max(r.released_at) from releases r where r.service_id = sv.id), (select max(c.at) from release_candidates c where c.service_id = sv.id)),
			greatest((select max(i.signal_at) from installations i where i.service_id = sv.id), (select max(d.started_at) from deployments d where d.service_id = sv.id))`+devboard.EnvServiceFrom+`
		where `+scope+` order by lower(ae.title) nulls last, lower(sv.name)`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ServiceSignals, error) {
		var x ServiceSignals
		err := r.Scan(&x.IntakeOwner, &x.IntakeOwnerID, &x.First, &x.Last, &x.ServiceID, &x.Service, &x.Provider, &x.Repository, &x.AppRef, &x.App, &x.Origin,
			&x.Branches.At, &x.Pipelines.At, &x.Scans.At, &x.Findings.At, &x.Releases.At, &x.Installs.At)
		for _, g := range []struct {
			s    *Signal
			ours bool
		}{{&x.Branches, true}, {&x.Pipelines, true}, {&x.Scans, false}, {&x.Findings, true}, {&x.Releases, true}, {&x.Installs, false}} {
			switch {
			case g.s.At != nil:
				g.s.State = "ok"
			case g.ours && x.Origin == "third_party":
				g.s.State = "none"
			default:
				g.s.State = "missing"
			}
		}
		return x, err
	})
}
