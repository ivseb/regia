package testmgmt

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// PlanFilter filtra il piano dei test di uno spazio.
type PlanFilter struct {
	Space  string
	Folder string // id della cartella; "none" = senza cartella; "" = tutte
	Deep   bool   // con le sottocartelle
	Q      string
	Kind   string
	State  string // categoria: todo, in_progress, done, cancelled; "" = tutte tranne le obsolete
	Limit  int
	Offset int
}

// Plan è il piano dei test di uno spazio: cartelle e casi.
type Plan struct {
	Space   SpaceInfo   `json:"space"`
	Folders []Folder    `json:"folders"`
	Items   []CaseBrief `json:"items"`
	Total   int         `json:"total"`
	Can     Can         `json:"can"`
}

// Plan restituisce il piano dei test di uno spazio.
func (s *Service) Plan(ctx context.Context, tx pgx.Tx, actor engine.Actor, f PlanFilter) (*Plan, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	if err := requireReady(ctx, tx); err != nil {
		return nil, err
	}
	sp, _, err := s.spaceOf(ctx, tx, actor, f.Space)
	if err != nil {
		return nil, err
	}
	p := &Plan{Space: sp, Items: []CaseBrief{}, Can: can(actor)}
	p.Can.Write = sp.Write
	if p.Folders, err = s.folders(ctx, tx, sp.ID); err != nil {
		return nil, err
	}
	// Casi dello spazio (per «Tutti i casi» e, tolti quelli nelle cartelle, «Senza cartella»).
	if err := tx.QueryRow(ctx, `select count(*) from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		where e.space_id = $1 and t.key = $2 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.number is not null`, sp.ID, CaseType).Scan(&p.Space.Cases); err != nil {
		return nil, err
	}
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 200
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	where := []string{"e.space_id = $1", "t.key = $2", "e.deleted_at is null", "e.number is not null"}
	args := []any{sp.ID, CaseType}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "$?", "$"+itoa(len(args))))
	}
	switch {
	case f.Folder == "none":
		where = append(where, "x.folder_id is null")
	case f.Folder != "" && f.Deep:
		add(`x.folder_id in (with recursive down as (select id from test_folders where id::text = $?
			union all select c.id from test_folders c join down on c.parent_id = down.id) select id from down)`, f.Folder)
	case f.Folder != "":
		add("x.folder_id::text = $?", f.Folder)
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		add("(e.title ilike '%' || $? || '%' or (sp.key || '-' || e.number) = upper($?) or x.automation_key ilike '%' || $? || '%')", q)
	}
	if f.Kind != "" {
		add("coalesce(x.kind, 'manual') = $?", f.Kind)
	}
	if f.State != "" {
		add("coalesce(o.category, '') = $?", f.State)
	} else {
		where = append(where, "coalesce(o.category, '') <> 'cancelled'")
	}
	from := ` from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join ext_test_case x on x.tenant_id = e.tenant_id and x.element_id = e.id
		left join elements a on a.tenant_id = x.tenant_id and a.id = x.application_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
		left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
		where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and ` + strings.Join(where, " and ")
	if err := tx.QueryRow(ctx, "select count(*)"+from, args...).Scan(&p.Total); err != nil {
		return nil, err
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := tx.Query(ctx, `select e.id, sp.key || '-' || e.number, e.title, coalesce(o.name, ''), coalesce(o.category, ''),
			coalesce(x.kind, 'manual'), x.folder_id, coalesce(jsonb_array_length(x.steps), 0), e.visibility_limited,
			a.id::text, sa.key || '-' || a.number, a.title,
			(select count(*) from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id where rt.key = 'verifies' and r.source_id = e.id)`+
		from+` order by e.number limit $`+itoa(len(args)-1)+` offset $`+itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	type row struct {
		c       CaseBrief
		limited bool
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		var appID, appKey, appTitle *string
		err := r.Scan(&x.c.ID, &x.c.Key, &x.c.Title, &x.c.State, &x.c.StateCategory, &x.c.Kind, &x.c.FolderID, &x.c.Steps, &x.limited,
			&appID, &appKey, &appTitle, &x.c.Covers)
		if appID != nil {
			x.c.Application = &Ref{ID: *appID, Key: deref(appKey), Title: deref(appTitle)}
		}
		return x, err
	})
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, x := range all {
		if x.limited {
			ok, err := s.eng.CanRead(ctx, tx, actor, x.c.ID)
			if err != nil {
				return nil, err
			}
			if !ok {
				p.Total--
				continue
			}
		}
		p.Items = append(p.Items, x.c)
		ids = append(ids, x.c.ID)
	}
	last, err := lastOutcomes(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for i := range p.Items {
		if o, ok := last[p.Items[i].ID]; ok {
			p.Items[i].LastOutcome, p.Items[i].LastRunAt = &o.status, o.at
		}
	}
	return p, nil
}

func itoa(n int) string { return strconv.Itoa(n) }

// outcome è l'ultimo esito di un caso.
type outcome struct {
	status string
	at     *string
}

// lastOutcomes: l'ultimo esito concluso di ogni caso, in qualunque ciclo (nativo o importato).
func lastOutcomes(ctx context.Context, tx pgx.Tx, ids []string) (map[string]outcome, error) {
	out := map[string]outcome{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `select distinct on (r.test_case_id) r.test_case_id::text, r.status, r.executed_at
		from test_runs r where r.test_case_id = any($1::uuid[]) and r.executed_at is not null
			and (r.origin <> 'native' or r.completed_at is not null)
		order by r.test_case_id, r.executed_at desc`, ids)
	if err != nil {
		return nil, err
	}
	var id, status string
	var at time.Time
	_, err = pgx.ForEachRow(rows, []any{&id, &status, &at}, func() error {
		x := at.Format(time.RFC3339)
		out[id] = outcome{status: status, at: &x}
		return nil
	})
	return out, err
}

// Coverage sono i casi che verificano un elemento (per un'epic anche quelli delle sue story).
type Coverage struct {
	Element Cover         `json:"element"`
	Cases   []CoveredCase `json:"cases"`
	Summary struct {
		Cases  int `json:"cases"`
		Passed int `json:"passed"`
		Failed int `json:"failed"`
		NotRun int `json:"not_run"`
	} `json:"summary"`
	Can Can `json:"can"`
}

// CoveredCase è un caso nella copertura, con l'elemento che verifica.
type CoveredCase struct {
	CaseBrief
	Via *Cover `json:"via"` // la story figlia, per la copertura di un'epic
}

// CoverageOf restituisce la copertura dei test di un elemento.
func (s *Service) CoverageOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Coverage, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	cv := &Coverage{Element: Cover{ID: el.ID, Key: el.Key, Title: el.Title, Type: el.TypeKey, TypeName: el.TypeName, State: el.State, StateCategory: el.StateCategory},
		Cases: []CoveredCase{}, Can: can(actor)}
	if ok, err := isReady(ctx, tx); err != nil || !ok {
		return cv, err
	}
	// Il caso è collegato all'elemento o a un suo figlio diretto (story di un'epic).
	rows, err := tx.Query(ctx, `select c.id, sc.key || '-' || c.number, c.title, coalesce(o.name, ''), coalesce(o.category, ''),
			coalesce(x.kind, 'manual'), x.folder_id, coalesce(jsonb_array_length(x.steps), 0),
			case when t.id = $1 then null else t.id::text end, st.key || '-' || t.number, t.title
		from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $2
		join elements t on t.tenant_id = r.tenant_id and t.id = r.target_id and t.deleted_at is null and (t.confidential_root_id is null or conf_viewer_ok(t.confidential_root_id))
		join spaces st on st.tenant_id = t.tenant_id and st.id = t.space_id
		join elements c on c.tenant_id = r.tenant_id and c.id = r.source_id and c.deleted_at is null and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id)) and c.number is not null
		join spaces sc on sc.tenant_id = c.tenant_id and sc.id = c.space_id
		left join options o on o.tenant_id = c.tenant_id and o.id = c.state_id
		left join ext_test_case x on x.tenant_id = c.tenant_id and x.element_id = c.id
		where (t.id = $1 or t.parent_id = $1) and coalesce(o.category, '') <> 'cancelled'
		order by sc.key, c.number limit 500`, el.ID, RelVerifies)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (CoveredCase, error) {
		var x CoveredCase
		var viaID, viaKey, viaTitle *string
		err := r.Scan(&x.ID, &x.Key, &x.Title, &x.State, &x.StateCategory, &x.Kind, &x.FolderID, &x.Steps, &viaID, &viaKey, &viaTitle)
		if viaID != nil {
			x.Via = &Cover{ID: *viaID, Key: deref(viaKey), Title: deref(viaTitle)}
		}
		return x, err
	})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	ids := []string{}
	for _, x := range all {
		if seen[x.ID] {
			continue
		}
		ok, err := s.eng.CanRead(ctx, tx, actor, x.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		seen[x.ID] = true
		cv.Cases = append(cv.Cases, x)
		ids = append(ids, x.ID)
	}
	last, err := lastOutcomes(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for i := range cv.Cases {
		c := &cv.Cases[i]
		if o, ok := last[c.ID]; ok {
			c.LastOutcome, c.LastRunAt = &o.status, o.at
		}
		cv.Summary.Cases++
		switch {
		case c.LastOutcome == nil:
			cv.Summary.NotRun++
		case *c.LastOutcome == "passed":
			cv.Summary.Passed++
		case *c.LastOutcome == "failed" || *c.LastOutcome == "blocked":
			cv.Summary.Failed++
		default:
			cv.Summary.NotRun++
		}
	}
	return cv, nil
}
