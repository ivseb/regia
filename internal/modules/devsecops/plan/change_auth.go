package plan

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/plansql"
	"regia/internal/platform/sqlval"
)

// Autorizzazione del change. Il gate «change approvato» accetta un change autorizzato in
// Regia anche senza richiesta di demand: correttivi ed emergenze non passano più solo con un override.
// L'autorizzazione la scrivono il processo del change (responsabile, CAB, CAB ristretto) e i modelli
// standard; non c'è un'API che la segni a mano.

// Vie dell'autorizzazione di un change.
const (
	ChangeViaStandard      = "standard"       // modello standard approvato dal CAB
	ChangeViaOwner         = "owner"          // responsabile dell'applicazione
	ChangeViaCAB           = "cab"            // CAB in seduta
	ChangeViaRestrictedCAB = "restricted_cab" // CAB ristretto, per le emergenze
	ChangeViaExternal      = "external"       // sistema esterno (connettore ITSM)
)

// ChangeAuth è lo stato di autorizzazione di un change dell'anagrafica.
type ChangeAuth struct {
	Review       string     `json:"scope_review,omitempty"`
	Revision     int        `json:"scope_revision,omitempty"`
	ID           string     `json:"id"`
	Number       string     `json:"number"`
	ElementID    *string    `json:"element_id,omitempty"`
	RequestID    *string    `json:"request_element_id,omitempty"`
	AuthorizedAt *time.Time `json:"authorized_at,omitempty"`
	AuthorizedBy *string    `json:"authorized_by,omitempty"`
	Via          string     `json:"authorized_via,omitempty"`
	Ref          string     `json:"authorization_ref,omitempty"`
}

// Authorized dice se il change è autorizzato.
func (c *ChangeAuth) Authorized() bool { return c != nil && c.AuthorizedAt != nil }

// changeAuthOf converte la riga letta in stato di autorizzazione.
func changeAuthOf(r plansql.ChangeAuthByElementRow) *ChangeAuth {
	return &ChangeAuth{Review: r.ScopeReview, Revision: int(r.ScopeRevision), ID: r.ID, Number: r.Number, ElementID: r.ElementID,
		RequestID: r.RequestElementID, AuthorizedAt: r.AuthorizedAt, AuthorizedBy: r.AuthorizedBy, Via: r.AuthorizedVia, Ref: r.AuthorizationRef}
}

// ChangeAuthorization cerca un change per numero o alias (anche senza richiesta): nil se non c'è.
func ChangeAuthorization(ctx context.Context, tx pgx.Tx, number string) (*ChangeAuth, error) {
	n := NormChange(number)
	if n == "" {
		return nil, nil
	}
	row, err := plansql.New(tx).ChangeAuthByNumber(ctx, n)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return changeAuthOf(plansql.ChangeAuthByElementRow(row)), nil
}

// ChangeAuthorizationByElement cerca il change di un elemento: nil se l'elemento non ne ha uno.
func ChangeAuthorizationByElement(ctx context.Context, tx pgx.Tx, elementID string) (*ChangeAuth, error) {
	row, err := plansql.New(tx).ChangeAuthByElement(ctx, &elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return changeAuthOf(row), nil
}

// SetChangeAuthorized segna il change autorizzato (via, chi, riferimento: modello o decisione).
// Idempotente: una seconda chiamata con la stessa via e lo stesso riferimento non cambia nulla.
func SetChangeAuthorized(ctx context.Context, tx pgx.Tx, actor engine.Actor, changeID, via, ref string) error {
	switch via {
	case ChangeViaStandard, ChangeViaOwner, ChangeViaCAB, ChangeViaRestrictedCAB, ChangeViaExternal:
	default:
		return engine.InvalidValue("authorized_via", "via di autorizzazione sconosciuta: %s", via)
	}
	ref = core.Clip(ref, 200)
	n, err := plansql.New(tx).SetChangeAuthorized(ctx, plansql.SetChangeAuthorizedParams{ID: changeID,
		AuthorizedBy: sqlval.OptionalString(actor.MemberID), Via: via, Ref: ref})
	if err != nil || n == 0 {
		return err
	}
	return PlanOpsAudit(ctx, tx, actor, "devsecops.change.authorized", "change", changeID, changeAuthorizedPayload{Via: via, Ref: ref})
}

// ClearChangeAuthorized toglie l'autorizzazione (change respinto, annullato o revocato).
func ClearChangeAuthorized(ctx context.Context, tx pgx.Tx, actor engine.Actor, changeID, reason string) error {
	n, err := plansql.New(tx).ClearChangeAuthorized(ctx, changeID)
	if err != nil || n == 0 {
		return err
	}
	return PlanOpsAudit(ctx, tx, actor, "devsecops.change.revoked", "change", changeID, changeRevokedPayload{Reason: core.Clip(reason, 500)})
}

// ChangeViaLabel è la via di autorizzazione in parole.
func ChangeViaLabel(via string) string {
	switch via {
	case ChangeViaStandard:
		return "modello standard"
	case ChangeViaOwner:
		return "responsabile dell'applicazione"
	case ChangeViaCAB:
		return "CAB"
	case ChangeViaRestrictedCAB:
		return "CAB ristretto"
	case ChangeViaExternal:
		return "sistema esterno"
	}
	return via
}

// Eventi del motore (engine.On/Emit) con cui il modulo «change» ascolta l'anagrafica senza che i due
// pacchetti si importino. L'id è quello della riga di changes.
const (
	// EventChange: il change è stato trovato o creato dall'anagrafica (rilascio, deploy, piano). Chi ascolta
	// gli dà il suo elemento con processo, se non l'ha ancora.
	EventChange = "devsecops.change"
	// EventChangeInProduction: un rilascio o un deploy riuscito in produzione porta questo change.
	EventChangeInProduction = "devsecops.change.in_production"
	// EventChangePlanned: un rilascio pianificato ha trovato o creato questo change. Chi ascolta dà al
	// change chi lo porta avanti (PlannedByOf dice chi ha pianificato e per quale applicazione).
	EventChangePlanned = "devsecops.change.planned"
)

type plannedKey struct{}

// PlannedBy dice chi ha pianificato il rilascio e per quale applicazione (vuota se è il rilascio di un asset).
type PlannedBy struct {
	Actor engine.Actor
	AppID string
}

// PlannedByOf legge dal contesto di EventChangePlanned chi ha pianificato.
func PlannedByOf(ctx context.Context) (PlannedBy, bool) {
	p, ok := ctx.Value(plannedKey{}).(PlannedBy)
	return p, ok
}
