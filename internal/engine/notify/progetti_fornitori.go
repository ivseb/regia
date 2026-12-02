package notify

import "regia/internal/platform/i18n"

// Altri eventi di KindProject (terza ondata di correzioni di usabilità, G24 e G25), in un file a
// parte per non toccare le righe di projects.go:
//   - claim_revoked: l'accettazione di un SAL è stata annullata, al contatto del fornitore;
//   - deliverable_revoked: l'accettazione di un deliverable è stata annullata, al contatto del fornitore;
//   - contact_invited: chi pianifica ha invitato una persona nuova come contatto del fornitore, agli
//     amministratori (la persona ha solo il ruolo sul work package; scadenza e gruppi li decidono loro).
func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.project.claim_revoked": {It: "{actor} ha annullato l'accettazione del SAL {number} ({key}): non conta più, va dichiarato di nuovo",
			En: "{actor} revoked the acceptance of progress claim {number} ({key}): it no longer counts and needs to be submitted again"},
		"notify.project.deliverable_revoked": {It: "{actor} ha annullato l'accettazione di {key}: va consegnato di nuovo",
			En: "{actor} revoked the acceptance of {key}: it needs to be delivered again"},
		"notify.project.contact_invited": {It: "{actor} ha invitato {member} come contatto del fornitore di {key}: ha solo il ruolo sul work package",
			En: "{actor} invited {member} as the supplier contact of {key}: they only have the role on the work package"},
	})
}
