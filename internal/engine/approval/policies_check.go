package approval

// Validazione di «Chi approva»: approvatori esistenti, soglie del tipo giusto e in ordine,
// almeno un passo dove serve, esiti che sono fasi del processo. I messaggi sono per chi non è
// tecnico: il client li traduce dal code (web/src/i18n/*/errors-chi-approva.ts).

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/policysql"
)

const (
	maxPolicyRules = 20
	maxPolicySteps = 10
	maxApprovers   = 10
)

// checkPolicy valida le regole per la politica descritta da sum. phases sono le fasi dei
// processi del tipo (vuote se il tipo non ha processi o la politica vale per tutti i tipi).
func checkPolicy(ctx context.Context, tx pgx.Tx, sum *PolicySummary, phases []string, p *Policy) error {
	if len(p.Rules) == 0 || len(p.Rules) > maxPolicyRules {
		return engine.InvalidParams("validation.who_approves.rules_count", "rules", map[string]any{"max": maxPolicyRules},
			"servono da 1 a %d soglie", maxPolicyRules)
	}
	if err := checkIf(sum, p.Rules); err != nil {
		return err
	}
	for i, r := range p.Rules {
		if err := checkRule(ctx, tx, sum, i+1, r); err != nil {
			return err
		}
	}
	if err := checkOrder(sum, p.Rules); err != nil {
		return err
	}
	if !sum.HasOutcomes || len(phases) == 0 {
		return nil
	}
	return checkOutcomes(phases, p)
}

// checkRule valida una soglia (la n-esima): tipo e intervallo della condizione, numero di passi e approvatori.
func checkRule(ctx context.Context, tx pgx.Tx, sum *PolicySummary, n int, r Rule) error {
	if err := checkThreshold(sum, n, r.When); err != nil {
		return err
	}
	if err := checkAutomatic(sum, n, r); err != nil {
		return err
	}
	if sum.NeedsSteps && len(r.Steps) == 0 && !r.Automatic {
		return engine.InvalidParams("validation.who_approves.no_steps", "rules", map[string]any{"rule": n},
			"soglia %d: serve almeno un passo di approvazione", n)
	}
	if len(r.Steps) > maxPolicySteps {
		return engine.InvalidParams("validation.who_approves.too_many_steps", "rules", map[string]any{"rule": n, "max": maxPolicySteps},
			"soglia %d: al massimo %d passi", n, maxPolicySteps)
	}
	for j, st := range r.Steps {
		if err := checkStep(ctx, tx, sum, n, j+1, st); err != nil {
			return err
		}
	}
	return nil
}

// checkThreshold controlla che la condizione della soglia sia del tipo giusto per la politica e che qualche valore la soddisfi.
func checkThreshold(sum *PolicySummary, n int, w When) error {
	amount := w.AmountLTE != nil || w.AmountGT != nil || w.Driver != ""
	risk := w.RiskLTE != nil || w.RiskGT != nil
	switch {
	case sum.Thresholds == ThresholdRisk && amount:
		return engine.InvalidParams("validation.who_approves.threshold_kind", "rules", map[string]any{"rule": n, "kind": ThresholdRisk},
			"soglia %d: qui le soglie sono sul livello di rischio, non sull'importo", n)
	case sum.Thresholds == ThresholdAmount && risk:
		return engine.InvalidParams("validation.who_approves.threshold_kind", "rules", map[string]any{"rule": n, "kind": ThresholdAmount},
			"soglia %d: qui le soglie sono sull'importo, non sul rischio", n)
	}
	if (w.AmountLTE != nil && w.AmountGT != nil && *w.AmountLTE <= *w.AmountGT) ||
		(w.RiskLTE != nil && w.RiskGT != nil && *w.RiskLTE <= *w.RiskGT) ||
		(w.AmountLTE != nil && *w.AmountLTE < 0) || (w.AmountGT != nil && *w.AmountGT < 0) {
		return engine.InvalidParams("validation.who_approves.threshold_empty", "rules", map[string]any{"rule": n},
			"soglia %d: nessun valore la soddisfa", n)
	}
	return nil
}

// checkStep valida il passo step (1-based) della soglia n: numero di approvatori, modalità e ciascun approvatore.
func checkStep(ctx context.Context, tx pgx.Tx, sum *PolicySummary, n, step int, st Step) error {
	if len(st.Approvers) == 0 || len(st.Approvers) > maxApprovers {
		return engine.InvalidParams("validation.who_approves.step_empty", "rules", map[string]any{"rule": n, "step": step, "max": maxApprovers},
			"soglia %d, passo %d: da 1 a %d approvatori", n, step, maxApprovers)
	}
	if st.Mode != "" && st.Mode != ModeAll && st.Mode != ModeAny {
		return engine.InvalidParams("validation.who_approves.step_mode", "rules", map[string]any{"rule": n, "step": step},
			"soglia %d, passo %d: scegli se devono firmare tutti o ne basta uno", n, step)
	}
	for _, a := range st.Approvers {
		if st.Independent && (sum.Area != AreaProjectGate || st.Mode != ModeAny || a.Body != "") {
			return engine.InvalidCode("validation.who_approves.independent", "rules", "Per una verifica indipendente scegli un passo del piano con una firma tra persone, gruppi o incarichi.")
		}
		if err := checkApprover(ctx, tx, n, step, a); err != nil {
			return err
		}
	}
	return nil
}

// checkOutcomes controlla che gli esiti indicati siano fasi del processo.
func checkOutcomes(phases []string, p *Policy) error {
	for _, o := range []struct{ k, v string }{{"approve", p.Outcomes.Approve}, {"reject", p.Outcomes.Reject}, {"defer", p.Outcomes.Defer}} {
		if o.v == "" {
			continue
		}
		if _, ok := hasPhase(phases, o.v); !ok {
			return engine.InvalidParams("validation.who_approves.outcome_phase", "outcomes", map[string]any{"outcome": o.k, "phase": o.v},
				"la fase %q non esiste nel processo", o.v)
		}
	}
	return nil
}

func (w When) empty() bool {
	return w.AmountLTE == nil && w.AmountGT == nil && w.Driver == "" && w.RiskLTE == nil && w.RiskGT == nil && strings.TrimSpace(w.If) == ""
}

// maxIfLen: lunghezza massima della condizione libera di una regola.
const maxIfLen = 500

// checkIf controlla le condizioni libere (When.If): scritte nel linguaggio delle regole di processo e, dove
// non ci sono soglie (cancelli di fase), messe in modo che ogni caso trovi la sua regola: quelle con condizione
// prima, l'ultima senza, che vale per tutto il resto. Senza condizioni libere, dove non ci sono soglie, la
// politica ha un solo elenco di passi.
func checkIf(sum *PolicySummary, rules []Rule) error {
	hasIf := false
	for i, r := range rules {
		src := strings.TrimSpace(r.When.If)
		if src == "" {
			continue
		}
		hasIf = true
		if len([]rune(src)) > maxIfLen {
			return engine.InvalidParams("validation.who_approves.if_invalid", "rules", map[string]any{"rule": i + 1, "error": "troppo lunga"},
				"regola %d: la condizione è troppo lunga", i+1)
		}
		if _, err := engine.ParseCondition(src); err != nil {
			return engine.InvalidParams("validation.who_approves.if_invalid", "rules", map[string]any{"rule": i + 1, "error": err.Error()},
				"regola %d: la condizione non è valida: %v", i+1, err)
		}
	}
	if sum.Thresholds != ThresholdNone {
		return nil
	}
	if !hasIf {
		if len(rules) > 1 || !rules[0].When.empty() {
			return engine.InvalidCode("validation.who_approves.no_thresholds", "rules", "qui non si usano soglie: un solo elenco di passi vale sempre")
		}
		return nil
	}
	for i, r := range rules {
		w := r.When
		if w.AmountLTE != nil || w.AmountGT != nil || w.Driver != "" || w.RiskLTE != nil || w.RiskGT != nil {
			return engine.InvalidCode("validation.who_approves.no_thresholds", "rules", "qui non si usano soglie: un solo elenco di passi vale sempre")
		}
		// Una regola senza condizione prima dell'ultima chiude la strada a quelle dopo.
		if i < len(rules)-1 && strings.TrimSpace(w.If) == "" {
			return engine.InvalidParams("validation.who_approves.if_order", "rules", map[string]any{"rule": i + 2},
				"regola %d: non scatta mai, perché una regola senza condizione prima vale già per tutto", i+2)
		}
	}
	if strings.TrimSpace(rules[len(rules)-1].When.If) != "" {
		return engine.InvalidCode("validation.who_approves.if_uncovered", "rules",
			"l'ultima regola deve valere per tutto il resto: toglile la condizione")
	}
	return nil
}

// checkApprover: una sola scelta (ruolo, organo, gruppo o persona) e che esista.
func checkApprover(ctx context.Context, tx pgx.Tx, rule, step int, a Approver) error {
	a.Role, a.Body, a.Member, a.Group = strings.TrimSpace(a.Role), strings.TrimSpace(a.Body), strings.TrimSpace(a.Member), strings.TrimSpace(a.Group)
	n := 0
	for _, v := range []string{a.Role, a.Body, a.Member, a.Group} {
		if v != "" {
			n++
		}
	}
	if n != 1 {
		return engine.InvalidParams("validation.who_approves.approver_choice", "rules", map[string]any{"rule": rule, "step": step},
			"soglia %d, passo %d: ogni approvatore è un ruolo, un organo, un gruppo o una persona", rule, step)
	}
	switch {
	case a.Role != "":
		return checkRoleApprover(ctx, tx, rule, step, a)
	case a.Body != "":
		return checkBodyApprover(ctx, tx, rule, step, a)
	case a.Group != "":
		return checkGroupApprover(ctx, tx, rule, step, a)
	}
	ok, err := policysql.New(tx).ActiveMemberExists(ctx, a.Member)
	if err == nil && !ok {
		return engine.InvalidParams("validation.who_approves.member_unknown", "rules", map[string]any{"rule": rule, "step": step},
			"soglia %d, passo %d: la persona non c'è o non è attiva", rule, step)
	}
	return err
}

// checkRoleApprover controlla che il ruolo scelto esista.
func checkRoleApprover(ctx context.Context, tx pgx.Tx, rule, step int, a Approver) error {
	ok, err := policysql.New(tx).ObjectRoleExists(ctx, &a.Role)
	if err == nil && !ok {
		return engine.InvalidParams("validation.who_approves.role_unknown", "rules", map[string]any{"rule": rule, "step": step, "role": a.Role},
			"soglia %d, passo %d: il ruolo %q non esiste", rule, step, a.Role)
	}
	return err
}

// checkBodyApprover controlla che l'organo scelto esista e non sia ambiguo.
func checkBodyApprover(ctx context.Context, tx pgx.Tx, rule, step int, a Approver) error {
	// Un organo preciso o un tipo; un tipo con più organi è ambiguo (bodies.go).
	n, err := bodiesOf(ctx, tx, a.Body)
	if err == nil && n == 0 && !bodyByID(a.Body) {
		// Se un altro decide al suo posto la regola funziona: salvare il resto non deve fermarsi qui.
		if who, err := deciding(ctx, tx, a); err != nil || who != a {
			return err
		}
	}
	if err == nil && n == 0 && bodyByID(a.Body) {
		return engine.InvalidParams("validation.who_approves.body_gone", "rules", map[string]any{"rule": rule, "step": step},
			"soglia %d, passo %d: l'organo scelto è archiviato o non c'è più", rule, step)
	}
	if err == nil && n == 0 {
		return engine.InvalidParams("validation.who_approves.body_unknown", "rules", map[string]any{"rule": rule, "step": step, "body": bodyKindName(a.Body)},
			"soglia %d, passo %d: nessun organo attivo %q", rule, step, bodyKindName(a.Body))
	}
	if err == nil && n > 1 {
		return engine.InvalidParams("validation.who_approves.body_ambiguous", "rules", map[string]any{"rule": rule, "step": step, "body": bodyKindName(a.Body), "count": n},
			"soglia %d, passo %d: ci sono %d organi «%s», scegli quale decide", rule, step, n, bodyKindName(a.Body))
	}
	return err
}

// checkGroupApprover controlla che il gruppo scelto esista.
func checkGroupApprover(ctx context.Context, tx pgx.Tx, rule, step int, a Approver) error {
	var ok bool
	var err error
	// Un gruppo dell'organizzazione (l'id; un valore che non è un id non può esistere).
	if engine.IsUUID(a.Group) {
		ok, err = policysql.New(tx).GroupExists(ctx, a.Group)
	}
	if err == nil && !ok {
		return engine.InvalidParams("validation.who_approves.group_unknown", "rules", map[string]any{"rule": rule, "step": step},
			"soglia %d, passo %d: il gruppo scelto non esiste", rule, step)
	}
	return err
}

// bounds: l'intervallo (lo, hi] della soglia sulla dimensione della politica; nil = illimitato.
func bounds(w When, kind string) (lo, hi *int64) {
	if kind == ThresholdRisk {
		if w.RiskGT != nil {
			v := int64(*w.RiskGT)
			lo = &v
		}
		if w.RiskLTE != nil {
			v := int64(*w.RiskLTE)
			hi = &v
		}
		return lo, hi
	}
	return w.AmountGT, w.AmountLTE
}

func inside(v int64, lo, hi *int64) bool {
	return (lo == nil || v > *lo) && (hi == nil || v <= *hi)
}

// checkOrder: vince la prima soglia vera, quindi una soglia già coperta da quelle prima non
// scatta mai (soglie non in ordine), e alla fine ogni valore deve avere la sua soglia. Le soglie
// con il driver valgono solo per una parte delle richieste: non coprono e non si controllano.
// Per i processi l'importo può mancare (richiesta senza stima): serve una soglia senza limiti.
func checkOrder(sum *PolicySummary, rules []Rule) error {
	kind := sum.Thresholds
	if kind != ThresholdAmount && kind != ThresholdRisk {
		return nil
	}
	// I valori in cui l'appartenenza a una soglia può cambiare: i confini e uno dopo l'ultimo.
	points := []int64{}
	for _, r := range rules {
		lo, hi := bounds(r.When, kind)
		for _, b := range []*int64{lo, hi} {
			if b != nil {
				points = append(points, *b, *b+1)
			}
		}
	}
	if len(points) == 0 {
		points = append(points, 0)
	}
	unbounded, seen, err := checkReach(rules, kind, points)
	if err != nil {
		return err
	}
	for _, v := range points {
		if !spansCover(seen, v) {
			return engine.InvalidCode("validation.who_approves.uncovered", "rules",
				"alcuni valori non hanno una soglia: l'ultima deve valere per tutto il resto («Oltre»)")
		}
	}
	if sum.Area == AreaProcess && !unbounded {
		return engine.InvalidCode("validation.who_approves.uncovered", "rules",
			"alcuni valori non hanno una soglia: l'ultima deve valere per tutto il resto («Oltre»)")
	}
	return nil
}

// span è l'intervallo (lo, hi] coperto da una soglia; nil = illimitato.
type span struct{ lo, hi *int64 }

// spansCover dice se un valore cade in una delle soglie già viste.
func spansCover(seen []span, v int64) bool {
	for _, s := range seen {
		if inside(v, s.lo, s.hi) {
			return true
		}
	}
	return false
}

// checkReach verifica che ogni soglia scatti per almeno un valore non già coperto da quelle prima; restituisce se
// ne esiste una senza limiti e gli intervalli visti.
func checkReach(rules []Rule, kind string, points []int64) (bool, []span, error) {
	var seen []span
	unbounded := false
	for i, r := range rules {
		if r.When.Driver != "" || strings.TrimSpace(r.When.If) != "" {
			continue // valgono solo per una parte dei casi: non coprono (e con la condizione libera nemmeno si controllano)
		}
		lo, hi := bounds(r.When, kind)
		reach := false
		for _, v := range points {
			if inside(v, lo, hi) && !spansCover(seen, v) {
				reach = true
				break
			}
		}
		// Il valore mancante (importo non stimato) lo prende solo una soglia senza limiti.
		if lo == nil && hi == nil && !unbounded {
			reach, unbounded = true, true
		}
		if !reach {
			return unbounded, seen, engine.InvalidParams("validation.who_approves.threshold_order", "rules", map[string]any{"rule": i + 1},
				"soglia %d: non scatta mai, perché le soglie prima coprono già i suoi valori (mettile in ordine crescente)", i+1)
		}
		seen = append(seen, span{lo, hi})
	}
	return unbounded, seen, nil
}

// checkCommonFacts: nelle politiche senza tipo unico la condizione libera può usare solo i dati comuni ai tipi
// coinvolti (quelli che il costruttore propone): un dato che manca a un tipo farebbe scattare la regola a caso.
func (s *Service) checkCommonFacts(ctx context.Context, tx pgx.Tx, actor engine.Actor, sum *PolicySummary, rules []Rule) error {
	if len(sum.FactTypes) == 0 {
		return nil
	}
	var known map[string]bool
	for i, r := range rules {
		src := strings.TrimSpace(r.When.If)
		if src == "" {
			continue
		}
		cond, err := engine.ParseCondition(src)
		if err != nil {
			continue // già segnalata da checkIf
		}
		if known == nil {
			facts, err := s.eng.CommonFacts(ctx, tx, actor, sum.FactTypes)
			if err != nil {
				return err
			}
			known = map[string]bool{}
			for _, f := range facts {
				known[f.Key] = true
			}
		}
		for _, k := range cond.Keys() {
			if !known[k] {
				return engine.InvalidParams("validation.who_approves.if_fact_not_common", "rules", map[string]any{"rule": i + 1, "fact": k},
					"regola %d: il dato «%s» non c'è in tutti gli elementi su cui si decide: scegli tra i dati comuni", i+1, k)
			}
		}
	}
	return nil
}

// checkAutomatic controlla che «nessuna firma» sia scelta solo dove ha senso e non insieme a chi firma.
func checkAutomatic(sum *PolicySummary, n int, r Rule) error {
	switch {
	case !r.Automatic:
		return nil
	case sum.Area != AreaProjectGate:
		return engine.InvalidParam("validation.who_approves.automatic_area", "rules", "rule", n,
			"regola %d: «nessuna firma» si può scegliere solo per i cancelli di fase di un progetto", n)
	case len(r.Steps) > 0:
		return engine.InvalidParam("validation.who_approves.automatic_steps", "rules", "rule", n,
			"regola %d: con «nessuna firma» non si indica chi firma", n)
	}
	return nil
}
