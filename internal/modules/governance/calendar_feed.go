package governance

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/modules"
)

// L'indirizzo personale del calendario: Outlook, Google o Apple lo leggono da soli e mostrano le sedute degli organi in
// cui la persona siede. Chi conosce l'indirizzo vede quando e dove si tengono, mai l'ordine del giorno. Regia ne
// conserva solo l'impronta: si vede una volta, poi se ne può creare un altro e quello di prima smette di funzionare.

// CalendarFeed dice se la persona ha un indirizzo e quando è stato letto l'ultima volta.
type CalendarFeed struct {
	Active     bool       `json:"active"`
	CreatedAt  *time.Time `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func feedHash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// CalendarFeedOf legge lo stato dell'indirizzo di chi chiede.
func (s *Service) CalendarFeedOf(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*CalendarFeed, error) {
	r, err := govsql.New(tx).CalendarFeedOf(ctx, actor.MemberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return &CalendarFeed{}, nil
	}
	if err != nil {
		return nil, err
	}
	return &CalendarFeed{Active: true, CreatedAt: &r.CreatedAt, LastUsedAt: r.LastUsedAt}, nil
}

// NewCalendarFeed crea l'indirizzo, o sostituisce quello di prima, e ne restituisce la parte segreta.
func (s *Service) NewCalendarFeed(ctx context.Context, tx pgx.Tx, actor engine.Actor) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	if err := govsql.New(tx).SaveCalendarFeed(ctx, govsql.SaveCalendarFeedParams{MemberID: actor.MemberID, TokenHash: feedHash(token)}); err != nil {
		return "", err
	}
	return token, feedAudit(ctx, tx, actor, "calendar_feed.create")
}

// DropCalendarFeed spegne l'indirizzo.
func (s *Service) DropCalendarFeed(ctx context.Context, tx pgx.Tx, actor engine.Actor) error {
	n, err := govsql.New(tx).DeleteCalendarFeed(ctx, actor.MemberID)
	if err != nil || n == 0 {
		return err
	}
	return feedAudit(ctx, tx, actor, "calendar_feed.revoke")
}

func feedAudit(ctx context.Context, tx pgx.Tx, actor engine.Actor, action string) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "member", EntityID: actor.MemberID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// ReadCalendarFeed compone il calendario di chi possiede l'indirizzo. engine.ErrNotFound se non esiste più o se la
// persona non può più entrare.
func (s *Service) ReadCalendarFeed(ctx context.Context, d *db.DB, token, base string) ([]byte, error) {
	owner, err := govsql.New(d.App).UseCalendarFeed(ctx, feedHash(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var out []byte
	err = d.InTenant(ctx, owner.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		// Con i moduli che usano gli organi spenti il calendario resta valido, ma vuoto.
		off, err := modules.AllOff(ctx, tx, modules.Demand, modules.Projects, modules.Devsecops, modules.GRC)
		if err != nil {
			return err
		}
		events := []icsEvent{}
		if !off {
			rows, err := govsql.New(tx).FeedMeetings(ctx, owner.MemberID)
			if err != nil {
				return err
			}
			for _, r := range rows {
				events = append(events, icsEvent{id: r.ID, body: r.Body, title: r.Title, location: r.Location, link: r.Link, url: meetingURL(base, r.ID),
					at: r.ScheduledAt, created: r.CreatedAt, minutes: r.DurationMinutes, cancelled: r.Status == Cancelled})
			}
		}
		out = writeICS("Regia", time.Now(), events)
		return nil
	})
	return out, err
}

func meetingURL(base, id string) string { return base + "/governance/meetings/" + id }

// MeetingICS è una seduta sola, da aprire con il proprio calendario.
func (s *Service) MeetingICS(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, base string) ([]byte, error) {
	m, err := s.head(ctx, tx, actor, id, false)
	if err != nil {
		return nil, err
	}
	return writeICS("Regia", time.Now(), []icsEvent{{id: m.ID, body: m.Body, title: m.Title, location: m.Location, link: m.Link, url: meetingURL(base, m.ID),
		at: m.ScheduledAt, created: time.Now(), minutes: int32Of(m.DurationMinutes), cancelled: m.Status == Cancelled}}), nil
}
