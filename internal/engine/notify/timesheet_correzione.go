package notify

import "regia/internal/platform/i18n"

// Correzione delle ore approvate (terza ondata di correzioni di usabilità, G2): due eventi in più
// delle notifiche KindTimesheet, in un file a parte per non toccare l'elenco di timesheet.go.
//   - correction: la persona chiede di correggere la settimana approvata (a chi può riaprirla);
//   - correction_declined: chi poteva riaprirla la lascia chiusa, con il motivo (alla persona).
func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.timesheet.correction": {It: "{member} chiede di correggere il timesheet approvato della settimana del {week}: {comment}",
			En: "{member} asks to correct the approved timesheet for the week of {week}: {comment}"},
		"notify.timesheet.correction_declined": {It: "{actor} ha lasciato chiuso il tuo timesheet della settimana del {week}: {comment}",
			En: "{actor} kept your timesheet for the week of {week} closed: {comment}"},
	})
}
