package engine

import (
	"strings"
)

// Rimedio dei controlli bloccanti.
//
// Un avviso come «serve uno sponsor prima di chiedere l'approvazione» diceva cosa manca ma non dove si
// rimedia. Ogni controllo di un passaggio (gate) ora porta il suo rimedio: chi scrive il processo lo può
// dichiarare (Gate.Remedy), altrimenti il motore lo ricava dalla condizione o dal controllo. L'interfaccia
// lo mostra come un pulsante accanto all'avviso.
//
// I tipi di rimedio:
//   - field: un campo della richiesta (Target = chiave del campo), si compila nel pannello Campi della
//     colonna di destra, senza cambiare scheda;
//   - estimate: «Aggiorna la stima» nei dati della domanda;
//   - roles: Persone e ruoli (Target = chiave del ruolo da assegnare);
//   - tab: una scheda della richiesta (Target = analisi, valutazioni, requisiti, dettagli…);
//   - budget: il budget della richiesta nella finanza (chi non la apre lo chiede a chi lo prepara);
//   - link: un indirizzo interno dell'applicazione (Target, che inizia con «/»);
//   - impacts: le stime attese dai team sugli impatti (chi deve stimare, con «Sollecita»): l'analisi
//     è la scheda della richiesta dove spesso si è già, rimandarci non diceva a chi tocca;
//   - project: il progetto nato dalla richiesta («Apri il progetto PRJ-3»): la richiesta lo aspetta, non c'è
//     niente da compilare su di lei;
//   - risk_assessment: il modulo «Valuta e tratta» del rischio, nella scheda Dettagli (probabilità e
//     impatto, trattamento, piano e scadenza non sono campi personalizzati: «Compila il campo» non
//     portava da nessuna parte).

// Remedy dice dove si rimedia a un controllo non superato.
type Remedy struct {
	Kind   string `json:"kind"`
	Target string `json:"target,omitempty"`
	// Label: testo del pulsante scritto da chi ha configurato il processo (vuoto = quello predefinito).
	Label string `json:"label,omitempty"`
}

var remedyKinds = map[string]bool{"project": true, "field": true, "estimate": true, "roles": true, "tab": true, "budget": true, "link": true, "impacts": true, "risk_assessment": true, "incident_postmortem": true, "incident_notifications": true}

// remedyFacts: fatti noti e dove si rimedia.
var remedyFacts = map[string]Remedy{
	"estimate_min":        {Kind: "estimate"},
	"estimate_max":        {Kind: "estimate"},
	"amount":              {Kind: "estimate"},
	"person_days":         {Kind: "estimate"},
	"impacts":             {Kind: "tab", Target: "analysis"},
	"impacts_to_estimate": {Kind: "impacts"},
	"approved_budget":     {Kind: "budget"},
	"budget_status":       {Kind: "budget"},
	"score":               {Kind: "tab", Target: "assessments"},
	"driver":              {Kind: "estimate"},
	"unit":                {Kind: "estimate"},
	"mandatory":           {Kind: "estimate"},
	"regulatory_deadline": {Kind: "estimate"},
	"desired_date":        {Kind: "estimate"},
	"planned_start":       {Kind: "estimate"},
	"planned_end":         {Kind: "estimate"},
	// Regole tra richiesta e progetto (modules/projects): dati calcolati, non campi da compilare.
	"started_projects": {Kind: "project"},
	"open_projects":    {Kind: "project"},
	"planned_cost":     {Kind: "tab", Target: "plan"},
	"parts_to_accept":  {Kind: "tab", Target: "wp"},
	// Ciclo del rischio (modules/risk, riskFacts): si rimedia nel modulo «Valuta e tratta».
	"inherent_score": {Kind: "risk_assessment"},
	"residual_score": {Kind: "risk_assessment"},
	"treatment":      {Kind: "risk_assessment"},
	"treatment_plan": {Kind: "risk_assessment"},
	"treatment_due":  {Kind: "risk_assessment"},
	// Chiusura dell'incidente (modules/risk): postmortem e notifiche normative stanno nella scheda «Dettagli».
	"postmortem":         {Kind: "incident_postmortem"},
	"open_notifications": {Kind: "incident_notifications"},
}

// remedyChecks: i controlli scritti nel codice dei moduli.
var remedyChecks = map[string]Remedy{
	"estimate": {Kind: "estimate"},
	"sponsor":  {Kind: "roles", Target: "sponsor"},
}

// valid dice se il rimedio dichiarato in un processo è utilizzabile.
func (r *Remedy) valid() bool {
	if r == nil || !remedyKinds[r.Kind] {
		return false
	}
	if r.Kind == "link" && !strings.HasPrefix(r.Target, "/") {
		return false // solo indirizzi interni: un processo non manda le persone fuori
	}
	return len(r.Label) <= 80 && len(r.Target) <= 200
}

// GateRemedy è gateRemedy per chi legge un processo da fuori (il percorso della richiesta).
func GateRemedy(g Gate) *Remedy { return gateRemedy(g) }

// gateRemedy restituisce il rimedio del controllo: quello dichiarato, o quello ricavato.
func gateRemedy(g Gate) *Remedy {
	if g.Remedy != nil && g.Remedy.valid() {
		r := *g.Remedy
		return &r
	}
	if r, ok := remedyChecks[g.Check]; ok && g.Condition == "" {
		return &r
	}
	return remedyFromCondition(g.Condition)
}

// remedyFromCondition guarda il primo fatto della condizione («role.sponsor: presente»,
// «-impacts_to_estimate: >0», «estimate_max: presente», «canale: presente»…).
func remedyFromCondition(cond string) *Remedy {
	cond = strings.TrimSpace(cond)
	if cond == "" {
		return nil
	}
	head, _, ok := strings.Cut(cond, ":")
	if !ok {
		return nil
	}
	fact := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(head), "-!"))
	fact = strings.ToLower(fact)
	switch {
	case strings.HasPrefix(fact, "role."):
		return &Remedy{Kind: "roles", Target: strings.TrimPrefix(fact, "role.")}
	case strings.Contains(fact, "requirements"):
		return &Remedy{Kind: "tab", Target: "requirements"}
	case strings.HasPrefix(fact, "assessment.") || strings.Contains(fact, "assessments"):
		return &Remedy{Kind: "tab", Target: "assessments"}
	}
	if r, ok := remedyFacts[fact]; ok {
		return &r
	}
	if fact == "" || strings.ContainsAny(fact, " ()") {
		return nil
	}
	// Un altro fatto è di solito un campo personalizzato della richiesta.
	return &Remedy{Kind: "field", Target: fact}
}
