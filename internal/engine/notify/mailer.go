package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify/internal/notifysql"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/telemetry"
)

// Email delle notifiche (facoltative). Le notifiche finiscono in outbox_events nella
// transazione dell'evento; il worker le raccoglie a intervalli regolari, ne fa un
// riepilogo per persona e lo invia via SMTP. Se l'invio fallisce riprova con attese
// crescenti; dopo maxAttempts tentativi rinuncia e lascia l'errore nella riga.
// Le notifiche già lette in app prima dell'invio non si mandano più.

const (
	outboxKind  = "notification.email"
	maxAttempts = 8
	claimLease  = 10 * time.Minute // un invio interrotto si riprende dopo questo tempo
)

// SMTPConfig è la configurazione del server di posta (REGIA_SMTP_*).
type SMTPConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	From     string
}

// Enabled: senza host e mittente le email sono spente.
func (c SMTPConfig) Enabled() bool { return c.Host != "" && c.From != "" }

// Sender invia un messaggio di testo semplice.
type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

// Mailer è il worker in-process delle email.
type Mailer struct {
	db       *db.DB
	send     Sender
	interval time.Duration
	baseURL  string
	log      *slog.Logger
}

// NewMailer: interval è la finestra di raggruppamento; baseURL (facoltativo) serve per i link.
func NewMailer(d *db.DB, s Sender, interval time.Duration, baseURL string, log *slog.Logger) *Mailer {
	if interval <= 0 {
		interval = 3 * time.Minute
	}
	return &Mailer{db: d, send: s, interval: interval, baseURL: strings.TrimRight(baseURL, "/"), log: log}
}

// Run invia i riepiloghi a ogni intervallo, finché ctx non è chiuso.
func (m *Mailer) Run(ctx context.Context) {
	t := time.NewTicker(m.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n, err := telemetry.Run(ctx, "mail", m.RunOnce); err != nil {
				m.log.Warn("invio email delle notifiche", "error", err)
			} else if n > 0 {
				m.log.Info("email delle notifiche inviate", "messages", n)
			}
		}
	}
}

// RunOnce elabora le email in attesa di tutti i tenant; restituisce i messaggi inviati.
func (m *Mailer) RunOnce(ctx context.Context) (int, error) {
	// Solo l'elenco dei tenant con lavoro passa dal ruolo di piattaforma; il resto gira
	// nella transazione del tenant, sotto RLS.
	tenants, err := notifysql.New(m.db.Owner).TenantsWithEmail(ctx, outboxKind)
	if err != nil {
		return 0, err
	}
	sent := 0
	var errs []error
	for _, t := range tenants {
		n, err := m.tenant(ctx, t)
		sent += n
		if err != nil {
			errs = append(errs, err)
		}
	}
	return sent, errors.Join(errs...)
}

type pending struct {
	eventID  int64
	attempts int
	item     Item
	read     bool
}

type recipient struct {
	email, name, lang string
	events            []pending
}

func (m *Mailer) tenant(ctx context.Context, tenantID string) (int, error) {
	byMember := map[string]*recipient{}
	var order []string
	err := m.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		// Presa in carico: le righe restano "in volo" per claimLease, così un altro worker
		// (o un riavvio) non le manda due volte mentre si parla con il server SMTP.
		q := notifysql.New(tx)
		claims, err := q.ClaimEmailEvents(ctx, notifysql.ClaimEmailEventsParams{LeaseSeconds: claimLease.Seconds(), Kind: outboxKind})
		if err != nil {
			return err
		}
		for _, c := range claims {
			if c.NotificationID == nil {
				continue
			}
			p, to, err := loadPending(ctx, q, c)
			if err != nil {
				return err
			}
			r := byMember[to.memberID]
			if r == nil {
				r = &recipient{email: to.email, name: to.name, lang: i18n.Norm(to.lang)}
				byMember[to.memberID] = r
				order = append(order, to.memberID)
			}
			r.events = append(r.events, p)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	sent := 0
	var errs []error
	for _, mid := range order {
		r := byMember[mid]
		var items []Item
		var done, all []int64
		attempts := 0
		for _, p := range r.events {
			all = append(all, p.eventID)
			attempts = max(attempts, p.attempts)
			if p.read {
				done = append(done, p.eventID)
				continue
			}
			items = append(items, p.item)
		}
		if len(items) == 0 {
			errs = append(errs, m.close(ctx, tenantID, done, nil, ""))
			continue
		}
		subject, body := m.compose(r.lang, items)
		finish := telemetry.Delivery(ctx, "email")
		sendErr := m.send.Send(ctx, r.email, subject, body)
		finish(sendErr != nil)
		if sendErr != nil {
			errs = append(errs, m.retry(ctx, tenantID, all, attempts, sendErr))
			continue
		}
		sent++
		ids := make([]string, 0, len(items))
		for _, it := range items {
			ids = append(ids, it.ID)
		}
		errs = append(errs, m.close(ctx, tenantID, all, ids, ""))
	}
	return sent, errors.Join(errs...)
}

// close segna gli eventi come spediti (e le notifiche come inviate per email).
func (m *Mailer) close(ctx context.Context, tenantID string, events []int64, notifications []string, lastError string) error {
	if len(events) == 0 {
		return nil
	}
	return m.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := notifysql.New(tx)
		if err := q.CloseEmailEvents(ctx, notifysql.CloseEmailEventsParams{Ids: events, LastError: lastError}); err != nil {
			return err
		}
		if len(notifications) > 0 {
			return q.MarkEmailed(ctx, notifications)
		}
		return nil
	})
}

// retry riprogramma l'invio con attesa crescente; oltre maxAttempts rinuncia.
func (m *Mailer) retry(ctx context.Context, tenantID string, events []int64, attempts int, cause error) error {
	msg := cause.Error()
	if len(msg) > 500 {
		msg = msg[:500]
	}
	if attempts >= maxAttempts {
		m.log.Warn("email di notifica abbandonata dopo troppi tentativi", "tenant", tenantID, "error", msg)
		return m.close(ctx, tenantID, events, nil, msg)
	}
	wait := m.interval * time.Duration(1<<min(attempts, 6))
	if wait > 6*time.Hour {
		wait = 6 * time.Hour
	}
	return m.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return notifysql.New(tx).RetryEmailEvents(ctx, notifysql.RetryEmailEventsParams{Ids: events, WaitSeconds: wait.Seconds(), LastError: msg})
	})
}

// compose scrive l'email nella lingua di chi la riceve: oggetto, corpo e testi di servizio.
func (m *Mailer) compose(lang string, items []Item) (subject, body string) {
	var b strings.Builder
	if len(items) == 1 {
		subject = i18n.T(lang, "mail.subject.one", i18n.P{"text": DescribeLang(lang, items[0])})
	} else {
		subject = i18n.T(lang, "mail.subject.many", i18n.P{"count": len(items)})
	}
	b.WriteString(i18n.T(lang, "mail.intro") + "\n\n")
	for _, it := range items {
		b.WriteString("- " + DescribeLang(lang, it))
		if it.Title != "" {
			b.WriteString("\n  «" + it.Title + "»")
		}
		if ex, _ := it.Payload["excerpt"].(string); ex != "" {
			b.WriteString("\n  " + ex)
		}
		if link := m.itemLink(it); link != "" {
			b.WriteString("\n  " + link)
		}
		b.WriteString("\n\n")
	}
	if m.baseURL != "" {
		b.WriteString(i18n.T(lang, "mail.all", i18n.P{"url": m.baseURL + "/notifications"}) + "\n")
	}
	b.WriteString(i18n.T(lang, "mail.prefs") + "\n")
	return subject, b.String()
}

// itemLink è il collegamento da mettere sotto una voce dell'email, o vuoto se non c'è un indirizzo di base o una pagina adatta.
func (m *Mailer) itemLink(it Item) string {
	path := itemPath(it)
	if m.baseURL == "" || path == "" {
		return ""
	}
	return m.baseURL + path
}

// asksForAnswer dice se la notifica è una domanda a cui chi la riceve deve rispondere.
func asksForAnswer(it Item) bool {
	ev, _ := it.Payload["event"].(string)
	return it.Kind == KindReferent && (ev == "question_asked" || ev == "clarify_asked")
}

// itemPath è la pagina di Regia che apre una notifica, o vuoto se non ce n'è una adatta.
func itemPath(it Item) string {
	switch {
	case it.Kind == KindVulnerability && SecurityLink(it.Payload) != "":
		return SecurityLink(it.Payload)
	case it.Kind == KindVulnerability && it.ElementKey != "":
		return "/e/" + it.ElementKey + appTab(it.Payload)
	case it.ElementKey != "" && asksForAnswer(it):
		// L'elenco delle richieste non c'è per chi entra solo dal portale: la pagina dell'elemento lo porta dove risponde.
		return "/e/" + it.ElementKey
	case it.ElementKey != "":
		return "/requests?sel=" + it.ElementKey
	case it.Kind == KindTimesheet:
		mem, _ := it.Payload["member_id"].(string)
		wk, _ := it.Payload["week"].(string)
		return TimesheetLink(mem, wk)
	case it.Kind == KindApproval:
		return "/budget" // un trasferimento tra due aree: si decide lì
	case it.Kind == KindBudget && it.Payload["event"] == AreaAssignedEvent:
		return "/budget"
	case it.Kind == KindProgram:
		return "/portal/programs"
	case it.Kind == KindAccess:
		return AccessLink(it.Payload)
	case it.Kind == KindConfigChange:
		return ConfigChangeLink(it.Payload)
	case it.Kind == KindDelegation:
		return DelegationLink()
	case it.Kind == KindMeeting:
		return MeetingLink(it.Payload)
	case it.Kind == KindExternalService:
		return ExternalServiceLink(it.Payload)
	}
	return ""
}

// SMTPSender invia con net/smtp: TLS implicito sulla porta 465, altrimenti STARTTLS
// se il server lo offre. L'autenticazione PLAIN avviene solo su connessione cifrata
// (o verso localhost), come impone net/smtp.
type SMTPSender struct {
	Cfg SMTPConfig
}

// Send spedisce un messaggio di testo a un solo destinatario. Mittente e destinatario sono validati come indirizzi; l'autenticazione avviene solo su connessione cifrata o verso localhost. La chiamata è registrata nella telemetria come fornitore «smtp».
func (s SMTPSender) Send(ctx context.Context, to, subject, body string) (err error) {
	ctx, done := telemetry.Provider(ctx, "smtp")
	defer func() { done(err != nil) }()
	from, err := mail.ParseAddress(s.Cfg.From)
	if err != nil {
		return fmt.Errorf("REGIA_SMTP_FROM non valido: %w", err)
	}
	rcpt, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("destinatario non valido: %w", err)
	}
	port := s.Cfg.Port
	if port == 0 {
		port = 587
	}
	addr := net.JoinHostPort(s.Cfg.Host, strconv.Itoa(port))
	dialer := &net.Dialer{Timeout: 20 * time.Second}
	tlsCfg := &tls.Config{ServerName: s.Cfg.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	if port == 465 {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsCfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	c, err := smtp.NewClient(conn, s.Cfg.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if port != 465 {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(tlsCfg); err != nil {
				return err
			}
		}
	}
	if s.Cfg.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.Cfg.User, s.Cfg.Password, s.Cfg.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(rcpt.Address); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(Message(s.Cfg.From, rcpt.Address, subject, body)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// Message compone un messaggio di testo UTF-8 in quoted-printable. I valori delle
// intestazioni sono ripuliti dagli a capo (niente iniezione di intestazioni).
func Message(from, to, subject, body string) []byte {
	clean := func(s string) string { return strings.NewReplacer("\r", " ", "\n", " ").Replace(s) }
	var b bytes.Buffer
	id := make([]byte, 12)
	_, _ = rand.Read(id)
	host := "regia"
	if a, err := mail.ParseAddress(from); err == nil {
		if _, d, ok := strings.Cut(a.Address, "@"); ok {
			host = d
		}
	}
	fmt.Fprintf(&b, "From: %s\r\n", clean(from))
	fmt.Fprintf(&b, "To: %s\r\n", clean(to))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", clean(subject)))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: <%s@%s>\r\n", hex.EncodeToString(id), clean(host))
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n")
	b.WriteString("Auto-Submitted: auto-generated\r\n\r\n")
	qp := quotedprintable.NewWriter(&b)
	_, _ = qp.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	_ = qp.Close()
	return b.Bytes()
}
