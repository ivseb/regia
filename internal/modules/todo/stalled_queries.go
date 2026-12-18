package todo

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

func JoinNames(n []string) string {
	s := ""
	for i, x := range n {
		if i > 0 {
			s += ", "
		}
		s += x
	}
	return s
}

// GroupCycles: i cicli di test aperti con casi ancora da eseguire assegnati ai colleghi dei miei gruppi o a
// nessuno, quando nessuno è assegnato a me (altrimenti il ciclo è già tra i miei casi). Per chi esegue i test: ha il
// ruolo «Tester», oppure gliene hanno già assegnato uno.
func GroupCycles(ctx context.Context, tx pgx.Tx, actor engine.Actor, mine []string) ([]Item, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select s.id::text, s.name, count(*)::int, coalesce(array_agg(distinct m.display_name order by m.display_name) filter (where m.id is not null), '{}')
		from test_sets s
		join test_set_items i on i.tenant_id = s.tenant_id and i.test_set_id = s.id
		left join members m on m.tenant_id = i.tenant_id and m.id = i.assignee_id
		where s.origin = 'native' and s.status = 'open' and i.status in ('no_run', 'not_completed', 'blocked')
		  and i.assignee_id is distinct from $1::uuid and not (s.id::text = any($2))
		  and (exists (select 1 from test_set_items x where x.assignee_id = $1)
		    or exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
		      where ro.key = 'tester' and (ra.member_id = $1 or ra.group_id in (select member_groups($1)))))
		  and (i.assignee_id is null or exists (select 1 from group_members gm where gm.member_id = i.assignee_id and gm.group_id in (select member_groups($1))))
		group by s.id, s.name, s.starts_on order by s.starts_on nulls last, s.name limit 20`, actor.MemberID, mine)
	if err != nil {
		return nil, err
	}
	var out []Item
	var (
		id, name string
		n        int
		who      []string
	)
	_, err = pgx.ForEachRow(rows, []any{&id, &name, &n, &who}, func() error {
		out = append(out, Item{Kind: "test_cycle", ID: id, Title: name, ContextID: id, Note: strconv.Itoa(n), Assignee: JoinNames(who)})
		return nil
	})
	return out, err
}

// StalledGate è il cancello di fase che si può chiedere, con il progetto a cui appartiene.
type StalledGate struct {
	Item      Item
	ProjectID string
}

// StalledGates legge i cancelli della fase corrente che si possono chiedere e non sono stati chiesti, sui progetti
// di cui il membro è project manager. Vale solo se il progetto è fermo davvero: il lavoro della fase è finito
// e i documenti richiesti sono approvati (una fase a metà non è «ferma»), oppure il cancello è stato respinto.
// La nota «to_ask» le distingue dalle approvazioni aperte; State è la fase.
func StalledGates(ctx context.Context, tx pgx.Tx, memberID string) ([]StalledGate, error) {
	rows, err := tx.Query(ctx, `select ph.id::text, p.id::text, p.ref, p.title, ph.name
		from plan_phases ph
		join elements p on p.tenant_id = ph.tenant_id and p.id = ph.project_id and p.deleted_at is null and p.resolved_at is null
			and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
		join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id and t.key = 'project'
		where ph.gate_enabled and ph.gate_status in ('open', 'rejected')
		  and ph.ordinal = (select min(x.ordinal) from plan_phases x where x.project_id = p.id and x.gate_enabled and x.gate_status <> 'approved')
		  and exists (select 1 from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
			where sh.element_id = p.id and (sh.member_id = $1 or sh.group_id in (select member_groups($1))))
		  and (ph.gate_status = 'rejected' or exists (select 1 from ext_deliverable dl where dl.plan_phase_id = ph.id and dl.internal and not dl.no_longer_required)
			or exists (select 1 from ext_work_package w where w.phase_id = ph.id))
		  and not exists (select 1 from (select element_id, phase_id from ext_work_package union all select element_id, phase_id from ext_milestone) v
			join elements e on e.id = v.element_id and e.deleted_at is null join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
			where v.phase_id = ph.id and o.category not in ('done', 'cancelled'))
		order by p.ref limit 20`, memberID)
	if err != nil {
		return nil, err
	}
	out := []StalledGate{}
	var id, project, ref, title, phase string
	_, err = pgx.ForEachRow(rows, []any{&id, &project, &ref, &title, &phase}, func() error {
		out = append(out, StalledGate{
			Item:      Item{Kind: "project_stalled", ID: id, Key: ref, Title: title, Context: title, ContextKey: ref, State: phase, Note: "to_ask"},
			ProjectID: project,
		})
		return nil
	})
	return out, err
}

// PlannedReleaseCounts conta i rilasci pianificati e, tra questi, quelli con la data prevista già passata.
func PlannedReleaseCounts(ctx context.Context, tx pgx.Tx) (planned, late int, err error) {
	err = tx.QueryRow(ctx, `select count(*)::int, count(*) filter (where planned_for < current_date)::int
		from release_plans where status = 'planned'`).Scan(&planned, &late)
	return planned, late, err
}

// BornEpic è un epic nato da un work package, con la board su cui sta.
type BornEpic struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Board string `json:"board"`
}

// BornEpics legge gli epic indicati con la board su cui stanno, i più recenti per primi, escludendo
// quelli riservati che chi legge non può vedere.
func BornEpics(ctx context.Context, tx pgx.Tx, ids []string) ([]BornEpic, error) {
	rows, err := tx.Query(ctx, `select e.ref, e.title, s.name from elements e
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		where e.id = any($1::uuid[]) and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		order by e.created_at desc`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[BornEpic])
}
