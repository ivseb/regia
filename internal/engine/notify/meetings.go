package notify

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// KindMeeting: sedute degli organi di governo. Avvisa i
// partecipanti (le presenze della seduta, il presidente e il segretario) quando la seduta cambia:
//   - moved: data o ora spostate ({before_date} {before_time} → {date} {time});
//   - relocated: stessa data, cambiano luogo o collegamento;
//   - cancelled: annullata, con la motivazione ({reason}).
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
		"notify.meeting": {It: "Novità sulla seduta «{title}» ({body}) del {date}", En: "News about the meeting “{title}” ({body}) on {date}"},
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
}

// MeetingChanged avvisa i partecipanti della seduta: chi è nelle presenze, il presidente e il segretario
// dell'organo, tolto chi ha fatto il cambiamento. Rispetta il silenziamento del tipo e le email.
func MeetingChanged(ctx context.Context, tx pgx.Tx, n MeetingNotice) ([]string, error) {
	p := map[string]any{"event": n.Event, "meeting_id": n.MeetingID, "body": n.Body, "title": n.Title,
		"date": n.Date, "time": n.Time, "location": n.Location, "link": n.Link}
	if n.Event == "moved" {
		p["before_date"], p["before_time"] = n.BeforeDate, n.BeforeTime
	}
	if n.Reason != "" {
		p["reason"] = n.Reason
	}
	if n.Item != "" {
		p["item"] = n.Item
	}
	rows, err := tx.Query(ctx, `
		with who as (
			select a.member_id from meeting_attendance a where a.meeting_id = $1
			union
			select b.chair_id from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id where m.id = $1
			union
			select b.secretary_id from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id where m.id = $1
		),
		rcpt as (
			select m.id as member_id from who join members m on m.id = who.member_id and m.status = 'active'
			left join notification_prefs p on p.member_id = m.id
			where m.id is distinct from $2::uuid and not ($3 = any(coalesce(p.muted_kinds, '{}')))
		),
		ins as (
			insert into notifications (tenant_id, member_id, actor_id, kind, payload)
			select app_tenant(), member_id, $2::uuid, $3, $4 from rcpt returning id, member_id
		),
		mail as (
			insert into outbox_events (tenant_id, kind, payload)
			select app_tenant(), 'notification.email', jsonb_build_object('notification_id', ins.id, 'member_id', ins.member_id)
			from ins left join notification_prefs p on p.member_id = ins.member_id
			where $5 and not ($3 = any(coalesce(p.email_muted_kinds, '{}')))
			returning 1
		)
		select member_id::text from ins`, n.MeetingID, sqlval.Nullable(n.ActorID), KindMeeting, p, EmailEnabled())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// describeMeeting è il testo delle notifiche KindMeeting, nella lingua di chi le riceve.
func describeMeeting(lang string, it Item, p i18n.P) string {
	str := func(k string) string { s, _ := it.Payload[k].(string); return s }
	p["date"], p["before_date"] = dayIn(lang, str("date")), dayIn(lang, str("before_date"))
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
