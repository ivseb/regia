package automation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/element"
	"regia/internal/engine/internal/controlsql"
	"regia/internal/engine/visibility"
	"regia/internal/platform/modules"
)

// LinkedElements registra come un modulo trova gli elementi collegati a quelli di un tipo.
func (s *Service) LinkedElements(typeKey string, fn core.LinkedFunc) {
	s.Hooks.Linked[typeKey] = append(s.Hooks.Linked[typeKey], fn)
}

// HasLinked dice se per quel tipo è registrato un modo di trovare gli elementi collegati.
func (s *Service) HasLinked(typeKey string) bool { return len(s.Hooks.Linked[typeKey]) > 0 }

type fromLinkedKey struct{}

// fromLinked dice se il contesto è quello di una regola scattata da un evento «linked:».
func fromLinked(ctx context.Context) bool {
	v, _ := ctx.Value(fromLinkedKey{}).(bool)
	return v
}

// linkedIDs raccoglie gli id degli elementi collegati, senza ripetizioni.
func (s *Service) linkedIDs(ctx context.Context, tx pgx.Tx, el *core.Element) ([]string, error) {
	var out []string
	if len(s.Hooks.Linked[el.TypeKey]) == 0 {
		return nil, nil
	}
	off, err := modules.Off(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, fn := range s.Hooks.Linked[el.TypeKey] {
		ids, err := fn(ctx, tx, el)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if id == el.ID || slices.Contains(out, id) {
				continue
			}
			// Un elemento di un modulo spento resta com'è: nessuno lo vede e nessuno lo seguirebbe.
			if len(off) > 0 {
				typeKey, err := controlsql.New(tx).TypeKeyOfElement(ctx, id)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return nil, err
				}
				if off[modules.OfType(typeKey)] {
					continue
				}
			}
			out = append(out, id)
		}
	}
	return out, nil
}

// matches dice se l'ingresso nella fase è quello descritto dall'evento «linked:enter:».
func (e RuleEvent) matchesPhase(to core.State) bool {
	switch {
	case e.Meaning != "":
		return to.Meaning == e.Meaning
	case e.Category != "":
		return to.Category == e.Category
	}
	return strings.EqualFold(e.Phase, to.Name)
}

// RunLinkedRules esegue, sugli elementi collegati a el, le regole «linked:enter:…» che
// descrivono l'ingresso di el nella fase to. Si chiama dopo le regole di entrata di el.
func (s *Service) RunLinkedRules(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, to core.State) error {
	if fromLinked(ctx) || !rulesAllowed(ctx) || len(s.Hooks.Linked[el.TypeKey]) == 0 {
		return nil
	}
	ids, err := s.linkedIDs(ctx, tx, el)
	if err != nil || len(ids) == 0 {
		return err
	}
	lctx := context.WithValue(ctx, fromLinkedKey{}, true)
	for _, id := range ids {
		other, err := s.Get(ctx, tx, SystemReader, id)
		if errors.Is(err, core.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if other.ProcessVersionID == nil {
			continue
		}
		fl, err := s.FlowOf(ctx, tx, other)
		if err != nil {
			return err
		}
		var events []string
		for _, r := range fl.W.Rules {
			ev, err := ParseRuleEvent(r.On)
			if err != nil || ev.Kind != "linked" || !ev.matchesPhase(to) || slices.Contains(events, r.On) {
				continue
			}
			events = append(events, r.On)
		}
		for _, ev := range events {
			if err := s.runRulesWith(lctx, tx, actor, other, fl.W, ev, nil, &element.RuleRun{Event: ev}); err != nil {
				return err
			}
		}
	}
	return nil
}

// LinkedUnmoved elenca gli elementi collegati che restano nella loro fase quando el entra in to: quelli che nessuna regola,
// di el o loro, sposta. Serve a dirlo prima del passaggio.
func (s *Service) LinkedUnmoved(ctx context.Context, tx pgx.Tx, el *core.Element, to core.State) ([]string, error) {
	ids, err := s.linkedIDs(ctx, tx, el)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	if movesPhase(fl.W, "enter", to, core.ActionSetLinkedPhase) {
		return nil, nil
	}
	var out []string
	for _, id := range ids {
		other, err := s.Get(ctx, tx, SystemReader, id)
		if errors.Is(err, core.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if other.ProcessVersionID != nil {
			ofl, err := s.FlowOf(ctx, tx, other)
			if err != nil {
				return nil, err
			}
			if movesPhase(ofl.W, "linked", to, core.ActionSetPhase) {
				continue
			}
		}
		out = append(out, id)
	}
	return out, nil
}

// movesPhase dice se una regola del processo, all'ingresso nella fase to, esegue l'azione di spostamento indicata.
func movesPhase(w *core.Workflow, event string, to core.State, action string) bool {
	return slices.ContainsFunc(w.Rules, func(r core.Rule) bool {
		ev, err := ParseRuleEvent(r.On)
		return err == nil && ev.Kind == event && ev.matchesPhase(to) &&
			slices.ContainsFunc(r.Actions, func(a core.Action) bool { return a.Kind == action })
	})
}

var linkedPhaseSchema = core.ActionSchema{Kind: core.ActionSetLinkedPhase, Name: "Cambia fase agli elementi collegati",
	Description: "Porta gli elementi collegati (il progetto di una richiesta, la richiesta d'origine di un progetto) in una fase, indicata per nome " +
		"o per significato (meaning:execution). Chi non può fare quel passaggio è saltato, e la cronologia lo dice.",
	Fields: []core.ActionField{
		{Key: "phase", Name: "Fase di arrivo (nome, o meaning:<key>)", Kind: "text", Required: true},
		{Key: "comment", Name: "Motivazione (modello)", Kind: "text", Help: "Serve se il passaggio chiede una motivazione."},
	}}

// linkedTarget sceglie la fase di arrivo nel processo dell'elemento collegato: per nome oppure
// per significato (meaning:<key>, la prima fase del percorso con quel significato).
func linkedTarget(states []core.State, want string) (core.State, bool) {
	if m, ok := strings.CutPrefix(want, "meaning:"); ok {
		return core.StateByMeaning(states, strings.TrimSpace(m))
	}
	return core.FindState(states, want)
}

func (s *Service) actSetLinkedPhase(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, a core.Action, f core.Facts, run *element.RuleRun) (string, error) {
	want := strings.TrimSpace(a.Params["phase"])
	ids, err := s.linkedIDs(ctx, tx, el)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", core.ErrNoEffect
	}
	comment := strings.TrimSpace(Render(a.Params["comment"], el, f, run))
	if r := []rune(comment); len(r) > 2000 {
		comment = string(r[:2000])
	}
	var moved, skipped []string
	for _, id := range ids {
		other, err := s.Get(ctx, tx, SystemReader, id)
		if errors.Is(err, core.ErrNotFound) {
			continue
		}
		if err != nil {
			return "", err
		}
		fl, err := s.FlowOf(ctx, tx, other)
		if err != nil {
			return "", err
		}
		target, ok := linkedTarget(fl.States, want)
		if !ok {
			skipped = append(skipped, s.skipLinked(ctx, tx, actor, other, run, fmt.Sprintf("il suo processo non ha la fase %q", want)))
			continue
		}
		if strings.EqualFold(other.State, target.Name) {
			continue
		}
		sp, err := tx.Begin(ctx)
		if err != nil {
			return "", err
		}
		_, err = s.Transition(ctx, sp, actor, other.ID, target.Name, comment, TransitionOpts{Rule: true})
		if err == nil {
			if err := sp.Commit(ctx); err != nil {
				return "", err
			}
			moved = append(moved, other.Key+": "+other.State+" → "+target.Name)
			continue
		}
		_ = sp.Rollback(ctx)
		msg, ok := userError(err)
		if !ok {
			return "", err
		}
		skipped = append(skipped, s.skipLinked(ctx, tx, actor, other, run, msg))
	}
	switch {
	case len(moved) == 0 && len(skipped) == 0:
		return "", core.ErrNoEffect
	case len(moved) == 0:
		return notAppliedPrefix + strings.Join(skipped, "; "), nil
	}
	return strings.Join(append(moved, skipped...), "; "), nil
}

// skipLinked annota nella cronologia dell'elemento collegato che la regola non ha potuto
// portarlo avanti, e dà la nota per la cronologia di chi ha la regola.
func (s *Service) skipLinked(ctx context.Context, tx pgx.Tx, actor core.Actor, other *core.Element, run *element.RuleRun, why string) string {
	note := other.Key + " saltato: " + why
	if run != nil {
		p := run.Payload()
		p["action"], p["note"] = core.ActionSetLinkedPhase, notAppliedPrefix+why
		_ = config.AddActivity(ctx, tx, other.ID, actor.MemberID, "rule", run.Rule.Key, p, nil)
	}
	return note
}

// checkLinkedPhase controlla il parametro «phase» di set_linked_phase alla pubblicazione: il
// significato deve essere del vocabolario; il nome di una fase del collegato non si può
// verificare qui (è un altro processo) e la regola lo salta se non c'è.
func checkLinkedPhase(a core.Action) []string {
	want := strings.TrimSpace(a.Params["phase"])
	if m, ok := strings.CutPrefix(want, "meaning:"); ok && !core.IsMeaning(strings.TrimSpace(m)) {
		return []string{fmt.Sprintf("significato %q non ammesso (%s)", m, strings.Join(core.Meanings, ", "))}
	}
	return nil
}

// --- Validazione alla pubblicazione ---

// condRef è il dato citato da una condizione, con il percorso del punto del processo in cui compare.
type condRef struct{ path, key string }

// workflowRefs raccoglie i dati citati nelle condizioni del processo e dice se le regole usano gli elementi collegati.
func workflowRefs(w *core.Workflow) ([]condRef, bool) {
	type src struct{ path, cond string }
	var conds []src
	for i, t := range w.Transitions {
		conds = append(conds, src{fmt.Sprintf("transitions[%d].when", i), t.When})
	}
	for i, g := range w.Gates {
		conds = append(conds, src{fmt.Sprintf("gates[%d].condition", i), g.Condition})
	}
	usesLinked := false
	for i, r := range w.Rules {
		conds = append(conds, src{fmt.Sprintf("rules[%d].when", i), r.When})
		if ev, err := ParseRuleEvent(r.On); err == nil && ev.Kind == "linked" {
			usesLinked = true
		}
		for j, a := range r.Actions {
			conds = append(conds, src{fmt.Sprintf("rules[%d].actions[%d].when", i, j), a.When})
			if a.Kind == core.ActionSetLinkedPhase {
				usesLinked = true
			}
		}
	}
	var refs []condRef
	for _, c := range conds {
		if c.cond == "" {
			continue
		}
		parsed, err := core.ParseCondition(c.cond)
		if err != nil {
			continue // già segnalata da Validate
		}
		for _, k := range parsed.Refs() {
			refs = append(refs, condRef{c.path, k})
		}
	}
	return refs, usesLinked
}

// ValidateLinked controlla ciò che dipende dai dati del tenant: i fatti citati tra graffe nelle
// condizioni (confronto tra due dati) devono esistere tra i fatti del tipo, e gli eventi e le
// azioni sugli elementi collegati hanno senso solo per i tipi che ne hanno.
func (s *Service) ValidateLinked(ctx context.Context, tx pgx.Tx, w *core.Workflow, typeID string) ([]core.Problem, error) {
	ps := []core.Problem{}
	if typeID == "" {
		return ps, nil
	}
	refs, usesLinked := workflowRefs(w)
	if len(refs) == 0 && !usesLinked {
		return ps, nil
	}
	t, err := core.LoadTypeByID(ctx, tx, typeID)
	if err != nil {
		return nil, err
	}
	if usesLinked && !s.HasLinked(t.Key) {
		ps = append(ps, core.Problem{Level: "warning", Path: "rules",
			Msg: fmt.Sprintf("il tipo %q non ha elementi collegati: le regole sugli elementi collegati non scatteranno", t.Key)})
	}
	if len(refs) == 0 {
		return ps, nil
	}
	roles, err := visibility.ObjectRoles(ctx, tx)
	if err != nil {
		return nil, err
	}
	facts, _, err := s.AvailableFactsIt(ctx, tx, SystemReader, t, roles)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, f := range facts {
		known[strings.ToLower(f.Key)] = true
	}
	for _, r := range refs {
		if !known[r.key] {
			ps = append(ps, core.Problem{Level: "error", Path: r.path,
				Msg:  fmt.Sprintf("il dato {%s} usato nel confronto non esiste tra i dati del tipo %q", r.key, t.Key),
				Code: "validation.rule.ref_unknown"})
		}
	}
	return ps, nil
}

// MeaningOfElement dice il significato della fase in cui si trova un elemento («esecuzione», «chiusura»…),
// letto dalla versione del processo che l'elemento segue. Vuoto se la fase non ne ha uno.
func (s *Service) MeaningOfElement(ctx context.Context, tx pgx.Tx, id string) (string, string, error) {
	el, err := s.Get(ctx, tx, SystemReader, id)
	if err != nil {
		return "", "", err
	}
	if el.ProcessVersionID == nil {
		return "", el.StateCategory, nil
	}
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return "", "", err
	}
	return core.MeaningOf(fl.States, el.State), el.StateCategory, nil
}
