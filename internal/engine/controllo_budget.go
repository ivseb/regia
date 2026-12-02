package engine

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// «Serve il budget approvato» (verifica di usabilità, N2). Ivan ha deciso che la richiesta si approva
// dopo il budget. I processi nuovi hanno il controllo dal pacchetto di partenza; le organizzazioni che
// esistono già lo ricevono come proposta, non imposto: chi amministra il processo lo vede sulla Sintesi
// della richiesta e lo accende con un clic, come «Riprendi» (riprendi.go). Lo stesso comando lo spegne
// o lo rende più o meno severo, perché c'è chi preferisce l'altro modello.
//
// Il controllo è il gate «budget_approvato» sui passaggi che chiedono un'approvazione:
//   - strict (predefinito nel pacchetto di partenza): serve il budget approvato;
//   - soft: basta che il budget non sia in sospeso (in bozza o inviato); chi non ha budget passa.

// Chiave del gate e condizioni (fatti di demand/budget_fatti.go).
const (
	BudgetGateKey    = "budget_approvato"
	budgetCondSoft   = "budget_approvato: >0 oppure budget_stato: assente"
	budgetCondStrict = "budget_approvato: >0"
)

// Modi del controllo.
const (
	BudgetCheckOff    = "off"
	BudgetCheckSoft   = "soft"
	BudgetCheckStrict = "strict"
)

// BudgetCheck dice a chi amministra il processo se il controllo c'è e come.
type BudgetCheck struct {
	ProcessKey  string `json:"process_key"`
	ProcessName string `json:"process_name"`
	// Steps: i passaggi che chiedono l'approvazione («Chiedi l'approvazione»).
	Steps []string `json:"steps"`
	Mode  string   `json:"mode"` // off | soft | strict
	// Draft: il processo ha una bozza aperta; il controllo si cambia dopo averla pubblicata o scartata.
	Draft bool `json:"draft"`
}

func budgetCond(mode string) string {
	if mode == BudgetCheckStrict {
		return budgetCondStrict
	}
	return budgetCondSoft
}

// budgetMode legge il modo dalla definizione: il gate deve esserci ed essere usato dai passaggi.
func budgetMode(w *Workflow) string {
	g, ok := w.gate(BudgetGateKey)
	if !ok {
		return BudgetCheckOff
	}
	used := false
	for _, t := range w.Transitions {
		if t.Approval != "" && slices.Contains(t.Gates, BudgetGateKey) {
			used = true
		}
	}
	if !used {
		return BudgetCheckOff
	}
	if strings.Contains(strings.ToLower(g.Condition), "oppure") {
		return BudgetCheckSoft
	}
	return BudgetCheckStrict
}

// approvalSteps sono le etichette dei passaggi che chiedono un'approvazione.
func approvalSteps(w *Workflow) []string {
	out := []string{}
	for _, t := range w.Transitions {
		if t.Approval != "" && !t.System && !slices.Contains(out, t.Label) {
			out = append(out, t.Label)
		}
	}
	return out
}

// BudgetCheckOf restituisce lo stato del controllo per il processo in vigore dell'elemento, solo a chi
// può configurare quel processo (agli altri nil). nil anche se il processo non chiede approvazioni.
func (s *Service) BudgetCheckOf(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) (*BudgetCheck, error) {
	if el.ProcessVersionID == nil {
		return nil, nil
	}
	c := &BudgetCheck{}
	var curID string
	err := tx.QueryRow(ctx, `select p.key, p.name, coalesce(c.id::text, ''),
		exists (select 1 from process_versions d where d.process_id = p.id and d.status = 'draft')
		from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
		left join process_versions c on c.process_id = p.id and c.status = 'published'
		where v.id = $1`, *el.ProcessVersionID).Scan(&c.ProcessKey, &c.ProcessName, &curID, &c.Draft)
	if err != nil {
		return nil, err
	}
	if curID == "" {
		return nil, nil
	}
	if ok, err := canProcessKey(ctx, tx, actor, c.ProcessKey); err != nil || !ok {
		return nil, err
	}
	w, err := loadVersion(ctx, tx, curID)
	if err != nil {
		return nil, err
	}
	if c.Steps = approvalSteps(w); len(c.Steps) == 0 {
		return nil, nil
	}
	c.Mode = budgetMode(w)
	return c, nil
}

// withBudgetCheck scrive il modo nella definizione: toglie il gate e lo rimette se serve.
func withBudgetCheck(w *Workflow, mode string, lang string) {
	w.Gates = slices.DeleteFunc(w.Gates, func(g Gate) bool { return g.Key == BudgetGateKey })
	for i := range w.Transitions {
		w.Transitions[i].Gates = slices.DeleteFunc(w.Transitions[i].Gates, func(k string) bool { return k == BudgetGateKey })
	}
	if mode == BudgetCheckOff {
		return
	}
	name, msg := "Budget approvato", "serve il budget approvato prima di chiedere l'approvazione: preparalo in Finanza e fallo approvare"
	if mode == BudgetCheckSoft {
		msg = "il budget della richiesta è in sospeso (in bozza o in approvazione): fallo approvare prima di chiedere l'approvazione"
	}
	if lang == "en" {
		name, msg = "Budget approved", "an approved budget is needed before asking for approval: prepare it in Finance and get it approved"
		if mode == BudgetCheckSoft {
			msg = "the request's budget is pending (draft or awaiting approval): get it approved before asking for approval"
		}
	}
	w.Gates = append(w.Gates, Gate{Key: BudgetGateKey, Name: name, Condition: budgetCond(mode), Message: msg, Remedy: &Remedy{Kind: "budget"}})
	for i := range w.Transitions {
		if w.Transitions[i].Approval != "" && !w.Transitions[i].System {
			w.Transitions[i].Gates = append(w.Transitions[i].Gates, BudgetGateKey)
		}
	}
}

// SetBudgetCheck accende, spegne o cambia il controllo del budget nel processo in vigore della
// richiesta: nuova versione del processo, e le richieste ferme nelle fasi da cui si chiede
// l'approvazione passano alla versione nuova (regola di transizione predefinita), così il controllo
// vale subito. Solo per chi configura il processo; non tocca un processo con una bozza aperta.
func (s *Service) SetBudgetCheck(ctx context.Context, tx pgx.Tx, actor Actor, ref, mode, lang string) (*BudgetCheck, error) {
	switch mode {
	case BudgetCheckOff, BudgetCheckSoft, BudgetCheckStrict:
	default:
		return nil, InvalidValue("mode", "modo non ammesso (off, soft, strict)")
	}
	el, err := s.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	c, err := s.BudgetCheckOf(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, ErrForbidden
	}
	if c.Draft {
		return nil, invalidCode("validation.process.resume_draft_open", "process", "il processo ha una bozza aperta: pubblicala o scartala, poi riprova")
	}
	if c.Mode == mode {
		return c, nil
	}
	pi, err := s.GetProcess(ctx, tx, actor, c.ProcessKey)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(pi.Current)
	prev, err := DecodeDefinition(raw)
	if err != nil {
		return nil, err
	}
	w, err := DecodeDefinition(raw)
	if err != nil {
		return nil, err
	}
	withBudgetCheck(w, mode, lang)
	def, _ := json.Marshal(w)
	notes := map[string]string{BudgetCheckOff: "Controllo del budget tolto", BudgetCheckSoft: "Controllo del budget: blocca i budget non ancora approvati",
		BudgetCheckStrict: "Controllo del budget: serve sempre il budget approvato"}[mode]
	if _, err := s.SaveDraft(ctx, tx, actor, pi.ID, def, notes); err != nil {
		return nil, err
	}
	rule := DefaultTransitionRule(prev, w)
	if _, _, err := s.PublishWith(ctx, tx, actor, pi.ID, PublishInput{Notes: notes, Transition: &rule}); err != nil {
		return nil, err
	}
	if err := auditProcess(ctx, tx, actor, "process.budget_check", pi.ID, map[string]any{
		"mode": mode, "before": c.Mode, "element": el.Key}); err != nil {
		return nil, err
	}
	c.Mode = mode
	return c, nil
}
