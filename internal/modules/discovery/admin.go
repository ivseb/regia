package discovery

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/discovery/internal/discoverysql"
	"regia/internal/platform/audit"
)

// Invitation restituisce il livello dell'incarico più ampio della persona, senza i poteri di amministrazione.
func Invitation(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	return discoverysql.New(tx).Invitation(ctx, id)
}

// RecordAdminRead registra la prima apertura di una Discovery a cui chi amministra non partecipa.
// Due letture contemporanee, anche da canali diversi, devono lasciare una sola traccia.
func RecordAdminRead(ctx context.Context, tx pgx.Tx, actor engine.Actor, h Head, channel string) error {
	if !h.Outside || h.Opened {
		return nil
	}
	n, err := discoverysql.New(tx).FirstRead(ctx, discoverysql.FirstReadParams{ID: h.ID, Rev: int32(h.Rev)})
	if err != nil || n == 0 {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Action: "discovery.admin_read", EntityType: "discovery", EntityID: h.ID,
	}, struct {
		Channel string `json:"channel"`
	}{channel})
}
