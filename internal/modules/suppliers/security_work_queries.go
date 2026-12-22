package suppliers

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/suppliers/internal/vendorsql"
)

// WorkOption è una voce da scegliere (persona o cambiamento) nel conferimento di un incarico.
type WorkOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// WorkItem è un incarico di collaudo come lo vede il fornitore.
type WorkItem struct {
	ID          string     `json:"id"`
	Scope       string     `json:"scope"`
	Materials   string     `json:"materials"`
	ExpiresAt   time.Time  `json:"expires_at"`
	TakenAt     *time.Time `json:"taken_at"`
	SubmittedAt *time.Time `json:"submitted_at"`
	Report      string     `json:"report"`
}

// InternalWork è un incarico come lo vede chi lo ha conferito.
type InternalWork struct {
	WorkItem
	Person     string     `json:"person"`
	Change     string     `json:"change"`
	Test       string     `json:"test"`
	ApprovedAt *time.Time `json:"approved_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	Approver   string     `json:"approver"`
	Active     bool       `json:"active"`
	OtherID    string     `json:"-"`
}

// internalWorkOf converte un incarico letto per chi lo ha conferito; i due elenchi hanno le stesse colonne.
func internalWorkOf(r vendorsql.WorkOfTestRow) InternalWork {
	return InternalWork{
		WorkItem: WorkItem{ID: r.ID, Scope: r.Scope, Materials: r.Materials, ExpiresAt: r.ExpiresAt, TakenAt: r.TakenAt, SubmittedAt: r.SubmittedAt, Report: r.Report},
		Person:   r.Person, Change: r.Change, Test: r.Test, ApprovedAt: r.ApprovedAt, RevokedAt: r.RevokedAt, Approver: r.Approver, Active: r.Active, OtherID: r.OtherID,
	}
}

// WorkRecords elenca gli incarichi di un collaudo, o gli incarichi approvati di un cambiamento.
func WorkRecords(ctx context.Context, tx pgx.Tx, id string, atChange bool) ([]InternalWork, error) {
	q := vendorsql.New(tx)
	var rows []vendorsql.WorkOfTestRow
	if atChange {
		list, err := q.WorkOfChange(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, r := range list {
			rows = append(rows, vendorsql.WorkOfTestRow(r))
		}
	} else {
		var err error
		if rows, err = q.WorkOfTest(ctx, id); err != nil {
			return nil, err
		}
	}
	out := make([]InternalWork, 0, len(rows))
	for _, r := range rows {
		out = append(out, internalWorkOf(r))
	}
	return out, nil
}

// ActivePeople elenca le persone dei fornitori a cui si può conferire un incarico.
func ActivePeople(ctx context.Context, tx pgx.Tx) ([]WorkOption, error) {
	rows, err := vendorsql.New(tx).ActivePeople(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]WorkOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, WorkOption(r))
	}
	return out, nil
}

// LinkedChanges elenca i cambiamenti collegati al collaudo a cui si può ancora conferire un incarico.
func LinkedChanges(ctx context.Context, tx pgx.Tx, test string) ([]WorkOption, error) {
	rows, err := vendorsql.New(tx).LinkedChanges(ctx, test)
	if err != nil {
		return nil, err
	}
	out := make([]WorkOption, 0, len(rows))
	for _, r := range rows {
		out = append(out, WorkOption(r))
	}
	return out, nil
}

// LockSecurityTest serializza anche il doppio invio della scheda del collaudo.
func LockSecurityTest(ctx context.Context, tx pgx.Tx, test string) error {
	return vendorsql.New(tx).LockSecurityTest(ctx, test)
}

// CreateWork conferisce l'incarico; senza righe (pgx.ErrNoRows) la persona o il cambiamento non sono ammessi o l'incarico c'è già.
func CreateWork(ctx context.Context, tx pgx.Tx, member, test, change, scope, materials string, expires time.Time, createdBy string) (string, error) {
	return vendorsql.New(tx).CreateWork(ctx, vendorsql.CreateWorkParams{MemberID: member, TestID: test, ChangeID: change, Scope: scope,
		Materials: materials, ExpiresAt: expires, CreatedBy: createdBy})
}

// LockWorkChange blocca l'incarico del collaudo e ne restituisce il cambiamento.
func LockWorkChange(ctx context.Context, tx pgx.Tx, id, test string) (string, error) {
	return vendorsql.New(tx).LockWorkChange(ctx, vendorsql.LockWorkChangeParams{ID: id, TestID: test})
}

// ReviewWork approva (approve) o revoca un incarico ancora aperto; restituisce le righe toccate.
func ReviewWork(ctx context.Context, tx pgx.Tx, id, test, member string, approve bool) (int64, error) {
	q := vendorsql.New(tx)
	if approve {
		return q.ApproveWork(ctx, vendorsql.ApproveWorkParams{ID: id, TestID: test, MemberID: member})
	}
	return q.RevokeWork(ctx, vendorsql.RevokeWorkParams{ID: id, TestID: test, MemberID: member})
}

// ExternalWork elenca gli incarichi attivi della persona del fornitore.
func ExternalWork(ctx context.Context, tx pgx.Tx, member string) ([]WorkItem, error) {
	rows, err := vendorsql.New(tx).ExternalWork(ctx, member)
	if err != nil {
		return nil, err
	}
	out := make([]WorkItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, WorkItem(r))
	}
	return out, nil
}

// TakeWork prende in carico l'incarico; restituisce il collaudo (pgx.ErrNoRows se non è disponibile).
func TakeWork(ctx context.Context, tx pgx.Tx, member, id string) (string, error) {
	return vendorsql.New(tx).TakeWork(ctx, vendorsql.TakeWorkParams{MemberID: member, ID: id})
}

// ReturnWork consegna il rapporto dell'incarico preso in carico; restituisce il collaudo.
func ReturnWork(ctx context.Context, tx pgx.Tx, member, id, report string) (string, error) {
	return vendorsql.New(tx).ReturnWork(ctx, vendorsql.ReturnWorkParams{MemberID: member, ID: id, Report: report})
}
