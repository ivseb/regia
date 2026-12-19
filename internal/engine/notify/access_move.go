package notify

import "regia/internal/platform/i18n"

// Eventi di KindAccess legati allo spostamento di una persona (internal/modules/identityrules):
//   - assignment_confirm: {member} ha cambiato unità e {count} suoi incarichi manuali aspettano conferma entro il {at};
//   - assignment_lapsed: un incarico manuale non confermato in tempo è stato revocato.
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
	})
}
