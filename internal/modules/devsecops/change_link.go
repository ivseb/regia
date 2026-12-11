package devsecops

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Collegare un change a una richiesta (verifica di usabilità, G22).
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
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from stakeholders sh
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id and e.deleted_at is null
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
		where r.key = any($2) and (sh.member_id = $1 or sh.group_id in (select member_groups($1))))`,
		actor.MemberID, changeLinkRoles).Scan(&ok)
	return ok, err
}

// canLinkChange dice se l'attore può collegare il change a una richiesta (o cambiarla): serve il
// ruolo sulla richiesta già collegata; senza richiesta basta averlo su una qualsiasi, e il server
// controlla poi anche quella scelta.
func canLinkChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, currentRequestID string) (bool, error) {
	// Il release manager collega il change del rilascio a una richiesta (verifica per compiti).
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
	var req *string
	if err := tx.QueryRow(ctx, "select request_element_id::text from changes where id::text = $1", changeID).Scan(&req); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", engine.ErrNotFound
		}
		return "", err
	}
	if req == nil {
		return "", nil
	}
	return *req, nil
}

// findChangeID trova il change dall'id, dal numero o da un suo alias.
func findChangeID(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `select id::text from changes where id::text = $1 or number = $2 or $2 = any(aliases)
		order by (id::text = $1) desc, (number = $2) desc limit 1`, ref, normChange(ref)).Scan(&id)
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
