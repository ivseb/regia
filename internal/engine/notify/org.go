package notify

import "regia/internal/platform/i18n"

// KindOrg: avviso nato da una regola di notifica dell'organizzazione (docs/sviluppo/avvisi-organizzazione.md),
// per esempio «quando una richiesta entra in Approvazione, avvisa il gruppo PMO».
//
// È obbligatorio: Emit non lo filtra con muted_kinds, quindi chi ha silenziato tutto lo riceve
// comunque in app. Le preferenze possono togliere solo l'email (email_muted_kinds). Gli altri
// vincoli di sempre restano: chi compie l'azione non avvisa sé stesso, e chi non può leggere
// l'elemento (riservatezza compresa) non riceve niente.
//
// Eventi nel payload (`event`): phase_enter, created, approval_opened; poi `process` (nome),
// `stage` (fase), `rule_id` e `message` (il testo breve della regola, facoltativo).
//
// Sta in un file a parte per aggiungersi a Kinds senza toccare la lista degli altri moduli.
const KindOrg = "org"

func init() {
	Kinds = append(Kinds, KindOrg)
	i18n.Register(map[string]i18n.Msg{
		"notify.org.phase_enter":     {It: "{key} è entrata nella fase «{stage}» ({process}){message_suffix}", En: "{key} entered the “{stage}” phase ({process}){message_suffix}"},
		"notify.org.created":         {It: "È nata la richiesta {key} ({process}){message_suffix}", En: "Request {key} was created ({process}){message_suffix}"},
		"notify.org.approval_opened": {It: "Si è aperta un'approvazione per {key} ({process}){message_suffix}", En: "An approval was opened for {key} ({process}){message_suffix}"},
		"notify.org":                 {It: "{key}: avviso dell'organizzazione{message_suffix}", En: "{key}: notice from your organization{message_suffix}"},
	})
}

func describeOrg(lang string, p i18n.P, event, message string) string {
	p["message_suffix"] = ""
	if message != "" {
		p["message_suffix"] = ": " + message
	}
	return byEvent(lang, "notify.org", event, p)
}
