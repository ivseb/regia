package engine

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Variante di processo scelta da un campo, anche dopo la creazione.
//
// StartProcess sceglie il processo alla nascita dell'elemento (il primo per priorità con la condizione di
// applicabilità vera). Se il campo che decide la variante (per esempio la metodologia «Correttiva») si compila
// dopo, il processo scelto alla nascita non è più quello giusto. Qui, quando cambia un campo citato dalle
// condizioni di applicabilità dei processi del tipo, si ricalcola la scelta: se ora vale un altro processo,
// l'elemento si sposta.
//
// Regole dello spostamento:
//   - solo se l'elemento non è finito (né completato né annullato): una richiesta chiusa non cambia strada;
//   - la fase si porta per nome; se il nuovo processo non ha una fase con quel nome, per categoria (la prima del
//     percorso con la stessa categoria); se l'elemento è ancora nella fase iniziale, va nella iniziale del nuovo;
//   - se non c'è corrispondenza non si sposta e lo dice: nella storia resta una riga «variant_blocked» che la
//     scheda mostra come avviso (VariantNotice);
//   - la storia registra process/variant con processo e fase prima e dopo; l'audit process.variant.
// Le regole «create» del nuovo processo non si rieseguono: l'elemento esiste già.

// VariantNotice è l'avviso della scheda: il campo chiede un altro processo ma l'elemento non si è potuto spostare.
type VariantNotice struct {
	Wanted string `json:"wanted"`           // nome del processo che varrebbe ora
	Phase  string `json:"phase"`            // fase dell'elemento
	Reason string `json:"reason"`           // finished | no_phase
	At     string `json:"at,omitempty"`     // quando (ISO)
	Active bool   `json:"active,omitempty"` // sempre vero se presente
}

// VariantChangedEvent: l'elemento è appena passato a un'altra variante di processo.
type VariantChangedEvent struct {
	Element *Element // l'elemento dopo lo spostamento
	Process string   // nome della nuova variante
	Rules   []Rule   // regole della nuova variante
	Actor   Actor
}

// VariantChangedFunc reagisce allo spostamento di variante nella stessa transazione.
type VariantChangedFunc func(ctx context.Context, tx pgx.Tx, ev VariantChangedEvent) error

// OnVariantChanged registra una reazione eseguita dopo lo spostamento di un elemento su un'altra variante.
func (s *Service) OnVariantChanged(fn VariantChangedFunc) {
	s.hooks.VariantChanged = append(s.hooks.VariantChanged, fn)
}

type variantCand struct {
	id, name, when, versionID string
	number                    int
}

func (s *Service) variantCandidates(ctx context.Context, tx pgx.Tx, typeID string) ([]variantCand, error) {
	rows, err := tx.Query(ctx, `
		select p.id, p.name, p.applies_when, v.id, v.number
		from process_definitions p
		join process_versions v on v.tenant_id = p.tenant_id and v.process_id = p.id and v.status = 'published'
		where p.type_id = $1 and not p.archived
		order by p.priority, p.key`, typeID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (variantCand, error) {
		var c variantCand
		err := r.Scan(&c.id, &c.name, &c.when, &c.versionID, &c.number)
		return c, err
	})
}

func (s *Service) variantOnChange(ctx context.Context, tx pgx.Tx, ev FieldsChangedEvent) error {
	el := ev.Element
	if el == nil || el.ProcessVersionID == nil {
		return nil
	}
	cands, err := s.variantCandidates(ctx, tx, el.TypeID)
	if err != nil || len(cands) < 2 {
		return err
	}
	// Solo se cambia un campo citato da una condizione di applicabilità.
	relevant := false
	for _, c := range cands {
		if c.when == "" {
			continue
		}
		cond, err := ParseCondition(c.when)
		if err != nil {
			continue
		}
		for _, k := range cond.Keys() {
			if slices.Contains(ev.Changed, k) {
				relevant = true
			}
		}
	}
	if !relevant {
		return nil
	}
	var curProcess, curName string
	var curNumber int
	if err := tx.QueryRow(ctx, `select p.id::text, p.name, v.number from process_versions v
		join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id where v.id = $1`, *el.ProcessVersionID).
		Scan(&curProcess, &curName, &curNumber); err != nil {
		return err
	}
	var facts Facts
	var chosen *variantCand
	for i, c := range cands {
		if c.when == "" {
			chosen = &cands[i]
			break
		}
		if facts == nil {
			if facts, err = s.ElementFacts(ctx, tx, el); err != nil {
				return err
			}
		}
		cond, err := ParseCondition(c.when)
		if err != nil {
			continue
		}
		if cond.Eval(facts) {
			chosen = &cands[i]
			break
		}
	}
	if chosen == nil || chosen.id == curProcess {
		return nil
	}
	if el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return s.variantBlocked(ctx, tx, ev, chosen.name, "finished")
	}
	cur, err := s.flowOf(ctx, tx, el)
	if err != nil {
		return err
	}
	t, err := loadTypeByID(ctx, tx, el.TypeID)
	if err != nil {
		return err
	}
	w, err := loadVersion(ctx, tx, chosen.versionID)
	if err != nil {
		return err
	}
	states := phaseStates(w, t.options)
	target, ok := findState(states, el.State)
	by := "name"
	if !ok && cur.w != nil && cur.w.Initial != "" && strings.EqualFold(el.State, cur.w.Initial) {
		target, ok = findState(states, w.Initial)
		by = "initial"
	}
	if !ok {
		by = "category"
		for _, st := range states {
			if !st.OffPath && st.Category == el.StateCategory {
				target, ok = st, true
				break
			}
		}
	}
	if !ok {
		return s.variantBlocked(ctx, tx, ev, chosen.name, "no_phase")
	}
	if _, err := tx.Exec(ctx, `update elements set process_version_id = $2 where id = $1`, el.ID, chosen.versionID); err != nil {
		return err
	}
	if err := writeState(ctx, tx, el.ID, target, ev.Actor.MemberID); err != nil {
		return err
	}
	if err := addActivity(ctx, tx, el.ID, ev.Actor.MemberID, "process", "variant",
		map[string]any{"process": chosen.name, "version": chosen.number, "state": target.Name, "by": by},
		map[string]any{"process": curName, "version": curNumber, "state": el.State}); err != nil {
		return err
	}
	if err := auditProcess(ctx, tx, ev.Actor, "process.variant", chosen.id, map[string]any{
		"element": el.Key, "from_process": curName, "to_process": chosen.name, "from_state": el.State, "to_state": target.Name, "by": by}); err != nil {
		return err
	}
	pv := chosen.versionID
	el.ProcessVersionID, el.StateID, el.State, el.StateCategory = &pv, &target.ID, target.Name, target.Category
	for _, fn := range s.hooks.VariantChanged {
		if err := fn(ctx, tx, VariantChangedEvent{Element: el, Process: chosen.name, Rules: w.Rules, Actor: ev.Actor}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) variantBlocked(ctx context.Context, tx pgx.Tx, ev FieldsChangedEvent, wanted, reason string) error {
	return addActivity(ctx, tx, ev.Element.ID, ev.Actor.MemberID, "process", "variant_blocked",
		map[string]any{"wanted": wanted, "phase": ev.Element.State, "reason": reason}, nil)
}

// VariantNoticeOf restituisce l'avviso della scheda: l'ultima volta che il campo ha chiesto un altro processo senza
// che l'elemento si potesse spostare, se è ancora vero (il processo desiderato non è quello attuale).
func (s *Service) VariantNoticeOf(ctx context.Context, tx pgx.Tx, el *Element) (*VariantNotice, error) {
	if el.ProcessVersionID == nil {
		return nil, nil
	}
	var n VariantNotice
	var at string
	err := tx.QueryRow(ctx, `select a.added->>'wanted', a.added->>'phase', a.added->>'reason', to_char(a.created_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		from activities a where a.element_id = $1 and a.kind = 'process' and a.field_key in ('variant_blocked', 'variant', 'migration')
		order by a.created_at desc, a.id desc limit 1`, el.ID).Scan(&n.Wanted, &n.Phase, &n.Reason, &at)
	if err != nil {
		return nil, nil
	}
	if n.Wanted == "" {
		return nil, nil
	}
	// Ancora vero solo se l'ultima riga è un blocco e il processo attuale è ancora un altro.
	var last string
	if err := tx.QueryRow(ctx, `select a.field_key from activities a where a.element_id = $1 and a.kind = 'process' and a.field_key in ('variant_blocked', 'variant', 'migration')
		order by a.created_at desc, a.id desc limit 1`, el.ID).Scan(&last); err != nil || last != "variant_blocked" {
		return nil, nil
	}
	var cur string
	if err := tx.QueryRow(ctx, `select p.name from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
		where v.id = $1`, *el.ProcessVersionID).Scan(&cur); err != nil || strings.EqualFold(cur, n.Wanted) {
		return nil, nil
	}
	n.At, n.Active = at, true
	return &n, nil
}
