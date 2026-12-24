package notify

import (
	"strings"

	"regia/internal/platform/i18n"
)

// KindByAdmin: chi amministra l'organizzazione ha agito d'ufficio al posto di chi riceve l'avviso
// (engine.RecordByAdmin). Il payload porta event (l'azione, con «_» al posto del punto), in_place_of
// (chi avrebbe dovuto agire, in parole) e reason (la motivazione, se c'è).
const KindByAdmin = "by_admin"

func init() {
	Kinds = append(Kinds, KindByAdmin)
	i18n.Register(map[string]i18n.Msg{
		"notify.by_admin.review_needed": {It: "Intervento amministrativo da riesaminare in Chi può fare che cosa, Ruoli.", En: "Review an administrative action under Who can do what, Roles."},
		"notify.by_admin.plain": {It: "{actor} ha agito d'ufficio, da amministratore, su {key}, al posto di chi doveva farlo — {in_place_of}",
			En: "{actor} acted, as administrator, on {key} in place of whoever had to do it — {in_place_of}"},
		"notify.by_admin": {It: "{actor} ha agito d'ufficio, da amministratore, su {key}, al posto di chi doveva farlo — {in_place_of}: «{reason}»",
			En: "{actor} acted, as administrator, on {key} in place of whoever had to do it — {in_place_of}: “{reason}”"},
		"notify.by_admin.review_answer": {It: "{actor} ha compilato d'ufficio, da amministratore, il questionario di {key}, al posto di chi doveva farlo — {in_place_of}",
			En: "{actor} filled in, as administrator, the questionnaire of {key} in place of whoever had to do it — {in_place_of}"},
		"notify.by_admin.review_decide": {It: "{actor} ha deciso d'ufficio, da amministratore, l'esito di {key}, al posto di chi doveva farlo — {in_place_of}: «{reason}»",
			En: "{actor} decided, as administrator, the outcome of {key} in place of whoever had to do it — {in_place_of}: “{reason}”"},
		"notify.by_admin.review_prescription": {It: "{actor} ha cambiato d'ufficio, da amministratore, le prescrizioni di {key}, al posto di chi doveva farlo — {in_place_of}",
			En: "{actor} changed, as administrator, the prescriptions of {key} in place of whoever had to do it — {in_place_of}"},
		"notify.by_admin.review_assign": {It: "{actor} ha assegnato d'ufficio, da amministratore, una sezione di {key}, al posto di chi doveva farlo — {in_place_of}",
			En: "{actor} assigned, as administrator, a section of {key} in place of whoever had to do it — {in_place_of}"},
		"notify.by_admin.gate_override": {It: "{actor} ha portato d'ufficio, da amministratore, {key} oltre i controlli non superati: «{reason}»",
			En: "{actor} moved, as administrator, {key} past the checks that were not met: “{reason}”"},
		"notify.by_admin.field_locked": {It: "{actor} ha modificato d'ufficio, da amministratore, un dato bloccato di {key}",
			En: "{actor} changed, as administrator, a locked field of {key}"},
	})
}

// describeByAdmin: il testo dell'azione, se ce n'è uno suo; altrimenti quello generico, con la motivazione
// solo se c'è. I dati bloccati («field.locked.budget») hanno un testo solo.
func describeByAdmin(lang, event string, p i18n.P) string {
	if strings.HasPrefix(event, "field_locked_") {
		event = "field_locked"
	}
	if k := "notify.by_admin." + event; event != "" && i18n.Has(k) {
		return i18n.T(lang, k, p)
	}
	if r, _ := p["reason"].(string); r == "" {
		return i18n.T(lang, "notify.by_admin.plain", p)
	}
	return i18n.T(lang, "notify.by_admin", p)
}
