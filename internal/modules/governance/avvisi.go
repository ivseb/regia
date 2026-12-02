package governance

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
)

// Avviso ai partecipanti di una seduta spostata, annullata o con un altro luogo (rifiniture dopo la quarta
// ondata; G10 della terza lo scriveva solo nella storia delle richieste all'ordine del giorno). Ricevono
// l'avviso le persone delle presenze, il presidente e il segretario dell'organo; chi ha fatto il
// cambiamento no. Date e ore nel fuso dell'organizzazione, come le mostra la seduta.

// localDay scrive un istante nel fuso dell'organizzazione: giorno (AAAA-MM-GG) e ora (HH:MM).
func localDay(ctx context.Context, tx pgx.Tx, at time.Time) (string, string, error) {
	var day, hour string
	err := tx.QueryRow(ctx, `select to_char(x, 'YYYY-MM-DD'), to_char(x, 'HH24:MI') from (select $1::timestamptz at time zone
		coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome') as x) s`, at).Scan(&day, &hour)
	return day, hour, err
}

// notifyParticipants avvisa i partecipanti. at è quando la seduta si tiene (dopo lo spostamento); per
// moved, before è quando si teneva prima.
func (s *Service) notifyParticipants(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, event string, at, before time.Time, title, location, link, reason string) error {
	day, hour, err := localDay(ctx, tx, at)
	if err != nil {
		return err
	}
	n := notify.MeetingNotice{Event: event, MeetingID: m.ID, ActorID: actor.MemberID, Body: m.Body, Title: title,
		Date: day, Time: hour, Location: location, Link: link, Reason: reason}
	if event == "moved" {
		if n.BeforeDate, n.BeforeTime, err = localDay(ctx, tx, before); err != nil {
			return err
		}
	}
	_, err = notify.MeetingChanged(ctx, tx, n)
	return err
}
