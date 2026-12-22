package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/controlsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// Lavoratore delle automazioni: esegue le regole a tempo («at:») e periodiche («every:»).
//
//   - Fuso: tenants.default_timezone (predefinito Europe/Rome). «Oggi» è il giorno in quel fuso;
//     una data senza ora (campo data, scadenza, inizio) vale a mezzanotte di quel giorno.
//   - Ora: le occorrenze di oggi scattano dal primo giro dopo run_hour (automation_settings).
//   - Idempotenza: prima di eseguire si «prenota» la riga di rule_runs (unica per processo,
//     regola, elemento e occorrenza). Una riga già presente vuol dire: già fatto.
//   - Recupero: un'occorrenza scatta se è caduta negli ultimi recoveryDays giorni e non prima
//     della pubblicazione della versione (una regola nuova non scatta su date passate).
//   - Condizione: si valuta una volta, all'occorrenza; se è falsa la riga resta «skipped».
//   - Tetto: al più max_per_run prenotazioni per giro e per tenant; le altre al giro dopo.
//   - Ogni esecuzione è una transazione a sé, con le azioni in un savepoint: un'azione che
//     fallisce lascia la riga in «error» con il motivo, senza fermare le altre.
//   - Elementi: quelli non cancellati, non in bozza e non chiusi (categoria done o cancelled).

const (
	recoveryDays = 7
	// skippedKeepDays: le righe «skipped» servono solo all'idempotenza della finestra di recupero.
	skippedKeepDays = 30
)

// AutomationSettings sono le impostazioni del tenant (automation_settings).
type AutomationSettings struct {
	Enabled   bool `json:"enabled"`
	RunHour   int  `json:"run_hour"`
	MaxPerRun int  `json:"max_per_run"`
}

// GetAutomationSettings legge le impostazioni (i predefiniti se il tenant non le ha cambiate).
func GetAutomationSettings(ctx context.Context, tx pgx.Tx) (AutomationSettings, error) {
	st := AutomationSettings{Enabled: true, RunHour: 8, MaxPerRun: 200}
	row, err := controlsql.New(tx).AutomationSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	return AutomationSettings{Enabled: row.Enabled, RunHour: int(row.RunHour), MaxPerRun: int(row.MaxPerRun)}, nil
}

// SetAutomationSettings salva le impostazioni (process.admin).
func SetAutomationSettings(ctx context.Context, tx pgx.Tx, actor Actor, st AutomationSettings) (AutomationSettings, error) {
	if err := requireProcessArea(ctx, tx, actor); err != nil {
		return st, err
	}
	if st.RunHour < 0 || st.RunHour > 23 {
		return st, invalidCode("validation.out_of_range", "run_hour", "ora non valida (0-23)")
	}
	if st.MaxPerRun < 1 || st.MaxPerRun > 5000 {
		return st, invalidCode("validation.out_of_range", "max_per_run", "tetto non valido (1-5000)")
	}
	if err := controlsql.New(tx).SaveAutomationSettings(ctx, controlsql.SaveAutomationSettingsParams{
		Enabled: st.Enabled, RunHour: int32(st.RunHour), MaxPerRun: int32(st.MaxPerRun)}); err != nil {
		return st, err
	}
	err := audit.AppendPayload(ctx, tx, audit.Event{Action: "automation.settings", EntityType: "automation", ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, automationSettingsAudit{Enabled: st.Enabled, RunHour: st.RunHour, MaxPerRun: st.MaxPerRun})
	return st, err
}

// --- Date dell'elemento ---

// DateSource è una data dell'elemento a cui si può legare un evento «at:».
type DateSource struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Source: base (scadenza, inizio) | field (campo data del tipo) | module.
	Source string `json:"source"`
	sql    string // select element_id, at …
}

// DescribeDate registra una data offerta da un modulo per un tipo di elemento. sql è una query
// che restituisce le colonne element_id (uuid) e at (timestamptz) per gli elementi del tipo.
func (s *Service) DescribeDate(typeKey, key, name, sql string) {
	r := &s.editor
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dates == nil {
		r.dates = map[string][]DateSource{}
	}
	r.dates[typeKey] = append(slices.DeleteFunc(r.dates[typeKey], func(d DateSource) bool { return d.Key == key }),
		DateSource{Key: key, Name: name, Source: "module", sql: sql})
}

// DateSources elenca le date del tipo: scadenza e inizio, i campi data, quelle dei moduli.
func (s *Service) DateSources(ctx context.Context, tx pgx.Tx, typeID string) ([]DateSource, error) {
	out := []DateSource{
		{Key: "due", Name: "Scadenza", Source: "base", sql: "select id as element_id, due_at as at from elements where due_at is not null"},
		{Key: "start", Name: "Inizio", Source: "base", sql: "select id as element_id, start_at as at from elements where start_at is not null"},
	}
	q := controlsql.New(tx)
	fields, err := q.DateFieldsOfType(ctx, typeID)
	if err != nil {
		return nil, err
	}
	typeKey := ""
	for _, f := range fields {
		typeKey = f.TypeKey
		// La data di un campo è una sorgente testuale perché DateSource.sql è una query composta a runtime
		// (le date dei moduli ne portano una propria): l'id viene dal database, mai dall'utente.
		out = append(out, DateSource{Key: "field." + f.Key, Name: f.Name, Source: "field",
			sql: fmt.Sprintf("select element_id, min(v_ts) as at from element_values where field_id = '%s' and v_ts is not null group by element_id", f.ID)})
	}
	if typeKey == "" {
		var err error
		if typeKey, err = q.ElementTypeKey(ctx, typeID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	s.editor.mu.RLock()
	out = append(out, s.editor.dates[typeKey]...)
	s.editor.mu.RUnlock()
	return out, nil
}

func findDate(ds []DateSource, key string) (DateSource, bool) {
	for _, d := range ds {
		if d.Key == key {
			return d, true
		}
	}
	return DateSource{}, false
}

// tenantDay è il giorno di una data nel fuso del tenant. Le date senza ora sono salvate a
// mezzanotte UTC: valgono quel giorno (cioè mezzanotte ora del tenant), senza conversioni.
func tenantDay(t time.Time, loc *time.Location) time.Time {
	u := t.UTC()
	if u.Hour() == 0 && u.Minute() == 0 && u.Second() == 0 {
		return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
	}
	l := t.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// isoWeekday: 1 = lunedì … 7 = domenica.
func isoWeekday(t time.Time) int {
	if w := int(t.Weekday()); w != 0 {
		return w
	}
	return 7
}

// --- Il lavoratore ---

// RunAutomations esegue i giri a intervalli finché ctx non è chiuso.
func (s *Service) RunAutomations(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	run := func() {
		finish := telemetry.Job(ctx, "automations")
		n, err := s.CheckAutomations(ctx, d, time.Now())
		finish(n, err)
		if err != nil {
			log.Warn("automazioni a tempo", "error", err)
		} else if n > 0 {
			log.Info("automazioni a tempo eseguite", "count", n)
		}
	}
	run()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

// CheckAutomations fa un giro su tutti i tenant (solo l'elenco passa dal ruolo di piattaforma).
// Restituisce le esecuzioni andate a buon fine.
func (s *Service) CheckAutomations(ctx context.Context, d *db.DB, now time.Time) (int, error) {
	tenants, err := controlsql.New(d.Owner).TenantIDs(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, t := range tenants {
		n, err := s.CheckAutomationsTenant(ctx, d, t, now)
		total += n
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// timedRule è una regola a tempo o periodica di una versione in uso.
type timedRule struct {
	rule      Rule
	ev        RuleEvent
	w         *Workflow
	processID string
	versionID string
	version   int
	typeID    string
	published time.Time
}

// candidate è un'occorrenza da eseguire.
type candidate struct {
	r          *timedRule
	elementID  string
	occurrence string
}

// CheckAutomationsTenant fa un giro nel tenant.
func (s *Service) CheckAutomationsTenant(ctx context.Context, d *db.DB, tenantID string, now time.Time) (int, error) {
	var cands []candidate
	var loc *time.Location
	var today time.Time
	err := d.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		st, err := GetAutomationSettings(ctx, tx)
		if err != nil || !st.Enabled {
			return err
		}
		q := controlsql.New(tx)
		if err := q.DeleteSkippedRuleRuns(ctx, now.AddDate(0, 0, -skippedKeepDays)); err != nil {
			return err
		}
		if err := q.DeleteOldAutomationLog(ctx, now.AddDate(0, 0, -logKeepDays)); err != nil {
			return err
		}
		loc = TenantLocation(ctx, tx)
		local := now.In(loc)
		today = dateOnly(local)
		hourOK := local.Hour() >= st.RunHour
		rules, err := s.timedRules(ctx, tx, loc)
		if err != nil {
			return err
		}
		budget := st.MaxPerRun
		for i := range rules {
			if budget <= 0 {
				break
			}
			found, err := s.occurrences(ctx, tx, &rules[i], loc, today, hourOK, budget)
			if err != nil {
				return err
			}
			cands = append(cands, found...)
			budget -= len(found)
		}
		return nil
	})
	if err != nil || len(cands) == 0 {
		return 0, err
	}
	done := 0
	var errs []error
	for _, c := range cands {
		ok, err := s.execute(ctx, d, tenantID, c, today)
		if err != nil {
			errs = append(errs, err)
		}
		if ok {
			done++
		}
	}
	return done, errors.Join(errs...)
}

// timedRules elenca le regole a tempo e periodiche delle versioni su cui c'è almeno un elemento.
func (s *Service) timedRules(ctx context.Context, tx pgx.Tx, loc *time.Location) ([]timedRule, error) {
	vers, err := controlsql.New(tx).TimedRuleVersions(ctx)
	if err != nil {
		return nil, err
	}
	var out []timedRule
	for _, v := range vers {
		var w Workflow
		if json.Unmarshal(v.Definition, &w) != nil {
			continue
		}
		w.compile()
		wp := &w
		for _, r := range w.Rules {
			ev, err := ParseRuleEvent(r.On)
			if err != nil || !ev.Timed() {
				continue
			}
			out = append(out, timedRule{rule: r, ev: ev, w: wp, processID: v.ProcessID, versionID: v.ID, version: int(v.Number),
				typeID: v.TypeID, published: tenantDay(v.Published, loc)})
		}
	}
	return out, nil
}

// openElements è il filtro degli elementi su cui una regola può agire. Resta testuale perché si
// compone con le date che i moduli descrivono con DescribeDate (query a runtime); le letture
// senza sorgente di date lo ripetono nei file .sql di controlsql.
const openElements = `e.deleted_at is null and not e.is_draft and e.number is not null
	and not exists (select 1 from options o where o.tenant_id = e.tenant_id and o.id = e.state_id and o.category in ('done', 'cancelled'))`

// occurrences trova le occorrenze dovute di una regola non ancora eseguite (al più limit).
func (s *Service) occurrences(ctx context.Context, tx pgx.Tx, r *timedRule, loc *time.Location, today time.Time, hourOK bool, limit int) ([]candidate, error) {
	low := today.AddDate(0, 0, -recoveryDays)
	if r.published.After(low) {
		low = r.published
	}
	if !hourOK {
		today = today.AddDate(0, 0, -1) // le occorrenze di oggi aspettano l'ora del tenant
	}
	if today.Before(low) {
		return nil, nil
	}
	if r.ev.Kind == "every" {
		return everyOccurrences(ctx, tx, r, today, low, limit)
	}
	return s.dateOccurrences(ctx, tx, r, loc, today, low, limit)
}

// everyOccurrences è il caso delle regole periodiche: l'ultima occorrenza del giorno scelto, non oltre oggi e non prima di low.
func everyOccurrences(ctx context.Context, tx pgx.Tx, r *timedRule, today, low time.Time, limit int) ([]candidate, error) {
	var out []candidate
	day := today
	if r.ev.Weekday != 0 {
		// L'ultimo giorno della settimana scelto, non oltre oggi e non prima di low.
		for isoWeekday(day) != r.ev.Weekday {
			day = day.AddDate(0, 0, -1)
		}
	}
	if day.Before(low) {
		return nil, nil
	}
	occ := day.Format(time.DateOnly)
	ids, err := controlsql.New(tx).OpenElementsDueEvery(ctx, controlsql.OpenElementsDueEveryParams{
		VersionID: r.versionID, ProcessID: r.processID, RuleKey: r.rule.Key, Occurrence: occ, MaxRows: int32(limit)})
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		out = append(out, candidate{r: r, elementID: id, occurrence: occ})
	}
	return out, nil
}

// dateOccurrences è il caso delle regole legate a una data: gli elementi la cui data, spostata dello scarto, cade
// nella finestra [low, today] e la cui occorrenza non è già stata eseguita.
func (s *Service) dateOccurrences(ctx context.Context, tx pgx.Tx, r *timedRule, loc *time.Location, today, low time.Time, limit int) ([]candidate, error) {
	var out []candidate
	ds, err := s.DateSources(ctx, tx, r.typeID)
	if err != nil {
		return nil, err
	}
	src, ok := findDate(ds, r.ev.Date)
	if !ok {
		return nil, nil // data non più disponibile (campo tolto dal tipo): la validazione lo segnala
	}
	// Le date che, spostate di offset giorni, cadono nella finestra [low, today] (con un giorno
	// di margine per il fuso; il controllo esatto è sotto).
	from := low.AddDate(0, 0, -r.ev.Offset-1)
	to := today.AddDate(0, 0, -r.ev.Offset+2)
	// SQL testuale: la sorgente della data (src.sql) è una query dei moduli composta a runtime.
	rows, err := tx.Query(ctx, `with d as (`+src.sql+`)
		select e.id::text, d.at from elements e join d on d.element_id = e.id
		where e.process_version_id = $1 and `+openElements+` and d.at >= $2 and d.at < $3
		order by d.at, e.number`, r.versionID, from, to)
	if err != nil {
		return nil, err
	}
	type hit struct {
		id string
		at time.Time
	}
	hits, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (hit, error) {
		var h hit
		err := row.Scan(&h.id, &h.at)
		return h, err
	})
	if err != nil {
		return nil, err
	}
	if len(hits) == 0 {
		return nil, nil
	}
	done := map[string]bool{}
	keys, err := controlsql.New(tx).RuleRunKeys(ctx, controlsql.RuleRunKeysParams{
		ProcessID: r.processID, RuleKey: r.rule.Key, Days: recoveryDays + skippedKeepDays})
	if err != nil {
		return nil, err
	}
	for _, k := range keys {
		done[k] = true
	}
	for _, h := range hits {
		occDay := tenantDay(h.at, loc).AddDate(0, 0, r.ev.Offset)
		if occDay.Before(low) || occDay.After(today) {
			continue
		}
		occ := occDay.Format(time.DateOnly)
		if done[h.id+"|"+occ] {
			continue
		}
		out = append(out, candidate{r: r, elementID: h.id, occurrence: occ})
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// execute esegue un'occorrenza nella sua transazione. ok = azioni eseguite (anche senza effetto).
func (s *Service) execute(ctx context.Context, d *db.DB, tenantID string, c candidate, today time.Time) (bool, error) {
	ok := false
	err := d.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := controlsql.New(tx)
		runID, err := q.InsertRuleRun(ctx, controlsql.InsertRuleRunParams{ProcessID: c.r.processID, VersionID: c.r.versionID,
			RuleKey: c.r.rule.Key, ElementID: c.elementID, Occurrence: c.occurrence, Event: c.r.rule.On})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // l'ha già presa un altro giro
		}
		if err != nil {
			return err
		}
		finish := func(status, note string) error {
			return q.FinishRuleRun(ctx, controlsql.FinishRuleRunParams{ID: runID, Status: status, Note: note})
		}
		el, err := s.Get(ctx, tx, SystemReader, c.elementID)
		if errors.Is(err, ErrNotFound) {
			return finish("skipped", "elemento non disponibile")
		}
		if err != nil {
			return err
		}
		f, err := s.ElementFacts(ctx, tx, el)
		if err != nil {
			return err
		}
		if c.r.rule.When != "" && !c.r.w.cond(c.r.rule.When).Eval(f) {
			return finish("skipped", "")
		}
		run := &RuleRun{Rule: c.r.rule, ProcessID: c.r.processID, VersionID: c.r.versionID, Version: c.r.version,
			Event: c.r.rule.On, Occurrence: c.occurrence, Facts: f, System: true, Today: today.Format(time.DateOnly)}
		id := c.r.processID + "/" + c.r.rule.Key + "/" + el.ID
		system := Actor{Permissions: []string{"*"}}
		sp, err := tx.Begin(ctx)
		if err != nil {
			return err
		}
		notes, did, failed := s.runTimedActions(ctx, sp, system, el, c, run, id)
		if failed != "" {
			_ = sp.Rollback(ctx)
		} else if err := sp.Commit(ctx); err != nil {
			return err
		}
		status, note := "ok", strings.Join(notes, "; ")
		if failed != "" {
			status, note = "error", failed
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "automation.run", EntityType: el.TypeKey, EntityID: el.ID},
			ruleRunAudit{ruleRunRecord: run.record(), Status: status, Note: note}); err != nil {
			return err
		}
		// Il registro delle esecuzioni (automation_log.go): gli errori e le esecuzioni che hanno fatto qualcosa.
		switch {
		case failed != "":
			err = logRun(ctx, tx, run, el.ID, "", RunError, failed)
		case did:
			st, n := runOutcome(notes)
			err = logRun(ctx, tx, run, el.ID, "", st, n)
		}
		if err != nil {
			return err
		}
		ok = failed == ""
		return finish(status, note)
	})
	return ok, err
}

// runTimedActions esegue le azioni della regola sul savepoint: si ferma al primo errore (restituito in failed);
// did dice se almeno un'azione ha avuto effetto.
func (s *Service) runTimedActions(ctx context.Context, sp pgx.Tx, system Actor, el *Element, c candidate, run *RuleRun, id string) (notes []string, did bool, failed string) {
	for _, a := range c.r.rule.Actions {
		actx := context.WithValue(withRule(ctx, id, automationKinds[a.Kind]), runKey{}, run)
		note, err := s.runRuleAction(actx, sp, system, el, a)
		if errors.Is(err, ErrNoEffect) {
			continue
		}
		if err != nil {
			return notes, did, a.Kind + ": " + err.Error()
		}
		if err := addActivity(ctx, sp, el.ID, "", "rule", c.r.rule.Key, ruleActionRecord{ruleRunRecord: run.record(), Action: a.Kind, Note: note}, nil); err != nil {
			return notes, did, err.Error()
		}
		did = true
		if note != "" {
			notes = append(notes, note)
		}
	}
	return notes, did, ""
}

// --- Esecuzioni di una regola (sola lettura) ---

// RuleRunItem è un'esecuzione di una regola a tempo o periodica.
type RuleRunItem struct {
	ElementKey   string    `json:"element_key"`
	ElementTitle string    `json:"element_title"`
	Occurrence   string    `json:"occurrence"`
	Version      int       `json:"version"`
	Status       string    `json:"status"`
	Note         string    `json:"note,omitempty"`
	FiredAt      time.Time `json:"fired_at"`
}

// RuleRuns elenca le ultime esecuzioni di una regola di un processo (process.admin).
func (s *Service) RuleRuns(ctx context.Context, tx pgx.Tx, actor Actor, processKey, ruleKey string, limit int) ([]RuleRunItem, error) {
	if err := requireProcess(ctx, tx, actor, processKey); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := controlsql.New(tx).RuleRunsOfRule(ctx, controlsql.RuleRunsOfRuleParams{Process: processKey, RuleKey: ruleKey, MaxRows: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]RuleRunItem, len(rows))
	for i, r := range rows {
		out[i] = RuleRunItem{ElementKey: r.ElementKey, ElementTitle: r.ElementTitle, Occurrence: r.Occurrence,
			Version: int(r.Version), Status: r.Status, Note: r.Note, FiredAt: r.FiredAt}
	}
	return out, nil
}

// --- Anteprima ---

// RulePreview è l'anteprima di una regola: quanti elementi del tipo la farebbero scattare.
type RulePreview struct {
	ConditionCount
	Event RuleEvent `json:"event"`
	// From e To: la finestra dell'anteprima (giorni nel fuso del tenant).
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// PreviewRule conta gli elementi del tipo (leggibili dalla persona) su cui la regola
// scatterebbe: per «at:» nei prossimi days giorni (occorrenze da oggi a oggi+days, con la
// condizione valutata sui dati di oggi), per «every:» al prossimo giro, per gli altri eventi
// oggi (come /conditions/count).
func (s *Service) PreviewRule(ctx context.Context, tx pgx.Tx, actor Actor, typeKey, on, when string, days int) (*RulePreview, error) {
	if err := requireProcessAny(ctx, tx, actor); err != nil {
		return nil, err
	}
	ev, err := ParseRuleEvent(on)
	if err != nil {
		return &RulePreview{ConditionCount: ConditionCount{Error: err.Error(), Items: []ConditionItem{}}}, nil
	}
	if days <= 0 || days > 366 {
		days = 30
	}
	if !ev.Timed() {
		cc, err := s.CountCondition(ctx, tx, actor, when, typeKey)
		if err != nil {
			return nil, err
		}
		return &RulePreview{ConditionCount: *cc, Event: ev}, nil
	}
	out := &RulePreview{ConditionCount: ConditionCount{Items: []ConditionItem{}}, Event: ev}
	c, err := ParseCondition(when)
	if err != nil {
		out.Error = err.Error()
		return out, nil
	}
	out.OK = true
	t, err := LoadType(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	loc := TenantLocation(ctx, tx)
	today := dateOnly(time.Now().In(loc))
	last := today.AddDate(0, 0, days)
	out.From, out.To = previewWindow(ev, today, last)
	dates, ok, err := s.previewDates(ctx, tx, t.ID, ev)
	if err != nil {
		return nil, err
	}
	if !ok {
		out.OK, out.Error = false, fmt.Sprintf("data %q non disponibile per il tipo", ev.Date)
		return out, nil
	}
	ids, err := controlsql.New(tx).OpenElementIDsOfType(ctx, controlsql.OpenElementIDsOfTypeParams{TypeID: t.ID, MaxRows: maxCountElements + 1})
	if err != nil {
		return nil, err
	}
	if len(ids) > maxCountElements {
		ids, out.Truncated = ids[:maxCountElements], true
	}
	for _, id := range ids {
		if ev.Kind == "at" && !previewInWindow(dates, id, ev, loc, today, last) {
			continue
		}
		el, err := s.Get(ctx, tx, actor, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out.Total++
		if err := s.previewMatch(ctx, tx, c, el, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// previewMatch valuta la condizione sui dati dell'elemento e, se è vera, lo conta tra i corrispondenti (e tra i primi cinque esempi).
func (s *Service) previewMatch(ctx context.Context, tx pgx.Tx, c Condition, el *Element, out *RulePreview) error {
	f, err := s.ElementFacts(ctx, tx, el)
	if err != nil {
		return err
	}
	if c.Eval(f) {
		out.Matched++
		if len(out.Items) < 5 {
			out.Items = append(out.Items, ConditionItem{Key: el.Key, Title: el.Title})
		}
	}
	return nil
}

// previewWindow dà la finestra dell'anteprima: per le regole periodiche il prossimo giro, per le altre da oggi a last.
func previewWindow(ev RuleEvent, today, last time.Time) (from, to string) {
	if ev.Kind == "every" {
		next := today
		for ev.Weekday != 0 && isoWeekday(next) != ev.Weekday {
			next = next.AddDate(0, 0, 1)
		}
		return next.Format(time.DateOnly), next.Format(time.DateOnly)
	}
	return today.Format(time.DateOnly), last.Format(time.DateOnly)
}

// previewDates legge la data di ogni elemento del tipo per le regole «at:»; ok = false se la data non è
// più disponibile per il tipo. Per gli altri eventi non legge niente.
func (s *Service) previewDates(ctx context.Context, tx pgx.Tx, typeID string, ev RuleEvent) (dates map[string]time.Time, ok bool, err error) {
	dates = map[string]time.Time{}
	if ev.Kind != "at" {
		return dates, true, nil
	}
	ds, err := s.DateSources(ctx, tx, typeID)
	if err != nil {
		return nil, false, err
	}
	src, found := findDate(ds, ev.Date)
	if !found {
		return nil, false, nil
	}
	// SQL testuale: come in occurrences, la sorgente della data arriva dai moduli.
	rows, err := tx.Query(ctx, `with d as (`+src.sql+`) select d.element_id::text, d.at from d
		join elements e on e.id = d.element_id where e.type_id = $1`, typeID)
	if err != nil {
		return nil, false, err
	}
	var id string
	var at time.Time
	if _, err := pgx.ForEachRow(rows, []any{&id, &at}, func() error { dates[id] = at; return nil }); err != nil {
		return nil, false, err
	}
	return dates, true, nil
}

// previewInWindow dice se l'occorrenza dell'elemento (la sua data spostata dello scarto) cade tra oggi e last.
func previewInWindow(dates map[string]time.Time, id string, ev RuleEvent, loc *time.Location, today, last time.Time) bool {
	at, ok := dates[id]
	if !ok {
		return false
	}
	occ := tenantDay(at, loc).AddDate(0, 0, ev.Offset)
	return !occ.Before(today) && !occ.After(last)
}
