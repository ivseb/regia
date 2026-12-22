package engine

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/sqlval"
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

func (s *Service) variantCandidates(ctx context.Context, tx pgx.Tx, typeID string) ([]variantCand, error) {
	rows, err := processsql.New(tx).PublishedProcessCandidates(ctx, typeID)
	if err != nil {
		return nil, err
	}
	out := make([]variantCand, len(rows))
	for i, r := range rows {
		out[i] = newProcessCandidate(r)
	}
	return out, nil
}

// variantRelevant dice se è cambiato un campo citato da una condizione di applicabilità delle varianti.
func variantRelevant(cands []variantCand, changed []string) bool {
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
			if slices.Contains(changed, k) {
				relevant = true
			}
		}
	}
	return relevant
}

// chooseVariant sceglie la prima variante senza condizione o con condizione vera; i fatti si leggono solo se servono.
func (s *Service) chooseVariant(ctx context.Context, tx pgx.Tx, el *Element, cands []variantCand) (*variantCand, error) {
	var facts Facts
	var err error
	for i, c := range cands {
		if c.when == "" {
			return &cands[i], nil
		}
		if facts == nil {
			if facts, err = s.ElementFacts(ctx, tx, el); err != nil {
				return nil, err
			}
		}
		cond, err := ParseCondition(c.when)
		if err != nil {
			continue
		}
		if cond.Eval(facts) {
			return &cands[i], nil
		}
	}
	return nil, nil
}

// variantTargetPhase trova nella variante la fase in cui mettere l'elemento: stesso nome, poi fase iniziale
// (se l'elemento era nella iniziale), infine stessa categoria. by dice con quale criterio.
func variantTargetPhase(states []State, el *Element, curW, w *Workflow) (State, string, bool) {
	target, ok := findState(states, el.State)
	by := "name"
	if !ok && curW != nil && curW.Initial != "" && strings.EqualFold(el.State, curW.Initial) {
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
	return target, by, ok
}

// moveToVariant sposta l'elemento sulla versione della variante scelta, nella fase trovata, con storia, registro e agganci dei moduli.
func (s *Service) moveToVariant(ctx context.Context, tx pgx.Tx, ev FieldsChangedEvent, chosen *variantCand, w *Workflow, target State, by, curName string, curNumber int) error {
	el := ev.Element
	if err := processsql.New(tx).SetElementProcessVersion(ctx, processsql.SetElementProcessVersionParams{ID: el.ID, VersionID: chosen.versionID}); err != nil {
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
	relevant := variantRelevant(cands, ev.Changed)
	if !relevant {
		return nil
	}
	curVersion, err := processsql.New(tx).ProcessVariantOfVersion(ctx, *el.ProcessVersionID)
	if err != nil {
		return err
	}
	curProcess, curName, curNumber := curVersion.ID, curVersion.Name, int(curVersion.Number)
	chosen, err := s.chooseVariant(ctx, tx, el, cands)
	if err != nil {
		return err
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
	target, by, ok := variantTargetPhase(states, el, cur.w, w)
	if !ok {
		return s.variantBlocked(ctx, tx, ev, chosen.name, "no_phase")
	}
	return s.moveToVariant(ctx, tx, ev, chosen, w, target, by, curName, curNumber)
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
	q := processsql.New(tx)
	// Una riga illeggibile o con campi nulli equivale a nessun avviso, come prima.
	last, err := q.LastVariantActivity(ctx, el.ID)
	if err != nil || last.Wanted == nil || last.Phase == nil || last.Reason == nil {
		return nil, nil
	}
	n := VariantNotice{Wanted: *last.Wanted, Phase: *last.Phase, Reason: *last.Reason}
	at := last.At
	if n.Wanted == "" {
		return nil, nil
	}
	// Ancora vero solo se l'ultima riga è un blocco e il processo attuale è ancora un altro.
	lastKey, err := q.LastVariantActivityKey(ctx, el.ID)
	if err != nil || sqlval.Deref(lastKey) != "variant_blocked" {
		return nil, nil
	}
	cur, err := q.ProcessNameOfVersion(ctx, *el.ProcessVersionID)
	if err != nil || strings.EqualFold(cur, n.Wanted) {
		return nil, nil
	}
	n.At, n.Active = at, true
	return &n, nil
}
