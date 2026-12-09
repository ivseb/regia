package notify

import "regia/internal/platform/i18n"

// Eventi di KindProject per la campagna di demand (ondata 5, C11), in un file a parte per non toccare le righe
// degli altri eventi. Le notifiche non sono legate a un elemento:
//   - campaign_open: la campagna è stata aperta, agli invitati;
//   - campaign_invite: una persona è stata invitata a una campagna già aperta;
//   - campaign_reminder: una scadenza si avvicina e al gruppo restano richieste incomplete (7 e 1 giorno prima).
func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.project.campaign_open": {It: "È aperta la campagna {campaign}: porta nel portale le richieste del tuo gruppo",
			En: "The {campaign} campaign is open: bring your group's requests to the portal"},
		"notify.project.campaign_invite": {It: "Sei invitato alla campagna {campaign}: porta nel portale le richieste del tuo gruppo",
			En: "You are invited to the {campaign} campaign: bring your group's requests to the portal"},
		"notify.project.campaign_reminder": {It: "Campagna {campaign}: scadenza «{phase}» il {due}, restano {incomplete} richieste da completare",
			En: "Campaign {campaign}: the \"{phase}\" deadline is {due} and {incomplete} requests are still to be completed"},
	})
}
