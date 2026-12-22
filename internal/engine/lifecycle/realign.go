package lifecycle

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/elementsql"
	"regia/internal/engine/process"
	"regia/internal/platform/sqlval"
)

// Riallineare il processo dopo un cambio di tipo o di spazio.
//
// Quando un elemento cambia tipo (storia → bug) o spazio (un'altra squadra), il processo che lo governa può essere
// un altro: i processi sono dei tipi e la condizione di applicabilità può citare lo spazio. Qui, a elemento già
// aggiornato (type_id, space_id), si sceglie il processo che vale adesso e si porta la fase:
//   - per nome; se il nuovo processo non ha una fase con quel nome, per categoria (la prima del percorso);
//   - un elemento ancora nella fase iniziale va nella iniziale del nuovo processo;
//   - se non c'è corrispondenza non si sposta niente: l'errore annulla l'operazione intera.
//
// Le regole «create» non si rieseguono: l'elemento esiste già. La storia registra process/variant.

// Realigned dice cosa è cambiato nel processo.
type Realigned struct {
	Process string // nome del processo che vale ora
	From    string // fase prima
	To      string // fase dopo
	Changed bool
}

// RealignProcess ricalcola processo e fase di `after` (l'elemento riletto dopo la modifica) rispetto a `before`
// (com'era prima). Non scrive nulla se tutto è già a posto.
func (s *Service) RealignProcess(ctx context.Context, tx pgx.Tx, actor core.Actor, before, after *core.Element) (*Realigned, error) {
	old, err := s.FlowOf(ctx, tx, before)
	if err != nil {
		return nil, err
	}
	t, err := core.LoadTypeByID(ctx, tx, after.TypeID)
	if err != nil {
		return nil, err
	}
	cands, err := s.VariantCandidates(ctx, tx, after.TypeID)
	if err != nil {
		return nil, err
	}
	w, states := t.Workflow, t.States
	var versionID *string
	var procName string
	if len(cands) > 0 {
		chosen, err := s.chooseCandidate(ctx, tx, after, cands)
		if err != nil {
			return nil, err
		}
		if chosen == nil {
			return nil, core.Invalid("process", "nessun processo si applica a questo elemento: chiedi all'amministratore di processo")
		}
		if w, err = core.LoadVersion(ctx, tx, chosen.VersionID); err != nil {
			return nil, err
		}
		states = core.PhaseStates(w, t.Options)
		versionID, procName = &chosen.VersionID, chosen.Name
	}
	// La fase: per nome, poi la iniziale, poi per categoria.
	target, ok := matchingPhase(states, before, old.W, w)
	if !ok {
		return nil, core.InvalidParams("validation.work.no_matching_phase", "phase", map[string]any{"phase": before.State},
			"il processo di destinazione non ha una fase come «%s»", before.State)
	}
	out := &Realigned{Process: procName, From: before.State, To: target.Name}
	sameProcess := sqlval.Deref(before.ProcessVersionID) == sqlval.Deref(versionID)
	if sameProcess && sqlval.Deref(before.StateID) == target.ID {
		return out, nil
	}
	q := elementsql.New(tx)
	if err := q.SetElementProcessVersion(ctx, elementsql.SetElementProcessVersionParams{ElementID: after.ID, VersionID: versionID}); err != nil {
		return nil, err
	}
	if err := process.WriteState(ctx, tx, after.ID, target, actor.MemberID); err != nil {
		return nil, err
	}
	out.Changed = true
	if versionID != nil {
		number, _ := q.ProcessVersionNumber(ctx, *versionID)
		if err := config.AddActivity(ctx, tx, after.ID, actor.MemberID, "process", "variant",
			map[string]any{"process": procName, "version": number, "state": target.Name, "by": "realign"},
			map[string]any{"state": before.State}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// chooseCandidate sceglie la prima variante senza condizione o con la condizione vera per l'elemento; una
// condizione che non si legge si salta. I fatti si leggono una volta sola, alla prima condizione.
func (s *Service) chooseCandidate(ctx context.Context, tx pgx.Tx, after *core.Element, cands []process.VariantCand) (*process.VariantCand, error) {
	var facts core.Facts
	var err error
	for i, c := range cands {
		if c.When == "" {
			return &cands[i], nil
		}
		if facts == nil {
			if facts, err = s.ElementFacts(ctx, tx, after); err != nil {
				return nil, err
			}
		}
		cond, err := core.ParseCondition(c.When)
		if err != nil {
			continue
		}
		if cond.Eval(facts) {
			return &cands[i], nil
		}
	}
	return nil, nil
}

// matchingPhase cerca la fase di destinazione: per nome, poi la iniziale (se prima era nella iniziale), poi per categoria.
func matchingPhase(states []core.State, before *core.Element, oldW, w *core.Workflow) (core.State, bool) {
	target, ok := core.FindState(states, before.State)
	if !ok && oldW != nil && oldW.Initial != "" && strings.EqualFold(before.State, oldW.Initial) && w != nil {
		target, ok = core.FindState(states, w.Initial)
	}
	if !ok {
		for _, st := range states {
			if !st.OffPath && st.Category == before.StateCategory {
				return st, true
			}
		}
	}
	return target, ok
}
