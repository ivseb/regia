package tenant

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
	"regia/internal/platform/tenant/internal/tenantsql"
)

// DeleteLimit è il tempo massimo per eliminare un'organizzazione: una piena di anni di lavoro ci mette più delle
// normali istruzioni, che il database ferma dopo pochi secondi.
const DeleteLimit = 10 * time.Minute

// ErrNotSuspended: si elimina solo un'organizzazione già sospesa, dove non lavora più nessuno.
var ErrNotSuspended = errors.New("l'organizzazione va prima sospesa")

// ErrConfirmMismatch: l'identificativo scritto per conferma non è quello dell'organizzazione.
var ErrConfirmMismatch = errors.New("l'identificativo scritto non corrisponde")

// Deletion è la traccia di un'organizzazione eliminata: resta fuori da ogni organizzazione, perché il registro di
// quella eliminata va via con lei.
type Deletion struct {
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	Members   int       `json:"members"`
	DeletedAt time.Time `json:"deleted_at"`
	DeletedBy string    `json:"deleted_by"`
}

// Delete elimina per sempre un'organizzazione sospesa con tutto ciò che contiene; gli account restano, con le altre
// organizzazioni di cui fanno parte. confirm è l'identificativo riscritto da chi elimina. L'ordine delle tabelle lo
// decide il database (purge_tenant): o va via tutto, o non cambia niente.
func Delete(ctx context.Context, d *db.DB, tenantID, confirm string, by Actor) (Deletion, error) {
	var out Deletion
	if !uuidRe.MatchString(tenantID) {
		return out, ErrNotFound
	}
	err := pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
		q := tenantsql.New(tx)
		current, err := q.LockTenantForDelete(ctx, tenantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if current.Status == "active" {
			return ErrNotSuspended
		}
		if confirm != current.Slug {
			return ErrConfirmMismatch
		}
		if err := q.AllowLongDelete(ctx, strconv.FormatInt(DeleteLimit.Milliseconds(), 10)); err != nil {
			return err
		}
		if err := q.SetTenantStatus(ctx, tenantsql.SetTenantStatusParams{Status: "offboarding", ID: tenantID}); err != nil {
			return err
		}
		if err := q.DeleteTenant(ctx, tenantID); err != nil {
			return err
		}
		out = Deletion{Slug: current.Slug, Name: current.Name, Members: int(current.Members)}
		return q.InsertTenantDeletion(ctx, tenantsql.InsertTenantDeletionParams{FormerID: tenantID, Slug: current.Slug, Name: current.Name,
			Members: current.Members, DeletedBy: by.AccountID})
	})
	return out, err
}

// Deletions elenca le organizzazioni eliminate dall'istanza, dalla più recente.
func Deletions(ctx context.Context, d *db.DB) ([]Deletion, error) {
	rows, err := tenantsql.New(d.Owner).ListTenantDeletions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Deletion, len(rows))
	for i, r := range rows {
		out[i] = Deletion{Slug: r.Slug, Name: r.Name, Members: int(r.Members), DeletedAt: r.DeletedAt.Time, DeletedBy: r.DeletedBy}
	}
	return out, nil
}
