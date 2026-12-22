package core

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Reader ricorda quali elementi l'attore può leggere, così ogni elemento si chiede una volta sola.
type Reader struct {
	s     *Service
	actor engine.Actor
	seen  map[string]bool
}

// Reader crea un lettore di visibilità per l'attore, che ricorda gli esiti già calcolati.
func (s *Service) Reader(actor engine.Actor) *Reader {
	return &Reader{s: s, actor: actor, seen: map[string]bool{}}
}

// Can dice se l'attore legge l'elemento, interrogando il motore una sola volta per elemento.
func (r *Reader) Can(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	if ok, done := r.seen[id]; done {
		return ok, nil
	}
	ok, err := r.s.Eng.CanRead(ctx, tx, r.actor, id)
	if err != nil {
		return false, err
	}
	r.seen[id] = ok
	return ok, nil
}

// limitItem toglie a una voce che chi guarda non può leggere titolo, persone, team, fornitore e collegamenti (restano date e avanzamento); per una leggibile toglie solo impatto ed epic non leggibili.
func limitItem(ctx context.Context, tx pgx.Tx, r *Reader, it *Item) error {
	ok, err := r.Can(ctx, tx, it.ID)
	if err != nil {
		return err
	}
	if !ok {
		it.Restricted = true
		it.Title = ""
		it.TeamID, it.Team = nil, nil
		it.ApplicationID, it.Application = nil, nil
		it.SupplierID, it.Supplier = nil, nil
		it.AssigneeID, it.Assignee = nil, nil
		it.Impact = nil
		it.Epics = []Ref{}
		if it.Conflicts != nil {
			it.Conflicts = []Conflict{}
		}
		return nil
	}
	if err := limitConflicts(ctx, tx, r, it.Conflicts); err != nil {
		return err
	}
	if it.Impact != nil {
		if ok, err := r.Can(ctx, tx, it.Impact.ID); err != nil {
			return err
		} else if !ok {
			it.Impact = nil
		}
	}
	epics := it.Epics[:0]
	for _, e := range it.Epics {
		ok, err := r.Can(ctx, tx, e.ID)
		if err != nil {
			return err
		}
		if ok {
			epics = append(epics, e)
		}
	}
	it.Epics = epics
	return nil
}

// limitBaselineScope toglie il titolo alle voci del perimetro della baseline che chi guarda non legge.
func limitBaselineScope(ctx context.Context, tx pgx.Tx, r *Reader, b *BaselineHead) error {
	if b != nil {
		for i := range b.Scope {
			ok, err := r.Can(ctx, tx, b.Scope[i].ID)
			if err != nil {
				return err
			}
			if !ok {
				b.Scope[i].Restricted, b.Scope[i].Title = true, ""
			}
		}
	}
	return nil
}

// LimitPlan applica al piano i limiti di visibilità del singolo elemento. Una voce che l'attore
// non può leggere resta nel piano con date, avanzamento e dipendenze, perché il Gantt e i numeri
// del progetto tornino, ma perde titolo, persone, team, fornitore e collegamenti. Le epiche, le
// richieste e il programma non leggibili spariscono o perdono il titolo allo stesso modo.
// Va chiamata dopo loadPlan e prima di computeNumbers, così anche ritardi e blocchi la rispettano.
func (s *Service) LimitPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *Plan, r *Reader) error {
	if r == nil {
		r = s.Reader(actor)
	}
	for i := range p.Items {
		if err := limitItem(ctx, tx, r, &p.Items[i]); err != nil {
			return err
		}
	}
	// Le richieste restano (servono al budget aggregato e alle scadenze), senza titolo se riservate.
	for i := range p.Project.Requests {
		rq := &p.Project.Requests[i]
		ok, err := r.Can(ctx, tx, rq.ID)
		if err != nil {
			return err
		}
		if !ok {
			rq.Restricted, rq.Title, rq.State = true, "", ""
		}
	}
	if err := limitBaselineScope(ctx, tx, r, p.Baseline); err != nil {
		return err
	}
	if err := limitDeps(ctx, tx, r, p.External); err != nil {
		return err
	}
	if err := limitDeps(ctx, tx, r, p.Dependents); err != nil {
		return err
	}
	if pg := p.Project.Program; pg != nil {
		ok, err := r.Can(ctx, tx, pg.ID)
		if err != nil {
			return err
		}
		if !ok {
			p.Project.Program = nil
		}
	}
	return nil
}

// LimitRefs toglie dall'elenco i riferimenti che l'attore non può leggere (i rischi collegati).
func LimitRefs(ctx context.Context, tx pgx.Tx, r *Reader, refs []ItemRef) ([]ItemRef, error) {
	out := refs[:0]
	for _, ir := range refs {
		ok, err := r.Can(ctx, tx, ir.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, ir)
		}
	}
	return out, nil
}
