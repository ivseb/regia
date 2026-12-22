package devsecops

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/plansql"
	"regia/internal/platform/sqlval"
)

// Collegare un change a una richiesta.
//
// Prima lo faceva solo l'amministratore del DevSecOps, in configurazione, scrivendo la chiave
// della richiesta, e solo per i change recenti. Ora lo fa anche chi lavora sulla richiesta
// (demand manager, PM, PMO), dalla certificazione del change o dalla pagina del rilascio, con un
// selettore. Il numero e il titolo del change restano all'amministratore.

// changeLinkRoles: i ruoli sulla richiesta che permettono di collegarle o staccarle un change.
var changeLinkRoles = []string{"demand_manager", "project_manager", "pmo"}

// managesRequest dice se l'attore lavora sulla richiesta con uno dei ruoli che collegano i change.
func managesRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) (bool, error) {
	if requestID == "" || actor.MemberID == "" {
		return false, nil
	}
	return engine.HasRole(ctx, tx, requestID, actor.MemberID, changeLinkRoles)
}

// managesAnyRequest dice se l'attore ha uno dei ruoli su almeno una richiesta: serve a mostrare
// «Collega a una richiesta» su un change ancora senza richiesta.
func managesAnyRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor) (bool, error) {
	if actor.MemberID == "" {
		return false, nil
	}
	return plansql.New(tx).ManagesAnyRequest(ctx, plansql.ManagesAnyRequestParams{MemberID: actor.MemberID, RoleKeys: changeLinkRoles})
}

// canLinkChange dice se l'attore può collegare il change a una richiesta (o cambiarla): serve il
// ruolo sulla richiesta già collegata; senza richiesta basta averlo su una qualsiasi, e il server
// controlla poi anche quella scelta.
func canLinkChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, currentRequestID string) (bool, error) {
	// Il release manager collega il change del rilascio a una richiesta.
	if CanManageReleases(actor) {
		return true, nil
	}
	if !actor.Has(PermRead) {
		return false, nil
	}
	if currentRequestID != "" {
		return managesRequest(ctx, tx, actor, currentRequestID)
	}
	return managesAnyRequest(ctx, tx, actor)
}

// changeRequestID restituisce la richiesta collegata al change (vuoto se non c'è).
func changeRequestID(ctx context.Context, tx pgx.Tx, changeID string) (string, error) {
	req, err := plansql.New(tx).ChangeRequestID(ctx, changeID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", engine.ErrNotFound
		}
		return "", err
	}
	return sqlval.Deref(req), nil
}

// findChangeID trova il change dall'id, dal numero o da un suo alias.
func findChangeID(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	id, err := plansql.New(tx).FindChangeID(ctx, plansql.FindChangeIDParams{Ref: ref, Number: normChange(ref)})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.ErrNotFound
	}
	return id, err
}

// CanLinkChangeRequest: l'attore può collegare il change (riga dell'anagrafica) a una richiesta o cambiarla.
// Lo usa la scheda del change per mostrare il comando; il server lo ricontrolla al salvataggio.
func CanLinkChangeRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, changeID string) (bool, error) {
	cur, err := changeRequestID(ctx, tx, changeID)
	if err != nil {
		return false, err
	}
	return canLinkChange(ctx, tx, actor, cur)
}
