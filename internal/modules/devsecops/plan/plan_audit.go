package plan

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// ---------------------------------------------------------------------------
// Registro

// Dati scritti nel registro dai piani di rilascio e dall'autorizzazione del change: le chiavi sono lette
// dal registro e dai cataloghi dei testi, perciò i nomi JSON non cambiano.

type changeAuthorizedPayload struct {
	Via string `json:"via"`
	Ref string `json:"ref"`
}

type changeRevokedPayload struct {
	Reason string `json:"reason"`
}

type BlackoutPayload struct {
	From         string   `json:"from"`
	To           string   `json:"to"`
	Label        string   `json:"label"`
	Environments []string `json:"environments"`
}

type blackoutDeletedPayload struct {
	Label string `json:"label"`
}

type changeLinkPayload struct {
	Request string `json:"request"`
	By      string `json:"by"`
}

type ReleasePlanCreatedPayload struct {
	Version      string  `json:"version"`
	Application  string  `json:"application"`
	Space        string  `json:"space"`
	Service      string  `json:"service"`
	Environment  string  `json:"environment"`
	Change       string  `json:"change"`
	AssetRelease string  `json:"asset_release"`
	PlannedFor   *string `json:"planned_for"`
}

type releasePlanAttachedPayload struct {
	Release string `json:"release"`
}

type releasePlanCancelledPayload struct {
	Reason string `json:"reason"`
}

type ReleaseItemAddedPayload struct {
	Release string `json:"release"`
	Plan    string `json:"plan"`
	Element string `json:"element"`
	Key     string `json:"key"`
	Reason  string `json:"reason"`
}

type ReleaseItemRemovedPayload struct {
	Release string `json:"release"`
	Plan    string `json:"plan"`
	Element string `json:"element"`
	Reason  string `json:"reason"`
}

// PlanOpsAudit scrive nel registro un'azione con i dati tipizzati.
func PlanOpsAudit(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entityType, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}
