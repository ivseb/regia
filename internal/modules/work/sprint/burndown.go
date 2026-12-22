package sprint

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/board"
	"regia/internal/modules/work/internal/boardsql"
)

// Burndown dello sprint ricavato dalla storia degli stati (activities, kind "state"): per ogni
// giorno, punti (o elementi) ancora aperti a fine giornata fra quelli pianificati nello sprint
// a quella data. Gli elementi spostati alla chiusura (carried_over) restano nel conto fino
// alla fine; quelli annullati escono dal conto dal giorno dell'annullamento.

// Point è un valore del grafico in un giorno.
type Point struct {
	Day   string  `json:"day"` // AAAA-MM-GG
	Value float64 `json:"value"`
}

// Burndown è il grafico di uno sprint.
type Burndown struct {
	Sprint    board.SprintRef `json:"sprint"`
	Goal      string          `json:"goal"`
	Unit      string          `json:"unit"` // points | items
	Start     string          `json:"start"`
	End       string          `json:"end"`
	Committed float64         `json:"committed"` // all'avvio
	Scope     float64         `json:"scope"`     // oggi (con gli elementi aggiunti dopo l'avvio)
	Remaining float64         `json:"remaining"`
	Completed float64         `json:"completed"`
	Ideal     []Point         `json:"ideal"`
	Actual    []Point         `json:"actual"`
	Started   bool            `json:"started"`
	Closed    bool            `json:"closed"`
}

type bdItem struct {
	added  time.Time
	weight float64
	points *float64
	cat    string // categoria attuale
	events []bdEvent
}

type bdEvent struct {
	at       time.Time
	from, to string // categorie
}

// catAt è la categoria dell'elemento alla fine dell'istante t.
func (it *bdItem) catAt(t time.Time) string {
	cat := ""
	for _, e := range it.events {
		if e.at.After(t) {
			if cat == "" {
				return e.from
			}
			return cat
		}
		cat = e.to
	}
	if cat == "" {
		return it.cat
	}
	return cat
}

// SprintBurndown calcola il burndown di uno sprint.
func (s *Service) SprintBurndown(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Burndown, error) {
	el, err := s.sprint(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	q := boardsql.New(tx)
	tz, err := q.TenantTimezone(ctx)
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc, _ = time.LoadLocation("Europe/Rome")
	}
	clock, err := q.SprintClock(ctx, el.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	goal, started, closed, committed, unit, carried := clock.Goal, clock.StartedAt, clock.ClosedAt, clock.Committed, clock.CommittedUnit, clock.CarriedOver
	now := time.Now()
	begin, end := burndownRange(el, loc, started, now)
	out := &Burndown{Goal: goal, Start: begin.Format(time.DateOnly), End: end.Format(time.DateOnly), Ideal: []Point{}, Actual: []Point{},
		Started: started != nil || el.StateCategory == "in_progress" || el.StateCategory == "done", Closed: el.StateCategory == "done"}
	out.Sprint = board.SprintRef{ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, Category: el.StateCategory, Start: &out.Start, End: &out.End}

	// Elementi: pianificati ora (con la data della pianificazione) e spostati alla chiusura.
	items, err := loadBurndownItems(ctx, q, el.ID, carried, begin, started)
	if err != nil {
		return nil, err
	}
	ids := burndownWeights(out, items, unit)
	// Storia degli stati, con la categoria della fase di partenza e di arrivo.
	if len(ids) > 0 {
		if err := loadBurndownEvents(ctx, q, ids, items); err != nil {
			return nil, err
		}
	}
	burndownSeries(out, items, loc, begin, now, closed, committed)
	return out, nil
}

// dayIn è la mezzanotte del giorno di t nel fuso dell'organizzazione.
func dayIn(loc *time.Location, t time.Time) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
}

// burndownRange: il grafico parte dalla data di inizio pianificata (o dall'avvio, se è avvenuto prima) e finisce alla scadenza.
func burndownRange(el *engine.Element, loc *time.Location, started *time.Time, now time.Time) (begin, end time.Time) {
	begin = dayIn(loc, now)
	if started != nil {
		begin = dayIn(loc, *started)
	}
	if el.StartAt != nil {
		if planned := time.Date(el.StartAt.Year(), el.StartAt.Month(), el.StartAt.Day(), 0, 0, 0, 0, loc); started == nil || planned.Before(begin) {
			begin = planned
		}
	}
	end = begin.AddDate(0, 0, 13)
	if el.DueAt != nil {
		end = time.Date(el.DueAt.Year(), el.DueAt.Month(), el.DueAt.Day(), 0, 0, 0, 0, loc)
	}
	if end.Before(begin) {
		end = begin
	}
	return begin, end
}

// burndownWeights sceglie l'unità di misura, assegna il peso a ogni elemento e restituisce i loro id.
func burndownWeights(out *Burndown, items map[string]*bdItem, unit *string) []string {
	ids := make([]string, 0, len(items))
	totalPoints := 0.0
	for k, it := range items {
		ids = append(ids, k)
		if it.points != nil {
			totalPoints += *it.points
		}
	}
	out.Unit = "points"
	if unit != nil {
		out.Unit = *unit
	} else if totalPoints == 0 {
		out.Unit = "items"
	}
	for _, it := range items {
		if out.Unit == "items" {
			it.weight = 1
		} else if it.points != nil {
			it.weight = *it.points
		}
	}
	return ids
}

// burndownRemainingAt: lavoro residuo e perimetro dello sprint al tempo t.
func burndownRemainingAt(items map[string]*bdItem, t time.Time) (rem, scope float64) {
	for _, it := range items {
		if it.added.After(t) {
			continue
		}
		c := it.catAt(t)
		if c == "cancelled" {
			continue
		}
		scope += it.weight
		if c != "done" {
			rem += it.weight
		}
	}
	return rem, scope
}

// burndownSeries compila serie reale, ideale e totali del grafico.
func burndownSeries(out *Burndown, items map[string]*bdItem, loc *time.Location, begin, now time.Time, closed *time.Time, committed *float64) {
	// Giorni: dall'inizio a oggi (o alla chiusura, o alla fine se già passata).
	last := dayIn(loc, now)
	if closed != nil && dayIn(loc, *closed).Before(last) {
		last = dayIn(loc, *closed)
	}
	if out.Started {
		for d := begin; !d.After(last); d = d.AddDate(0, 0, 1) {
			rem, _ := burndownRemainingAt(items, d.AddDate(0, 0, 1).Add(-time.Nanosecond))
			out.Actual = append(out.Actual, Point{Day: d.Format(time.DateOnly), Value: round1(rem)})
			if len(out.Actual) > 400 {
				break
			}
		}
	}
	rem, scope := burndownRemainingAt(items, now)
	out.Remaining, out.Scope, out.Completed = round1(rem), round1(scope), round1(scope-rem)
	if committed != nil {
		out.Committed = round1(*committed)
	} else {
		_, sc := burndownRemainingAt(items, begin.AddDate(0, 0, 1).Add(-time.Nanosecond))
		if !out.Started {
			sc = scope
		}
		out.Committed = round1(sc)
	}
	out.Ideal = []Point{{Day: out.Start, Value: out.Committed}, {Day: out.End, Value: 0}}
}

// loadBurndownItems legge gli elementi pianificati ora (con la data della pianificazione) e quelli spostati alla chiusura.
func loadBurndownItems(ctx context.Context, q *boardsql.Queries, sprintID string, carried []string, begin time.Time, started *time.Time) (map[string]*bdItem, error) {
	rows, err := q.BurndownItems(ctx, boardsql.BurndownItemsParams{SprintID: sprintID, Carried: carried})
	if err != nil {
		return nil, err
	}
	items := map[string]*bdItem{}
	for _, r := range rows {
		if _, ok := items[r.ID]; ok {
			continue
		}
		// Pianificato prima dell'avvio: fa parte dell'impegno da subito. Dopo l'avvio: entra
		// nel conto dal momento in cui è stato aggiunto (aumento del perimetro).
		it := &bdItem{added: begin, points: r.Points, cat: r.Category}
		if r.Added != nil && r.Added.After(begin) && (started == nil || r.Added.After(*started)) {
			it.added = *r.Added
		}
		items[r.ID] = it
	}
	return items, nil
}

// loadBurndownEvents aggiunge a ogni elemento i passaggi di fase, in ordine di tempo.
func loadBurndownEvents(ctx context.Context, q *boardsql.Queries, ids []string, items map[string]*bdItem) error {
	rows, err := q.BurndownStateEvents(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if it := items[r.ElementID]; it != nil {
			it.events = append(it.events, bdEvent{at: r.CreatedAt, from: r.FromCategory, to: r.ToCategory})
		}
	}
	return nil
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }
