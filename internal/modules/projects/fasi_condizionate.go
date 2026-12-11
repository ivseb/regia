package projects

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// Fasi che servono solo ad alcuni progetti (K29): il modello di piano elenca tutte le fasi e, per quelle che non
// servono sempre, la condizione (TemplatePhase.When), di solito la dimensione del progetto. La dimensione però si sa
// dopo la nascita: il progetto nasce con tutte le fasi, e quando il dato arriva (o cambia) le fasi escono o rientrano.
//
// Nessun progetto perde niente:
//   - se un dato della condizione manca, la fase resta;
//   - una fase esce solo se il progetto è ancora in pianificazione, nessun cancello è stato chiesto e dentro la fase
//     non c'è niente: work package, milestone, documenti richiesti;
//   - rientra solo una fase uscita così; se il progetto è già partito, solo dopo le fasi già passate;
//   - cambiare il modello non tocca i progetti che ci sono: si guarda solo quando cambia un loro campo.

// FieldsChanged: è cambiato un campo del progetto. Se una fase del suo modello dipende da quel campo, si riguarda.
// Si registra dopo il piano documentale (internal/api/pianodoc.go): prima cadono i documenti non più richiesti, poi la
// fase rimasta vuota.
func (s *Service) FieldsChanged(ctx context.Context, tx pgx.Tx, ev engine.FieldsChangedEvent) error {
	if ev.Element == nil || ev.Element.TypeKey != TypeProject || ev.Element.StateCategory == "done" || ev.Element.StateCategory == "cancelled" {
		return nil
	}
	var tpl string
	var skipped []string
	if err := tx.QueryRow(ctx, `select template, skipped_phases from ext_project where element_id = $1`, ev.Element.ID).Scan(&tpl, &skipped); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	phs, err := phasesFor(ctx, tx, tpl)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) { // modello archiviato: i progetti che ci sono restano come sono
			return nil
		}
		return err
	}
	var facts engine.Facts
	var added, removed []string
	for i, ph := range phs {
		if ph.when == "" {
			continue
		}
		cond, err := engine.ParseCondition(ph.when)
		if err != nil || !slices.ContainsFunc(cond.Keys(), func(k string) bool { return slices.Contains(ev.Changed, k) }) {
			continue
		}
		if facts == nil {
			if facts, err = s.eng.ElementFacts(ctx, tx, ev.Element); err != nil {
				return err
			}
		}
		if slices.ContainsFunc(cond.Keys(), func(k string) bool { return len(facts[k]) == 0 }) {
			continue
		}
		out := slices.ContainsFunc(skipped, func(n string) bool { return strings.EqualFold(n, ph.name) })
		switch needed := cond.Eval(facts); {
		case needed && out:
			ok, err := addTemplatePhase(ctx, tx, ev.Element, phs, i)
			if err != nil {
				return err
			}
			if ok {
				skipped = slices.DeleteFunc(skipped, func(n string) bool { return strings.EqualFold(n, ph.name) })
				added = append(added, ph.name)
			}
		case !needed && !out:
			ok, err := dropEmptyPhase(ctx, tx, ev.Element, ph.name)
			if err != nil {
				return err
			}
			if ok {
				skipped = append(skipped, ph.name)
				removed = append(removed, ph.name)
			}
		}
	}
	if len(added) == 0 && len(removed) == 0 {
		return nil
	}
	if skipped == nil {
		skipped = []string{}
	}
	if _, err := tx.Exec(ctx, `update ext_project set skipped_phases = $2 where element_id = $1`, ev.Element.ID, skipped); err != nil {
		return err
	}
	for field, names := range map[string][]string{"phase_added": added, "phase_skipped": removed} {
		for _, n := range names {
			if err := engine.AddActivity(ctx, tx, ev.Element.ID, ev.Actor.MemberID, "pianodoc", field, map[string]any{"document": n}, nil); err != nil {
				return err
			}
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "plan.phases.fit", EntityType: TypeProject, EntityID: ev.Element.ID,
		ActorAccountID: ev.Actor.AccountID, ActorMemberID: ev.Actor.MemberID, IP: ev.Actor.IP,
		Payload: map[string]any{"template": tpl, "added": added, "removed": removed}}); err != nil {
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
	var ord int
	err := tx.QueryRow(ctx, `delete from plan_phases p where p.project_id = $1 and lower(p.name) = lower($2)
		and not exists (select 1 from plan_phases g where g.project_id = $1 and (g.gate_status <> 'open' or g.gate_request_id is not null))
		and not exists (select 1 from ext_work_package w where w.phase_id = p.id)
		and not exists (select 1 from ext_milestone m where m.phase_id = p.id)
		and not exists (select 1 from ext_deliverable d where d.plan_phase_id = p.id and d.status <> 'cancelled')
		returning p.ordinal`, el.ID, name).Scan(&ord)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `update plan_phases set ordinal = ordinal - 1 where project_id = $1 and ordinal > $2`, el.ID, ord)
	return true, err
}

// addTemplatePhase rimette nel piano la fase i del modello, dopo l'ultima fase che nel modello la precede; dice se
// l'ha messa. Non la mette se c'è già una fase con quel nome, o se il suo posto è fra le fasi già passate.
func addTemplatePhase(ctx context.Context, tx pgx.Tx, el *engine.Element, phs []phaseTpl, i int) (bool, error) {
	before := make([]string, 0, i)
	for _, p := range phs[:i] {
		before = append(before, strings.ToLower(p.name))
	}
	var there bool
	var ord, passed int
	if err := tx.QueryRow(ctx, `select
		exists (select 1 from plan_phases where project_id = $1 and lower(name) = lower($2)),
		coalesce((select max(ordinal) + 1 from plan_phases where project_id = $1 and lower(name) = any($3)), 0),
		coalesce((select max(p.ordinal) + 1 from plan_phases p where p.project_id = $1 and (p.gate_status <> 'open'
			or exists (select 1 from ext_work_package w join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id
				left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
				where w.phase_id = p.id and e.deleted_at is null and o.category in ('in_progress', 'done')))), 0)`,
		el.ID, phs[i].name, before).Scan(&there, &ord, &passed); err != nil {
		return false, err
	}
	if there || ord < passed {
		return false, nil
	}
	if _, err := tx.Exec(ctx, `update plan_phases set ordinal = ordinal + 1 where project_id = $1 and ordinal >= $2`, el.ID, ord); err != nil {
		return false, err
	}
	_, err := tx.Exec(ctx, `insert into plan_phases (tenant_id, project_id, name, ordinal, gate_enabled, gate_from_model) values (app_tenant(), $1, $2, $3, $4, $4)`,
		el.ID, phs[i].name, ord, phs[i].gate)
	return true, err
}
