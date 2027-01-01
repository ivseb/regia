package notify

import "regia/internal/platform/i18n"

// Gli avvisi a chi aspetta i soldi di un lavoro, a chi li prepara e a chi li tiene.
const (
	// BudgetRejectedEvent e BudgetDeferredEvent: chi decide ha respinto o rinviato il budget di un lavoro.
	BudgetRejectedEvent = "budget_rejected"
	BudgetDeferredEvent = "budget_deferred"
	// BudgetFreedEvent: un lavoro si è chiuso e ha lasciato dei soldi.
	BudgetFreedEvent = "budget_freed"
	// MoneyAskedEvent: servono altri soldi per un lavoro, ma la nuova versione del budget non è potuta partire da sola.
	MoneyAskedEvent = "money_asked"
	// MoneyGrantedEvent e MoneyRefusedEvent: com'è finita la domanda di altri soldi.
	MoneyGrantedEvent = "money_granted"
	MoneyRefusedEvent = "money_refused"
	// DaysGrantedEvent: il business ha dato più giorni a un progetto, e il piano va aggiornato.
	DaysGrantedEvent = "days_granted"
	// CloseProposedEvent: chi guida il progetto propone al business di chiuderlo.
	CloseProposedEvent = "close_proposed"
)

func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.money.budget_rejected": {It: "{key}: il budget di {amount} non è stato approvato", En: "{key}: the budget of {amount} was not approved"},
		"notify.money.budget_deferred": {It: "{key}: la decisione sul budget di {amount} è rimandata", En: "{key}: the decision on the budget of {amount} has been put off"},
		"notify.money.budget_freed":    {It: "{key} si è chiuso: {amount} del suo budget tornano liberi", En: "{key} has closed: {amount} of its budget becomes free"},
		"notify.money.money_asked":     {It: "{key}: servono {amount} in più, c'è da preparare la nuova versione del budget", En: "{key}: {amount} more is needed, a new version of the budget has to be prepared"},
		"notify.money.money_asked.less": {It: "{key}: bastano {amount} in meno, c'è da preparare la nuova versione del budget",
			En: "{key}: {amount} less is enough, a new version of the budget has to be prepared"},
		"notify.money.money_granted":      {It: "{key}: approvati {amount} in più, il progetto può usarli", En: "{key}: {amount} more approved, the project can use it"},
		"notify.money.money_granted.part": {It: "{key}: approvati {amount} in più, dei {asked} chiesti", En: "{key}: {amount} more approved, out of the {asked} asked for"},
		"notify.money.money_granted.less": {It: "{key}: il budget scende di {amount}, come chiesto", En: "{key}: the budget goes down by {amount}, as asked"},
		"notify.money.money_refused":      {It: "{key}: i {amount} in più non sono stati approvati, restano i soldi di prima", En: "{key}: the {amount} more was not approved, the money stays as before"},
		"notify.money.money_refused.less": {It: "{key}: la riduzione di {amount} non è stata approvata, restano i soldi di prima", En: "{key}: the cut of {amount} was not approved, the money stays as before"},
		"notify.money.days_granted":       {It: "{key}: il business ha dato {days} giorni in più, aggiorna il piano", En: "{key}: the business gave {days} more days, update the plan"},
		"notify.money.close_proposed":     {It: "{key}: chi guida il progetto propone di chiuderlo, decidi tu", En: "{key}: the project lead proposes to close the project, you decide"},
	})
}

// describeMoneyAsk dice com'è andata, quanto vale e perché.
func describeMoneyAsk(lang string, it Item) string {
	cents := func(k string) int64 { n, _ := it.Payload[k].(float64); return int64(n) }
	event, _ := it.Payload["event"].(string)
	amount, asked := cents("amount_cents"), cents("asked_cents")
	key := "notify.money." + event
	switch {
	case amount < 0:
		amount, key = -amount, key+".less"
	case event == MoneyGrantedEvent && amount != asked:
		key += ".part"
	}
	text := i18n.T(lang, key, i18n.P{"key": it.ElementKey, "amount": Amount(lang, amount), "asked": Amount(lang, asked), "days": cents("days")})
	if note, _ := it.Payload["note"].(string); note != "" {
		text += ": " + note
	}
	return text
}
