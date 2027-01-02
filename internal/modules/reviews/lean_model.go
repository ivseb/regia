package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
)

// Modello «Demand snello, valutazioni nel progetto» (docs/development/project-assessments.md).
//
// Nella richiesta si decide solo cosa fare e se c'è budget, con una stima di massima; sicurezza,
// architettura, privacy e compliance si valutano dopo, sul progetto e sui work package. Il modello
// non cancella niente: crea i tipi di valutazione sul progetto, pubblica nuove versioni dei
// processi del work package e del progetto (regole e cancelli) e una nuova versione del processo
// delle richieste senza le valutazioni. Le richieste già avviate restano sulla loro versione.

const (
	// LeanDemandProcess è il processo delle richieste che il modello alleggerisce.
	LeanDemandProcess = "demand_standard"
	// LeanEstimatePhase è il nome che prende la fase «Valutazione» della richiesta.
	LeanEstimatePhase = "Stima di massima"
	leanOldPhase      = "Valutazione"
	leanNotes         = "Demand snello: valutazioni nel progetto"
)

// LeanProcesses sono i processi di cui il modello pubblica una nuova versione.
var LeanProcesses = []string{LeanDemandProcess, "project_standard", "work_package_standard"}

// LeanTypeKeys sono le chiavi dei tipi di valutazione del modello.
func LeanTypeKeys() []string {
	raw, err := starters.ReadFile("starter/assessments_project.json")
	if err != nil {
		return nil
	}
	p, err := ParsePackage(raw)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(p.Types))
	for _, t := range p.Types {
		out = append(out, t.Key)
	}
	return out
}

// LeanResult dice cosa ha fatto il modello. Skipped: processi lasciati com'erano perché hanno una
// bozza aperta (non si sovrascrive il lavoro di nessuno).
type LeanResult struct {
	Types     []string `json:"types"`
	Processes []string `json:"processes"`
	Skipped   []string `json:"skipped"`
}

// ApplyLean porta nel tenant il modello snello. È idempotente: applicato due volte non crea
// doppioni né nuove versioni. Va eseguito dopo le Provision di demand, projects e reviews.
//
// oncePerProject: un altro modello, da applicare dopo questo, apre le stesse valutazioni una volta sola sul progetto.
// Se il processo del progetto lo fa già, vale lo stesso senza dirlo: l'ordine dei modelli non conta. I tipi per le singole
// applicazioni ci sono lo stesso (chi li vuole li accende da una regola), ma non si aprono da soli: sicurezza,
// architettura e privacy risponderebbero alle stesse domande per ogni applicazione toccata.
func (s *Service) ApplyLean(ctx context.Context, tx pgx.Tx, adminMemberID string, oncePerProject bool) (*LeanResult, error) {
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	raw, err := starters.ReadFile("starter/assessments_project.json")
	if err != nil {
		return nil, err
	}
	p, err := ParsePackage(raw)
	if err != nil {
		return nil, err
	}
	if !oncePerProject {
		if oncePerProject, err = s.projectOpensReviews(ctx, tx, actor); err != nil {
			return nil, err
		}
	}
	if oncePerProject {
		p.dropPerApplicationRules()
	}
	res := &LeanResult{Types: []string{}, Processes: []string{}, Skipped: []string{}}
	// I tipi già presenti non si toccano: chi li ha cambiati dopo il primo avvio li ritrova così.
	todo := *p
	todo.Types = nil
	for _, t := range p.Types {
		if _, err := s.reviewType(ctx, tx, t.Key); errors.Is(err, engine.ErrNotFound) {
			todo.Types = append(todo.Types, t)
		} else if err != nil {
			return nil, err
		}
	}
	ir, err := s.Import(ctx, tx, actor, &todo, true)
	if err != nil {
		return nil, fmt.Errorf("valutazioni nel progetto: %w", err)
	}
	res.Types = ir.Types
	res.Processes = append(res.Processes, ir.Processes...)
	for _, k := range ir.Skipped {
		if hasDraft(ctx, tx, k) {
			res.Skipped = append(res.Skipped, k)
		}
	}
	applied, skipped, err := s.leanDemand(ctx, tx, actor)
	if err != nil {
		return nil, fmt.Errorf("processo delle richieste: %w", err)
	}
	if applied {
		res.Processes = append(res.Processes, LeanDemandProcess)
	}
	if skipped {
		res.Skipped = append(res.Skipped, LeanDemandProcess)
	}
	return res, nil
}

// projectOpensReviews dice se il processo del progetto apre già delle valutazioni sul progetto intero.
func (s *Service) projectOpensReviews(ctx context.Context, tx pgx.Tx, actor engine.Actor) (bool, error) {
	pi, err := s.eng.GetProcess(ctx, tx, actor, "project_standard")
	if errors.Is(err, engine.ErrNotFound) || (err == nil && pi.Current == nil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(pi.Current.Rules, func(r engine.Rule) bool {
		return slices.ContainsFunc(r.Actions, func(a engine.Action) bool { return a.Kind == ActionOpen })
	}), nil
}

// dropPerApplicationRules toglie dal pacchetto le regole che aprono una valutazione su ogni work package.
func (p *Package) dropPerApplicationRules() {
	perApplication := func(a engine.Action) bool {
		return a.Kind == ActionOpen && slices.ContainsFunc(p.Types, func(t PackageType) bool { return t.Key == a.Ref && t.Scope == ScopeWorkPackage })
	}
	for i := range p.ProcessPatches {
		pp := &p.ProcessPatches[i]
		pp.Rules = slices.DeleteFunc(pp.Rules, func(r engine.Rule) bool { return slices.ContainsFunc(r.Actions, perApplication) })
	}
}

func hasDraft(ctx context.Context, tx pgx.Tx, process string) bool {
	ok, _ := reviewsql.New(tx).ProcessHasDraft(ctx, process)
	return ok
}

// leanDemand pubblica la nuova versione del processo delle richieste: senza il cancello delle
// valutazioni e senza le regole che le aprono, con la fase «Valutazione» che diventa «Stima di
// massima» (tempi, costi e asset impattati indicativi) e senza l'obbligo di stimare ogni impatto.
// Restituisce applied (nuova versione pubblicata) e skipped (bozza aperta: non si tocca).
func (s *Service) leanDemand(ctx context.Context, tx pgx.Tx, actor engine.Actor) (applied, skipped bool, err error) {
	pi, err := s.eng.GetProcess(ctx, tx, actor, LeanDemandProcess)
	if errors.Is(err, engine.ErrNotFound) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if pi.Draft != nil {
		return false, true, nil
	}
	if pi.Current == nil {
		return false, false, nil
	}
	raw, _ := json.Marshal(pi.Current)
	w, err := engine.DecodeDefinition(raw)
	if err != nil {
		return false, false, err
	}
	if !LeanDefinition(w) {
		return false, false, nil
	}
	def, _ := json.Marshal(w)
	if _, err := s.eng.SaveDraft(ctx, tx, actor, pi.ID, def, leanNotes); err != nil {
		return false, false, err
	}
	if _, problems, err := s.eng.Publish(ctx, tx, actor, pi.ID, leanNotes); err != nil {
		return false, false, fmt.Errorf("%w %v", err, problems)
	}
	return true, false, nil
}

// LeanDefinition alleggerisce la definizione del processo delle richieste. Dice se ha cambiato qualcosa.
func LeanDefinition(w *engine.Workflow) bool {
	changed := false
	// Cancelli delle valutazioni: via dai passaggi e dall'elenco.
	var gone []string
	w.Gates = slices.DeleteFunc(w.Gates, func(g engine.Gate) bool {
		if assessmentGate(g.Condition) {
			gone = append(gone, g.Key)
			return true
		}
		return false
	})
	for i := range w.Transitions {
		t := &w.Transitions[i]
		n := len(t.Gates)
		t.Gates = slices.DeleteFunc(t.Gates, func(k string) bool {
			// Basta una stima di massima: gli impatti non devono essere stimati uno per uno.
			return slices.Contains(gone, k) || (k == "analisi_tecnica" && strings.EqualFold(t.To, "Prioritizzazione"))
		})
		if len(t.Gates) == 0 {
			t.Gates = nil
		}
		changed = changed || len(t.Gates) != n
	}
	changed = changed || len(gone) > 0
	// Regole che aprono valutazioni sulla richiesta.
	n := len(w.Rules)
	w.Rules = slices.DeleteFunc(w.Rules, func(r engine.Rule) bool {
		return slices.ContainsFunc(r.Actions, func(a engine.Action) bool { return a.Kind == ActionOpen })
	})
	changed = changed || len(w.Rules) != n
	if renameLeanPhase(w) {
		changed = true
	}
	return changed
}

// renameLeanPhase rinomina la fase «Valutazione» in «Stima di massima» e riallinea fase iniziale, passaggi e regole; dice se ha cambiato qualcosa.
func renameLeanPhase(w *engine.Workflow) bool {
	changed := false
	for i := range w.Phases {
		ph := &w.Phases[i]
		if ph.Name != leanOldPhase {
			continue
		}
		ph.Name = LeanEstimatePhase
		ph.Description = "Stima di massima: tempi, costi (stima minima e massima) e applicazioni o asset impattati indicativi. Le valutazioni di sicurezza, architettura e compliance si fanno poi sul progetto."
		if len(ph.Labels) > 0 {
			ph.Labels = map[string]string{"en": "Rough estimate"}
		}
		changed = true
		if w.Initial == leanOldPhase {
			w.Initial = LeanEstimatePhase
		}
		for j := range w.Transitions {
			t := &w.Transitions[j]
			for k, f := range t.From {
				if f == leanOldPhase {
					t.From[k] = LeanEstimatePhase
				}
			}
			if t.To == leanOldPhase {
				t.To = LeanEstimatePhase
				if t.Label == "Avvia la valutazione" {
					t.Label = "Avvia la stima di massima"
				}
			}
		}
		for j := range w.Rules {
			r := &w.Rules[j]
			for _, ev := range []string{"enter:", "exit:"} {
				if r.On == ev+leanOldPhase {
					r.On = ev + LeanEstimatePhase
				}
			}
		}
	}
	return changed
}

// assessmentGate dice se la condizione di un cancello legge i fatti delle valutazioni
// (open_mandatory_assessments, unfavorable_assessments…).
func assessmentGate(condition string) bool {
	return strings.Contains(condition, "_assessments")
}
