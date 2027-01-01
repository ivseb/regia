package notify

import (
	"strings"

	"regia/internal/platform/i18n"
)

// Eventi di KindProject per la campagna di demand, in un file a parte per non toccare le righe
// degli altri eventi. Le prime tre non sono legate a un elemento, le altre alla richiesta:
//   - campaign_open: la campagna è stata aperta, agli invitati;
//   - campaign_invite: una persona è stata invitata a una campagna già aperta;
//   - campaign_reminder: una scadenza si avvicina e al gruppo restano richieste incomplete (7 e 1 giorno prima);
//   - campaign_won, campaign_left_out: alla chiusura, che cosa ha avuto la richiesta, a chi ha chiesto e allo sponsor;
//   - campaign_short: la richiesta riceve meno di quanto chiesto, a chi ne ha verificato la stima.
const (
	CampaignWon     = "campaign_won"
	CampaignLeftOut = "campaign_left_out"
	CampaignShort   = "campaign_short"
)

func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.project.campaign_open": {It: "È aperta «{campaign}»: porta nel portale le richieste del tuo gruppo",
			En: "“{campaign}” is open: bring your group's requests to the portal"},
		"notify.project.campaign_invite": {It: "Sei invitato a «{campaign}»: porta nel portale le richieste del tuo gruppo",
			En: "You are invited to “{campaign}”: bring your group's requests to the portal"},
		"notify.project.campaign_reminder": {It: "«{campaign}»: scadenza «{phase}» il {due}, restano {incomplete} richieste da completare",
			En: "“{campaign}”: the \"{phase}\" deadline is {due} and {incomplete} requests are still to be completed"},
		"notify.campaign.won": {It: "{campaign}: {key} ottiene {amount}", En: "{campaign}: {key} gets {amount}"},
		"notify.campaign.won_less": {It: "{campaign}: {key} ottiene {amount} su {asked} richiesti",
			En: "{campaign}: {key} gets {amount} of the {asked} requested"},
		"notify.campaign.later":    {It: ", più {later} negli anni dopo", En: ", plus {later} in later years"},
		"notify.campaign.left_out": {It: "{campaign}: {key} per ora non ottiene budget", En: "{campaign}: {key} gets no budget for now"},
		"notify.campaign.won_note": {It: "Resta fuori: {note}", En: "Left out: {note}"},
		"notify.campaign.short": {It: "Hai verificato tu la stima: se non basta, dillo nella richiesta prima che il budget sia firmato",
			En: "You verified the estimate: if it isn't enough, say so in the request before the budget is signed"},
		"notify.campaign.left_out_note": {It: "Perché: {note}", En: "Why: {note}"},
	})
}

// describeCampaignOutcome: l'importo è quello dell'esercizio in gara, come nelle pagine; gli anni dopo si dicono a parte.
func describeCampaignOutcome(lang string, it Item, p i18n.P) string {
	cents := func(k string) int64 { n, _ := it.Payload[k].(float64); return int64(n) }
	money := euro
	if lang == i18n.En {
		money = euroEn
	}
	got, asked, later, note := cents("amount_cents"), cents("asked_cents"), cents("later_cents"), payloadStr(it, "note")
	p["campaign"], p["amount"], p["asked"], p["later"], p["note"] = payloadStr(it, "campaign"), money(got), money(asked), money(later), strings.TrimRight(note, ".")
	text, why := "notify.campaign.won", "notify.campaign.won_note"
	switch {
	case payloadStr(it, "event") == CampaignLeftOut:
		text, why = "notify.campaign.left_out", "notify.campaign.left_out_note"
	case got < asked:
		text = "notify.campaign.won_less"
	}
	out := i18n.T(lang, text, p)
	if later > 0 {
		out += i18n.T(lang, "notify.campaign.later", p)
	}
	if note != "" {
		out += ". " + i18n.T(lang, why, p)
	}
	if payloadStr(it, "event") == CampaignShort {
		out += ". " + i18n.T(lang, "notify.campaign.short", p)
	}
	return out
}
