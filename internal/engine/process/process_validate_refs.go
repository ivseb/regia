package process

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/sqlval"
)

// validateRefs controlla i riferimenti ai dati del tenant: ruoli, gruppi, controlli,
// politiche di approvazione.
// Le modifiche che accompagnano la versione contano: una politica legata al nome di prima di una fase la
// segue, e un campo nuovo esiste già per le regole che lo citano.
func (s *Service) validateRefs(ctx context.Context, tx pgx.Tx, w *core.Workflow, typeID string, changes VersionChanges) ([]core.Problem, error) {
	q := processsql.New(tx)
	keys, err := q.ObjectRoleKeys(ctx)
	if err != nil {
		return nil, err
	}
	roleKeys := make([]string, len(keys))
	for i, k := range keys {
		roleKeys[i] = sqlval.Deref(k)
	}
	rc := &refsCheck{s: s, ctx: ctx, tx: tx, q: q, typeID: typeID, roleKeys: roleKeys, changes: changes, ps: []core.Problem{}}
	rc.checkPhaseRefs(w)
	if err := rc.checkTransitionRefs(w); err != nil {
		return nil, err
	}
	// Azioni e controlli già presenti in una versione pubblicata dei processi del tipo erano
	// validi alla loro pubblicazione: si accettano anche se questo motore non li conosce.
	// Succede nel provisioning, dove ogni modulo valida con un motore che ha solo le sue
	// registrazioni; nel server tutti i moduli sono registrati e la regola non cambia nulla.
	knownActions, knownGuards, err := publishedRefs(ctx, tx, typeID)
	if err != nil {
		return nil, err
	}
	rc.knownActions = knownActions
	rc.checkGateRefs(w, knownGuards)
	for i, r := range w.Rules {
		if err := rc.checkRuleRefs(i, r); err != nil {
			return nil, err
		}
	}
	more, err := s.ValidateLinked(ctx, tx, w, typeID)
	if err != nil {
		return nil, err
	}
	return append(rc.ps, more...), nil
}

// refsCheck accumula i problemi sui riferimenti ai dati del tenant mentre i passi di validateRefs li controllano.
type refsCheck struct {
	s            *Service
	ctx          context.Context
	tx           pgx.Tx
	q            *processsql.Queries
	typeID       string
	roleKeys     []string
	knownActions map[string]bool
	changes      VersionChanges
	dates        []core.DateSource
	ps           []core.Problem
}

func (rc *refsCheck) problem(level, path, msg, code string) {
	rc.ps = append(rc.ps, core.Problem{Level: level, Path: path, Msg: msg, Code: code})
}

// checkPhaseRefs controlla i ruoli da avvisare quando un elemento resta troppo in una fase.
func (rc *refsCheck) checkPhaseRefs(w *core.Workflow) {
	for i, p := range w.Phases {
		for _, r := range p.LateRoles {
			if !slices.Contains(rc.roleKeys, r) {
				rc.problem("error", fmt.Sprintf("phases[%d].late_roles", i), fmt.Sprintf("ruolo %q inesistente", r), "")
			}
		}
	}
}

// checkTransitionRefs controlla i ruoli dei passaggi e le politiche di approvazione che richiedono.
func (rc *refsCheck) checkTransitionRefs(w *core.Workflow) error {
	for i, t := range w.Transitions {
		for _, r := range t.Roles {
			if !slices.Contains(rc.roleKeys, r) {
				rc.problem("error", fmt.Sprintf("transitions[%d].roles", i), fmt.Sprintf("ruolo %q inesistente", r), "")
			}
		}
		if t.Approval != "" {
			ok, err := rc.policyExists(t.To)
			if err != nil {
				return err
			}
			if !ok {
				rc.problem("error", fmt.Sprintf("transitions[%d].approval", i),
					fmt.Sprintf("nessuna politica di approvazione attiva per la fase %q", t.To), "")
			}
		}
	}
	return nil
}

// policyExists cerca la politica della fase, anche con il nome che la fase ha adesso.
func (rc *refsCheck) policyExists(phase string) (bool, error) {
	names := []string{phase}
	for from, to := range rc.changes.phases() {
		if strings.EqualFold(to, phase) {
			names = append(names, from)
		}
	}
	for _, name := range names {
		ok, err := rc.q.ApprovalPolicyExists(rc.ctx, processsql.ApprovalPolicyExistsParams{Stage: name, TypeID: rc.typeID})
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// checkGateRefs controlla che i controlli dei cancelli esistano o fossero già in una versione pubblicata.
func (rc *refsCheck) checkGateRefs(w *core.Workflow, knownGuards map[string]bool) {
	for i, g := range w.Gates {
		if g.Check != "" && !knownGuards[g.Check] {
			if _, ok := rc.s.Hooks.Guards[g.Check]; !ok {
				rc.problem("error", fmt.Sprintf("gates[%d].check", i), fmt.Sprintf("controllo %q non disponibile", g.Check), "")
			}
		}
		for _, r := range g.Roles {
			if !slices.Contains(rc.roleKeys, r) {
				rc.problem("error", fmt.Sprintf("gates[%d].roles", i), fmt.Sprintf("ruolo %q inesistente", r), "")
			}
		}
	}
}

// checkRuleRefs controlla l'evento e le azioni di una regola.
func (rc *refsCheck) checkRuleRefs(i int, r core.Rule) error {
	if err := rc.checkEventRef(i, r); err != nil {
		return err
	}
	for j, a := range r.Actions {
		ap := fmt.Sprintf("rules[%d].actions[%d]", i, j)
		if err := rc.checkActionRefs(ap, a); err != nil {
			return err
		}
	}
	return nil
}

// checkEventRef controlla che il campo, il tipo di valutazione o la data dell'evento esistano.
func (rc *refsCheck) checkEventRef(i int, r core.Rule) error {
	ev, _ := automation.ParseRuleEvent(r.On)
	path := fmt.Sprintf("rules[%d].on", i)
	switch {
	case ev.Kind == "change" && ev.Field != "titolo" && rc.typeID != "":
		ok, err := rc.q.TypeFieldExists(rc.ctx, processsql.TypeFieldExistsParams{TypeID: rc.typeID, Key: ev.Field})
		if err != nil {
			return err
		}
		if !ok && !rc.changes.adds(ev.Field) {
			rc.problem("error", path, fmt.Sprintf("il campo %q non è del tipo", ev.Field), "validation.rule.field_unknown")
		}
	case ev.Kind == "review" && ev.Review != "*":
		ok, err := rc.q.ReviewTypeExists(rc.ctx, ev.Review)
		if err != nil {
			return err
		}
		if !ok {
			rc.problem("error", path, fmt.Sprintf("il tipo di valutazione %q non esiste", ev.Review), "validation.rule.review_unknown")
		}
	case ev.Kind == "at" && rc.typeID != "":
		if rc.dates == nil {
			var err error
			if rc.dates, err = rc.s.DateSources(rc.ctx, rc.tx, rc.typeID); err != nil {
				return err
			}
		}
		if _, ok := automation.FindDate(rc.dates, ev.Date); !ok {
			rc.problem("error", path, fmt.Sprintf("la data %q non è del tipo", ev.Date), "validation.rule.date_unknown")
		}
	}
	return nil
}

// checkActionRefs controlla ruolo, gruppo, tipo di azione e membro citati da un'azione.
func (rc *refsCheck) checkActionRefs(ap string, a core.Action) error {
	if a.Role != "" && !slices.Contains(rc.roleKeys, a.Role) {
		rc.problem("error", ap+".role", fmt.Sprintf("ruolo %q inesistente", a.Role), "validation.rule.role_unknown")
	}
	if a.Group != "" {
		if err := rc.checkGroupRef(ap, a); err != nil {
			return err
		}
	}
	if skip, err := rc.checkKindRef(ap, a); err != nil || skip {
		return err
	}
	if a.Member != "" {
		ok, err := rc.q.ActiveMemberExists(rc.ctx, a.Member)
		if err != nil {
			return err
		}
		if !ok {
			rc.problem("error", ap+".member", "membro inesistente o non attivo", "validation.rule.member_unknown")
		}
	}
	return nil
}

// checkGroupRef controlla che il gruppo esista e, per assegnare un ruolo, abbia persone attive.
func (rc *refsCheck) checkGroupRef(ap string, a core.Action) error {
	ok, err := rc.q.GroupExists(rc.ctx, a.Group)
	if err != nil {
		return err
	}
	if !ok {
		rc.problem("error", ap+".group", fmt.Sprintf("gruppo %q inesistente", a.Group), "validation.rule.group_unknown")
	} else if a.Kind == "assign_role" {
		covered, err := rc.q.GroupHasActiveMembers(rc.ctx, a.Group)
		if err != nil {
			return err
		}
		if !covered {
			rc.problem("warning", ap+".group", fmt.Sprintf("Il gruppo %q non ha persone attive. Chiedi a chi amministra l’organizzazione di verificare la copertura.", a.Group), "validation.rule.group_unstaffed")
		}
	}
	return nil
}

// checkKindRef controlla parametri e dati dell'azione; restituisce true se l'azione, già nota da una versione pubblicata,
// non va controllata oltre.
func (rc *refsCheck) checkKindRef(ap string, a core.Action) (bool, error) {
	s := rc.s
	if core.AutomationKinds[a.Kind] {
		if missing := s.missingParams(a); len(missing) > 0 {
			rc.missingProblems(ap, missing)
			return false, nil
		}
		msgs, err := s.CheckAutomation(rc.ctx, rc.tx, rc.typeID, a)
		if err != nil {
			return false, err
		}
		for _, m := range msgs {
			rc.problem("error", ap, m, "validation.rule.param_invalid")
		}
		return false, nil
	}
	if a.Kind == "assign_role" || a.Kind == "" {
		return false, nil
	}
	d, ok := s.Hooks.Actions[a.Kind]
	if !ok && rc.knownActions[a.Kind] {
		return true, nil
	}
	if !ok {
		rc.problem("error", ap+".kind", fmt.Sprintf("azione %q non disponibile (%s)", a.Kind, strings.Join(s.ActionKinds(), ", ")), "validation.rule.action_unknown")
		return false, nil
	}
	if missing := s.missingParams(a); len(missing) > 0 {
		rc.missingProblems(ap, missing)
		return false, nil
	}
	if d.Check != nil {
		msgs, err := d.Check(withRuleType(rc.ctx, rc.tx, rc.typeID), rc.tx, a)
		if err != nil {
			return false, err
		}
		for _, m := range msgs {
			code, msg := splitRuleProblem(m)
			rc.problem("error", ap, msg, code)
		}
	}
	return false, nil
}

// missingProblems segnala i parametri obbligatori mancanti di un'azione.
func (rc *refsCheck) missingProblems(ap string, missing []core.ActionField) {
	for _, f := range missing {
		rc.problem("error", ap+"."+f.Key, fmt.Sprintf("manca %q: %s", f.Key, f.Name), "validation.rule.param_required")
	}
}

// Guards elenca i controlli registrati dai moduli (per l'editor dei gate).
func (s *Service) GuardNames() []string {
	out := make([]string, 0, len(s.Hooks.Guards))
	for k := range s.Hooks.Guards {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// publishedRefs raccoglie i tipi di azione e i controlli usati dalle versioni pubblicate
// dei processi di un tipo.
func publishedRefs(ctx context.Context, tx pgx.Tx, typeID string) (map[string]bool, map[string]bool, error) {
	actions, guards := map[string]bool{}, map[string]bool{}
	if typeID == "" {
		return actions, guards, nil
	}
	defs, err := processsql.New(tx).PublishedDefinitionsOfType(ctx, typeID)
	if err != nil {
		return nil, nil, err
	}
	for _, raw := range defs {
		var w core.Workflow
		if json.Unmarshal(raw, &w) != nil {
			continue
		}
		for _, g := range w.Gates {
			if g.Check != "" {
				guards[g.Check] = true
			}
		}
		for _, r := range w.Rules {
			for _, a := range r.Actions {
				actions[a.Kind] = true
			}
		}
	}
	return actions, guards, nil
}
