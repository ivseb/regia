package knowledge

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/audit"
)

// recordReadingOpened scrive registro e storia della campagna aperta e avvisa chi deve leggere.
func recordReadingOpened(ctx context.Context, tx pgx.Tx, actor engine.Actor, pageID, campaignID, name string, version int, due *time.Time, added []string) error {
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.reading.create", EntityType: TypePage, EntityID: pageID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		CampaignID string `json:"campaign_id"`
		Version    int    `json:"version"`
		People     int    `json:"people"`
	}{campaignID, version, len(added)}); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, pageID, actor.MemberID, "page", "reading_opened", readingActivity{name, version}, nil); err != nil {
		return err
	}
	return emitReading(ctx, tx, pageID, actor.MemberID, added, "reading_requested", name, version, dueText(due))
}

// readingActivity è il dettaglio nella storia della pagina di una campagna aperta o confermata.
type readingActivity struct {
	Campaign string `json:"campaign"`
	Version  int    `json:"version"`
}

// readingNotice è il contenuto delle notifiche di una campagna; la scadenza manca se la campagna non ne ha.
type readingNotice struct {
	Event   string `json:"event"`
	Version int    `json:"version"`
	Name    string `json:"name"`
	Due     string `json:"due,omitempty"`
}

// dueText scrive la scadenza come testo, vuoto se non c'è.
func dueText(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

func emitReading(ctx context.Context, tx pgx.Tx, pageID, actorID string, members []string, event, name string, version int, due string) error {
	if len(members) == 0 {
		return nil
	}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindDocument, ElementID: pageID, ActorID: actorID, Members: members},
		readingNotice{event, version, name, due})
	return err
}

type campaignRow struct {
	id, pageID, name, status string
	version                  int
	due                      *time.Time
	reopen                   bool
}

func loadCampaign(ctx context.Context, tx pgx.Tx, campaignID string) (*campaignRow, error) {
	if !uuidRe.MatchString(campaignID) {
		return nil, engine.ErrNotFound
	}
	r, err := knowledgesql.New(tx).LockCampaign(ctx, campaignID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	return &campaignRow{id: r.ID, pageID: r.PageID, name: r.Name, status: r.Status, version: int(r.Version), due: r.DueDate, reopen: r.ReopenOnApproval}, err
}
