package engine

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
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
func logRun(ctx context.Context, tx pgx.Tx, run *RuleRun, elementID, actorID, status, note string) error {
	if r := []rune(note); len(r) > 1000 {
		note = string(r[:999]) + "…"
	}
	name := run.Rule.Name
	if r := []rune(name); len(r) > 200 {
		name = string(r[:200])
	}
	var version any
	if run.Version > 0 {
		version = run.Version
	}
	_, err := tx.Exec(ctx, `insert into automation_log (tenant_id, process_id, version, rule_key, rule_name, event, element_id, occurrence, status, note, system, actor_id)
		values (app_tenant(), $1, $2, $3, $4, left($5, 200), $6, $7, $8, $9, $10, $11)`,
		sqlval.Nullable(run.ProcessID), version, run.Rule.Key, name, run.Event, elementID, run.Occurrence, status, note, run.System, sqlval.Nullable(actorID))
	return err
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
func (s *Service) AutomationRuns(ctx context.Context, tx pgx.Tx, actor Actor, f AutomationRunFilter) (items []AutomationRun, more bool, err error) {
	if err := requireProcessAny(ctx, tx, actor); err != nil {
		return nil, false, err
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	where := []string{"true"}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	switch f.Status {
	case "":
	case RunApplied, RunNotApplied, RunError:
		where = append(where, "l.status = "+arg(f.Status))
	case "problems":
		where = append(where, "l.status <> 'applied'")
	default:
		return nil, false, invalidCode("validation.out_of_range", "status", "esito %q non valido (applied, not_applied, error, problems)", f.Status)
	}
	if f.Process != "" {
		where = append(where, "(p.key = "+arg(f.Process)+" or p.id::text = "+arg(f.Process)+")")
	}
	if f.Days > 0 {
		where = append(where, "l.at >= now() - make_interval(days => "+arg(min(f.Days, 3660))+")")
	}
	if f.Before > 0 {
		where = append(where, "l.id < "+arg(f.Before))
	}
	rows, err := tx.Query(ctx, `select l.id, l.at, l.rule_key, l.rule_name, l.event, coalesce(p.key, ''), coalesce(p.name, ''), coalesce(l.version, 0),
			coalesce(e.ref, ''), e.title, l.occurrence, l.status, l.note, l.system, coalesce(m.display_name, '')
		from automation_log l
		join elements e on e.tenant_id = l.tenant_id and e.id = l.element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join process_definitions p on p.tenant_id = l.tenant_id and p.id = l.process_id
		left join members m on m.tenant_id = l.tenant_id and m.id = l.actor_id
		where `+strings.Join(where, " and ")+`
		order by l.id desc limit `+arg(f.Limit+1), args...)
	if err != nil {
		return nil, false, err
	}
	items, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (AutomationRun, error) {
		var it AutomationRun
		err := r.Scan(&it.ID, &it.At, &it.RuleKey, &it.RuleName, &it.Event, &it.ProcessKey, &it.ProcessName, &it.Version,
			&it.ElementKey, &it.ElementTitle, &it.Occurrence, &it.Status, &it.Note, &it.System, &it.Actor)
		return it, err
	})
	if err != nil {
		return nil, false, err
	}
	if len(items) > f.Limit {
		items, more = items[:f.Limit], true
	}
	return items, more, nil
}
