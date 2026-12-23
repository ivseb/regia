package timesheet

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/internal/timesql"
)

// ActivityHours sono i minuti registrati su un'attività dentro un gruppo del raggruppamento scelto.
type ActivityHours struct {
	ElementID, Ref, Title string
	Key, Label            string
	TeamID, Team          string
	Request               string
	// Minutes nel periodo; con OnEstimate, tutti quelli dell'attività che la persona può leggere.
	Minutes  int64
	Estimate int64
	// Cents e Unpriced (minuti senza tariffa) solo con Cost.
	Cents, Unpriced int64
}

// ActivityQuery dice che cosa leggere. Cost richiede finance.read e una transazione con app.finance. OnEstimate
// tiene solo le attività con una stima e ne conta tutte le ore, non solo quelle del periodo.
type ActivityQuery struct {
	By         string
	Cost       bool
	OnEstimate bool
}

// Scope dice di chi sono le ore che l'attore può leggere: all, team (la persona e i team che guida) o own.
func (s *Service) Scope(ctx context.Context, tx pgx.Tx, actor engine.Actor) (string, error) {
	all, ids, err := memberScope(ctx, tx, actor)
	switch {
	case err != nil:
		return "", err
	case all:
		return "all", nil
	case len(ids) > 1:
		return "team", nil
	}
	return "own", nil
}

// maxRows è quante righe legge al massimo il report ore, dalle più grandi.
const maxRows = 5000

// HoursByActivity elenca le ore registrate nel periodo, per attività e gruppo: è il report ore, con le sue regole di
// visibilità, diviso anche per attività. partial: le righe erano troppe e mancano le più piccole.
func (s *Service) HoursByActivity(ctx context.Context, tx pgx.Tx, actor engine.Actor, f TimeFilter, in ActivityQuery) (out []ActivityHours, partial bool, err error) {
	if !actor.Has("element.read") || (in.Cost && !actor.Has("finance.read")) {
		return nil, false, engine.ErrForbidden
	}
	rows, err := aggregate(ctx, tx, actor, f, []string{in.By, "element"}, in.Cost)
	if err != nil {
		return nil, false, err
	}
	teams, err := perElement(ctx, tx, actor, f, "team")
	if err != nil {
		return nil, false, err
	}
	requests, err := perElement(ctx, tx, actor, f, "request")
	if err != nil {
		return nil, false, err
	}
	for _, r := range rows {
		a := ActivityHours{ElementID: r.k2, Key: r.k1, Label: r.l1, TeamID: teams[r.k2].k1, Team: teams[r.k2].l1,
			Request: withoutRef(requests[r.k2].l1), Minutes: r.minutes, Unpriced: r.unpriced}
		a.Ref, a.Title, _ = strings.Cut(r.l2, " ")
		if in.By == "request" {
			a.Label = withoutRef(a.Label)
		}
		// Con i costi la lettura porta i centesimi al posto della stima.
		if in.Cost {
			a.Cents = r.est
		} else {
			a.Estimate = r.est
		}
		if !in.OnEstimate || a.Estimate > 0 {
			out = append(out, a)
		}
	}
	if in.OnEstimate {
		err = fillAllMinutes(ctx, tx, actor, out)
	}
	return out, len(rows) == maxRows, err
}

// perElement dice a quale team o a quale richiesta appartiene ogni attività con ore nel periodo.
func perElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, f TimeFilter, dim string) (map[string]aggRow, error) {
	rows, err := aggregate(ctx, tx, actor, f, []string{dim, "element"}, false)
	if err != nil {
		return nil, err
	}
	out := make(map[string]aggRow, len(rows))
	for _, r := range rows {
		out[r.k2] = r
	}
	return out, nil
}

// fillAllMinutes mette in ogni attività tutte le ore registrate finora che l'attore può leggere: la stima copre
// l'attività intera, non il periodo guardato.
func fillAllMinutes(ctx context.Context, tx pgx.Tx, actor engine.Actor, list []ActivityHours) error {
	people, err := HoursOf(ctx, tx, actor)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(list))
	for _, a := range list {
		ids = append(ids, a.ElementID)
	}
	rows, err := timesql.New(tx).ElementMinutes(ctx, timesql.ElementMinutesParams{Ids: ids, People: people})
	if err != nil {
		return err
	}
	minutes := map[string]int64{}
	for _, r := range rows {
		minutes[r.ElementID] = r.Minutes
	}
	for i := range list {
		list[i].Minutes = minutes[list[i].ElementID]
	}
	return nil
}

// withoutRef toglie il riferimento da un'etichetta «REQ-12 Titolo».
func withoutRef(label string) string {
	if _, title, ok := strings.Cut(label, " "); ok {
		return title
	}
	return label
}
