package automation

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/element"
	"regia/internal/engine/facts"
	"regia/internal/engine/internal/processsql"
)

// RunRules esegue le regole dell'evento ("create", "enter:<fase>", "exit:<fase>").
func (s *Service) RunRules(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, w *core.Workflow, event string) error {
	return s.runRulesOf(ctx, tx, actor, el, w, event, nil)
}

// RerunRules esegue di nuovo le regole di un evento sull'elemento, limitandosi alle azioni
// dei tipi indicati, che devono essere idempotenti (es. open_review: una valutazione già
// aperta non si riapre). Serve quando cambiano i dati su cui le regole si basano, per
// esempio un impatto aggiunto a una richiesta già entrata nella fase delle valutazioni.
func (s *Service) RerunRules(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, event string, kinds ...string) error {
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return err
	}
	return s.runRulesOf(ctx, tx, actor, el, fl.W, event, kinds)
}

func (s *Service) runRulesOf(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, w *core.Workflow, event string, kinds []string) error {
	return s.runRulesWith(ctx, tx, actor, el, w, event, kinds, &element.RuleRun{Event: event})
}

// runRulesWith esegue le regole dell'evento con i dati dell'esecuzione (fatti già pronti per
// i cambi di campo, occorrenza per gli eventi a tempo). Le azioni girano un livello più in
// basso nella catena delle regole (automation.go): così una modifica fatta da una regola fa
// scattare le regole sugli eventi solo al primo livello e una regola non riscatta su sé stessa.
func (s *Service) runRulesWith(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, w *core.Workflow, event string, kinds []string, base *element.RuleRun) error {
	if !rulesAllowed(ctx) {
		return nil
	}
	chain := chainOf(ctx)
	var lf *facts.LazyFacts
	loadFacts := func() (core.Facts, error) {
		if base.Facts != nil {
			return base.Facts, nil
		}
		if lf == nil {
			lf = &facts.LazyFacts{S: s.factsService, El: el}
		}
		return lf.Get(ctx, tx)
	}
	versionLoaded := false
	for _, r := range w.Rules {
		if !strings.EqualFold(r.On, event) {
			continue
		}
		if !ruleHasKinds(r, kinds) {
			continue
		}
		if !versionLoaded && el.ProcessVersionID != nil {
			if err := loadRunVersion(ctx, tx, el, base); err != nil {
				return err
			}
			versionLoaded = true
		}
		id := base.ProcessID + "/" + r.Key + "/" + el.ID
		if chain.has(id) {
			continue // la regola ha causato questo evento sullo stesso elemento: non riscatta
		}
		if r.When != "" {
			f, err := loadFacts()
			if err != nil {
				return err
			}
			if !w.Cond(r.When).Eval(f) {
				continue
			}
		}
		run := *base
		run.Rule = r
		if run.Facts == nil && needsFacts(r) {
			f, err := loadFacts()
			if err != nil {
				return err
			}
			run.Facts = f
		}
		notes, did, err := s.runRuleActions(ctx, tx, actor, el, r, id, &run, kinds)
		if err != nil {
			return err
		}
		// Il registro delle esecuzioni (automation_log.go): solo se la regola ha fatto qualcosa.
		if did {
			status, note := runOutcome(notes)
			if err := logRun(ctx, tx, &run, el.ID, actor.MemberID, status, note); err != nil {
				return err
			}
		}
	}
	return nil
}

// loadRunVersion completa i dati dell'esecuzione con processo e versione dell'elemento.
func loadRunVersion(ctx context.Context, tx pgx.Tx, el *core.Element, base *element.RuleRun) error {
	pid, n, err := versionRef(ctx, tx, *el.ProcessVersionID)
	if err != nil {
		return err
	}
	base.ProcessID, base.VersionID, base.Version = pid, *el.ProcessVersionID, n
	return nil
}

// ruleHasKinds dice se la regola ha almeno un'azione dei tipi richiesti (nessun filtro: sempre vero).
func ruleHasKinds(r core.Rule, kinds []string) bool {
	return kinds == nil || slices.ContainsFunc(r.Actions, func(a core.Action) bool { return slices.Contains(kinds, a.Kind) })
}

// runRuleActions esegue le azioni di una regola e le annota nella storia; dice se almeno una ha avuto effetto.
func (s *Service) runRuleActions(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, r core.Rule, id string, run *element.RuleRun, kinds []string) ([]string, bool, error) {
	var notes []string
	did := false
	for _, a := range r.Actions {
		if kinds != nil && !slices.Contains(kinds, a.Kind) {
			continue
		}
		actx := context.WithValue(withRule(ctx, id, core.AutomationKinds[a.Kind]), element.RunKey{}, run)
		note, err := s.runRuleAction(actx, tx, actor, el, a)
		if errors.Is(err, core.ErrNoEffect) {
			continue // niente da fare (es. valutazione già aperta): nessuna voce nella storia
		}
		if err != nil {
			return notes, did, err
		}
		p := run.Payload()
		p["action"], p["note"] = a.Kind, note
		if err := config.AddActivity(ctx, tx, el.ID, actor.MemberID, "rule", r.Key, p, nil); err != nil {
			return notes, did, err
		}
		did = true
		notes = append(notes, note)
	}
	return notes, did, nil
}

// needsFacts: le azioni delle automazioni usano i fatti dell'elemento per i modelli di testo.
func needsFacts(r core.Rule) bool {
	for _, a := range r.Actions {
		if core.AutomationKinds[a.Kind] {
			return true
		}
	}
	return false
}

// runRuleAction esegue un'azione di regola. Le azioni delle automazioni girano in un
// savepoint: un valore rifiutato o un riferimento sparito lascia una nota nella storia invece
// di bloccare la modifica di chi ha causato l'evento. Le altre azioni si comportano come prima.
func (s *Service) runRuleAction(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, a core.Action) (string, error) {
	if !core.AutomationKinds[a.Kind] {
		return s.runAction(ctx, tx, actor, el, a)
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return "", err
	}
	note, err := s.runAction(ctx, sp, actor, el, a)
	if err == nil || errors.Is(err, core.ErrNoEffect) {
		if cerr := sp.Commit(ctx); cerr != nil {
			return "", cerr
		}
		return note, err
	}
	_ = sp.Rollback(ctx)
	if msg, ok := userError(err); ok {
		return notAppliedPrefix + msg, nil
	}
	return "", err
}

// userError dice se l'errore è un problema dei dati (da annotare) e non un guasto.
func userError(err error) (string, bool) {
	var ve *core.ValidationError
	switch {
	case errors.As(err, &ve):
		return ve.Error(), true
	case errors.Is(err, core.ErrForbidden), errors.Is(err, core.ErrNotFound), errors.Is(err, core.ErrConflict):
		return err.Error(), true
	}
	return "", false
}

func (s *Service) runAction(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, a core.Action) (string, error) {
	if on, err := s.ActionOn(ctx, tx, a); err != nil || !on {
		return "", cmp.Or(err, core.ErrNoEffect)
	}
	switch a.Kind {
	case "assign_role":
		groupID := ""
		if a.Group != "" {
			var err error
			groupID, err = processsql.New(tx).GroupIDByName(ctx, a.Group)
			if errors.Is(err, pgx.ErrNoRows) {
				// Il gruppo è stato rinominato o archiviato dopo la pubblicazione: si segnala nella storia.
				return "gruppo " + a.Group + " non trovato", nil
			}
			if err != nil {
				return "", err
			}
		}
		if err := SetStakeholder(ctx, tx, actor, el.ID, a.Role, a.Member, groupID, a.Replace); err != nil {
			return "", err
		}
		return "", nil
	case core.ActionSetField, core.ActionNotify, core.ActionComment, core.ActionCreateLinked, core.ActionWebhook, core.ActionSetPhase, core.ActionSetLinkedPhase:
		return s.runAutomation(ctx, tx, actor, el, a)
	default:
		if d, ok := s.Hooks.Actions[a.Kind]; ok {
			return d.Run(ctx, tx, actor, el, a)
		}
		return "azione " + a.Kind + " non disponibile", nil
	}
}
