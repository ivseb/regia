package process

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/processsql"
)

// I processi di partenza affidano alcuni ruoli a gruppi (PMO, Compliance…) che non ogni organizzazione ha: chi lavora
// da solo non ne ha nessuno. WithoutGroupActions porta il processo senza quelle azioni; AddGroupActions le aggiunge
// quando l'organizzazione sceglie un modo di lavorare che prevede quei gruppi.

func assignsGroup(a core.Action) bool { return a.Kind == "assign_role" && a.Group != "" }

// WithoutGroupActions toglie dal processo le azioni che assegnano un ruolo a un gruppo, e le regole che non fanno altro.
func WithoutGroupActions(w *core.Workflow) {
	rules := make([]core.Rule, 0, len(w.Rules))
	for _, r := range w.Rules {
		kept := slices.DeleteFunc(slices.Clone(r.Actions), assignsGroup)
		if len(kept) == 0 && len(r.Actions) > 0 {
			continue
		}
		r.Actions = kept
		rules = append(rules, r)
	}
	w.Rules = rules
}

// AddGroupActions aggiunge al processo del pacchetto le azioni sui gruppi che non ha mai avuto, come nuova versione
// pubblicata. Un'azione presente in una versione passata è stata tolta da qualcuno e non torna; un processo assente o
// con una bozza aperta resta com'è.
func (s *Service) AddGroupActions(ctx context.Context, tx pgx.Tx, actor core.Actor, b *core.Bundle, notes string) error {
	p, err := s.GetProcess(ctx, tx, actor, b.Key)
	if errors.Is(err, core.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if p.Draft != nil || p.Current == nil {
		return nil
	}
	past, err := groupActionsEver(ctx, tx, p.ID)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(p.Current)
	if err != nil {
		return err
	}
	w, err := DecodeDefinition(raw)
	if err != nil {
		return err
	}
	if !mergeGroupActions(w, b.Definition.Rules, past) {
		return nil
	}
	def, err := json.Marshal(w)
	if err != nil {
		return err
	}
	if _, err := s.SaveDraft(ctx, tx, actor, p.ID, def, notes); err != nil {
		return err
	}
	if _, problems, err := s.Publish(ctx, tx, actor, p.ID, notes); err != nil {
		return fmt.Errorf("processo %s: %w %v", b.Key, err, problems)
	}
	return nil
}

func groupActionKey(a core.Action) string { return a.Role + "\x00" + strings.ToLower(a.Group) }

// groupActionsEver elenca le azioni sui gruppi di tutte le versioni del processo.
func groupActionsEver(ctx context.Context, tx pgx.Tx, processID string) (map[string]bool, error) {
	defs, err := processsql.New(tx).AllVersionDefinitions(ctx, processID)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, raw := range defs {
		var w core.Workflow
		if err := json.Unmarshal(raw, &w); err != nil {
			return nil, err
		}
		for _, r := range w.Rules {
			for _, a := range r.Actions {
				if assignsGroup(a) {
					out[groupActionKey(a)] = true
				}
			}
		}
	}
	return out, nil
}

// mergeGroupActions porta in w le azioni sui gruppi delle regole di partenza, saltando quelle già viste e quelle che
// aspettano una fase che il processo non ha più. Dice se è cambiato qualcosa.
func mergeGroupActions(w *core.Workflow, starter []core.Rule, past map[string]bool) bool {
	changed := false
	for _, r := range starter {
		missing := slices.DeleteFunc(slices.Clone(r.Actions), func(a core.Action) bool { return !assignsGroup(a) || past[groupActionKey(a)] })
		if len(missing) == 0 || !RuleFits(w, r) {
			continue
		}
		changed = true
		at := slices.IndexFunc(w.Rules, func(x core.Rule) bool { return x.Key == r.Key })
		if at < 0 {
			r.Actions = missing
			w.Rules = append(w.Rules, r)
			continue
		}
		w.Rules[at].Actions = append(missing, w.Rules[at].Actions...)
	}
	return changed
}

// RuleFits dice se la regola può stare nel processo: se scatta entrando o uscendo da una fase, la fase deve esserci.
func RuleFits(w *core.Workflow, r core.Rule) bool {
	ev, err := automation.ParseRuleEvent(r.On)
	if err != nil {
		return false
	}
	if ev.Kind != "enter" && ev.Kind != "exit" {
		return true
	}
	return slices.ContainsFunc(w.Phases, func(p core.Phase) bool { return strings.EqualFold(p.Name, ev.Phase) })
}
