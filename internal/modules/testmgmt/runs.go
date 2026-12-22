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
	"regia/internal/modules/testmgmt/internal/testsql"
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
	q := testsql.New(tx)
	row, err := q.GetRun(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("run", "", "esecuzione inesistente")
	}
	if err != nil {
		return nil, err
	}
	v.ID, v.Origin, v.Status, v.CaseVersion, v.Preconditions, v.ItemID, v.Tester = row.ID, row.Origin, row.Status, intp32(row.CaseVersion), row.Preconditions, row.ItemID, row.Tester
	v.StartedAt, v.ExecutedAt, v.Duration, v.Notes, v.URL, v.Variant = row.StartedAt, row.ExecutedAt, intp32(row.DurationSeconds), row.Notes, row.Url, row.Variant
	caseID, caseKey, caseTitle, setID, completed := row.CaseID, row.CaseKey, &row.CaseTitle, row.CycleID, row.CompletedAt
	cyc := CycleRef{Name: row.CycleName, Version: row.CycleVersion, Environment: row.CycleEnvironment, ChangeNumber: row.CycleChange, Application: row.CycleApplication}
	links := row.Links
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
	steps, err := q.GetRunSteps(ctx, testsql.GetRunStepsParams{MemberID: actor.MemberID, RunID: v.ID})
	if err != nil {
		return nil, err
	}
	v.Steps = append(v.Steps, runStepsOf(steps)...)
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

// runStepsOf porta i passi letti dal database nella forma della vista.
func runStepsOf(rows []testsql.GetRunStepsRow) []RunStep {
	var out []RunStep
	for _, r := range rows {
		st := RunStep{Position: int(r.Position), Action: r.Action, Expected: r.Expected, Data: r.Data, Status: r.Status, Actual: r.Actual}
		if r.BugID != nil && r.BugKey != nil {
			st.Bug = &Ref{ID: *r.BugID, Key: *r.BugKey, Title: sqlval.Deref(r.BugTitle)}
		}
		if r.ExecutedAt != nil {
			x := r.ExecutedAt.Format(time.RFC3339)
			st.At = &x
		}
		out = append(out, st)
	}
	return out
}

// bugSpaces: gli spazi in cui l'attore può aprire un bug, quello del caso per primo.
func (s *Service) bugSpaces(ctx context.Context, tx pgx.Tx, actor engine.Actor, caseID *string) ([]string, error) {
	q := testsql.New(tx)
	all, err := q.ListBugSpaces(ctx, sqlval.Deref(caseID))
	if err != nil {
		return nil, err
	}
	var caseSpace string
	if caseID != nil {
		if caseSpace, err = q.ElementSpace(ctx, *caseID); err != nil {
			return nil, err
		}
	}
	out := []string{}
	for _, x := range all {
		r, err := s.eng.Rights(ctx, tx, actor, x.ID)
		if err != nil {
			return nil, err
		}
		if r.Write || (actor.Has(PermExecute) && r.Read && !r.Restricted && len(out) == 0 && x.ID == caseSpace) {
			out = append(out, x.Key)
		}
	}
	return out, nil
}

// bugPriorities: le opzioni del campo priorità dei bug, nell'ordine.
func bugPriorities(ctx context.Context, tx pgx.Tx) ([]string, error) {
	return testsql.New(tx).BugPriorityOptions(ctx)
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
	q := testsql.New(tx)
	if err := q.LockItem(ctx, itemID); err != nil {
		return nil, err
	}
	open, err := q.OpenRunOfItem(ctx, &itemID)
	if err == nil {
		return s.Run(ctx, tx, actor, open)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	info, err := q.ItemRunInfo(ctx, itemID)
	if err != nil {
		return nil, err
	}
	caseID, testKey, testName, env, variant := info.TestCaseID, info.TestKey, info.TestName, info.Environment, info.Variant
	_ = testKey
	_ = testName
	if caseID == nil {
		return nil, engine.InvalidCode("validation.testing.case_missing", "item", "il caso di test non c'è più")
	}
	c, err := s.Case(ctx, tx, actor, *caseID)
	if err != nil {
		return nil, err
	}
	runID, err := q.InsertRun(ctx, testsql.InsertRunParams{CycleID: cycleID, ItemID: itemID, CaseID: c.ID, CaseVersion: int32(c.StepsVersion), TestKey: c.Key,
		Name: c.Title, Environment: env, MemberID: sqlval.OptionalString(actor.MemberID), Variant: variant})
	if err != nil {
		return nil, err
	}
	if err := q.SetRunSourceKey(ctx, runID); err != nil {
		return nil, err
	}
	params := variantReplacer(variant)
	for i, st := range c.StepList {
		if err := q.InsertRunStep(ctx, testsql.InsertRunStepParams{RunID: runID, Position: int32(i + 1), Action: params.Replace(st.Action),
			Expected: params.Replace(st.Expected), Data: params.Replace(st.Data)}); err != nil {
			return nil, err
		}
	}
	if err := q.StartItem(ctx, itemID); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.run.start", EntityType: "test_run", EntityID: runID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Case string `json:"case"`
	}{c.Key}); err != nil {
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
	if err := testsql.New(tx).LockRun(ctx, id); err != nil {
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
	if err := testsql.New(tx).RecordStep(ctx, testsql.RecordStepParams{RunID: v.ID, Position: int32(pos), Status: in.Status, Actual: in.Actual}); err != nil {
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
	q := testsql.New(tx)
	if err := q.FinishRun(ctx, testsql.FinishRunParams{ID: v.ID, Status: status, Notes: strings.TrimSpace(in.Notes)}); err != nil {
		return nil, err
	}
	if v.ItemID != nil {
		if err := q.FinishItem(ctx, testsql.FinishItemParams{ID: *v.ItemID, Status: status}); err != nil {
			return nil, err
		}
	}
	if v.ItemID != nil {
		if err := s.decayItemCycle(ctx, tx, actor, *v.ItemID); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.run.finish", EntityType: "test_run", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Status string `json:"status"`
	}{status}); err != nil {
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
	q := testsql.New(tx)
	if err := q.DeleteRun(ctx, v.ID); err != nil {
		return err
	}
	if v.ItemID != nil {
		// Torna allo stato dell'ultima esecuzione conclusa, o «non eseguito».
		if err := q.RevertItemStatus(ctx, *v.ItemID); err != nil {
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
	if err := testsql.New(tx).LockRun(ctx, id); err != nil {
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
	if err := linkStepToBug(ctx, tx, actor, v, pos, bug.ID); err != nil {
		return nil, err
	}
	if err := registerNativeDefect(ctx, tx, v, bug, in.Severity); err != nil {
		return nil, err
	}
	if err := shareStepBug(ctx, tx, actor, v, bug, st); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.run.bug", EntityType: "test_run", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, stepBugPayload{Bug: bug.Key, Step: pos}); err != nil {
		return nil, err
	}
	return s.Run(ctx, tx, actor, v.ID)
}

// registerNativeDefect registra il bug appena aperto fra i difetti del ciclo e ne imposta la gravità, se indicata.
func registerNativeDefect(ctx context.Context, tx pgx.Tx, v *RunView, bug *engine.Element, severity string) error {
	// Una priorità illeggibile non blocca il bug: resta vuota, come prima.
	prio, _ := testsql.New(tx).BugPriorityName(ctx, &bug.ID)
	sets, changes := []string{}, []string{}
	if v.Cycle != nil {
		sets = append(sets, v.Cycle.ID)
		if v.Cycle.ChangeNumber != "" {
			changes = append(changes, v.Cycle.ChangeNumber)
		}
	}
	q := testsql.New(tx)
	if err := q.InsertNativeDefect(ctx, testsql.InsertNativeDefectParams{BugID: bug.ID, ExternalID: bug.Key, Project: bug.SpaceKey, Summary: bug.Title,
		Status: bug.State, Priority: prio, TestSetIds: sets, ChangeNumbers: changes}); err != nil {
		return err
	}
	if severity != "" {
		if !slices.Contains([]string{"critical", "high", "medium", "low"}, severity) {
			return planError(ctx)
		}
		if err := q.SetDefectSeverity(ctx, testsql.SetDefectSeverityParams{ElementID: bug.ID, Severity: severity}); err != nil {
			return err
		}
	}
	return nil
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
	rows, err := testsql.New(tx).ListCaseRuns(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out := make([]CaseRun, len(rows))
	for i, r := range rows {
		out[i] = CaseRun{Variant: r.Variant, ID: r.ID, Origin: r.Origin, Status: r.Status, InProgress: r.InProgress, Cycle: r.Cycle, CycleID: r.CycleID,
			Version: r.Version, Environment: r.Environment, Tester: r.Tester, ExecutedAt: r.ExecutedAt, CaseVersion: intp32(r.CaseVersion)}
	}
	return out, nil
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
	rows, err := testsql.New(tx).ListMyItems(ctx, sqlval.OptionalString(actor.MemberID))
	if err != nil {
		return nil, err
	}
	out := make([]MyItem, len(rows))
	for i, r := range rows {
		x := &out[i]
		x.ID, x.CaseID, x.CaseKey, x.CaseTitle, x.Status, x.OpenRunID = r.ID, r.CaseID, r.TestKey, r.TestName, r.Status, r.OpenRunID
		x.Cycle = CycleRef{ID: r.CycleID, Name: r.Name, Version: r.Release, Environment: r.Environment, ChangeNumber: r.ChangeNumber}
	}
	return out, nil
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
	if err := linkStepToBug(ctx, tx, actor, v, pos, bug.ID); err != nil {
		return nil, err
	}
	if err := trackStepBug(ctx, tx, actor, v, bug.ID); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.run.bug_link", EntityType: "test_run", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, stepBugPayload{Bug: bug.Key, Step: pos}); err != nil {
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
	q := testsql.New(tx)
	if err := q.UnlinkStepBug(ctx, testsql.UnlinkStepBugParams{RunID: v.ID, Position: int32(pos)}); err != nil {
		return nil, err
	}
	if v.Case != nil {
		if err := q.UnlinkCaseFromBug(ctx, testsql.UnlinkCaseFromBugParams{Relation: RelVerifies, CaseID: v.Case.ID, BugID: st.Bug.ID}); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.run.bug_unlink", EntityType: "test_run", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, stepBugPayload{Bug: st.Bug.Key, Step: pos}); err != nil {
		return nil, err
	}
	return s.Run(ctx, tx, actor, v.ID)
}

// intp32 converte un intero opzionale del database nel tipo della vista.
func intp32(v *int32) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

// stepBugPayload è il dettaglio che il registro conserva quando un bug si collega a un passo o se ne stacca.
type stepBugPayload struct {
	Bug  string `json:"bug"`
	Step int    `json:"step"`
}

// linkStepToBug collega il bug al passo e, se il caso c'è, il caso al bug con la relazione «verifica».
// A esecuzione conclusa il bug si aggiunge e basta: l'esito del passo non cambia.
func linkStepToBug(ctx context.Context, tx pgx.Tx, actor engine.Actor, v *RunView, pos int, bugID string) error {
	q := testsql.New(tx)
	if err := q.LinkStepBug(ctx, testsql.LinkStepBugParams{BugID: bugID, InProgress: v.InProgress, RunID: v.ID, Position: int32(pos)}); err != nil {
		return err
	}
	if v.Case == nil {
		return nil
	}
	return q.LinkCaseToTarget(ctx, testsql.LinkCaseToTargetParams{SourceID: v.Case.ID, TargetID: bugID, MemberID: sqlval.OptionalString(actor.MemberID), Relation: RelVerifies})
}
