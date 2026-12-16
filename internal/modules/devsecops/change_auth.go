package devsecops

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Autorizzazione del change (ondata 3). Il gate «change approvato» accetta un change autorizzato in
// Regia anche senza richiesta di demand: correttivi ed emergenze non passano più solo con un override.
// L'autorizzazione la scrivono il processo del change (responsabile, CAB, CAB ristretto) e i modelli
// standard; non c'è un'API che la segni a mano.

// Vie dell'autorizzazione di un change.
const (
	ChangeViaStandard     = "standard"      // modello standard approvato dal CAB
	ChangeViaResponsabile = "responsabile"  // responsabile dell'applicazione
	ChangeViaCAB          = "cab"           // CAB in seduta
	ChangeViaCABRistretto = "cab_ristretto" // CAB ristretto, per le emergenze
	ChangeViaEsterno      = "esterno"       // sistema esterno (connettore ITSM)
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

const changeAuthCols = `scope_review,scope_revision,id::text, number, element_id::text, request_element_id::text, authorized_at, authorized_by::text,
	coalesce(authorized_via, ''), coalesce(authorization_ref, '')`

func scanChangeAuth(row pgx.Row) (*ChangeAuth, error) {
	var c ChangeAuth
	err := row.Scan(&c.Review, &c.Revision, &c.ID, &c.Number, &c.ElementID, &c.RequestID, &c.AuthorizedAt, &c.AuthorizedBy, &c.Via, &c.Ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ChangeAuthorization cerca un change per numero o alias (anche senza richiesta): nil se non c'è.
func ChangeAuthorization(ctx context.Context, tx pgx.Tx, number string) (*ChangeAuth, error) {
	n := normChange(number)
	if n == "" {
		return nil, nil
	}
	return scanChangeAuth(tx.QueryRow(ctx, `select `+changeAuthCols+` from changes
		where kind = 'change' and (number = $1 or $1 = any(aliases)) order by number = $1 desc limit 1`, n))
}

// ChangeAuthorizationByElement cerca il change di un elemento: nil se l'elemento non ne ha uno.
func ChangeAuthorizationByElement(ctx context.Context, tx pgx.Tx, elementID string) (*ChangeAuth, error) {
	return scanChangeAuth(tx.QueryRow(ctx, `select `+changeAuthCols+` from changes where element_id = $1`, elementID))
}

// SetChangeAuthorized segna il change autorizzato (via, chi, riferimento: modello o decisione).
// Idempotente: una seconda chiamata con la stessa via e lo stesso riferimento non cambia nulla.
func SetChangeAuthorized(ctx context.Context, tx pgx.Tx, actor engine.Actor, changeID, via, ref string) error {
	switch via {
	case ChangeViaStandard, ChangeViaResponsabile, ChangeViaCAB, ChangeViaCABRistretto, ChangeViaEsterno:
	default:
		return engine.InvalidValue("authorized_via", "via di autorizzazione sconosciuta: %s", via)
	}
	ref = clip(ref, 200)
	var by *string
	if actor.MemberID != "" {
		by = &actor.MemberID
	}
	tag, err := tx.Exec(ctx, `update changes set authorized_at = now(), authorized_by = $2, authorized_via = $3,
		authorization_ref = nullif($4, ''), updated_at = now()
		where id = $1 and (authorized_at is null or authorized_via is distinct from $3 or coalesce(authorization_ref, '') <> $4)`,
		changeID, by, via, ref)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return auditEvent(ctx, tx, actor, "devsecops.change.authorized", "change", changeID, map[string]any{"via": via, "ref": ref})
}

// ClearChangeAuthorized toglie l'autorizzazione (change respinto, annullato o revocato).
func ClearChangeAuthorized(ctx context.Context, tx pgx.Tx, actor engine.Actor, changeID, reason string) error {
	tag, err := tx.Exec(ctx, `update changes set authorized_at = null, authorized_by = null, authorized_via = null,
		authorization_ref = null, updated_at = now() where id = $1 and authorized_at is not null`, changeID)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return auditEvent(ctx, tx, actor, "devsecops.change.revoked", "change", changeID, map[string]any{"reason": clip(reason, 500)})
}

// changeViaLabel è la via di autorizzazione in parole.
func changeViaLabel(via string) string {
	switch via {
	case ChangeViaStandard:
		return "modello standard"
	case ChangeViaResponsabile:
		return "responsabile dell'applicazione"
	case ChangeViaCAB:
		return "CAB"
	case ChangeViaCABRistretto:
		return "CAB ristretto"
	case ChangeViaEsterno:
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
	// EventChangePlanned: un rilascio pianificato ha trovato o creato questo change (L24). Chi ascolta dà al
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
