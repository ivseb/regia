package notify

import "regia/internal/platform/i18n"

// Quando la sospensione di un membro lascia un organo con meno votanti del quorum, la migrazione 0565
// scrive un avviso KindMeeting, evento quorum_at_risk, a presidente e segretario dell'organo: il
// payload porta l'organo ({body}, body_id), la persona sospesa ({member}), i votanti attivi rimasti
// ({voting}) e il quorum richiesto ({required}). Non è legato a una seduta: apre la pagina dell'organo.
func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.meeting.quorum_at_risk": {
			It: "{member} è stato sospeso: «{body}» ha {voting} votanti attivi e il quorum richiesto è {required}. Cambia i membri o il quorum, altrimenti l'organo non può deliberare",
			En: "{member} was suspended: “{body}” has {voting} active voting members and the quorum is {required}. Change the members or the quorum, or the body cannot decide"},
	})
}
