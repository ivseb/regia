package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Un ciclo è un test set di origine «native» delle tabelle generiche (0120, 0126): ha
// applicazione, versione (colonna release), ambiente e numero di change, come i test set letti
// da ALM. I test set di origine «import» (migrazione da ALM) si vedono come cicli chiusi.

// Stati del ciclo.
const (
	CycleOpen   = "open"
	CycleClosed = "closed"
	maxItems    = 2000
)

// Counts sono i casi pianificati del ciclo per stato attuale.
type Counts struct {
	Planned      int `json:"planned"`
	Passed       int `json:"passed"`
	Failed       int `json:"failed"`
	Blocked      int `json:"blocked"`
	NotCompleted int `json:"not_completed"`
	NoRun        int `json:"no_run"`
	NA           int `json:"na"`
}

const countsCols = `count(i.id), count(i.id) filter (where i.status = 'passed'), count(i.id) filter (where i.status = 'failed'),
	count(i.id) filter (where i.status = 'blocked'), count(i.id) filter (where i.status = 'not_completed'),
	count(i.id) filter (where i.status = 'no_run'), count(i.id) filter (where i.status = 'na')`

func (c *Counts) dest() []any {
	return []any{&c.Planned, &c.Passed, &c.Failed, &c.Blocked, &c.NotCompleted, &c.NoRun, &c.NA}
}

// CycleBrief è un ciclo in un elenco.
type CycleBrief struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Origin       string  `json:"origin"`
	Status       string  `json:"status"`
	Application  *Ref    `json:"application"`
	Version      string  `json:"version"`
	Environment  string  `json:"environment"`
	ChangeNumber string  `json:"change_number"`
	StartsOn     *string `json:"starts_on"`
	EndsOn       *string `json:"ends_on"`
	Counts       Counts  `json:"counts"`
	Mine         int     `json:"mine"` // casi assegnati all'attore e non ancora eseguiti
	// Tipo del ciclo (sistema, accettazione…): nullo per i cicli importati e per quelli di prima.
	Kind    *string `json:"kind"`
	Project *Ref    `json:"project"`
	// AcceptanceStatus: none, requested, signed, rejected (solo i cicli di accettazione lo usano).
	AcceptanceStatus string `json:"acceptance_status"`
}

// CycleFilter filtra l'elenco dei cicli.
type CycleFilter struct {
	Application string
	Status      string // open, closed, "" = tutti
	Mine        bool
	Q           string
	Kind        string // tipo del ciclo; «none» = senza tipo
	Project     string // chiave o id del progetto
}

const cycleCols = `s.id, s.name, s.origin, s.status, a.id::text, a.ref, a.title, s.release, s.environment, s.change_number,
	s.starts_on, s.ends_on, s.cycle_kind, s.project_element_id::text, pj.ref, pj.title, s.acceptance_status`

const cycleFrom = ` from test_sets s
	left join elements pj on pj.tenant_id = s.tenant_id and pj.id = s.project_element_id and pj.deleted_at is null and (pj.confidential_root_id is null or conf_viewer_ok(pj.confidential_root_id))
	left join elements a on a.tenant_id = s.tenant_id and a.id = s.application_element_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
	left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id`

func scanCycle(row pgx.Row, extra ...any) (CycleBrief, error) {
	var c CycleBrief
	var appID, appKey, appTitle *string
	var starts, ends *time.Time
	var projID, projKey, projTitle *string
	dest := append([]any{&c.ID, &c.Name, &c.Origin, &c.Status, &appID, &appKey, &appTitle, &c.Version, &c.Environment, &c.ChangeNumber, &starts, &ends,
		&c.Kind, &projID, &projKey, &projTitle, &c.AcceptanceStatus}, extra...)
	if err := row.Scan(dest...); err != nil {
		return c, err
	}
	if projID != nil && projKey != nil {
		c.Project = &Ref{ID: *projID, Key: *projKey, Title: sqlval.Deref(projTitle)}
	}
	if appID != nil {
		c.Application = &Ref{ID: *appID, Key: sqlval.Deref(appKey), Title: sqlval.Deref(appTitle)}
	}
	c.StartsOn, c.EndsOn = day(starts), day(ends)
	if c.Origin == "import" {
		c.Status = CycleClosed
	}
	return c, nil
}

func day(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}

// Cycles elenca i cicli nativi e importati, dai più recenti.
func (s *Service) Cycles(ctx context.Context, tx pgx.Tx, actor engine.Actor, f CycleFilter) ([]CycleBrief, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	where := []string{"s.origin in ('native', 'import')"}
	args := []any{sqlval.Nullable(actor.MemberID)}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "$?", "$"+itoa(len(args))))
	}
	if f.Application != "" {
		add("(a.id::text = $? or a.id = element_ref_id($?))", f.Application)
	}
	switch f.Status {
	case CycleOpen:
		where = append(where, "s.origin = 'native' and s.status = 'open'")
	case CycleClosed:
		where = append(where, "(s.origin = 'import' or s.status = 'closed')")
	}
	if f.Kind == "none" {
		where = append(where, "s.cycle_kind is null")
	} else if f.Kind != "" {
		add("s.cycle_kind = $?", f.Kind)
	}
	if f.Project != "" {
		add("(s.project_element_id::text = $? or s.project_element_id = element_ref_id($?))", f.Project)
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		add("(s.name ilike '%' || $? || '%' or s.change_number = upper($?) or s.release ilike '%' || $? || '%')", q)
	}
	if f.Mine {
		where = append(where, "exists (select 1 from test_set_items m where m.test_set_id = s.id and m.assignee_id = $1)")
	}
	rows, err := tx.Query(ctx, `select `+cycleCols+`, `+countsCols+`,
			count(i.id) filter (where i.assignee_id = $1 and i.status in ('no_run', 'not_completed'))`+cycleFrom+`
		left join test_set_items i on i.tenant_id = s.tenant_id and i.test_set_id = s.id
		where `+strings.Join(where, " and ")+`
		group by s.tenant_id, s.id, a.tenant_id, a.id, sa.tenant_id, sa.id, pj.tenant_id, pj.id
		order by (s.origin = 'native' and s.status = 'open') desc, coalesce(s.starts_on, s.first_seen_at::date) desc, s.name, s.id`, args...)
	if err != nil {
		return nil, err
	}
	out := []CycleBrief{}
	for rows.Next() {
		var c CycleBrief
		var n Counts
		var mine int
		c, err = scanCycle(rows, append(n.dest(), &mine)...)
		if err != nil {
			rows.Close()
			return nil, err
		}
		c.Counts, c.Mine = n, mine
		out = append(out, c)
	}
	return out, rows.Err()
}

// CycleItem è un caso pianificato nel ciclo.
type CycleItem struct {
	CaseState      string  `json:"case_state,omitempty"`
	Revision       int     `json:"revision,omitempty"`
	TestedRevision int     `json:"tested_revision,omitempty"`
	Variant        string  `json:"variant"`
	ID             string  `json:"id"`
	CaseID         *string `json:"case_id"`
	CaseKey        string  `json:"case_key"`
	CaseTitle      string  `json:"case_title"`
	Kind           string  `json:"kind"`
	Steps          int     `json:"steps"`
	Status         string  `json:"status"`
	AssigneeID     *string `json:"assignee_id"`
	Assignee       string  `json:"assignee"`
	LastRunAt      *string `json:"last_run_at"`
	OpenRunID      *string `json:"open_run_id"` // esecuzione in corso
	LastRunID      *string `json:"last_run_id"`
	Defects        int     `json:"defects"`
	FolderPath     string  `json:"folder_path"`
	CaseVisible    bool    `json:"-"`
}

// DefectBrief è un difetto del ciclo.
type DefectBrief struct {
	ID       string  `json:"id"`
	Key      string  `json:"key"`
	Summary  string  `json:"summary"`
	Status   string  `json:"status"`
	Open     bool    `json:"open"`
	Severity string  `json:"severity"`
	URL      string  `json:"url"`
	Element  *string `json:"element_key"`
}

// CycleView è il dettaglio del ciclo.
type CycleView struct {
	CycleBrief
	Description string        `json:"description"`
	Items       []CycleItem   `json:"items"`
	Defects     []DefectBrief `json:"defects"`
	Can         struct {
		Edit    bool `json:"edit"`
		Execute bool `json:"execute"`
	} `json:"can"`
	// AccessFrom: chi concede i ruoli dei test (gli amministratori, come per il riquadro di sola
	// lettura degli sprint), per chi apre il ciclo senza poterlo eseguire o modificare. Vuoto altrimenti.
	AccessFrom []string `json:"access_from"`
	// ChangeKnown: esiste un change con quel numero (o alias). Un refuso stacca i test dalla
	// certificazione e dal gate: l'interfaccia lo avvisa. Assente senza numero.
	ChangeKnown *bool `json:"change_known,omitempty"`
	// Exit: criteri di uscita con l'esito riga per riga (solo cicli nativi). ExitCriteria: quelli del ciclo (nulli = predefiniti del tipo).
	Exit         *ExitResult     `json:"exit,omitempty"`
	ExitCriteria *ExitCriteria   `json:"exit_criteria,omitempty"`
	Acceptance   *AcceptanceView `json:"acceptance,omitempty"`
	// SuggestedProject: l'unico progetto con un work package su questa applicazione, se il ciclo non ne ha uno.
	SuggestedProject *Ref `json:"suggested_project,omitempty"`
}

// changeKnown dice se il numero è quello di un change noto (dalla pipeline o messo a mano).
func changeKnown(ctx context.Context, tx pgx.Tx, number string) (*bool, error) {
	if number == "" {
		return nil, nil
	}
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from changes where number = upper($1) or upper($1) = any(aliases))`, number).Scan(&ok); err != nil {
		return nil, err
	}
	return &ok, nil
}

func (s *Service) cycleRow(ctx context.Context, tx pgx.Tx, id string) (*CycleView, error) {
	var v CycleView
	var n Counts
	c, err := scanCycle(tx.QueryRow(ctx, `select `+cycleCols+`, s.description, `+countsCols+cycleFrom+`
		left join test_set_items i on i.tenant_id = s.tenant_id and i.test_set_id = s.id
		where s.id::text = $1 and s.origin in ('native', 'import')
		group by s.tenant_id, s.id, a.tenant_id, a.id, sa.tenant_id, sa.id, pj.tenant_id, pj.id`, id), append([]any{&v.Description}, n.dest()...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("cycle", "", "ciclo inesistente")
	}
	if err != nil {
		return nil, err
	}
	c.Counts = n
	v.CycleBrief = c
	return &v, nil
}

// Cycle restituisce il ciclo con i casi pianificati e i difetti.
func (s *Service) Cycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*CycleView, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	v, err := s.cycleRow(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if v.ChangeKnown, err = changeKnown(ctx, tx, v.ChangeNumber); err != nil {
		return nil, err
	}
	v.Items, v.Defects = []CycleItem{}, []DefectBrief{}
	rows, err := tx.Query(ctx, `select i.id, i.test_case_id::text, coalesce(c.ref, i.test_key), coalesce(c.title, i.test_name),
			coalesce(x.kind, 'manual'), coalesce(jsonb_array_length(x.steps), 0), i.status, i.assignee_id::text, coalesce(m.display_name, ''),
			i.last_run_at, coalesce(c.visibility_limited, false),
			(select r.id::text from test_runs r where r.item_id = i.id and r.completed_at is null and r.origin = 'native' order by r.started_at desc limit 1),
			last_run.id::text,
			(select count(*) from test_defects d where d.open and $2::uuid = any(d.test_set_ids) and d.element_id is not null
			   and exists (select 1 from test_run_steps rs join test_runs r on r.tenant_id = rs.tenant_id and r.id = rs.run_id where r.item_id = i.id and rs.bug_id = d.element_id)),
			x.folder_id::text, i.variant, coalesce(cs.name,''), coalesce(x.steps_version,0), coalesce(last_run.case_version,0)
		from test_set_items i
		left join elements c on c.tenant_id = i.tenant_id and c.id = i.test_case_id and c.deleted_at is null and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id))
		left join spaces sc on sc.tenant_id = c.tenant_id and sc.id = c.space_id
		left join ext_test_case x on x.tenant_id = c.tenant_id and x.element_id = c.id
		left join options cs on cs.tenant_id = c.tenant_id and cs.id = c.state_id
		left join lateral (
			select r.id, r.case_version from test_runs r
			where r.tenant_id = i.tenant_id and r.item_id = i.id and (r.completed_at is not null or r.origin <> 'native')
			order by r.executed_at desc nulls last, r.id desc limit 1
		) last_run on true
		left join members m on m.tenant_id = i.tenant_id and m.id = i.assignee_id
		where i.test_set_id = $1 order by i.position, i.test_key limit 5000`, v.ID, v.ID)
	if err != nil {
		return nil, err
	}
	type withFolder struct {
		it     CycleItem
		folder *string
		vis    bool
	}
	all := []withFolder{}
	for rows.Next() {
		var w withFolder
		var last *time.Time
		var limited bool
		if err := rows.Scan(&w.it.ID, &w.it.CaseID, &w.it.CaseKey, &w.it.CaseTitle, &w.it.Kind, &w.it.Steps, &w.it.Status, &w.it.AssigneeID, &w.it.Assignee,
			&last, &limited, &w.it.OpenRunID, &w.it.LastRunID, &w.it.Defects, &w.folder, &w.it.Variant, &w.it.CaseState, &w.it.Revision, &w.it.TestedRevision); err != nil {
			rows.Close()
			return nil, err
		}
		if last != nil {
			x := last.Format(time.RFC3339)
			w.it.LastRunAt = &x
		}
		w.vis = !limited
		all = append(all, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	paths := map[string]string{}
	for _, w := range all {
		if !w.vis && w.it.CaseID != nil {
			ok, err := s.eng.CanRead(ctx, tx, actor, *w.it.CaseID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		if w.folder != nil {
			p, ok := paths[*w.folder]
			if !ok {
				if p, err = folderPath(ctx, tx, *w.folder); err != nil {
					return nil, err
				}
				paths[*w.folder] = p
			}
			w.it.FolderPath = p
		}
		v.Items = append(v.Items, w.it)
	}
	drows, err := tx.Query(ctx, `select d.id, coalesce(e.ref, d.external_id), d.summary, d.status, d.open, d.severity, d.url, e.ref
		from test_defects d
		left join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where $1::uuid = any(d.test_set_ids) order by d.open desc, `+severityOrder+`, d.first_seen_at limit 200`, v.ID)
	if err != nil {
		return nil, err
	}
	if v.Defects, err = pgx.CollectRows(drows, func(r pgx.CollectableRow) (DefectBrief, error) {
		var d DefectBrief
		err := r.Scan(&d.ID, &d.Key, &d.Summary, &d.Status, &d.Open, &d.Severity, &d.URL, &d.Element)
		return d, err
	}); err != nil {
		return nil, err
	}
	native := v.Origin == "native"
	if native {
		if err := s.fillAcceptance(ctx, tx, actor, v); err != nil {
			return nil, err
		}
	}
	v.Can.Edit = native && actor.Has(PermWrite)
	v.Can.Execute = native && v.Status == CycleOpen && actor.Has(PermExecute)
	v.AccessFrom = []string{}
	if native && (!actor.Has(PermWrite) || !actor.Has(PermExecute)) {
		if v.AccessFrom, err = grantersOf(ctx, tx, actor); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// grantersOf: chi può concedere i ruoli dei test (amministratori dell'organizzazione attivi,
// escluso chi chiede), al massimo tre, per dire a chi chiedere il ruolo.
func grantersOf(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]string, error) {
	rows, err := tx.Query(ctx, `
		select m.display_name from members m
		where m.status = 'active' and m.member_type = 'standard' and m.id is distinct from nullif($1, '')::uuid and exists (
		  select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
		  where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.permissions && array['*', 'tenant.admin']
		    and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id))))
		order by m.display_name limit 3`, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if out == nil {
		out = []string{}
	}
	return out, err
}

const severityOrder = `case d.severity when 'critical' then 0 when 'high' then 1 when 'medium' then 2 when 'low' then 3 else 4 end`

// CycleInput crea o modifica un ciclo.
type CycleInput struct {
	Name         *string `json:"name"`
	Application  *string `json:"application"`
	Version      *string `json:"version"`
	Environment  *string `json:"environment"`
	ChangeNumber *string `json:"change_number"`
	StartsOn     *string `json:"starts_on"`
	EndsOn       *string `json:"ends_on"`
	Description  *string `json:"description"`
	Status       *string `json:"status"`
	// Kind: tipo del ciclo («» lo toglie). Project: chiave o id del progetto («» lo toglie).
	Kind    *string `json:"kind"`
	Project *string `json:"project"`
	// ExitCriteria: criteri di uscita del ciclo; i campi assenti seguono i predefiniti del tipo.
	ExitCriteria *ExitCriteria `json:"exit_criteria"`
}

func parseDay(field string, s *string) (*time.Time, bool, error) {
	if s == nil {
		return nil, false, nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil, true, nil
	}
	t, err := time.Parse(time.DateOnly, v)
	if err != nil {
		return nil, true, engine.DateInvalid(field, "data non valida (AAAA-MM-GG)")
	}
	return &t, true, nil
}

func trimMax(field string, s *string, max int) (string, error) {
	v := strings.TrimSpace(*s)
	if len(v) > max {
		return "", engine.TooLong(field, max, "testo troppo lungo")
	}
	return v, nil
}

// CreateCycle crea un ciclo (testing.write).
func (s *Service) CreateCycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CycleInput) (*CycleView, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	if err := requireReady(ctx, tx); err != nil {
		return nil, err
	}
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		return nil, engine.Required("name", "il nome del ciclo è obbligatorio")
	}
	var id string
	if err := tx.QueryRow(ctx, `insert into test_sets (tenant_id, id, origin, source_key, name, status, created_by)
		values (app_tenant(), gen_random_uuid(), 'native', gen_random_uuid()::text, 'nuovo', 'open', $1) returning id`, sqlval.Nullable(actor.MemberID)).Scan(&id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update test_sets set source_key = id::text, url = '/test/cycles/' || id where id = $1`, id); err != nil {
		return nil, err
	}
	if err := s.applyCycle(ctx, tx, actor, id, in); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.cycle.create", EntityType: "test_cycle", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"name": strings.TrimSpace(*in.Name)}}); err != nil {
		return nil, err
	}
	return s.Cycle(ctx, tx, actor, id)
}

// UpdateCycle modifica un ciclo nativo; «status» lo apre o lo chiude.
func (s *Service) UpdateCycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CycleInput) (*CycleView, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	v, err := s.cycleRow(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if v.Origin != "native" {
		return nil, engine.InvalidCode("validation.testing.imported", "cycle", "il ciclo viene da ALM e si legge soltanto")
	}
	// Il perimetro di una firma resta immutabile anche durante l'approvazione.
	var locked bool
	var app, version, env, change string
	if err := tx.QueryRow(ctx, `select acceptance_status in ('requested','signed') or exists(select from acceptance_targets where cycle_id=$1),coalesce(application_element_id::text,''), release, environment, change_number from test_sets where id=$1 for update`, v.ID).Scan(&locked, &app, &version, &env, &change); err != nil {
		return nil, err
	}
	if err := s.applyCycle(ctx, tx, actor, v.ID, in); err != nil {
		return nil, err
	}
	if locked {
		var same bool
		if err := tx.QueryRow(ctx, `select coalesce(application_element_id::text,'')=$2 and release=$3 and environment=$4 and change_number=$5 from test_sets where id=$1`, v.ID, app, version, env, change).Scan(&same); err != nil {
			return nil, err
		}
		if !same {
			return nil, engine.InvalidCode("validation.testing.signed_scope", "version", "L’applicazione, la versione, l’ambiente e il change sono vincolati all’accettazione. Crea un nuovo ciclo per un’altra consegna.")
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.cycle.update", EntityType: "test_cycle", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	return s.Cycle(ctx, tx, actor, v.ID)
}

func (s *Service) applyCycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CycleInput) error {
	set := func(col string, v any) error {
		_, err := tx.Exec(ctx, `update test_sets set `+col+` = $2, updated_at = now() where id = $1`, id, v)
		return err
	}
	for _, f := range []struct {
		field, col string
		v          *string
		max        int
	}{{"name", "name", in.Name, 300}, {"version", "release", in.Version, 200}, {"environment", "environment", in.Environment, 120}, {"description", "description", in.Description, 20000}} {
		if f.v == nil {
			continue
		}
		v, err := trimMax(f.field, f.v, f.max)
		if err != nil {
			return err
		}
		if f.field == "name" && v == "" {
			return engine.Required("name", "il nome del ciclo è obbligatorio")
		}
		if err := set(f.col, v); err != nil {
			return err
		}
	}
	if in.ChangeNumber != nil {
		n, err := trimMax("change_number", in.ChangeNumber, 120)
		if err != nil {
			return err
		}
		n = strings.ToUpper(n)
		if err := set("change_number", n); err != nil {
			return err
		}
		// I difetti del ciclo seguono il numero di change.
		if _, err := tx.Exec(ctx, `update test_defects d set change_numbers = coalesce((select array_agg(distinct s.change_number) from test_sets s
				where s.id = any(d.test_set_ids) and s.change_number <> ''), '{}'), updated_at = now()
			where $1::uuid = any(d.test_set_ids) and d.origin = 'native'`, id); err != nil {
			return err
		}
	}
	if in.Application != nil {
		var app any
		if strings.TrimSpace(*in.Application) != "" {
			a, err := s.appOf(ctx, tx, actor, *in.Application)
			if err != nil {
				return err
			}
			app = a.ID
		}
		if err := set("application_element_id", app); err != nil {
			return err
		}
	}
	for _, f := range []struct {
		field, col string
		v          *string
	}{{"starts_on", "starts_on", in.StartsOn}, {"ends_on", "ends_on", in.EndsOn}} {
		t, ok, err := parseDay(f.field, f.v)
		if err != nil {
			return err
		}
		if ok {
			if err := set(f.col, t); err != nil {
				return err
			}
		}
	}
	if err := s.applyKindProject(ctx, tx, actor, id, in); err != nil {
		return err
	}
	var bad bool
	if err := tx.QueryRow(ctx, `select starts_on is not null and ends_on is not null and ends_on < starts_on from test_sets where id = $1`, id).Scan(&bad); err != nil {
		return err
	}
	if bad {
		return engine.DateInvalid("ends_on", "la fine viene prima dell'inizio")
	}
	if in.Status != nil {
		if *in.Status != CycleOpen && *in.Status != CycleClosed {
			return engine.InvalidCode("validation.testing.cycle_status", "status", "stato del ciclo non valido")
		}
		if err := set("status", *in.Status); err != nil {
			return err
		}
	}
	return nil
}

// PlanInput aggiunge casi al ciclo: per chiave, o tutti quelli di una cartella.
type PlanInput struct {
	FromCycle string   `json:"from_cycle"`
	Variants  []string `json:"variants"`
	Cases     []string `json:"cases"`
	Folder    string   `json:"folder"`
	Deep      bool     `json:"deep"`
	Assignee  string   `json:"assignee"`
}

// AddItems pianifica casi nel ciclo; quelli già presenti si saltano.
func (s *Service) AddItems(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycleID string, in PlanInput) (map[string]int, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	v, err := s.cycleRow(ctx, tx, cycleID)
	if err != nil {
		return nil, err
	}
	if v.Origin != "native" {
		return nil, engine.InvalidCode("validation.testing.imported", "cycle", "il ciclo viene da ALM e si legge soltanto")
	}
	ids := []string{}
	for _, ref := range in.Cases {
		c, err := s.caseElement(ctx, tx, actor, ref)
		if err != nil {
			return nil, err
		}
		if c.StateCategory == "cancelled" {
			return nil, engine.InvalidCode("validation.testing.case_obsolete", "cases", "il caso %s è obsoleto", c.Key)
		}
		ids = append(ids, c.ID)
	}
	if in.Folder != "" {
		rows, err := tx.Query(ctx, `select e.id::text from ext_test_case x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
			left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
			where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and coalesce(o.category, '') <> 'cancelled' and x.folder_id in (
				with recursive down as (select id from test_folders where id::text = $1
					union all select c.id from test_folders c join down on c.parent_id = down.id where $2)
				select id from down) order by e.number`, in.Folder, in.Deep)
		if err != nil {
			return nil, err
		}
		more, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		for _, id := range more {
			if ok, err := s.eng.CanRead(ctx, tx, actor, id); err != nil {
				return nil, err
			} else if ok {
				ids = append(ids, id)
			}
		}
	}
	var assignee any
	if in.Assignee != "" {
		if err := checkMember(ctx, tx, in.Assignee); err != nil {
			return nil, err
		}
		assignee = in.Assignee
	}
	variants, err := normalizeVariants(in.Variants)
	if err != nil {
		return nil, err
	}
	if len(ids)*len(variants) > maxItems {
		return nil, engine.InvalidCode("validation.testing.too_many_items", "cases", "al massimo 2000 casi per ciclo")
	}
	var cases, configs []string
	if in.FromCycle != "" {
		if len(in.Cases) > 0 || in.Folder != "" || len(in.Variants) > 0 || in.FromCycle == v.ID {
			return nil, engine.InvalidCode("validation.testing.copy_plan", "from_cycle", "Scegli un ciclo di origine diverso, senza altri casi o varianti.")
		}
		source, err := s.Cycle(ctx, tx, actor, in.FromCycle)
		if err != nil {
			return nil, err
		}
		for _, it := range source.Items {
			if it.CaseID != nil {
				cases = append(cases, *it.CaseID)
				configs = append(configs, it.Variant)
			}
		}
	} else {
		for _, id := range ids {
			for _, variant := range variants {
				cases = append(cases, id)
				configs = append(configs, variant)
			}
		}
	}
	// Copiamo solo riferimenti a casi visibili e non obsoleti. I tentativi,
	// le decisioni e la firma restano nel ciclo da cui si è partiti.
	if _, err := tx.Exec(ctx, `select 1 from test_sets where id=$1 for update`, v.ID); err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `insert into test_set_items
      (tenant_id, id, test_set_id, source_key, test_case_id, test_key, test_name, status, assignee_id, position, variant)
      select app_tenant(), gen_random_uuid(), $1, e.id::text || case when u.variant='' then '' else ':'||u.variant end,
        e.id, e.ref, left(e.title,300), 'no_run', $3,
        (select coalesce(max(position),0) from test_set_items where test_set_id=$1) + u.ord, u.variant
      from unnest($2::uuid[], $4::text[]) with ordinality as u(id,variant,ord)
      join elements e on e.id=u.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
      left join options o on o.tenant_id=e.tenant_id and o.id=e.state_id
      where coalesce(o.category,'')<>'cancelled'
      on conflict do nothing`, v.ID, cases, assignee, configs)
	if err != nil {
		return nil, err
	}
	added := int(tag.RowsAffected())
	var total int
	if err := tx.QueryRow(ctx, `select count(*) from test_set_items where test_set_id=$1`, v.ID).Scan(&total); err != nil {
		return nil, err
	}
	if total > maxItems {
		return nil, engine.InvalidCode("validation.testing.too_many_items", "cases", "al massimo 2000 casi per ciclo")
	}
	if added > 0 {
		if err := s.decayAcceptance(ctx, tx, actor, v.ID, ""); err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.cycle.plan", EntityType: "test_cycle", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"added": added, "from_cycle": in.FromCycle}}); err != nil {
		return nil, err
	}
	return map[string]int{"added": added, "skipped": len(cases) - added}, nil
}

func checkMember(ctx context.Context, tx pgx.Tx, id string) error {
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from members where id::text = $1)`, id).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.testing.member", "assignee", "persona inesistente")
	}
	return nil
}

// itemOf legge un caso pianificato con il suo ciclo.
func (s *Service) itemOf(ctx context.Context, tx pgx.Tx, itemID string) (cycleID, origin, status string, err error) {
	err = tx.QueryRow(ctx, `select s.id, s.origin, s.status from test_set_items i join test_sets s on s.tenant_id = i.tenant_id and s.id = i.test_set_id
		where i.id::text = $1`, itemID).Scan(&cycleID, &origin, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		err = engine.NotFound("item", "", "caso pianificato inesistente")
	}
	return
}

// AssignItem cambia chi esegue un caso pianificato ("" = nessuno).
func (s *Service) AssignItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemID, member string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	_, origin, _, err := s.itemOf(ctx, tx, itemID)
	if err != nil {
		return err
	}
	if origin != "native" {
		return engine.InvalidCode("validation.testing.imported", "cycle", "il ciclo viene da ALM e si legge soltanto")
	}
	var m any
	if member != "" {
		if err := checkMember(ctx, tx, member); err != nil {
			return err
		}
		m = member
	}
	_, err = tx.Exec(ctx, `update test_set_items set assignee_id = $2, updated_at = now() where id = $1`, itemID, m)
	return err
}

// RemoveItem toglie un caso dal ciclo, se non ha esecuzioni.
func (s *Service) RemoveItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemID string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	cycleID, origin, _, err := s.itemOf(ctx, tx, itemID)
	if err != nil {
		return err
	}
	if origin != "native" {
		return engine.InvalidCode("validation.testing.imported", "cycle", "il ciclo viene da ALM e si legge soltanto")
	}
	var runs bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from test_runs where item_id = $1)`, itemID).Scan(&runs); err != nil {
		return err
	}
	if runs {
		return engine.InvalidCode("validation.testing.item_has_runs", "item", "il caso ha già esecuzioni nel ciclo: segnalo come non applicabile invece di toglierlo")
	}
	if _, err := tx.Exec(ctx, `delete from test_set_items where id = $1`, itemID); err != nil {
		return err
	}
	if err := s.decayAcceptance(ctx, tx, actor, cycleID, ""); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "testing.cycle.unplan", EntityType: "test_cycle", EntityID: cycleID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// applyKindProject imposta tipo, progetto e criteri di uscita. Con l'accettazione richiesta o firmata
// tipo e progetto non si cambiano: la firma riguarda quel ciclo di quel progetto.
func (s *Service) applyKindProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CycleInput) error {
	if in.Kind == nil && in.Project == nil && in.ExitCriteria == nil {
		return nil
	}
	var kind, proj *string
	var locked bool
	if err := tx.QueryRow(ctx, `select cycle_kind, acceptance_status in ('requested','signed') or exists(select from acceptance_targets where cycle_id=$1), project_element_id::text from test_sets where id = $1`, id).Scan(&kind, &locked, &proj); err != nil {
		return err
	}

	if in.Kind != nil {
		k := strings.TrimSpace(*in.Kind)
		if k != "" && !validKind(k) {
			return engine.InvalidCode("validation.testing.cycle_kind", "kind", "tipo di ciclo non valido")
		}
		if locked && k != sqlval.Deref(kind) {
			return engine.InvalidCode("validation.testing.acceptance_locked", "kind", "l'accettazione è già stata chiesta o firmata: il tipo e il progetto del ciclo non si cambiano")
		}
		if _, err := tx.Exec(ctx, `update test_sets set cycle_kind = $2, updated_at = now() where id = $1`, id, sqlval.Nullable(k)); err != nil {
			return err
		}
	}
	if in.Project != nil {
		var pid any
		if ref := strings.TrimSpace(*in.Project); ref != "" {
			el, err := s.eng.Get(ctx, tx, actor, ref)
			if err != nil {
				return engine.NotFound("project", "", "progetto inesistente")
			}
			if el.TypeKey != "project" {
				return engine.InvalidCode("validation.testing.project_type", "project", "l'elemento indicato non è un progetto")
			}
			pid = el.ID
			if locked && el.ID != sqlval.Deref(proj) {
				return engine.InvalidCode("validation.testing.acceptance_locked", "project", "l'accettazione è già stata chiesta o firmata: il tipo e il progetto del ciclo non si cambiano")
			}
		} else if locked {
			return engine.InvalidCode("validation.testing.acceptance_locked", "project", "l'accettazione è già stata chiesta o firmata: il tipo e il progetto del ciclo non si cambiano")
		}
		if _, err := tx.Exec(ctx, `update test_sets set project_element_id = $2, updated_at = now() where id = $1`, id, pid); err != nil {
			return err
		}
	}
	if in.ExitCriteria != nil {
		if err := in.ExitCriteria.validate(); err != nil {
			return err
		}
		raw, _ := json.Marshal(in.ExitCriteria)
		if string(raw) == "{}" {
			raw = nil
		}
		if _, err := tx.Exec(ctx, `update test_sets set exit_criteria = $2, updated_at = now() where id = $1`, id, raw); err != nil {
			return err
		}
	}
	return nil
}
