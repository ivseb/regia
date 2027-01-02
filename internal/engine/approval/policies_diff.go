package approval

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/engine/approval/internal/policysql"
)

// Change è un cambiamento da mostrare in «Cosa cambia se pubblichi»: un codice con i parametri,
// che l'interfaccia scrive in frasi nella lingua di chi guarda.
//
//   - rule_added, rule_removed: {when, steps, automatic?}
//   - threshold_changed: {before, after, steps_before?, steps_after?}
//   - steps_changed: {when, steps_before, steps_after}
//   - signature_dropped: {when, steps_before}, signature_required: {when, steps_after}
//   - outcome_changed: {outcome, before, after}
//   - open_requests: {count}, le approvazioni già aperte restano con le regole di prima
//   - none: nessun cambiamento
//
// when, before e after sono condizioni di una regola (When); steps sono i passi come elenchi di
// nomi leggibili (un elenco per passo, gli approvatori del passo in parallelo).
type Change struct {
	Code string `json:"code"`
	// Params: parametri di traduzione, con chiavi diverse per ogni code (vedi sopra): restano una mappa.
	Params map[string]any `json:"params,omitempty"`
}

// Preview è l'anteprima di una modifica.
type Preview struct {
	Changes      []Change `json:"changes"`
	OpenRequests int      `json:"open_requests"`
	Version      int      `json:"version"`
}

func sameJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// stepNames: i passi come elenchi di nomi leggibili.
func stepNames(steps []Step, names map[string]string) [][]string {
	out := [][]string{}
	for _, st := range steps {
		row := []string{}
		for _, a := range st.Approvers {
			n := names[ApproverKey(a)]
			if n == "" {
				n = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(ApproverKey(a), "role:"), "body:"), "group:"), "member:")
			}
			row = append(row, n)
		}
		out = append(out, row)
	}
	return out
}

// diffPolicies confronta due versioni delle regole. Le soglie si appaiano prima per condizione
// uguale, poi nell'ordine; le altre sono aggiunte o tolte.
func diffPolicies(before, after Policy, names map[string]string, outcomes bool) []Change {
	out := []Change{}
	if outcomes {
		out = append(out, diffOutcomes(before, after)...)
	}
	pair, used := pairRules(before, after)
	for i, a := range after.Rules {
		out = append(out, diffRule(before, a, pair[i], names)...)
	}
	for j, b := range before.Rules {
		if !used[j] {
			out = append(out, Change{"rule_removed", ruleParams(b, names)})
		}
	}
	return out
}

// diffOutcomes elenca gli esiti (approva, respingi, rinvia) che cambiano fase.
func diffOutcomes(before, after Policy) []Change {
	out := []Change{}
	for _, o := range []struct{ k, b, a string }{
		{"approve", before.Outcomes.Approve, after.Outcomes.Approve},
		{"reject", before.Outcomes.Reject, after.Outcomes.Reject},
		{"defer", before.Outcomes.Defer, after.Outcomes.Defer},
	} {
		if !strings.EqualFold(o.b, o.a) {
			out = append(out, Change{"outcome_changed", map[string]any{"outcome": o.k, "before": o.b, "after": o.a}})
		}
	}
	return out
}

// pairRules appaia ogni regola nuova a una di prima: pair[i] è l'indice della regola di prima, -1 se è nuova;
// used segna quelle di prima già appaiate.
func pairRules(before, after Policy) (pair []int, used []bool) {
	pair = make([]int, len(after.Rules)) // indice della regola di prima, -1 = nuova
	used = make([]bool, len(before.Rules))
	for i, a := range after.Rules {
		pair[i] = -1
		for j, b := range before.Rules {
			if !used[j] && sameJSON(a.When, b.When) {
				pair[i], used[j] = j, true
				break
			}
		}
	}
	// Le soglie rimaste si appaiano nell'ordine: è una soglia cambiata, non una tolta e una aggiunta.
	var free []int
	for j := range before.Rules {
		if !used[j] {
			free = append(free, j)
		}
	}
	for i := range after.Rules {
		if pair[i] < 0 && len(free) > 0 {
			pair[i], used[free[0]] = free[0], true
			free = free[1:]
		}
	}
	return pair, used
}

// diffRule descrive i cambiamenti di una regola nuova rispetto alla sua gemella di prima (j, o -1 se è aggiunta).
func diffRule(before Policy, a Rule, j int, names map[string]string) []Change {
	var out []Change
	for k, step := range a.Steps {
		wasIndependent := j >= 0 && k < len(before.Rules[j].Steps) && before.Rules[j].Steps[k].Independent
		if wasIndependent != step.Independent {
			out = append(out, Change{"step_independence_changed", map[string]any{"when": a.When, "step": k + 1, "after": step.Independent}})
		}
	}
	switch {
	case j < 0:
		return append(out, Change{"rule_added", ruleParams(a, names)})
	case a.Automatic != before.Rules[j].Automatic:
		out = append(out, signatureChange(before.Rules[j], a, names))
		if !sameJSON(a.When, before.Rules[j].When) {
			out = append(out, Change{"threshold_changed", map[string]any{"before": before.Rules[j].When, "after": a.When}})
		}
	case !sameJSON(a.When, before.Rules[j].When):
		p := map[string]any{"before": before.Rules[j].When, "after": a.When}
		if !sameJSON(a.Steps, before.Rules[j].Steps) {
			p["steps_before"], p["steps_after"] = stepNames(before.Rules[j].Steps, names), stepNames(a.Steps, names)
		}
		out = append(out, Change{"threshold_changed", p})
	case !sameJSON(a.Steps, before.Rules[j].Steps):
		sb, sa := stepNames(before.Rules[j].Steps, names), stepNames(a.Steps, names)
		if !sameJSON(sb, sa) {
			out = append(out, Change{"steps_changed", map[string]any{"when": a.When, "steps_before": sb, "steps_after": sa}})
		}
		// La scelta «tutti» / «ne basta uno» cambiata su un passo che c'era già.
		for k := range a.Steps {
			if k < len(before.Rules[j].Steps) && stepMode(a.Steps[k]) != stepMode(before.Rules[j].Steps[k]) {
				out = append(out, Change{"step_mode_changed", map[string]any{"when": a.When, "step": k + 1, "names": sa[k],
					"before": stepMode(before.Rules[j].Steps[k]), "after": stepMode(a.Steps[k])}})
			}
		}
	}
	return out
}

// prepare legge la politica, controlla il permesso e valida le regole nuove.
func (s *Service) prepare(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, next *Policy, lock bool) (*PolicySummary, Policy, error) {
	sum, procs, err := s.summary(ctx, tx, actor, id, lock)
	if err != nil {
		return nil, Policy{}, err
	}
	if !sum.CanEdit {
		return nil, Policy{}, engine.ErrForbidden
	}
	var before Policy
	raw, err := policysql.New(tx).PolicyRules(ctx, id)
	if err != nil {
		return nil, Policy{}, err
	}
	if err := json.Unmarshal(raw, &before); err != nil {
		return nil, Policy{}, err
	}
	normalize(&before)
	normalize(next)
	if next.DueDays < 0 || next.DueDays > maxDueDays {
		return nil, Policy{}, engine.InvalidParams("validation.who_approves.due_days", "due_days", map[string]any{"max": maxDueDays},
			"la scadenza va da 0 (nessuna) a %d giorni lavorativi", maxDueDays)
	}
	if !sum.HasOutcomes {
		next.Outcomes = before.Outcomes
	}
	if err := checkPolicy(ctx, tx, sum, phasesFor(procs, sum.typeID), next); err != nil {
		return nil, Policy{}, err
	}
	if err := s.checkCommonFacts(ctx, tx, actor, sum, next.Rules); err != nil {
		return nil, Policy{}, err
	}
	return sum, before, nil
}

// PreviewPolicy dice cosa cambierebbe salvando le regole indicate, comprese le approvazioni già
// aperte con la politica (restano con le regole di prima).
func (s *Service) PreviewPolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, next Policy) (*Preview, error) {
	sum, before, err := s.prepare(ctx, tx, actor, id, &next, false)
	if err != nil {
		return nil, err
	}
	names, err := approverNames(ctx, tx, before.Rules, next.Rules)
	if err != nil {
		return nil, err
	}
	pv := &Preview{Changes: diffPolicies(before, next, names, sum.HasOutcomes), OpenRequests: sum.OpenRequests, Version: sum.Version}
	if before.DueDays != next.DueDays {
		pv.Changes = append(pv.Changes, Change{"due_days_changed", map[string]any{"before": before.DueDays, "after": next.DueDays}})
	}
	if len(pv.Changes) == 0 {
		pv.Changes = append(pv.Changes, Change{Code: "none"})
	} else if sum.OpenRequests > 0 {
		pv.Changes = append(pv.Changes, Change{"open_requests", map[string]any{"count": sum.OpenRequests}})
	}
	// Ruoli che le richieste aperte non hanno: l'approvazione si fermerebbe all'apertura.
	gaps, err := roleGaps(ctx, tx, sum.typeID, next)
	if err != nil {
		return nil, err
	}
	pv.Changes = append(pv.Changes, gaps...)
	// Passi che sugli elementi già aperti non avrebbero nessuno (organo, persona o gruppo senza chi decide).
	empties, err := stepGaps(ctx, tx, sum.typeID, next)
	if err != nil {
		return nil, err
	}
	pv.Changes = append(pv.Changes, empties...)
	return pv, nil
}

// signatureChange descrive una regola che smette di chiedere firme, o che torna a chiederle; «steps» sono le firme
// tolte nel primo caso, quelle nuove nel secondo.
func signatureChange(before, after Rule, names map[string]string) Change {
	if after.Automatic {
		return Change{"signature_dropped", ruleParams(Rule{When: after.When, Steps: before.Steps}, names)}
	}
	return Change{"signature_required", ruleParams(after, names)}
}

// ruleParams sono i parametri di una regola aggiunta o tolta.
func ruleParams(r Rule, names map[string]string) map[string]any {
	p := map[string]any{"when": r.When, "steps": stepNames(r.Steps, names)}
	if r.Automatic {
		p["automatic"] = true
	}
	return p
}
