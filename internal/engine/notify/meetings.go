package notify

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify/internal/notifysql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// KindMeeting: sedute degli organi di governo. Avvisa i
// partecipanti (le presenze della seduta, il presidente e il segretario) quando la seduta cambia:
//   - moved: data o ora spostate ({before_date} {before_time} → {date} {time});
//   - relocated: stessa data, cambiano luogo o collegamento;
//   - cancelled: annullata, con la motivazione ({reason});
//   - scheduled, series_scheduled: una seduta nuova o una serie di {count} sedute, create dal calendario;
//   - series_moved, series_cancelled: cambiano insieme {count} sedute di una serie, con un avviso solo.
//
// Non è legata a un elemento (element_id nullo): apre la seduta. Le date nel payload sono AAAA-MM-GG e le
// ore HH:MM, nel fuso dell'organizzazione; si scrivono nella lingua di chi riceve.
const KindMeeting = "meeting"

func init() {
	Kinds = append(Kinds, KindMeeting)
	i18n.Register(map[string]i18n.Msg{
		"notify.meeting.moved": {It: "{actor} ha spostato la seduta «{title}» ({body}) dal {before_date} alle {before_time} al {date} alle {time}",
			En: "{actor} moved the meeting “{title}” ({body}) from {before_date} at {before_time} to {date} at {time}"},
		"notify.meeting.relocated": {It: "{actor} ha cambiato luogo o collegamento della seduta «{title}» ({body}) del {date} alle {time}",
			En: "{actor} changed the place or link of the meeting “{title}” ({body}) on {date} at {time}"},
		"notify.meeting.cancelled": {It: "{actor} ha annullato la seduta «{title}» ({body}) del {date} alle {time}: {reason}",
			En: "{actor} cancelled the meeting “{title}” ({body}) on {date} at {time}: {reason}"},
		"notify.meeting.scheduled": {It: "{actor} ha fissato una seduta di «{body}» il {date} alle {time}",
			En: "{actor} scheduled a meeting of “{body}” on {date} at {time}"},
		"notify.meeting.series_scheduled": {It: "{actor} ha fissato {count} sedute di «{body}»: la prima è il {date} alle {time}",
			En: "{actor} scheduled {count} meetings of “{body}”: the first is on {date} at {time}"},
		"notify.meeting.series_moved": {It: "{actor} ha cambiato {count} sedute di «{body}»: la prima è il {date} alle {time}",
			En: "{actor} changed {count} meetings of “{body}”: the first is on {date} at {time}"},
		"notify.meeting.series_cancelled": {It: "{actor} ha annullato {count} sedute di «{body}», dal {date}: {reason}",
			En: "{actor} cancelled {count} meetings of “{body}”, from {date}: {reason}"},
		"notify.meeting.agenda_added": {It: "{actor} ha aggiunto «{item}» all'ordine del giorno della seduta «{title}» ({body}) del {date} alle {time}",
			En: "{actor} added “{item}” to the agenda of the meeting “{title}” ({body}) on {date} at {time}"},
		// Proposta al comitato: evento «proposal» al segretario, «proposal_added» e «proposal_declined» a chi l'ha fatta.
		"notify.meeting.proposal": {It: "{actor} propone {key} per «{body}»: {ask}. La mette all'ordine del giorno il segretario.",
			En: "{actor} proposes {key} for “{body}”: {ask}. The secretary puts it on the agenda."},
		"notify.meeting.proposal_added": {It: "{key} è stata messa all'ordine del giorno della seduta «{title}» ({body}) del {date}",
			En: "{key} was put on the agenda of the meeting “{title}” ({body}) on {date}"},
		"notify.meeting.proposal_declined": {It: "La proposta di {key} per «{body}» non è stata accolta: {reason}",
			En: "The proposal of {key} for “{body}” was not accepted: {reason}"},
		"notify.meeting.proposal_withdrawn": {It: "{actor} ha ritirato la proposta di {key} per «{body}»: non c'è più niente da mettere all'ordine del giorno",
			En: "{actor} withdrew the proposal of {key} for “{body}”: there is nothing left to put on the agenda"},
		"notify.meeting.reason": {It: "Motivo: {reason}", En: "Reason: {reason}"},
		"notify.meeting":        {It: "Novità sulla seduta «{title}» ({body}) del {date}", En: "News about the meeting “{title}” ({body}) on {date}"},
	})
}

// MeetingNotice è un cambiamento di una seduta da avvisare ai partecipanti.
type MeetingNotice struct {
	Event     string // moved | relocated | cancelled
	MeetingID string
	ActorID   string // chi ha cambiato la seduta (non riceve l'avviso)
	Body      string // nome dell'organo
	Title     string
	// Date, Time: quando si tiene (o si teneva, se annullata); Before*: prima dello spostamento.
	Date, Time             string
	BeforeDate, BeforeTime string
	Location, Link         string
	Reason                 string
	// Item: «DEM-9 Titolo», il punto aggiunto all'ordine del giorno (evento agenda_added).
	Item string
	// Count: quante sedute della serie cambiano insieme (eventi series_moved e series_cancelled).
	Count int
}

// MeetingChanged avvisa i partecipanti della seduta: chi è nelle presenze, il presidente e il segretario
// dell'organo, tolto chi ha fatto il cambiamento. Rispetta il silenziamento del tipo e le email.
func MeetingChanged(ctx context.Context, tx pgx.Tx, n MeetingNotice) ([]string, error) {
	payload, err := json.Marshal(meetingPayloadOf(n))
	if err != nil {
		return nil, err
	}
	return notifysql.New(tx).MeetingRecipients(ctx, notifysql.MeetingRecipientsParams{MeetingID: n.MeetingID,
		ActorID: sqlval.OptionalString(n.ActorID), Kind: KindMeeting, Payload: payload, EmailEnabled: EmailEnabled()})
}

// describeMeeting è il testo delle notifiche KindMeeting, nella lingua di chi le riceve.
func describeMeeting(lang string, it Item, p i18n.P) string {
	str := func(k string) string { s, _ := it.Payload[k].(string); return s }
	p["date"], p["before_date"] = dayIn(lang, str("date")), dayIn(lang, str("before_date"))
	p["reason_suffix"] = ""
	if reason := str("reason"); reason != "" {
		p["reason_suffix"] = ". " + i18n.T(lang, "notify.meeting.reason", i18n.P{"reason": reason})
	}
	return byEvent(lang, "notify.meeting", eventOf(it), p)
}

// MeetingLink è il percorso dell'interfaccia che apre la seduta (per le email).
func MeetingLink(payload map[string]any) string {
	if body, _ := payload["body_id"].(string); body != "" {
		return "/governance/bodies/" + body
	}
	id, _ := payload["meeting_id"].(string)
	return "/governance/meetings/" + id
}
