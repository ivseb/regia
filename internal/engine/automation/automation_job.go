package automation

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

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/element"
	"regia/internal/engine/internal/controlsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/modules"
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
func SetAutomationSettings(ctx context.Context, tx pgx.Tx, actor core.Actor, st AutomationSettings) (AutomationSettings, error) {
	if err := RequireProcessArea(ctx, tx, actor); err != nil {
		return st, err
	}
	if st.RunHour < 0 || st.RunHour > 23 {
		return st, core.InvalidCode("validation.out_of_range", "run_hour", "ora non valida (0-23)")
	}
	if st.MaxPerRun < 1 || st.MaxPerRun > 5000 {
		return st, core.InvalidCode("validation.out_of_range", "max_per_run", "tetto non valido (1-5000)")
	}
	if err := controlsql.New(tx).SaveAutomationSettings(ctx, controlsql.SaveAutomationSettingsParams{
		Enabled: st.Enabled, RunHour: int32(st.RunHour), MaxPerRun: int32(st.MaxPerRun)}); err != nil {
		return st, err
	}
	err := audit.AppendPayload(ctx, tx, audit.Event{Action: "automation.settings", EntityType: "automation", ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, config.AutomationSettingsAudit{Enabled: st.Enabled, RunHour: st.RunHour, MaxPerRun: st.MaxPerRun})
	return st, err
}

// DescribeDate registra una data offerta da un modulo per un tipo di elemento. sql è una query
// che restituisce le colonne element_id (uuid) e at (timestamptz) per gli elementi del tipo.
func (s *Service) DescribeDate(typeKey, key, name, sql string) {
	r := &s.Editor
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Dates == nil {
		r.Dates = map[string][]core.DateSource{}
	}
	r.Dates[typeKey] = append(slices.DeleteFunc(r.Dates[typeKey], func(d core.DateSource) bool { return d.Key == key }),
		core.DateSource{Key: key, Name: name, Source: "module", Sql: sql})
}

// DateSources elenca le date del tipo: scadenza e inizio, i campi data, quelle dei moduli.
func (s *Service) DateSources(ctx context.Context, tx pgx.Tx, typeID string) ([]core.DateSource, error) {
	out := []core.DateSource{
		{Key: "due", Name: "Scadenza", Source: "base", Sql: "select id as element_id, due_at as at from elements where due_at is not null"},
		{Key: "start", Name: "Inizio", Source: "base", Sql: "select id as element_id, start_at as at from elements where start_at is not null"},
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
		out = append(out, core.DateSource{Key: "field." + f.Key, Name: f.Name, Source: "field",
			Sql: fmt.Sprintf("select element_id, min(v_ts) as at from element_values where field_id = '%s' and v_ts is not null group by element_id", f.ID)})
	}
	if typeKey == "" {
		var err error
		if typeKey, err = q.ElementTypeKey(ctx, typeID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	s.Editor.Mu.RLock()
	out = append(out, s.Editor.Dates[typeKey]...)
	s.Editor.Mu.RUnlock()
	return out, nil
}

// FindDate cerca per chiave una data offerta da un modulo.
func FindDate(ds []core.DateSource, key string) (core.DateSource, bool) {
	for _, d := range ds {
		if d.Key == key {
			return d, true
		}
	}
	return core.DateSource{}, false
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
	rule      core.Rule
	ev        RuleEvent
	w         *core.Workflow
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
	off, err := modules.Off(ctx, tx)
	if err != nil {
		return nil, err
	}
	var out []timedRule
	for _, v := range vers {
		if off[modules.OfType(v.TypeKey)] {
			continue // solleciti e scadenze di elementi che nessuno può aprire
		}
		var w core.Workflow
		if json.Unmarshal(v.Definition, &w) != nil {
			continue
		}
		w.Compile()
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
	src, ok := FindDate(ds, r.ev.Date)
	if !ok {
		return nil, nil // data non più disponibile (campo tolto dal tipo): la validazione lo segnala
	}
	// Le date che, spostate di offset giorni, cadono nella finestra [low, today] (con un giorno
	// di margine per il fuso; il controllo esatto è sotto).
	from := low.AddDate(0, 0, -r.ev.Offset-1)
	to := today.AddDate(0, 0, -r.ev.Offset+2)
	// SQL testuale: la sorgente della data (src.sql) è una query dei moduli composta a runtime.
	rows, err := tx.Query(ctx, `with d as (`+src.Sql+`)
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
		if errors.Is(err, core.ErrNotFound) {
			return finish("skipped", "elemento non disponibile")
		}
		if err != nil {
			return err
		}
		f, err := s.ElementFacts(ctx, tx, el)
		if err != nil {
			return err
		}
		if c.r.rule.When != "" && !c.r.w.Cond(c.r.rule.When).Eval(f) {
			return finish("skipped", "")
		}
		run := &element.RuleRun{Rule: c.r.rule, ProcessID: c.r.processID, VersionID: c.r.versionID, Version: c.r.version,
			Event: c.r.rule.On, Occurrence: c.occurrence, Facts: f, System: true, Today: today.Format(time.DateOnly)}
		id := c.r.processID + "/" + c.r.rule.Key + "/" + el.ID
		system := core.Actor{Permissions: []string{"*"}}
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
			config.RuleRunAudit{RuleRunRecord: run.Record(), Status: status, Note: note}); err != nil {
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
func (s *Service) runTimedActions(ctx context.Context, sp pgx.Tx, system core.Actor, el *core.Element, c candidate, run *element.RuleRun, id string) (notes []string, did bool, failed string) {
	for _, a := range c.r.rule.Actions {
		actx := context.WithValue(withRule(ctx, id, core.AutomationKinds[a.Kind]), element.RunKey{}, run)
		note, err := s.runRuleAction(actx, sp, system, el, a)
		if errors.Is(err, core.ErrNoEffect) {
			continue
		}
		if err != nil {
			return notes, did, a.Kind + ": " + err.Error()
		}
		if err := config.AddActivity(ctx, sp, el.ID, "", "rule", c.r.rule.Key, config.RuleActionRecord{RuleRunRecord: run.Record(), Action: a.Kind, Note: note}, nil); err != nil {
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

// --- Anteprima ---
