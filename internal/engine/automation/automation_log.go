package automation

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/element"
	"regia/internal/engine/internal/controlsql"
	"regia/internal/platform/sqlval"
)

// Registro delle esecuzioni delle automazioni (automation_log, migrazione 0153): una riga ogni
// volta che una regola scatta su un elemento e fa qualcosa, sugli eventi e nei giri a tempo. La
// pagina «Automazioni» della configurazione lo legge con AutomationRuns (process.admin).

// Esiti di un'esecuzione.
const (
	RunApplied    = "applied"     // tutte le azioni sono andate
	RunNotApplied = "not_applied" // almeno un'azione non si è potuta applicare (il motivo è nella nota)
	RunError      = "error"       // il giro a tempo è fallito: effetti annullati
)

// notAppliedPrefix apre la nota di un'azione che non si è potuta applicare (runRuleAction).
const notAppliedPrefix = "non applicata: "

// logKeepDays: le righe più vecchie si cancellano al giro del lavoratore (la storia
// dell'elemento e l'audit restano).
const logKeepDays = 365

// runOutcome riassume le note delle azioni di un'esecuzione: esito e nota unica.
func runOutcome(notes []string) (status, note string) {
	status = RunApplied
	var parts []string
	for _, n := range notes {
		if strings.HasPrefix(n, notAppliedPrefix) {
			status = RunNotApplied
		}
		if n != "" {
			parts = append(parts, n)
		}
	}
	return status, strings.Join(parts, "; ")
}

// logRun scrive una riga del registro, nella transazione dell'esecuzione.
func logRun(ctx context.Context, tx pgx.Tx, run *element.RuleRun, elementID, actorID, status, note string) error {
	if r := []rune(note); len(r) > 1000 {
		note = string(r[:999]) + "…"
	}
	name := run.Rule.Name
	if r := []rune(name); len(r) > 200 {
		name = string(r[:200])
	}
	var version *int32
	if run.Version > 0 {
		v := int32(run.Version)
		version = &v
	}
	return controlsql.New(tx).InsertAutomationLog(ctx, controlsql.InsertAutomationLogParams{
		ProcessID: sqlval.OptionalString(run.ProcessID), Version: version, RuleKey: run.Rule.Key, RuleName: name,
		Event: run.Event, ElementID: elementID, Occurrence: run.Occurrence, Status: status, Note: note,
		System: run.System, ActorID: sqlval.OptionalString(actorID)})
}

// AutomationRun è una riga del registro, con i nomi per la pagina.
type AutomationRun struct {
	ID           int64     `json:"id"`
	At           time.Time `json:"at"`
	RuleKey      string    `json:"rule_key"`
	RuleName     string    `json:"rule_name"`
	Event        string    `json:"event"`
	ProcessKey   string    `json:"process_key,omitempty"`
	ProcessName  string    `json:"process_name,omitempty"`
	Version      int       `json:"version,omitempty"`
	ElementKey   string    `json:"element_key"`
	ElementTitle string    `json:"element_title"`
	Occurrence   string    `json:"occurrence,omitempty"`
	Status       string    `json:"status"`
	Note         string    `json:"note,omitempty"`
	System       bool      `json:"system"`
	Actor        string    `json:"actor,omitempty"`
}

// AutomationRunFilter: filtri della pagina. Vuoti = tutto.
type AutomationRunFilter struct {
	Status  string // applied | not_applied | error | problems (not_applied + error)
	Process string // chiave o id del processo
	Days    int    // ultimi N giorni (0 = sempre)
	Before  int64  // per pagine successive: righe con id minore
	Limit   int
}

// AutomationRuns elenca le esecuzioni delle automazioni dell'organizzazione, dalla più recente
// (process.admin). more dice se ce ne sono altre oltre il limite.
func (s *Service) AutomationRuns(ctx context.Context, tx pgx.Tx, actor core.Actor, f AutomationRunFilter) (items []AutomationRun, more bool, err error) {
	if err := RequireProcessAny(ctx, tx, actor); err != nil {
		return nil, false, err
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	p := controlsql.AutomationRunsParams{Process: f.Process, Before: f.Before, MaxRows: int32(f.Limit + 1)}
	switch f.Status {
	case "":
	case RunApplied, RunNotApplied, RunError:
		p.Status = f.Status
	case "problems":
		p.Problems = true
	default:
		return nil, false, core.InvalidCode("validation.out_of_range", "status", "esito %q non valido (applied, not_applied, error, problems)", f.Status)
	}
	if f.Days > 0 {
		p.Days = int32(min(f.Days, 3660))
	}
	if f.Before <= 0 {
		p.Before = 0
	}
	rows, err := controlsql.New(tx).AutomationRuns(ctx, p)
	if err != nil {
		return nil, false, err
	}
	items = make([]AutomationRun, len(rows))
	for i, r := range rows {
		items[i] = AutomationRun{ID: r.ID, At: r.At, RuleKey: r.RuleKey, RuleName: r.RuleName, Event: r.Event,
			ProcessKey: r.ProcessKey, ProcessName: r.ProcessName, Version: int(r.Version), ElementKey: r.ElementKey,
			ElementTitle: r.ElementTitle, Occurrence: r.Occurrence, Status: r.Status, Note: r.Note, System: r.System, Actor: r.Actor}
	}
	if len(items) > f.Limit {
		items, more = items[:f.Limit], true
	}
	return items, more, nil
}
