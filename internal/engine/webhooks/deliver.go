package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/webhooks/internal/webhooksql"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// Formato del payload, versione 1 (documentato in docs/development/access.md, "Webhook"). L'ordine
// dei campi è fisso: il corpo salvato è esattamente quello firmato e inviato.
type envelope struct {
	Version    int         `json:"version"`
	ID         string      `json:"id"`
	Type       string      `json:"type"`
	OccurredAt time.Time   `json:"occurred_at"`
	Tenant     tenantRef   `json:"tenant"`
	Actor      *actorRef   `json:"actor"`
	Element    *elementRef `json:"element"`
	Data       any         `json:"data"` // struct dell'evento o, per gli eventi della storia, i dati grezzi
}

type tenantRef struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type actorRef struct {
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
}

type elementRef struct {
	ID            string `json:"id"`
	Key           string `json:"key"`
	Type          string `json:"type"`
	TypeName      string `json:"type_name"`
	Title         string `json:"title"`
	Phase         string `json:"phase"`
	PhaseCategory string `json:"phase_category"`
	URL           string `json:"url,omitempty"`
}

func (e envelope) marshal() (string, error) {
	b, err := json.Marshal(e)
	return string(b), err
}

func (s *Service) envelope(ctx context.Context, tx pgx.Tx, event string, at time.Time, actorID *string, el *engine.Element, data any) envelope {
	ev := envelope{Version: Version, ID: db.NewID(), Type: event, OccurredAt: at.UTC().Truncate(time.Millisecond), Data: data}
	if ev.Data == nil {
		ev.Data = map[string]any{}
	}
	q := webhooksql.New(tx)
	if t, err := q.TenantRef(ctx); err == nil {
		ev.Tenant = tenantRef(t)
	}
	if actorID != nil && *actorID != "" {
		if name, err := q.MemberName(ctx, *actorID); err == nil {
			ev.Actor = &actorRef{MemberID: *actorID, Name: name}
		}
	}
	if el != nil {
		ev.Element = &elementRef{ID: el.ID, Key: el.Key, Type: el.TypeKey, TypeName: el.TypeName, Title: el.Title, Phase: el.State, PhaseCategory: el.StateCategory}
		if s.o.BaseURL != "" && el.Key != "" {
			ev.Element.URL = s.o.BaseURL + "/e/" + el.Key
		}
	}
	return ev
}

// Tempi delle consegne.
const (
	maxAttempts = 10
	claimLease  = 2 * time.Minute // una consegna interrotta (riavvio) si riprende dopo
	firstRetry  = 30 * time.Second
	maxRetry    = 6 * time.Hour
	batch       = 50
)

// Backoff è l'attesa prima del tentativo successivo al numero attempts (1 = primo fallito):
// 30 s, 1 min, 2 min, 4 min... fino a 6 ore.
func Backoff(attempts int) time.Duration {
	d := firstRetry << min(max(attempts-1, 0), 20)
	if d > maxRetry || d <= 0 {
		return maxRetry
	}
	return d
}

// Run elabora outbox e consegne a intervalli regolari, finché ctx non è chiuso.
func (s *Service) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := telemetry.Run(ctx, "webhook", s.RunOnce); err != nil {
				s.o.Log.Warn("webhook", "error", err)
			}
		}
	}
}

// RunOnce trasforma gli eventi dell'outbox in consegne e invia quelle dovute.
// Restituisce il numero di tentativi di invio fatti.
func (s *Service) RunOnce(ctx context.Context) (int, error) {
	errDispatch := s.dispatch(ctx)
	n, errDeliver := s.deliverDue(ctx)
	return n, errors.Join(errDispatch, errDeliver)
}

type outboxEvent struct {
	Event      string          `json:"event"`
	ElementID  string          `json:"element_id"`
	ActorID    *string         `json:"actor_id"`
	ActivityID int64           `json:"activity_id"`
	Added      json.RawMessage `json:"added"`
	Removed    json.RawMessage `json:"removed"`
	At         time.Time       `json:"at"`
	// WebhookID: l'evento va solo a questo webhook (azione «webhook» di una regola,
	// engine.WebhookEvent), senza guardare iscrizioni e filtro.
	WebhookID string `json:"webhook_id,omitempty"`
}

func (s *Service) dispatch(ctx context.Context) error {
	// Solo l'elenco dei tenant con lavoro passa dal ruolo di piattaforma.
	tenants, err := webhooksql.New(s.o.DB.Owner).TenantsWithOutbox(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, t := range tenants {
		errs = append(errs, s.dispatchTenant(ctx, t))
	}
	return errors.Join(errs...)
}

// outboxItem è un evento dell'outbox già letto, con l'id della riga.
type outboxItem struct {
	id int64
	ev outboxEvent
}

type hook struct {
	id     string
	events []string
	filter string
}

func (s *Service) dispatchTenant(ctx context.Context, tenantID string) error {
	return s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := webhooksql.New(tx)
		items, err := claimOutboxItems(ctx, q)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return nil
		}
		hooks, err := activeHooks(ctx, q)
		if err != nil {
			return err
		}
		// Il worker legge come sistema: vede ogni elemento del tenant (non le bozze, che
		// hanno un proprietario: l'id nullo non lo è di nessuna).
		system := engine.Actor{MemberID: "00000000-0000-0000-0000-000000000000", Permissions: []string{"*"}}
		for _, it := range items {
			targets := hooksFor(it, hooks)
			if len(targets) == 0 {
				continue
			}
			if err := s.queueDeliveries(ctx, tx, q, system, it, targets); err != nil {
				return err
			}
		}
		return nil
	})
}

// claimOutboxItems prende gli eventi in coda e scarta quelli con un payload illeggibile.
func claimOutboxItems(ctx context.Context, q *webhooksql.Queries) ([]outboxItem, error) {
	claimed, err := q.ClaimOutbox(ctx)
	if err != nil {
		return nil, err
	}
	var items []outboxItem
	for _, c := range claimed {
		it := outboxItem{id: c.ID}
		if json.Unmarshal(c.Payload, &it.ev) == nil {
			items = append(items, it)
		}
	}
	return items, nil
}

// activeHooks legge i webhook attivi del tenant.
func activeHooks(ctx context.Context, q *webhooksql.Queries) ([]hook, error) {
	active, err := q.ActiveHooks(ctx)
	if err != nil {
		return nil, err
	}
	hooks := make([]hook, 0, len(active))
	for _, h := range active {
		hooks = append(hooks, hook{id: h.ID, events: h.Events, filter: h.Filter})
	}
	return hooks, nil
}

// hooksFor sceglie i webhook a cui va l'evento: quello indicato dalla regola, oppure quelli iscritti all'evento.
func hooksFor(it outboxItem, hooks []hook) []hook {
	var targets []hook
	for _, h := range hooks {
		if it.ev.WebhookID != "" {
			if h.id == it.ev.WebhookID {
				targets = append(targets, hook{id: h.id}) // la regola l'ha scelto: niente filtro
			}
			continue
		}
		for _, e := range h.events {
			if e == it.ev.Event {
				targets = append(targets, h)
				break
			}
		}
	}
	return targets
}

// queueDeliveries accoda una consegna per ogni webhook di destinazione il cui filtro lascia passare l'elemento.
func (s *Service) queueDeliveries(ctx context.Context, tx pgx.Tx, q *webhooksql.Queries, system engine.Actor, it outboxItem, targets []hook) error {
	el, err := s.o.Eng.Get(ctx, tx, system, it.ev.ElementID)
	if errors.Is(err, engine.ErrNotFound) {
		return nil // elemento cancellato o bozza: niente da consegnare
	}
	if err != nil {
		return err
	}
	var facts engine.Facts
	data := s.eventData(ctx, tx, it.ev)
	body := ""
	eventID := ""
	for _, h := range targets {
		pass, err := s.passesFilter(ctx, tx, h, el, &facts)
		if err != nil {
			return err
		}
		if !pass {
			continue
		}
		if body == "" {
			ev := s.envelope(ctx, tx, it.ev.Event, it.ev.At, it.ev.ActorID, el, data)
			if body, err = ev.marshal(); err != nil {
				return err
			}
			eventID = ev.ID
		}
		if err := q.InsertDelivery(ctx, webhooksql.InsertDeliveryParams{ID: db.NewID(), WebhookID: h.id, EventID: eventID,
			Event: it.ev.Event, Body: body}); err != nil {
			return err
		}
	}
	return nil
}

// passesFilter applica il filtro del webhook ai fatti dell'elemento, calcolati una sola volta e riusati (facts).
func (s *Service) passesFilter(ctx context.Context, tx pgx.Tx, h hook, el *engine.Element, facts *engine.Facts) (bool, error) {
	if h.filter == "" {
		return true, nil
	}
	c, err := engine.ParseCondition(h.filter)
	if err != nil {
		return false, nil // filtro diventato non valido: si salta, la configurazione lo mostrerà
	}
	if *facts == nil {
		if *facts, err = s.o.Eng.ElementFacts(ctx, tx, el); err != nil {
			return false, err
		}
	}
	return c.Eval(*facts), nil
}

// eventData costruisce la parte "data" dell'evento dalla voce della storia.
func (s *Service) eventData(ctx context.Context, tx pgx.Tx, ev outboxEvent) any {
	// Added e Removed sono JSON della storia, di forma libera: restano mappe.
	added := map[string]any{}
	removed := map[string]any{}
	_ = json.Unmarshal(ev.Added, &added)
	_ = json.Unmarshal(ev.Removed, &removed)
	switch ev.Event {
	case "element.created":
		return createdData{Phase: added["state"]}
	case "element.phase_changed":
		return phaseChangedData{From: removed["name"], To: added["name"], Comment: added["comment"]}
	case "comment.created":
		return s.commentEventData(ctx, tx, added)
	case "approval.decided":
		return approvalDecidedData{Decision: added["decision"], Comment: added["comment"], Conditions: added["conditions"]}
	case "review.completed":
		return reviewCompletedData{Review: added["review"], ReviewType: added["type"], Team: added["team"], Outcome: added["outcome"]}
	}
	if added == nil {
		// Un «added» nullo nella storia azzera la mappa: nel corpo firmato i dati restano «{}», non «null».
		return map[string]any{}
	}
	return added
}

// commentEventData aggiunge il testo del commento, tranne che per quelli a visibilità ristretta.
func (s *Service) commentEventData(ctx context.Context, tx pgx.Tx, added map[string]any) commentData {
	out := commentData{CommentID: added["comment_id"]}
	id, ok := added["comment_id"].(string)
	if !ok {
		return out
	}
	c, err := webhooksql.New(tx).CommentForEvent(ctx, id)
	if err != nil {
		return out
	}
	// I commenti a visibilità ristretta non escono dal sistema: solo l'id.
	if c.VisibilityLimited {
		out.Restricted = true
		return out
	}
	text := c.BodyText
	if r := []rune(text); len(r) > 4000 {
		text = string(r[:4000])
	}
	out.Text = &text
	return out
}

type due struct {
	id, webhookID, eventID, event, body, url string
	attempts                                 int
	secret                                   []byte
	active                                   bool
}

func (s *Service) deliverDue(ctx context.Context) (int, error) {
	tenants, err := webhooksql.New(s.o.DB.Owner).TenantsWithDueDeliveries(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, t := range tenants {
		k, err := s.deliverTenant(ctx, t)
		n += k
		errs = append(errs, err)
	}
	return n, errors.Join(errs...)
}

func (s *Service) deliverTenant(ctx context.Context, tenantID string) (int, error) {
	var list []due
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		// Presa in carico: la consegna resta "in volo" per claimLease, così un altro worker
		// (o un riavvio) non la manda due volte mentre si aspetta la risposta.
		rows, err := webhooksql.New(tx).ClaimDueDeliveries(ctx, webhooksql.ClaimDueDeliveriesParams{LeaseSeconds: claimLease.Seconds(), BatchSize: batch})
		if err != nil {
			return err
		}
		for _, r := range rows {
			list = append(list, due{id: r.ID, webhookID: r.WebhookID, eventID: r.EventID, event: r.Event, body: r.Body,
				attempts: int(r.Attempts), url: r.Url, secret: r.SecretEnc, active: r.Active})
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	var errs []error
	for _, d := range list {
		finish := telemetry.Delivery(ctx, "webhook")
		res := s.send(ctx, d)
		finish(res.err != "")
		errs = append(errs, s.record(ctx, tenantID, d, res))
	}
	return len(list), errors.Join(errs...)
}

type result struct {
	status   int
	err      string
	duration time.Duration
	final    bool // errore che un nuovo tentativo non risolve
}

// Sign calcola la firma: HMAC-SHA256 del testo "<timestamp>.<corpo>" con il segreto,
// in esadecimale. L'intestazione è X-Regia-Signature: t=<timestamp>,v1=<firma>.
func Sign(secret string, ts int64, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(ts, 10)))
	m.Write([]byte("."))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

func (s *Service) send(ctx context.Context, d due) result {
	if !d.active {
		return result{err: "webhook disattivato", final: true}
	}
	secret, err := s.o.Box.Open(d.secret, secretContext(d.webhookID))
	if err != nil {
		return result{err: "segreto illeggibile: la chiave applicativa è cambiata", final: true}
	}
	body := []byte(d.body)
	ts := time.Now().Unix()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.url, bytes.NewReader(body))
	if err != nil {
		return result{err: "URL non valido", final: true}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Regia-Webhooks/1")
	req.Header.Set("X-Regia-Event", d.event)
	req.Header.Set("X-Regia-Event-Id", d.eventID)
	req.Header.Set("X-Regia-Delivery", d.id)
	req.Header.Set("X-Regia-Signature", fmt.Sprintf("t=%d,v1=%s", ts, Sign(string(secret), ts, body)))
	start := time.Now()
	resp, err := s.client.Do(req)
	dur := time.Since(start)
	if err != nil {
		msg := err.Error()
		if errors.Is(err, ErrBlockedAddress) {
			msg = ErrBlockedAddress.Error()
		}
		return result{err: clip.Bytes(msg, 500), duration: dur}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	r := result{status: resp.StatusCode, duration: dur}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		r.err = "risposta " + resp.Status
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			r.err += ": i redirect non si seguono, aggiorna l'URL"
		}
	}
	return r
}

func (s *Service) record(ctx context.Context, tenantID string, d due, r result) error {
	return s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var status *int32
		if r.status != 0 {
			st := int32(r.status)
			status = &st
		}
		ms := int32(r.duration.Milliseconds())
		q := webhooksql.New(tx)
		if r.err == "" {
			return q.MarkDelivered(ctx, webhooksql.MarkDeliveredParams{ID: d.id, ResponseStatus: status, DurationMs: &ms})
		}
		if r.final || d.attempts >= maxAttempts {
			return q.MarkFailed(ctx, webhooksql.MarkFailedParams{ID: d.id, ResponseStatus: status, LastError: &r.err, DurationMs: &ms})
		}
		return q.ScheduleRetry(ctx, webhooksql.ScheduleRetryParams{ID: d.id, ResponseStatus: status, LastError: &r.err,
			DurationMs: &ms, WaitSeconds: Backoff(d.attempts).Seconds()})
	})
}
