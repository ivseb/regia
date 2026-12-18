package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Esecuzione passo per passo: un'esecuzione nativa è una riga di test_runs con i passi copiati
// dal caso in test_run_steps. Finché è in corso ha completed_at nullo; alla fine l'esito va sul
// caso pianificato (test_set_items.status), che è quello che contano certificazione e gate.

var stepStatuses = []string{"passed", "failed", "blocked", "na", "no_run"}
var runStatuses = []string{"passed", "failed", "blocked", "not_completed", "na"}

// RunStep è un passo dell'esecuzione.
type RunStep struct {
	Position int     `json:"position"`
	Action   string  `json:"action"`
	Expected string  `json:"expected"`
	Data     string  `json:"data"`
	Status   string  `json:"status"`
	Actual   string  `json:"actual"`
	Bug      *Ref    `json:"bug"`
	At       *string `json:"executed_at"`
}

// RunView è un'esecuzione.
type RunView struct {
	Variant       string     `json:"variant"`
	ID            string     `json:"id"`
	Origin        string     `json:"origin"`
	Status        string     `json:"status"`
	InProgress    bool       `json:"in_progress"`
	Case          *Ref       `json:"case"`
	CaseVersion   *int       `json:"case_version"`
	Preconditions string     `json:"preconditions"`
	Cycle         *CycleRef  `json:"cycle"`
	ItemID        *string    `json:"item_id"`
	Tester        string     `json:"tester"`
	StartedAt     *time.Time `json:"started_at"`
	ExecutedAt    *time.Time `json:"executed_at"`
	Duration      *int       `json:"duration_seconds"`
	Notes         string     `json:"notes"`
	URL           string     `json:"url"`
	Links         []Link     `json:"links"` // allegati rimasti in ALM
	Steps         []RunStep  `json:"steps"`
	BugSpaces     []string   `json:"bug_spaces"`
	BugPriorities []string   `json:"bug_priorities"`
	Can           struct {
		Execute bool `json:"execute"`
		// Bug: aprire, collegare e staccare i bug dei passi. Vale anche a esecuzione conclusa: è una registrazione in più
		// e non cambia l'esito.
		Bug bool `json:"bug"`
	} `json:"can"`
}

// CycleRef è il ciclo di un'esecuzione.
type CycleRef struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Version      string `json:"version"`
	Environment  string `json:"environment"`
	ChangeNumber string `json:"change_number"`
	Application  string `json:"application"`
}

// Run restituisce un'esecuzione con i suoi passi.
func (s *Service) Run(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*RunView, error) {
	executor, denied := runActor(ctx, tx, actor, id, true)
	if denied == nil {
		actor = executor
	} else if !errors.Is(denied, engine.ErrForbidden) || !canRead(actor) {
		return nil, denied
	}
	v := &RunView{Steps: []RunStep{}, BugSpaces: []string{}, BugPriorities: []string{}, Links: []Link{}}
	var links []byte
	var caseID, caseKey, caseTitle, setID *string
	var cyc CycleRef
	var completed *time.Time
	err := tx.QueryRow(ctx, `select r.id, r.origin, r.status, r.completed_at, r.test_case_id::text, c.ref, coalesce(c.title, r.name),
			r.case_version, coalesce(rev.preconditions, x.preconditions, ''), r.item_id::text, coalesce(m.display_name, r.tester, ''), r.started_at, r.executed_at,
			r.duration_seconds, r.notes, r.url, r.links, s.id::text, coalesce(s.name, ''), coalesce(s.release, ''), coalesce(s.environment, r.environment), coalesce(s.change_number, ''),
			coalesce(a.title, ''), r.variant
		from test_runs r
		left join elements c on c.tenant_id = r.tenant_id and c.id = r.test_case_id and c.deleted_at is null and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id))
		left join spaces sc on sc.tenant_id = c.tenant_id and sc.id = c.space_id
		left join ext_test_case x on x.tenant_id = c.tenant_id and x.element_id = c.id
		left join test_case_versions rev on rev.tenant_id=r.tenant_id and rev.case_id=c.id and rev.version=r.case_version
        left join members m on m.tenant_id = r.tenant_id and m.id = r.tester_member_id
		left join test_sets s on s.tenant_id = r.tenant_id and s.id = r.test_set_id
		left join elements a on (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id)) and a.tenant_id = s.tenant_id and a.id = s.application_element_id
		where r.id::text = $1 and r.origin in ('native', 'import')`, id).
		Scan(&v.ID, &v.Origin, &v.Status, &completed, &caseID, &caseKey, &caseTitle, &v.CaseVersion, &v.Preconditions, &v.ItemID, &v.Tester,
			&v.StartedAt, &v.ExecutedAt, &v.Duration, &v.Notes, &v.URL, &links, &setID, &cyc.Name, &cyc.Version, &cyc.Environment, &cyc.ChangeNumber, &cyc.Application, &v.Variant)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("run", "", "esecuzione inesistente")
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(links, &v.Links)
	if v.Variant != "" {
		v.Preconditions = variantReplacer(v.Variant).Replace(v.Preconditions)
	}
	if caseID != nil {
		if ok, err := s.eng.CanRead(ctx, tx, actor, *caseID); err != nil {
			return nil, err
		} else if !ok {
			return nil, engine.NotFound("run", "", "esecuzione inesistente")
		}
		v.Case = &Ref{ID: *caseID, Key: sqlval.Deref(caseKey), Title: sqlval.Deref(caseTitle)}
	}
	if setID != nil {
		cyc.ID = *setID
		v.Cycle = &cyc
	}
	v.InProgress = v.Origin == "native" && completed == nil
	rows, err := tx.Query(ctx, `select rs.position, rs.action, rs.expected, rs.data, rs.status, rs.actual, rs.bug_id::text, coalesce(b.ref,sd.ref),coalesce(b.title,sd.headline), rs.executed_at
		from test_run_steps rs
 left join shared_defects sd on sd.element_id=rs.bug_id and not sd.hidden and (sd.reporter_id=$2 or exists(select from defect_checks where element_id=sd.element_id and member_id=$2))
 left join elements b on b.tenant_id = rs.tenant_id and b.id = rs.bug_id and b.deleted_at is null and (b.confidential_root_id is null or conf_viewer_ok(b.confidential_root_id))
		left join spaces sp on sp.tenant_id = b.tenant_id and sp.id = b.space_id
		where rs.run_id = $1 order by rs.position`, v.ID, actor.MemberID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var st RunStep
		var bugID, bugKey, bugTitle *string
		var at *time.Time
		if err := rows.Scan(&st.Position, &st.Action, &st.Expected, &st.Data, &st.Status, &st.Actual, &bugID, &bugKey, &bugTitle, &at); err != nil {
			rows.Close()
			return nil, err
		}
		if bugID != nil && bugKey != nil {
			st.Bug = &Ref{ID: *bugID, Key: *bugKey, Title: sqlval.Deref(bugTitle)}
		}
		if at != nil {
			x := at.Format(time.RFC3339)
			st.At = &x
		}
		v.Steps = append(v.Steps, st)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	v.Can.Execute = v.InProgress && denied == nil
	v.Can.Bug = v.Origin == "native" && denied == nil
	if v.Can.Bug {
		if v.BugSpaces, err = s.bugSpaces(ctx, tx, actor, caseID); err != nil {
			return nil, err
		}
		if v.BugPriorities, err = bugPriorities(ctx, tx); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// bugSpaces: gli spazi in cui l'attore può aprire un bug, quello del caso per primo.
func (s *Service) bugSpaces(ctx context.Context, tx pgx.Tx, actor engine.Actor, caseID *string) ([]string, error) {
	rows, err := tx.Query(ctx, `select sp.id, sp.key from spaces sp join space_types st on st.tenant_id = sp.tenant_id and st.space_id = sp.id
		join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
		where t.key = 'bug' and not sp.archived
		order by (sp.id = (select space_id from elements where id::text = $1)) desc, sp.key`, sqlval.Deref(caseID))
	if err != nil {
		return nil, err
	}
	type sp struct{ id, key string }
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (sp, error) {
		var x sp
		err := r.Scan(&x.id, &x.key)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	var caseSpace string
	if caseID != nil {
		if err := tx.QueryRow(ctx, "select space_id from elements where id=$1", *caseID).Scan(&caseSpace); err != nil {
			return nil, err
		}
	}
	out := []string{}
	for _, x := range all {
		r, err := s.eng.Rights(ctx, tx, actor, x.id)
		if err != nil {
			return nil, err
		}
		if r.Write || (actor.Has(PermExecute) && r.Read && !r.Restricted && len(out) == 0 && x.id == caseSpace) {
			out = append(out, x.key)
		}
	}
	return out, nil
}

// bugPriorities: le opzioni del campo priorità dei bug, nell'ordine.
func bugPriorities(ctx context.Context, tx pgx.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, `select o.name from field_defs f join options o on o.tenant_id = f.tenant_id and o.option_set_id = f.option_set_id
		where f.key = 'priorita' and not o.archived order by o.ordinal, o.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// StartRun avvia (o riprende) l'esecuzione di un caso pianificato (testing.execute).
func (s *Service) StartRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemID string) (*RunView, error) {
	actor, authErr := runActor(ctx, tx, actor, itemID, false)
	if authErr != nil {
		return nil, authErr
	}
	cycleID, origin, status, err := s.itemOf(ctx, tx, itemID)
	if err != nil {
		return nil, err
	}
	if origin != "native" || status != CycleOpen {
		return nil, engine.InvalidCode("validation.testing.cycle_closed", "cycle", "il ciclo è chiuso: riaprilo per eseguire")
	}
	if _, err := tx.Exec(ctx, `select 1 from test_set_items where id = $1 for update`, itemID); err != nil {
		return nil, err
	}
	var open string
	err = tx.QueryRow(ctx, `select id from test_runs where item_id = $1 and origin = 'native' and completed_at is null order by started_at desc limit 1`, itemID).Scan(&open)
	if err == nil {
		return s.Run(ctx, tx, actor, open)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var caseID *string
	var testKey, testName, env, variant string
	if err := tx.QueryRow(ctx, `select i.test_case_id::text, i.test_key, i.test_name, s.environment,i.variant from test_set_items i
		join test_sets s on s.tenant_id = i.tenant_id and s.id = i.test_set_id where i.id = $1`, itemID).Scan(&caseID, &testKey, &testName, &env, &variant); err != nil {
		return nil, err
	}
	if caseID == nil {
		return nil, engine.InvalidCode("validation.testing.case_missing", "item", "il caso di test non c'è più")
	}
	c, err := s.Case(ctx, tx, actor, *caseID)
	if err != nil {
		return nil, err
	}
	var runID string
	if err := tx.QueryRow(ctx, `insert into test_runs (tenant_id, id, origin, source_key, test_set_id, item_id, test_case_id, case_version, test_key, name,
			status, environment, tester_member_id, started_at,variant)
		values (app_tenant(), gen_random_uuid(), 'native', gen_random_uuid()::text, $1, $2, $3, $4, $5, $6, 'not_completed', $7, $8, now(), $9)
		returning id`, cycleID, itemID, c.ID, c.StepsVersion, c.Key, c.Title, env, sqlval.Nullable(actor.MemberID), variant).Scan(&runID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update test_runs set source_key = id::text where id = $1`, runID); err != nil {
		return nil, err
	}
	params := variantReplacer(variant)
	for i, st := range c.StepList {
		if _, err := tx.Exec(ctx, `insert into test_run_steps (tenant_id, run_id, position, action, expected, data) values (app_tenant(), $1, $2, $3, $4, $5)`,
			runID, i+1, params.Replace(st.Action), params.Replace(st.Expected), params.Replace(st.Data)); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `update test_set_items set status = case when status in ('no_run') then 'not_completed' else status end, updated_at = now() where id = $1`, itemID); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.run.start", EntityType: "test_run", EntityID: runID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"case": c.Key}}); err != nil {
		return nil, err
	}
	return s.Run(ctx, tx, actor, runID)
}

// openRun legge un'esecuzione in corso e la blocca per la scrittura.
func (s *Service) openRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*RunView, error) {
	actor, authErr := runActor(ctx, tx, actor, id, true)
	if authErr != nil {
		return nil, authErr
	}
	if _, err := tx.Exec(ctx, `select 1 from test_runs where id::text = $1 for update`, id); err != nil {
		return nil, err
	}
	v, err := s.Run(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if !v.InProgress {
		return nil, engine.InvalidCode("validation.testing.run_done", "run", "l'esecuzione è conclusa: avviane una nuova")
	}
	return v, nil
}

// StepInput registra l'esito di un passo.
type StepInput struct {
	Status string  `json:"status"`
	Actual *string `json:"actual"`
}

// RecordStep registra esito e risultato effettivo di un passo.
func (s *Service) RecordStep(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string, pos int, in StepInput) (*RunView, error) {
	v, err := s.openRun(ctx, tx, actor, runID)
	if err != nil {
		return nil, err
	}
	if pos < 1 || pos > len(v.Steps) {
		return nil, engine.NotFound("step", "", "passo inesistente")
	}
	if in.Status != "" && !slices.Contains(stepStatuses, in.Status) {
		return nil, engine.InvalidCode("validation.testing.step_status", "status", "esito del passo non valido")
	}
	if in.Actual != nil && len(*in.Actual) > 20000 {
		return nil, engine.TooLong("actual", 20000, "risultato troppo lungo")
	}
	if _, err := tx.Exec(ctx, `update test_run_steps set status = coalesce(nullif($3, ''), status), actual = coalesce($4, actual),
			executed_at = case when nullif($3, '') is null then executed_at else now() end
		where run_id = $1 and position = $2`, v.ID, pos, in.Status, in.Actual); err != nil {
		return nil, err
	}
	return s.Run(ctx, tx, actor, v.ID)
}

// FinishInput conclude un'esecuzione.
type FinishInput struct {
	Status string `json:"status"` // facoltativo con i passi: si calcola; obbligatorio senza passi
	Notes  string `json:"notes"`
}

// runOutcome calcola l'esito dai passi: un fallito vince, poi un bloccato; tutti superati o non
// applicabili = superato; altrimenti non completato.
func runOutcome(steps []RunStep) string {
	failed, blocked, done, na := 0, 0, 0, 0
	for _, s := range steps {
		switch s.Status {
		case "failed":
			failed++
		case "blocked":
			blocked++
		case "passed":
			done++
		case "na":
			na++
		}
	}
	switch {
	case failed > 0:
		return "failed"
	case blocked > 0:
		return "blocked"
	case len(steps) > 0 && na == len(steps):
		return "na"
	case len(steps) > 0 && done+na == len(steps):
		return "passed"
	}
	return "not_completed"
}

// FinishRun conclude l'esecuzione: l'esito va sul caso pianificato.
func (s *Service) FinishRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string, in FinishInput) (*RunView, error) {
	v, err := s.openRun(ctx, tx, actor, runID)
	if err != nil {
		return nil, err
	}
	status := runOutcome(v.Steps)
	if in.Status != "" {
		if !slices.Contains(runStatuses, in.Status) {
			return nil, engine.InvalidCode("validation.testing.run_status", "status", "esito non valido")
		}
		// Con i passi l'esito non può essere migliore di quello che dicono i passi.
		if len(v.Steps) > 0 && in.Status == "passed" && status != "passed" {
			return nil, engine.InvalidCode("validation.testing.run_status", "status", "non tutti i passi sono superati")
		}
		status = in.Status
	} else if len(v.Steps) == 0 {
		return nil, engine.Required("status", "indica l'esito del test")
	}
	if len(in.Notes) > 20000 {
		return nil, engine.TooLong("notes", 20000, "note troppo lunghe")
	}
	if _, err := tx.Exec(ctx, `update test_runs set status = $2, raw_status = $2, notes = $3, completed_at = now(), executed_at = now(),
			duration_seconds = greatest(0, extract(epoch from now() - coalesce(started_at, now()))::int), updated_at = now()
		where id = $1`, v.ID, status, strings.TrimSpace(in.Notes)); err != nil {
		return nil, err
	}
	if v.ItemID != nil {
		if _, err := tx.Exec(ctx, `update test_set_items set status = $2, raw_status = $2, last_run_at = now(), updated_at = now() where id = $1`, *v.ItemID, status); err != nil {
			return nil, err
		}
	}
	if v.ItemID != nil {
		if err := s.decayItemCycle(ctx, tx, actor, *v.ItemID); err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.run.finish", EntityType: "test_run", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"status": status}}); err != nil {
		return nil, err
	}
	return s.Run(ctx, tx, actor, v.ID)
}

// AbortRun cancella un'esecuzione in corso (non ancora conclusa): il caso torna com'era.
func (s *Service) AbortRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string) error {
	v, err := s.openRun(ctx, tx, actor, runID)
	if err != nil {
		return err
	}
	for _, st := range v.Steps {
		if st.Bug != nil {
			return engine.InvalidCode("validation.testing.run_has_bugs", "run", "dall'esecuzione sono nati dei bug: concludila invece di annullarla")
		}
	}
	if _, err := tx.Exec(ctx, `delete from test_runs where id = $1`, v.ID); err != nil {
		return err
	}
	if v.ItemID != nil {
		// Torna allo stato dell'ultima esecuzione conclusa, o «non eseguito».
		if _, err := tx.Exec(ctx, `update test_set_items i set status = coalesce((select r.status from test_runs r where r.item_id = i.id and r.completed_at is not null
				order by r.completed_at desc limit 1), 'no_run'), updated_at = now() where i.id = $1`, *v.ItemID); err != nil {
			return err
		}
	}
	return audit.Append(ctx, tx, audit.Event{Action: "testing.run.abort", EntityType: "test_run", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// BugInput apre un bug da un passo.
type BugInput struct {
	Severity string `json:"severity"`
	Space    string `json:"space"`
	Title    string `json:"title"`
	Priority string `json:"priority"`
	Notes    string `json:"notes"`
}

// bugRun apre l'esecuzione per i bug dei passi: in corso o conclusa (le esecuzioni importate no, non sono di Regia).
func (s *Service) bugRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*RunView, error) {
	actor, authErr := runActor(ctx, tx, actor, id, true)
	if authErr != nil {
		return nil, authErr
	}
	if _, err := tx.Exec(ctx, `select 1 from test_runs where id::text = $1 for update`, id); err != nil {
		return nil, err
	}
	v, err := s.Run(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if v.Origin != "native" {
		return nil, engine.InvalidCode("validation.testing.run_imported", "run", "l'esecuzione è importata: i bug restano dove sono")
	}
	return v, nil
}

// BugFromStep apre un bug precompilato da un passo dell'esecuzione: il bug verifica il caso
// (relazione «verifies» dal caso al bug), è un difetto del ciclo e del suo change.
func (s *Service) BugFromStep(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string, pos int, in BugInput) (*RunView, error) {
	v, err := s.bugRun(ctx, tx, actor, runID)
	if err != nil {
		return nil, err
	}
	if pos < 1 || pos > len(v.Steps) {
		return nil, engine.NotFound("step", "", "passo inesistente")
	}
	st := v.Steps[pos-1]
	if st.Bug != nil {
		return nil, engine.InvalidCode("validation.testing.step_has_bug", "step", "il passo ha già il bug %s", st.Bug.Key)
	}
	space := strings.TrimSpace(in.Space)
	if space == "" && len(v.BugSpaces) > 0 {
		space = v.BugSpaces[0]
	}
	if !slices.Contains(v.BugSpaces, strings.ToUpper(space)) {
		return nil, engine.InvalidCode("validation.testing.bug_space", "space", "in questo spazio non puoi aprire bug")
	}
	lang := i18n.Lang(ctx)
	title := strings.TrimSpace(in.Title)
	if title == "" && v.Case != nil {
		title = i18n.T(lang, "testing.bug.title", i18n.P{"case": v.Case.Title, "n": fmt.Sprint(pos)})
	}
	body := bugBody(lang, v, st, strings.TrimSpace(in.Notes))
	fields := map[string]any{}
	if p := strings.TrimSpace(in.Priority); p != "" {
		fields["priorita"] = p
	}
	bug, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: strings.ToUpper(space), TypeKey: "bug", Title: title, BodyText: body, Fields: fields})
	if err != nil {
		return nil, err
	}
	// A esecuzione conclusa il bug si aggiunge e basta: l'esito del passo non cambia.
	if _, err := tx.Exec(ctx, `update test_run_steps set bug_id = $3,
			status = case when $4 and status in ('no_run', 'passed') then 'failed' else status end,
			executed_at = coalesce(executed_at, now()) where run_id = $1 and position = $2`, v.ID, pos, bug.ID, v.InProgress); err != nil {
		return nil, err
	}
	if v.Case != nil {
		if _, err := tx.Exec(ctx, `insert into relations (tenant_id, type_id, source_id, target_id, created_by)
			select app_tenant(), id, $2, $3, $4 from relation_types where key = $1 on conflict do nothing`, RelVerifies, v.Case.ID, bug.ID, sqlval.Nullable(actor.MemberID)); err != nil {
			return nil, err
		}
	}
	var prio string
	_ = tx.QueryRow(ctx, `select o.name from options o where o.id::text = (select fields->>'priorita' from elements where id = $1)`, bug.ID).Scan(&prio)
	sets, changes := []string{}, []string{}
	if v.Cycle != nil {
		sets = append(sets, v.Cycle.ID)
		if v.Cycle.ChangeNumber != "" {
			changes = append(changes, v.Cycle.ChangeNumber)
		}
	}
	if _, err := tx.Exec(ctx, `insert into test_defects (tenant_id, id, origin, source_key, external_id, project, summary, status, open, severity, raw_severity,
			test_set_ids, change_numbers, element_id, source_updated_at)
		values (app_tenant(), gen_random_uuid(), 'native', $1::text, $2, $3, left($4, 300), $5, true, test_defect_severity($6), left($6, 60), $7, $8, $1::uuid, now())`,
		bug.ID, bug.Key, bug.SpaceKey, bug.Title, bug.State, prio, sets, changes); err != nil {
		return nil, err
	}
	if in.Severity != "" {
		if !slices.Contains([]string{"critical", "high", "medium", "low"}, in.Severity) {
			return nil, planError(ctx)
		}
		if _, err = tx.Exec(ctx, "update test_defects set severity=$2,raw_severity=$2 where element_id=$1", bug.ID, in.Severity); err != nil {
			return nil, err
		}
	}
	if err := shareStepBug(ctx, tx, actor, v, bug, st); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.run.bug", EntityType: "test_run", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"bug": bug.Key, "step": pos}}); err != nil {
		return nil, err
	}
	return s.Run(ctx, tx, actor, v.ID)
}

// bugBody è la descrizione precompilata del bug: dove, cosa ci si aspettava, cosa è successo.
func bugBody(lang string, v *RunView, st RunStep, notes string) string {
	var b strings.Builder
	line := func(key string, p i18n.P) {
		b.WriteString(i18n.T(lang, key, p))
		b.WriteString("\n")
	}
	if v.Case != nil {
		line("testing.bug.case", i18n.P{"key": v.Case.Key, "title": v.Case.Title})
	}
	if v.Cycle != nil {
		line("testing.bug.cycle", i18n.P{"name": v.Cycle.Name, "version": v.Cycle.Version, "env": v.Cycle.Environment})
		if v.Cycle.ChangeNumber != "" {
			line("testing.bug.change", i18n.P{"n": v.Cycle.ChangeNumber})
		}
	}
	b.WriteString("\n")
	line("testing.bug.step", i18n.P{"n": fmt.Sprint(st.Position), "action": st.Action})
	if st.Data != "" {
		line("testing.bug.data", i18n.P{"data": st.Data})
	}
	if st.Expected != "" {
		line("testing.bug.expected", i18n.P{"text": st.Expected})
	}
	if st.Actual != "" {
		line("testing.bug.actual", i18n.P{"text": st.Actual})
	}
	if notes != "" {
		b.WriteString("\n" + notes + "\n")
	}
	return strings.TrimSpace(b.String())
}

// CaseRun è un'esecuzione nella storia di un caso.
type CaseRun struct {
	Variant     string     `json:"variant"`
	ID          string     `json:"id"`
	Origin      string     `json:"origin"`
	Status      string     `json:"status"`
	InProgress  bool       `json:"in_progress"`
	Cycle       string     `json:"cycle"`
	CycleID     *string    `json:"cycle_id"`
	Version     string     `json:"version"`
	Environment string     `json:"environment"`
	Tester      string     `json:"tester"`
	ExecutedAt  *time.Time `json:"executed_at"`
	CaseVersion *int       `json:"case_version"`
}

// CaseRuns è la storia delle esecuzioni di un caso, dalla più recente.
func (s *Service) CaseRuns(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]CaseRun, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.caseElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select r.id, r.origin, r.status, r.origin = 'native' and r.completed_at is null, coalesce(s.name, ''), s.id::text,
			coalesce(s.release, ''), coalesce(nullif(r.environment, ''), s.environment, ''), coalesce(m.display_name, r.tester, ''), coalesce(r.executed_at, r.started_at), r.case_version, r.variant
		from test_runs r
		left join test_sets s on s.tenant_id = r.tenant_id and s.id = r.test_set_id
		left join members m on m.tenant_id = r.tenant_id and m.id = r.tester_member_id
		where r.test_case_id = $1 order by coalesce(r.executed_at, r.started_at) desc nulls last limit 200`, el.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (CaseRun, error) {
		var x CaseRun
		err := r.Scan(&x.ID, &x.Origin, &x.Status, &x.InProgress, &x.Cycle, &x.CycleID, &x.Version, &x.Environment, &x.Tester, &x.ExecutedAt, &x.CaseVersion, &x.Variant)
		return x, err
	})
}

// MyItem è un caso assegnato all'attore in un ciclo aperto.
type MyItem struct {
	CycleItem
	Cycle CycleRef `json:"cycle"`
}

// Mine elenca i casi da eseguire assegnati all'attore nei cicli aperti.
func (s *Service) Mine(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]MyItem, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	rows, err := tx.Query(ctx, `select i.id, i.test_case_id::text, i.test_key, i.test_name || case when i.variant='' then '' else ' · '||i.variant end, i.status,
			(select r.id::text from test_runs r where r.item_id = i.id and r.completed_at is null and r.origin = 'native' limit 1),
			s.id, s.name, s.release, s.environment, s.change_number
		from test_set_items i join test_sets s on s.tenant_id = i.tenant_id and s.id = i.test_set_id
		where s.origin = 'native' and s.status = 'open' and i.assignee_id = $1 and i.status in ('no_run', 'not_completed', 'blocked')
		order by s.starts_on nulls last, s.name, i.position, i.id`, sqlval.Nullable(actor.MemberID))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (MyItem, error) {
		var x MyItem
		err := r.Scan(&x.ID, &x.CaseID, &x.CaseKey, &x.CaseTitle, &x.Status, &x.OpenRunID, &x.Cycle.ID, &x.Cycle.Name, &x.Cycle.Version, &x.Cycle.Environment, &x.Cycle.ChangeNumber)
		return x, err
	})
}

// LinkBug collega al passo un bug che c'è già (cercato per chiave), invece di aprirne uno nuovo. Come il bug nato dal
// passo, verifica il caso. Vale anche a esecuzione conclusa; l'esito non cambia.
func (s *Service) LinkBug(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string, pos int, bugRef string) (*RunView, error) {
	v, err := s.bugRun(ctx, tx, actor, runID)
	if err != nil {
		return nil, err
	}
	if pos < 1 || pos > len(v.Steps) {
		return nil, engine.NotFound("step", "", "passo inesistente")
	}
	st := v.Steps[pos-1]
	if st.Bug != nil {
		return nil, engine.InvalidCode("validation.testing.step_has_bug", "step", "il passo ha già il bug %s", st.Bug.Key)
	}
	bug, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(bugRef))
	if err != nil {
		if errors.Is(err, engine.ErrNotFound) {
			return nil, engine.NotFound("bug", "element", "bug inesistente")
		}
		return nil, err
	}
	if bug.TypeKey != "bug" {
		return nil, engine.InvalidCode("validation.testing.not_a_bug", "bug", "%s non è un bug", bug.Key)
	}
	if _, err := tx.Exec(ctx, `update test_run_steps set bug_id = $3,
			status = case when $4 and status in ('no_run', 'passed') then 'failed' else status end,
			executed_at = coalesce(executed_at, now()) where run_id = $1 and position = $2`, v.ID, pos, bug.ID, v.InProgress); err != nil {
		return nil, err
	}
	if v.Case != nil {
		if _, err := tx.Exec(ctx, `insert into relations (tenant_id, type_id, source_id, target_id, created_by)
			select app_tenant(), id, $2, $3, $4 from relation_types where key = $1 on conflict do nothing`, RelVerifies, v.Case.ID, bug.ID, sqlval.Nullable(actor.MemberID)); err != nil {
			return nil, err
		}
	}
	if err := trackStepBug(ctx, tx, actor, v, bug.ID); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.run.bug_link", EntityType: "test_run", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"bug": bug.Key, "step": pos}}); err != nil {
		return nil, err
	}
	return s.Run(ctx, tx, actor, v.ID)
}

// UnlinkBug stacca dal passo il bug sbagliato (il bug resta com'è). Il collegamento «verifica» col caso si toglie solo
// se nessun altro passo di un'esecuzione di quel caso lo usa ancora.
func (s *Service) UnlinkBug(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string, pos int) (*RunView, error) {
	v, err := s.bugRun(ctx, tx, actor, runID)
	if err != nil {
		return nil, err
	}
	if pos < 1 || pos > len(v.Steps) {
		return nil, engine.NotFound("step", "", "passo inesistente")
	}
	st := v.Steps[pos-1]
	if st.Bug == nil {
		return nil, engine.InvalidCode("validation.testing.step_no_bug", "step", "il passo non ha un bug collegato")
	}
	if _, err := tx.Exec(ctx, `update test_run_steps set bug_id = null where run_id = $1 and position = $2`, v.ID, pos); err != nil {
		return nil, err
	}
	if v.Case != nil {
		if _, err := tx.Exec(ctx, `delete from relations r using relation_types rt
			where rt.key = $1 and rt.tenant_id = r.tenant_id and rt.id = r.type_id and r.source_id = $2 and r.target_id = $3
			and not exists (select 1 from test_run_steps rs join test_runs tr on tr.tenant_id = rs.tenant_id and tr.id = rs.run_id
				where rs.bug_id = $3 and tr.test_case_id = $2)`, RelVerifies, v.Case.ID, st.Bug.ID); err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.run.bug_unlink", EntityType: "test_run", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"bug": st.Bug.Key, "step": pos}}); err != nil {
		return nil, err
	}
	return s.Run(ctx, tx, actor, v.ID)
}
