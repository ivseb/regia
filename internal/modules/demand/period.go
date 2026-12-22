package demand

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/requestsql"
	"regia/internal/platform/sqlval"
)

// Stima di massima nel tempo: da quale a quale trimestre ci si aspetta il lavoro.
//
// È la finestra della richiesta (elements.start_at e due_at): la stessa che legge la roadmap e che il progetto
// eredita quando nasce. Qui si scrive per trimestre, quando un piano ancora non c'è: dal primo giorno del
// trimestre d'inizio all'ultimo del trimestre di fine. Quando gli impatti hanno le loro date la finestra la
// calcola il piano (planning.save), e da qui si legge soltanto.

// Fatti per le condizioni del processo («planned_start: presente»).
const (
	FactPeriodStart = "planned_start"
	FactPeriodEnd   = "planned_end"
	lockPeriod      = "period"
)

// quarter è un trimestre: anno e numero (1-4).
type quarter struct{ year, n int }

// parseQuarter legge «2027-Q1».
func parseQuarter(s string) (quarter, error) {
	var q quarter
	if _, err := fmt.Sscanf(s, "%4d-Q%1d", &q.year, &q.n); err != nil || len(s) != 7 || q.n < 1 || q.n > 4 || q.year < 2000 || q.year > 2100 {
		return q, fmt.Errorf("trimestre non valido")
	}
	return q, nil
}

func (q quarter) start() time.Time {
	return time.Date(q.year, time.Month(3*(q.n-1)+1), 1, 0, 0, 0, 0, time.UTC)
}

// end è l'ultimo giorno del trimestre.
func (q quarter) end() time.Time { return q.start().AddDate(0, 3, -1) }

// String formatta il trimestre come «2027-Q1», il formato che parseQuarter rilegge.
func (q quarter) String() string { return fmt.Sprintf("%04d-Q%d", q.year, q.n) }

func (q quarter) before(o quarter) bool { return q.year < o.year || (q.year == o.year && q.n < o.n) }

// quarterOf è il trimestre in cui cade un giorno.
func quarterOf(t time.Time) quarter {
	t = t.UTC()
	return quarter{t.Year(), (int(t.Month())-1)/3 + 1}
}

// periodOf è il periodo previsto della richiesta, per trimestre; nil se la finestra manca.
func periodOf(el *engine.Element) (from, to *string) {
	if el.StartAt == nil || el.DueAt == nil {
		return nil, nil
	}
	f, t := quarterOf(*el.StartAt).String(), quarterOf(*el.DueAt).String()
	return &f, &t
}

// validatePeriod: i due trimestri si danno insieme; "" su entrambi toglie il periodo.
func (d Data) validatePeriod() error {
	if d.PeriodFrom == nil && d.PeriodTo == nil {
		return nil
	}
	if d.PeriodFrom == nil || d.PeriodTo == nil || (*d.PeriodFrom == "") != (*d.PeriodTo == "") {
		return engine.InvalidCode("validation.demand.period_both", "period_from", "indica sia il trimestre d'inizio sia quello di fine")
	}
	if *d.PeriodFrom == "" {
		return nil
	}
	from, err := parseQuarter(*d.PeriodFrom)
	if err != nil {
		return engine.InvalidCode("validation.demand.period_format", "period_from", "trimestre non valido, formato AAAA-Qn (2027-Q1)")
	}
	to, err := parseQuarter(*d.PeriodTo)
	if err != nil {
		return engine.InvalidCode("validation.demand.period_format", "period_to", "trimestre non valido, formato AAAA-Qn (2027-Q1)")
	}
	if to.before(from) {
		return engine.InvalidCode("validation.demand.period_range", "period_to", "il trimestre di fine viene prima di quello d'inizio")
	}
	return nil
}

// periodChanges dice se la modifica cambia davvero il periodo della richiesta.
func (d Data) periodChanges(el *engine.Element) bool {
	if d.PeriodFrom == nil || d.PeriodTo == nil {
		return false
	}
	from, to := periodOf(el)
	if from == nil {
		return *d.PeriodFrom != ""
	}
	return *d.PeriodFrom != *from || *d.PeriodTo != *to
}

// plannedByImpacts: almeno un impatto non annullato della richiesta ha le sue date. Da lì la finestra è del piano.
func plannedByImpacts(ctx context.Context, tx pgx.Tx, requestID string) (bool, error) {
	return requestsql.New(tx).PlannedByImpacts(ctx, requestID)
}

type periodChange struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// writePeriod scrive la finestra della richiesta dai due trimestri e lo lascia nella storia.
func (s *Service) writePeriod(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, d Data) error {
	if !d.periodChanges(el) {
		return nil
	}
	planned, err := plannedByImpacts(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	if planned {
		return engine.InvalidCode("validation.demand.period_from_plan", "period_from",
			"le date della richiesta vengono dal piano degli impatti: si spostano dal piano")
	}
	var start, end *time.Time
	var payload periodChange
	if *d.PeriodFrom != "" {
		from, _ := parseQuarter(*d.PeriodFrom)
		to, _ := parseQuarter(*d.PeriodTo)
		a, b := from.start(), to.end()
		start, end = &a, &b
		payload = periodChange{Start: a.Format(time.DateOnly), End: b.Format(time.DateOnly)}
	}
	if err := requestsql.New(tx).WritePeriod(ctx, requestsql.WritePeriodParams{
		ID: el.ID, StartAt: start, DueAt: end, UpdatedBy: sqlval.OptionalString(actor.MemberID),
	}); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "schedule", "window", payload, nil)
}
