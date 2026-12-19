package testmgmt

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
)

type Preparation struct {
	Program     string `json:"program"`
	Application string `json:"application"`
	Project     string `json:"project"`
	Tester      string `json:"tester"`
	Version     string `json:"version"`
	Environment string `json:"environment"`
	Title       string `json:"title"`
	Steps       []Step `json:"steps"`
	Reuse       string `json:"reuse"`
}

type Candidate struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type PreparedCycle struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Status  string `json:"status"`
	Ready   bool   `json:"ready"`
}
type Mandate struct {
	Program Candidate       `json:"program"`
	App     Candidate       `json:"application"`
	Project Candidate       `json:"project"`
	Signer  Candidate       `json:"signer"`
	Testers []Candidate     `json:"testers"`
	Cycles  []PreparedCycle `json:"cycles"`
	Space   string          `json:"-"`
}

// La preparazione è un incarico su una sola applicazione. Il portale usa il titolo
// condiviso del progetto. Ogni richiesta ripete gli stessi controlli della lista.
const delegationScope = `with scope as (
 select distinct w.id program,w.name,app.id application,app.title,pr.id project,
 coalesce(nullif(p.headline,''),pr.title) project_name,sp.key space,sp.id space_id,w.manager_id as owner_id,o.display_name
 from program_applications x join org_units w on w.id=x.program_id
 join members o on o.id=w.manager_id and o.status='active' and (o.access_until is null or o.access_until>now())
 join members actor on actor.id=x.planner_id and actor.member_type<>'supplier'
 join org_units t on t.id=x.team_id and not t.archived
 join spaces sp on sp.id=t.space_id and not sp.archived and coalesce(sp.settings->>'access','')<>'restricted'
 join elements app on app.id=x.application_id and app.deleted_at is null and app.confidential_root_id is null
 join program_publications p on p.program_id=w.id or exists(select from program_participants ap where ap.element_id=p.element_id and ap.program_id=w.id)
 join elements pr on pr.id=p.element_id and pr.deleted_at is null and pr.confidential_root_id is null
 join element_types et on et.id=pr.type_id and et.key='project'
 join spaces ps on ps.id=pr.space_id and not ps.archived and coalesce(ps.settings->>'access','')<>'restricted'
 where x.planner_id=$1 and o.id<>$1 and exists(select from program_duties($1) a
 where a.program_id=w.id and a.duty in ('business','test','coordinate'))
 and (actor.member_type='standard' or p.published)
) `

func Mandates(ctx context.Context, tx pgx.Tx, a engine.Actor) ([]Mandate, error) {
	rows, err := tx.Query(ctx, delegationScope+`select s.program,s.name,s.application,s.title,s.project,s.project_name,s.space,s.owner_id,s.display_name,
 coalesce((select jsonb_agg(z order by z->>'name') from (select jsonb_build_object('id',m.id,'name',m.display_name) z from members m
 where m.member_type<>'supplier' and exists(select from program_duties(m.id) d where d.program_id=s.program and d.duty in ('business','test','coordinate'))
  ) names),'[]'::jsonb),
 coalesce((select jsonb_agg(jsonb_build_object('id',c.id,'name',c.name,'version',c.release,'status',c.acceptance_status,
 'ready',c.status='open' and c.acceptance_status in ('none','rejected') and exists(select from test_set_items i where i.test_set_id=c.id)
 and not exists(select from test_set_items i where i.test_set_id=c.id and i.status not in ('passed','na'))) order by c.updated_at desc)
 from test_sets c join acceptance_plans p on p.anchor_id=c.id and p.delegated
 join acceptance_targets t on t.anchor_id=c.id and t.program_id=s.program and t.signer_id=s.owner_id
 where c.application_element_id=s.application and c.project_element_id=s.project and c.created_by=$1
 and not exists(select from test_set_items it join elements tc on tc.id=it.test_case_id
 where it.test_set_id=c.id and (tc.space_id<>s.space_id or tc.created_by is distinct from $1 or tc.deleted_at is not null or tc.confidential_root_id is not null))
 ), '[]'::jsonb)
 from scope s order by s.name,s.title,s.project_name`, a.MemberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Mandate, error) {
		var m Mandate
		err := row.Scan(&m.Program.ID, &m.Program.Name, &m.App.ID, &m.App.Name, &m.Project.ID, &m.Project.Name, &m.Space, &m.Signer.ID, &m.Signer.Name, &m.Testers, &m.Cycles)
		return m, err
	})
}

// Il motore riceve i permessi solo dopo aver identificato un progetto pubblicato,
// lo spazio del team e il destinatario. Nessun permesso viene salvato sulla persona.
func plannerActor(a engine.Actor) engine.Actor {
	a.Permissions = append(slices.Clone(a.Permissions), PermWrite, "element.read", "element.write")
	return a
}

func (s *Service) Prepare(ctx context.Context, tx pgx.Tx, a engine.Actor, in Preparation) (string, error) {
	mandates, err := Mandates(ctx, tx, a)
	if err != nil {
		return "", err
	}
	for _, m := range mandates {
		if m.App.ID != in.Application || m.Project.ID != in.Project || m.Program.ID != in.Program {
			continue
		}
		if !slices.ContainsFunc(m.Testers, func(t Candidate) bool { return t.ID == in.Tester }) {
			return "", engine.ErrForbidden
		}
		if strings.TrimSpace(in.Version) == "" || strings.TrimSpace(in.Environment) == "" || strings.TrimSpace(in.Title) == "" {
			return "", planError(ctx)
		}
		return s.prepareCycle(ctx, tx, plannerActor(a), m, in)
	}
	return "", engine.ErrForbidden
}

func (s *Service) prepareCycle(ctx context.Context, tx pgx.Tx, a engine.Actor, m Mandate, in Preparation) (string, error) {
	items := PlanInput{Assignee: in.Tester}
	if in.Reuse != "" {
		if !slices.ContainsFunc(m.Cycles, func(c PreparedCycle) bool { return c.ID == in.Reuse }) {
			return "", engine.ErrForbidden
		}
		items.FromCycle = in.Reuse
	} else {
		if len(in.Steps) == 0 {
			return "", planError(ctx)
		}
		c, err := s.CreateCase(ctx, tx, a, CaseInput{Title: in.Title, Space: m.Space, Application: in.Application, Verifies: []string{in.Project}, Steps: in.Steps})
		if err != nil {
			return "", err
		}
		items.Cases = []string{c.ID}
	}
	kind := KindAcceptance
	v, err := s.CreateCycle(ctx, tx, a, CycleInput{Name: &in.Title, Kind: &kind, Version: &in.Version, Environment: &in.Environment, Project: &in.Project, Application: &in.Application})
	if err != nil {
		return "", err
	}
	result, err := s.AddItems(ctx, tx, a, v.ID, items)
	if err != nil {
		return "", err
	}
	if result["added"] < 1 {
		return "", planError(ctx)
	}
	p := AcceptancePlan{Targets: []Target{{Program: in.Program, Cycle: v.ID, Mandatory: true, Signer: m.Signer.ID}}}
	if err = s.SavePlan(ctx, tx, a, v.ID, p); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, "update acceptance_plans set delegated=true where anchor_id=$1", v.ID); err != nil {
		return "", err
	}
	if in.Tester != a.MemberID {
		_, err = notify.EmitDirect(ctx, tx, notify.KindProgram, []string{in.Tester}, map[string]any{"_test": v.ID})
	}
	return v.ID, err
}

func (s *Service) SubmitPrepared(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) error {
	mandates, err := Mandates(ctx, tx, a)
	if err != nil {
		return err
	}
	for _, m := range mandates {
		for _, c := range m.Cycles {
			if c.ID != id {
				continue
			}
			if !c.Ready {
				return planError(ctx)
			}
			_, err = s.RequestAcceptance(ctx, tx, plannerActor(a), id)
			return err
		}
	}
	return engine.ErrForbidden
}
