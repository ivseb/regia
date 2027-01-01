package notify

import "regia/internal/platform/i18n"

// Eventi di KindAccess legati all'identità aziendale (internal/modules/identityrules):
//   - assignment_confirm: {member} ha cambiato unità e {count} suoi incarichi manuali aspettano conferma entro il {at};
//   - assignment_lapsed: un incarico manuale non confermato in tempo è stato revocato;
//   - groups_unreadable: i gruppi dell'accesso aziendale arrivano in una forma che Regia non sa leggere;
//   - reorg_failed: la riorganizzazione {title} programmata per il {date} non si è potuta applicare (internal/modules/reorg).
func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.access.assignment_confirm": {
			It:    "{member} ha cambiato unità, da «{from_unit}» a «{to_unit}»: {count} incarichi aspettano la tua conferma entro il {at}",
			En:    "{member} moved from “{from_unit}” to “{to_unit}”: {count} assignments await your confirmation by {at}",
			OneIt: "{member} ha cambiato unità, da «{from_unit}» a «{to_unit}»: un incarico aspetta la tua conferma entro il {at}",
			OneEn: "{member} moved from “{from_unit}” to “{to_unit}”: one assignment awaits your confirmation by {at}"},
		"notify.access.assignment_lapsed": {
			It: "L'incarico «{role}» di {member} su «{unit}» è decaduto: nessuno l'ha confermato dopo lo spostamento",
			En: "The “{role}” assignment of {member} on “{unit}” has lapsed: nobody confirmed it after the move"},
		"notify.access.groups_unreadable": {
			It: "I gruppi dell'accesso aziendale non si leggono più: nessuno ha perso i suoi, ma da ora non si aggiornano",
			En: "The groups from corporate sign-in can no longer be read: nobody lost theirs, but they are no longer updated"},
		"notify.access.reorg_failed": {
			It: "La riorganizzazione «{title}», programmata per il {day}, non è stata applicata: {why}",
			En: "The reorganization “{title}”, scheduled for {day}, was not applied: {why}"},
		"notify.access.reorg_reason.validation.reorg.cycle": {
			It: "uno spostamento metterebbe un'unità sotto sé stessa", En: "a move would put a unit under itself"},
		"notify.access.reorg_reason.validation.reorg.close_children": {
			It: "sposta prima le unità che stanno sotto quella da chiudere", En: "first move the units under the one to close"},
	})
}

// reorgWhy è il motivo per cui una riorganizzazione non si è applicata, nella lingua di chi riceve.
func reorgWhy(lang string, payload map[string]any) string {
	code, _ := payload["code"].(string)
	if k := "notify.access.reorg_reason." + code; i18n.Has(k) {
		return i18n.T(lang, k)
	}
	detail, _ := payload["detail"].(string)
	return detail
}
