package notify

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify/internal/notifysql"
)

// decodePayload legge il contenuto di una notifica: lo definisce chi la emette, quindi resta
// una mappa. Un JSON illeggibile dà una mappa vuota, come una notifica senza contenuto.
func decodePayload(raw []byte) map[string]any {
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func itemOf(r notifysql.ListNotificationsRow) Item {
	return Item{ID: r.ID, Kind: r.Kind, Payload: decodePayload(r.Payload), ElementID: r.ElementID, ElementKey: r.ElementKey,
		Title: r.Title, Type: r.TypeKey, ActorName: r.ActorName, ReadAt: r.ReadAt, CreatedAt: r.CreatedAt}
}

// emailItemOf è la notifica da inviare per email: le prime colonne sono quelle dell'elenco.
func emailItemOf(r notifysql.EmailNotificationRow) Item {
	return Item{ID: r.ID, Kind: r.Kind, Payload: decodePayload(r.Payload), ElementID: r.ElementID, ElementKey: r.ElementKey,
		Title: r.Title, Type: r.TypeKey, ActorName: r.ActorName, ReadAt: r.ReadAt, CreatedAt: r.CreatedAt}
}

// approvalActivePayload: contenuto dell'avviso di un passo di approvazione diventato attivo.
type approvalActivePayload struct {
	Event     string `json:"event,omitempty"` // «nobody»: nessuno può decidere il passo
	RequestID string `json:"request_id"`
	Stage     string `json:"stage"`
}

// I contenuti delle notifiche scritti da questo pacchetto dichiarano i campi in ordine alfabetico
// di chiave JSON, come li scriveva la mappa che sostituiscono. I campi facoltativi hanno omitempty;
// Actor è un puntatore perché un nome trovato ma vuoto resta presente.

type timesheetSubmittedPayload struct {
	Count     int      `json:"count"`
	Event     string   `json:"event"`
	Member    string   `json:"member"`
	MemberID  string   `json:"member_id"`
	RequestID string   `json:"request_id"`
	Week      string   `json:"week"`
	Weeks     []string `json:"weeks"`
}

type timesheetOutcomePayload struct {
	Actor    *string `json:"actor,omitempty"`
	Comment  string  `json:"comment,omitempty"`
	Event    string  `json:"event"`
	MemberID string  `json:"member_id"`
	Week     string  `json:"week"`
}

type delegationPayload struct {
	Actor    *string `json:"actor,omitempty"`
	Event    string  `json:"event"`
	From     string  `json:"from"`
	Member   string  `json:"member"`
	MemberID string  `json:"member_id"`
	Scope    string  `json:"scope"`
	To       string  `json:"to"`
}

// meetingPayload: before_date e before_time ci sono solo per lo spostamento (anche se vuoti).
type meetingPayload struct {
	BeforeDate *string `json:"before_date,omitempty"`
	BeforeTime *string `json:"before_time,omitempty"`
	Body       string  `json:"body"`
	Count      int     `json:"count,omitempty"`
	Date       string  `json:"date"`
	Event      string  `json:"event"`
	Item       string  `json:"item,omitempty"`
	Link       string  `json:"link"`
	Location   string  `json:"location"`
	MeetingID  string  `json:"meeting_id"`
	Reason     string  `json:"reason,omitempty"`
	Time       string  `json:"time"`
	Title      string  `json:"title"`
}

func meetingPayloadOf(n MeetingNotice) meetingPayload {
	p := meetingPayload{Event: n.Event, MeetingID: n.MeetingID, Body: n.Body, Title: n.Title, Date: n.Date, Time: n.Time,
		Location: n.Location, Link: n.Link, Reason: n.Reason, Item: n.Item, Count: n.Count}
	if n.Event == "moved" {
		p.BeforeDate, p.BeforeTime = &n.BeforeDate, &n.BeforeTime
	}
	return p
}

// mailTarget è chi riceve l'email di una notifica; tutto vuoto se la notifica o la persona non
// ci sono più (l'evento si chiude senza inviare).
type mailTarget struct{ memberID, email, name, lang string }

// loadPending legge la notifica di un evento dell'outbox con i dati del destinatario.
func loadPending(ctx context.Context, q *notifysql.Queries, c notifysql.ClaimEmailEventsRow) (pending, mailTarget, error) {
	p := pending{eventID: c.ID, attempts: int(c.Attempts)}
	row, err := q.EmailNotification(ctx, *c.NotificationID)
	if errors.Is(err, pgx.ErrNoRows) {
		p.item.Payload = map[string]any{}
		p.read = true
		return p, mailTarget{}, nil
	}
	if err != nil {
		return p, mailTarget{}, err
	}
	p.item = emailItemOf(row)
	p.read = p.item.ReadAt != nil || row.Email == ""
	return p, mailTarget{memberID: row.MemberID, email: row.Email, name: row.DisplayName, lang: row.Locale}, nil
}
