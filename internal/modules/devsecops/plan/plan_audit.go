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

// BlackoutPayload è il dato scritto nel registro quando si crea o si modifica un blocco dei
// rilasci: periodo (AAAA-MM-GG), etichetta e ambienti coperti.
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

// ReleasePlanCreatedPayload è il dato scritto nel registro alla creazione di un piano di
// rilascio: versione, applicazione, servizio, ambiente, change e data prevista (assente se non fissata).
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

// ReleaseItemAddedPayload è il dato scritto nel registro quando un elemento è collegato a mano
// a un rilascio, con il motivo dichiarato da chi lo collega.
type ReleaseItemAddedPayload struct {
	Release string `json:"release"`
	Plan    string `json:"plan"`
	Element string `json:"element"`
	Key     string `json:"key"`
	Reason  string `json:"reason"`
}

// ReleaseItemRemovedPayload è il dato scritto nel registro quando un elemento collegato a mano
// è tolto da un rilascio, con il motivo.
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
