package notify

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify/internal/notifysql"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/telemetry"
	"regia/internal/platform/webpush"
)

const (
	pushKind  = "notification.push"
	pushLease = 2 * time.Minute
	// pushLife: un avviso che non è partito in un giorno non si manda più, e il servizio non lo tiene più a lungo.
	pushLife = 24 * time.Hour
	// pushMany: se ne arrivano di più insieme, un avviso solo li conta. Una riassegnazione in blocco farebbe suonare il
	// telefono decine di volte.
	pushMany = 3
)

// Pusher consegna gli avvisi ai browser delle persone.
type Pusher struct {
	db       *db.DB
	client   *webpush.Client
	interval time.Duration
	log      *slog.Logger
}

// NewPusher prepara il lavoro che consegna gli avvisi; interval è anche l'attesa di base fra due tentativi.
func NewPusher(d *db.DB, c *webpush.Client, interval time.Duration, log *slog.Logger) *Pusher {
	return &Pusher{db: d, client: c, interval: max(interval, time.Second), log: log}
}

// Run consegna gli avvisi a ogni intervallo, finché ctx non è chiuso.
func (p *Pusher) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := telemetry.Run(ctx, "push", p.RunOnce); err != nil && ctx.Err() == nil {
				p.log.Warn("invio degli avvisi del browser", "error", err)
			}
		}
	}
}

// RunOnce consegna gli avvisi in attesa di tutte le organizzazioni; restituisce quanti ne sono arrivati ai servizi.
func (p *Pusher) RunOnce(ctx context.Context) (int, error) {
	tenants, err := notifysql.New(p.db.Owner).TenantsWithEmail(ctx, pushKind)
	if err != nil {
		return 0, err
	}
	sent := 0
	var errs []error
	for _, t := range tenants {
		n, err := p.tenant(ctx, t)
		sent += n
		errs = append(errs, err)
	}
	return sent, errors.Join(errs...)
}

// delivery è ciò che va a una persona in un giro.
type delivery struct {
	lang    string
	events  []pushEvent
	devices []notifysql.ListDevicesRow
}

type pushEvent struct {
	id       int64
	attempts int
	alert    Alert
}

// Un messaggio può coprire più eventi, ciascuno con i suoi tentativi.
type pushMessage struct {
	alert     Alert
	events    []pushEvent
	delivered bool
}

func (d *delivery) messages() []pushMessage {
	if len(d.events) > pushMany {
		body := i18n.T(d.lang, "push.many", i18n.P{"count": len(d.events)})
		summary := Alert{ID: "many", Title: alertTitle, Body: body, URL: "/notifications"}
		return []pushMessage{{alert: summary, events: d.events}}
	}
	messages := make([]pushMessage, len(d.events))
	for i, event := range d.events {
		messages[i] = pushMessage{alert: event.alert, events: d.events[i : i+1]}
	}
	return messages
}

func (p *Pusher) tenant(ctx context.Context, tenantID string) (int, error) {
	var out []*delivery
	err := p.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = collect(ctx, notifysql.New(tx))
		return err
	})
	if err != nil {
		return 0, err
	}
	sent := 0
	var errs []error
	down := outage{}
	for _, d := range out {
		n, err := p.deliver(ctx, tenantID, d, down)
		sent += n
		errs = append(errs, err)
	}
	return sent, errors.Join(errs...)
}

// outage ricorda, in un giro, i servizi che non rispondono: con il firewall chiuso ogni tentativo aspetterebbe la scadenza
// e gli avvisi per gli altri servizi resterebbero in fila dietro.
type outage map[string]error

func (o outage) send(ctx context.Context, c *webpush.Client, d webpush.Device, a Alert) error {
	host := ""
	if u, err := url.Parse(d.Endpoint); err == nil {
		host = u.Host
	}
	if err := o[host]; err != nil {
		return err
	}
	err := SendAlert(ctx, c, d, a)
	var answered webpush.StatusError
	if err != nil && webpush.Temporary(err) && !errors.As(err, &answered) {
		o[host] = err
	}
	return err
}

// collect prende in carico gli eventi e li raccoglie per persona; chiude subito quelli che non vanno mandati.
func collect(ctx context.Context, q *notifysql.Queries) ([]*delivery, error) {
	setting, err := q.PushSetting(ctx)
	if err != nil {
		return nil, err
	}
	claims, err := q.ClaimEmailEvents(ctx, notifysql.ClaimEmailEventsParams{LeaseSeconds: pushLease.Seconds(), Kind: pushKind})
	if err != nil {
		return nil, err
	}
	var skip []int64
	var order []*delivery
	byMember := map[string]*delivery{}
	wanted := map[string]func(string) bool{}
	for _, c := range claims {
		if c.NotificationID == nil || !setting.Enabled {
			skip = append(skip, c.ID)
			continue
		}
		row, err := q.EmailNotification(ctx, *c.NotificationID)
		if errors.Is(err, pgx.ErrNoRows) {
			skip = append(skip, c.ID)
			continue
		}
		if err != nil {
			return nil, err
		}
		it := emailItemOf(row)
		if wanted[row.MemberID] == nil {
			if wanted[row.MemberID], err = pushWanted(ctx, q, row.MemberID); err != nil {
				return nil, err
			}
		}
		if it.ReadAt != nil || time.Since(it.CreatedAt) > pushLife || !wanted[row.MemberID](it.Kind) {
			skip = append(skip, c.ID)
			continue
		}
		d := byMember[row.MemberID]
		if d == nil {
			d = &delivery{lang: i18n.Norm(row.Locale)}
			if d.devices, err = q.ListDevices(ctx, row.MemberID); err != nil {
				return nil, err
			}
			byMember[row.MemberID] = d
			order = append(order, d)
		}
		d.events = append(d.events, pushEvent{id: c.ID, attempts: int(c.Attempts), alert: alertOf(d.lang, it)})
	}
	if len(skip) == 0 {
		return order, nil
	}
	return order, q.CloseEmailEvents(ctx, notifysql.CloseEmailEventsParams{Ids: skip})
}

// deliver prova tutti i dispositivi. Per ogni avviso basta una consegna: riprovare lo stesso avviso
// su tutti farebbe suonare due volte i dispositivi che lo hanno già ricevuto.
func (p *Pusher) deliver(ctx context.Context, tenantID string, d *delivery, down outage) (int, error) {
	messages := d.messages()
	reached, retry := 0, error(nil)
	outcome := map[string]error{}
	for _, dev := range d.devices {
		var failed error
		for i, m := range messages {
			finish := telemetry.Delivery(ctx, "push")
			failed = down.send(ctx, p.client, webpush.Device{Endpoint: dev.Endpoint, P256dh: dev.P256dh, Auth: dev.Auth}, m.alert)
			finish(failed != nil)
			if failed != nil {
				break
			}
			messages[i].delivered = true
			reached++
		}
		outcome[dev.ID] = failed
		if failed != nil && webpush.Temporary(failed) {
			retry = failed
		}
	}
	err := p.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := notifysql.New(tx)
		for id, failed := range outcome {
			if err := noteOutcome(ctx, q, id, failed); err != nil {
				return err
			}
		}
		return p.finishPush(ctx, q, messages, retry)
	})
	return reached, err
}

// Dopo un errore temporaneo restano in coda sia l'avviso fallito sia quelli che nessun dispositivo
// ha ancora ricevuto. Un vecchio evento all'ultimo tentativo non deve far scadere quelli nuovi.
func (p *Pusher) finishPush(ctx context.Context, q *notifysql.Queries, messages []pushMessage, retry error) error {
	var closed []int64
	pending := map[int][]int64{}
	for _, m := range messages {
		for _, e := range m.events {
			if m.delivered || retry == nil {
				closed = append(closed, e.id)
			} else {
				pending[e.attempts] = append(pending[e.attempts], e.id)
			}
		}
	}
	if len(closed) > 0 {
		if err := q.CloseEmailEvents(ctx, notifysql.CloseEmailEventsParams{Ids: closed}); err != nil {
			return err
		}
	}
	for attempts, ids := range pending {
		last := clip.Runes(retry.Error(), 500)
		if attempts >= maxAttempts {
			if err := q.CloseEmailEvents(ctx, notifysql.CloseEmailEventsParams{Ids: ids, LastError: last}); err != nil {
				return err
			}
			continue
		}
		wait := min(p.interval*time.Duration(1<<attempts), time.Hour)
		if err := q.RetryEmailEvents(ctx, notifysql.RetryEmailEventsParams{Ids: ids, WaitSeconds: wait.Seconds(), LastError: last}); err != nil {
			return err
		}
	}
	return nil
}

// noteOutcome segna sul dispositivo com'è andata; uno che non esiste più si toglie.
func noteOutcome(ctx context.Context, q *notifysql.Queries, id string, failed error) error {
	switch {
	case failed == nil:
		return q.DeviceSent(ctx, id)
	case errors.Is(failed, webpush.ErrGone):
		return q.DropDevice(ctx, id)
	}
	return q.DeviceFailed(ctx, notifysql.DeviceFailedParams{ID: id, LastError: clip.Runes(failed.Error(), 500)})
}

// SendAlert consegna un avviso a un dispositivo.
func SendAlert(ctx context.Context, c *webpush.Client, d webpush.Device, a Alert) error {
	body, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return c.Send(ctx, d, webpush.Message{Body: body, TTL: pushLife, Urgent: true})
}
