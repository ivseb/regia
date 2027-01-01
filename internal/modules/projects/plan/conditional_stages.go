package plan

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/platform/audit"
)

// Fasi che servono solo ad alcuni progetti: il modello di piano elenca tutte le fasi e, per quelle che non
// servono sempre, la condizione (TemplatePhase.When), di solito la dimensione del progetto. La dimensione però si sa
// dopo la nascita: il progetto nasce con tutte le fasi, e quando il dato arriva (o cambia) le fasi escono o rientrano.
//
// Nessun progetto perde niente:
//   - se un dato della condizione manca, la fase resta;
//   - una fase esce solo se il progetto è ancora in pianificazione, nessun cancello è stato chiesto e dentro la fase
//     non c'è niente: work package, milestone, documenti richiesti;
//   - rientra solo una fase uscita così; se il progetto è già partito, solo dopo le fasi già passate;
//   - cambiare il modello non tocca i progetti che ci sono: si guarda solo quando cambia un loro campo.

// conditionalState raccoglie, mentre si rivedono le fasi condizionate, i fatti dell'elemento (letti una volta sola) e le
// fasi saltate, aggiunte e tolte.
type conditionalState struct {
	facts                   engine.Facts
	skipped, added, removed []string
}

// reviewConditionalPhase rivede una fase del modello con una condizione che dipende dai campi cambiati: la aggiunge se
// ora serve e prima era saltata, la toglie se non serve più ed è vuota.
func (s *Service) reviewConditionalPhase(ctx context.Context, tx pgx.Tx, ev engine.FieldsChangedEvent, phs []phaseTpl, i int, ph phaseTpl, cs *conditionalState) error {
	if ph.when == "" {
		return nil
	}
	cond, err := engine.ParseCondition(ph.when)
	if err != nil || !slices.ContainsFunc(cond.Keys(), func(k string) bool { return slices.Contains(ev.Changed, k) }) {
		return nil
	}
	if cs.facts == nil {
		if cs.facts, err = s.Eng.ElementFacts(ctx, tx, ev.Element); err != nil {
			return err
		}
	}
	if slices.ContainsFunc(cond.Keys(), func(k string) bool { return len(cs.facts[k]) == 0 }) {
		return nil
	}
	out := slices.ContainsFunc(cs.skipped, func(n string) bool { return strings.EqualFold(n, ph.name) })
	switch needed := cond.Eval(cs.facts); {
	case needed && out:
		ok, err := addTemplatePhase(ctx, tx, ev.Element, phs, i)
		if err != nil {
			return err
		}
		if ok {
			cs.skipped = slices.DeleteFunc(cs.skipped, func(n string) bool { return strings.EqualFold(n, ph.name) })
			cs.added = append(cs.added, ph.name)
		}
	case !needed && !out:
		ok, err := dropEmptyPhase(ctx, tx, ev.Element, ph.name)
		if err != nil {
			return err
		}
		if ok {
			cs.skipped = append(cs.skipped, ph.name)
			cs.removed = append(cs.removed, ph.name)
		}
	}
	return nil
}

// FieldsChanged: è cambiato un campo del progetto. Se una fase del suo modello dipende da quel campo, si riguarda.
// Si registra dopo il piano documentale (internal/api/docplan/docplan.go): prima cadono i documenti non più richiesti, poi la
// fase rimasta vuota.
func (s *Service) FieldsChanged(ctx context.Context, tx pgx.Tx, ev engine.FieldsChangedEvent) error {
	if ev.Element == nil || ev.Element.TypeKey != core.TypeProject || ev.Element.StateCategory == "done" || ev.Element.StateCategory == "cancelled" {
		return nil
	}
	stages, err := itemssql.New(tx).ProjectStages(ctx, ev.Element.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	tpl, skipped := stages.Template, stages.SkippedPhases
	phs, err := phasesFor(ctx, tx, tpl)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) { // modello archiviato: i progetti che ci sono restano come sono
			return nil
		}
		return err
	}
	cs := &conditionalState{skipped: skipped}
	for i, ph := range phs {
		if err := s.reviewConditionalPhase(ctx, tx, ev, phs, i, ph, cs); err != nil {
			return err
		}
	}
	skipped, added, removed := cs.skipped, cs.added, cs.removed
	return s.saveConditionalStages(ctx, tx, ev, tpl, skipped, added, removed)
}

func (s *Service) saveConditionalStages(ctx context.Context, tx pgx.Tx, ev engine.FieldsChangedEvent, tpl string, skipped, added, removed []string) error {
	if len(added) == 0 && len(removed) == 0 {
		return nil
	}
	if skipped == nil {
		skipped = []string{}
	}
	if err := itemssql.New(tx).SaveSkippedPhases(ctx, itemssql.SaveSkippedPhasesParams{ElementID: ev.Element.ID, SkippedPhases: skipped}); err != nil {
		return err
	}
	for field, names := range map[string][]string{"phase_added": added, "phase_skipped": removed} {
		for _, n := range names {
			if err := engine.AddActivity(ctx, tx, ev.Element.ID, ev.Actor.MemberID, "docplan", field, StageActivity{Document: n}, nil); err != nil {
				return err
			}
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.phases.fit", EntityType: core.TypeProject, EntityID: ev.Element.ID,
		ActorAccountID: ev.Actor.AccountID, ActorMemberID: ev.Actor.MemberID, IP: ev.Actor.IP},
		StagesFitted{Template: tpl, Added: added, Removed: removed}); err != nil {
		return err
	}
	// I documenti richiesti si riagganciano alla fase appena rientrata.
	if len(added) > 0 && s.AfterCreate != nil {
		return s.AfterCreate(ctx, tx, ev.Actor, ev.Element)
	}
	return nil
}

// dropEmptyPhase toglie la fase se non c'è niente da perdere; dice se l'ha tolta.
func dropEmptyPhase(ctx context.Context, tx pgx.Tx, el *engine.Element, name string) (bool, error) {
	if el.StateCategory != "todo" {
		return false, nil
	}
	q := itemssql.New(tx)
	ord, err := q.DeleteEmptyPhase(ctx, itemssql.DeleteEmptyPhaseParams{ProjectID: el.ID, Name: name})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	err = q.ClosePhaseSlot(ctx, itemssql.ClosePhaseSlotParams{ProjectID: el.ID, Ordinal: ord})
	return true, err
}

// addTemplatePhase rimette nel piano la fase i del modello, dopo l'ultima fase che nel modello la precede; dice se
// l'ha messa. Non la mette se c'è già una fase con quel nome, o se il suo posto è fra le fasi già passate.
func addTemplatePhase(ctx context.Context, tx pgx.Tx, el *engine.Element, phs []phaseTpl, i int) (bool, error) {
	before := make([]string, 0, i)
	for _, p := range phs[:i] {
		before = append(before, strings.ToLower(p.name))
	}
	q := itemssql.New(tx)
	pos, err := q.PhasePosition(ctx, itemssql.PhasePositionParams{ProjectID: &el.ID, Name: &phs[i].name, EarlierNames: before})
	if err != nil {
		return false, err
	}
	if pos.Present || pos.Ordinal < pos.Passed {
		return false, nil
	}
	if err := q.OpenPhaseSlot(ctx, itemssql.OpenPhaseSlotParams{ProjectID: el.ID, Ordinal: int64(pos.Ordinal)}); err != nil {
		return false, err
	}
	err = q.AddTemplatePhase(ctx, itemssql.AddTemplatePhaseParams{ProjectID: el.ID, Name: phs[i].name, Ordinal: pos.Ordinal, GateEnabled: phs[i].gate})
	return true, err
}

// StageActivity è il contenuto dell'evento di storia che nomina un documento di fase.
type StageActivity struct {
	Document string `json:"document"`
}

// StagesFitted è il contenuto dell'evento di storia con le fasi aggiunte e tolte per adattare il progetto a un modello.
type StagesFitted struct {
	Template string   `json:"template"`
	Added    []string `json:"added"`
	Removed  []string `json:"removed"`
}
