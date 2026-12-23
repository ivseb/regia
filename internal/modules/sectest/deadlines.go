package sectest

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/deadlines"
	"regia/internal/platform/modules"
)

// La coda unica delle scadenze (deadlines) mostra anche i test di sicurezza da ripetere: scaduti o entro il
// preavviso della configurazione, con il test già prenotato se c'è. La riga si apre sul test prenotato o,
// se non ce n'è, sull'applicazione, dove si richiede.

func (s *Service) registerDeadlines() {
	deadlines.Register(deadlines.Source{Kind: deadlines.KindPentest, Label: "Test di sicurezza in scadenza", Modules: []string{modules.Devsecops}, Load: s.loadDeadlines})
}

func (s *Service) loadDeadlines(ctx context.Context, tx pgx.Tx, actor engine.Actor, today time.Time) ([]deadlines.Item, error) {
	if !canRead(actor) {
		return nil, nil
	}
	_, _, notice, err := s.settings(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := s.dueRows(ctx, tx, "", "", notice)
	if err != nil {
		return nil, err
	}
	var out []deadlines.Item
	for _, d := range rows {
		if d.DueOn == nil || (d.Status != DueOverdue && d.Status != DueSoon) {
			continue
		}
		due, err := time.Parse(time.DateOnly, *d.DueOn)
		if err != nil {
			return nil, err
		}
		left := int(due.Sub(today).Hours() / 24)
		name := KindName("it", d.Kind) // come le altre sorgenti: i nomi della coda sono in italiano
		it := deadlines.Item{Kind: deadlines.KindPentest, ID: d.Application.ID + ":" + d.Kind, Key: d.Application.Key + " · " + name,
			Ref: d.Application.Key, Object: d.Application.Key + " · " + d.Application.Title, ObjectRef: d.Application.Key,
			Application: d.Application.Key, Class: name, ClassKey: d.Kind, DueOn: *d.DueOn, DaysLeft: left,
			Status: "todo", Actions: []string{deadlines.ActionOpen}}
		if left < 0 {
			it.Status = "late"
		}
		if d.Booked != nil {
			it.Ref, it.Parent = d.Booked.Key, d.Booked.Key
		}
		out = append(out, it)
	}
	return out, nil
}
