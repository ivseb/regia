// Package suppliers raccoglie le query dei fornitori delegati: l'anagrafica, gli affidamenti di
// applicazioni con data di fine, il perimetro di chi lavora per un fornitore e gli incarichi di
// collaudo di sicurezza. Un fornitore è un'unità dell'albero di tipo «supplier», le sue persone ne sono
// membri e un affidamento è un incarico del ruolo «Fornitore» sull'applicazione, con titolare l'unità.
package suppliers

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/suppliers/internal/vendorsql"
)

// Row è un fornitore con i conteggi mostrati in elenco.
type Row struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Note        string    `json:"note"`
	Archived    bool      `json:"archived"`
	CreatedAt   time.Time `json:"created_at"`
	People      int       `json:"people"`
	ActiveApps  int       `json:"active_applications"`
	NextEndDate *string   `json:"next_end"`
}

// Person è una persona di un fornitore.
type Person struct {
	ID     string `json:"id"`
	Name   string `json:"display_name"`
	Email  string `json:"email"`
	Status string `json:"status"`
}

// Assignment è l'affidamento di un'applicazione a un fornitore, sempre con una data di fine.
type Assignment struct {
	ID         string     `json:"id"`
	SupplierID string     `json:"supplier_id"`
	Supplier   string     `json:"supplier"`
	AppID      string     `json:"application_id"`
	AppKey     string     `json:"application_key"`
	App        string     `json:"application"`
	StartsOn   string     `json:"starts_on"`
	EndsOn     string     `json:"ends_on"`
	Note       string     `json:"note"`
	GrantedBy  *string    `json:"granted_by"`
	CreatedAt  time.Time  `json:"created_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	RevokedBy  *string    `json:"revoked_by"`
	RevokeNote string     `json:"revoke_note"`
	State      string     `json:"state"` // active | scheduled | expired | revoked
}

// PortalApp è un'applicazione del perimetro con le vulnerabilità aperte, come la vede il portale.
type PortalApp struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	Title       string     `json:"title"`
	Criticality *string    `json:"criticality"`
	Team        *string    `json:"team"`
	EndsOn      string     `json:"ends_on"`
	Critical    int        `json:"critical"`
	High        int        `json:"high"`
	Medium      int        `json:"medium"`
	Low         int        `json:"low"`
	Overdue     int        `json:"overdue"`
	NextDue     *time.Time `json:"next_due"`
}

// rowOf converte un fornitore letto dal database; le tre letture hanno le stesse colonne.
func rowOf(r vendorsql.ListSuppliersRow) Row {
	return Row{ID: r.ID, Name: r.Name, Note: r.Note, Archived: r.Archived, CreatedAt: r.CreatedAt, People: int(r.People),
		ActiveApps: int(r.ActiveApps), NextEndDate: r.NextEndDate}
}

// assignmentOf converte un affidamento letto dal database; le quattro letture hanno le stesse colonne.
func assignmentOf(r vendorsql.AssignmentByIDRow) Assignment {
	return Assignment{ID: r.ID, SupplierID: r.SupplierID, Supplier: r.Supplier, AppID: r.ApplicationID, AppKey: r.ApplicationKey, App: r.Application,
		StartsOn: r.StartsOn, EndsOn: r.EndsOn, Note: r.Note, GrantedBy: r.GrantedBy, CreatedAt: r.CreatedAt, RevokedAt: r.RevokedAt,
		RevokedBy: r.RevokedBy, RevokeNote: r.RevokeNote, State: r.State}
}

// List elenca i fornitori, quelli attivi per primi.
func List(ctx context.Context, tx pgx.Tx) ([]Row, error) {
	rows, err := vendorsql.New(tx).ListSuppliers(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]Row, 0, len(rows))
	for _, r := range rows {
		items = append(items, rowOf(r))
	}
	return items, nil
}

// Create inserisce un fornitore; il nome duplicato restituisce l'errore del database (violazione di unicità).
func Create(ctx context.Context, tx pgx.Tx, name, note string) (string, error) {
	return vendorsql.New(tx).CreateSupplier(ctx, vendorsql.CreateSupplierParams{Name: name, Note: note})
}

// ByID legge un fornitore per identificativo.
func ByID(ctx context.Context, tx pgx.Tx, id string) (Row, error) {
	r, err := vendorsql.New(tx).SupplierByID(ctx, id)
	return rowOf(vendorsql.ListSuppliersRow(r)), err
}

// ByIDText legge un fornitore da un identificativo ricevuto come testo (percorso della richiesta).
func ByIDText(ctx context.Context, tx pgx.Tx, id string) (Row, error) {
	r, err := vendorsql.New(tx).SupplierByIDText(ctx, id)
	return rowOf(vendorsql.ListSuppliersRow(r)), err
}

// People elenca le persone del fornitore, quelle attive per primi.
func People(ctx context.Context, tx pgx.Tx, supplier string) ([]Person, error) {
	rows, err := vendorsql.New(tx).SupplierPeople(ctx, supplier)
	if err != nil {
		return nil, err
	}
	people := make([]Person, 0, len(rows))
	for _, r := range rows {
		people = append(people, Person{ID: r.ID, Name: r.DisplayName, Email: r.Email, Status: r.Status})
	}
	return people, nil
}

// AssignmentsOfSupplier elenca gli affidamenti di un fornitore, quelli in corso per primi.
func AssignmentsOfSupplier(ctx context.Context, tx pgx.Tx, supplier string) ([]Assignment, error) {
	rows, err := vendorsql.New(tx).AssignmentsOfSupplier(ctx, &supplier)
	if err != nil {
		return nil, err
	}
	out := make([]Assignment, 0, len(rows))
	for _, r := range rows {
		out = append(out, assignmentOf(vendorsql.AssignmentByIDRow(r)))
	}
	return out, nil
}

// AssignmentByID legge un affidamento; se non esiste la lista è vuota.
func AssignmentByID(ctx context.Context, tx pgx.Tx, id string) ([]Assignment, error) {
	rows, err := vendorsql.New(tx).AssignmentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Assignment, 0, len(rows))
	for _, r := range rows {
		out = append(out, assignmentOf(r))
	}
	return out, nil
}

// AssignmentsOfApplication elenca gli affidamenti di un'applicazione, indicata per identificativo o chiave.
func AssignmentsOfApplication(ctx context.Context, tx pgx.Tx, app string) ([]Assignment, error) {
	rows, err := vendorsql.New(tx).AssignmentsOfApplication(ctx, app)
	if err != nil {
		return nil, err
	}
	out := make([]Assignment, 0, len(rows))
	for _, r := range rows {
		out = append(out, assignmentOf(vendorsql.AssignmentByIDRow(r)))
	}
	return out, nil
}

// ActiveAssignments elenca gli affidamenti in corso di tutti i fornitori.
func ActiveAssignments(ctx context.Context, tx pgx.Tx) ([]Assignment, error) {
	rows, err := vendorsql.New(tx).ActiveAssignments(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Assignment, 0, len(rows))
	for _, r := range rows {
		out = append(out, assignmentOf(vendorsql.AssignmentByIDRow(r)))
	}
	return out, nil
}

// LockID blocca il fornitore per la modifica e ne restituisce l'identificativo.
func LockID(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	return vendorsql.New(tx).LockSupplier(ctx, id)
}

// Rename cambia il nome; un nome già usato restituisce la violazione di unicità del database.
func Rename(ctx context.Context, tx pgx.Tx, id, name string) error {
	return vendorsql.New(tx).RenameSupplier(ctx, vendorsql.RenameSupplierParams{ID: id, Name: name})
}

// SetNote cambia la nota del fornitore.
func SetNote(ctx context.Context, tx pgx.Tx, id, note string) error {
	return vendorsql.New(tx).SetSupplierNote(ctx, vendorsql.SetSupplierNoteParams{ID: id, Note: note})
}

// SetArchived archivia o riattiva il fornitore; da archiviato perde subito il perimetro, gli affidamenti restano nella storia.
func SetArchived(ctx context.Context, tx pgx.Tx, id string, archived bool) error {
	return vendorsql.New(tx).SetSupplierArchived(ctx, vendorsql.SetSupplierArchivedParams{ID: id, Archived: archived})
}

// IsArchived dice se il fornitore è archiviato.
func IsArchived(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	return vendorsql.New(tx).SupplierIsArchived(ctx, id)
}

// IDAndArchived restituisce identificativo e stato di archiviazione del fornitore.
func IDAndArchived(ctx context.Context, tx pgx.Tx, id string) (supplierID string, archived bool, err error) {
	r, err := vendorsql.New(tx).SupplierIDAndArchived(ctx, id)
	return r.ID, r.Archived, err
}

// ApplicationID risolve un'applicazione del catalogo da identificativo o chiave.
func ApplicationID(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	return vendorsql.New(tx).ResolveApplication(ctx, ref)
}

// Today restituisce la data di oggi secondo il database, lo stesso giorno che decide se un affidamento è in corso.
func Today(ctx context.Context, tx pgx.Tx) (string, error) {
	return vendorsql.New(tx).DatabaseToday(ctx)
}

// Assign crea l'affidamento; un affidamento già in corso restituisce la violazione di unicità.
func Assign(ctx context.Context, tx pgx.Tx, supplier, app string, starts, ends time.Time, note, grantedBy string) (string, error) {
	return vendorsql.New(tx).Assign(ctx, vendorsql.AssignParams{SupplierID: &supplier, ApplicationID: &app,
		StartsOn: starts.Format(time.DateOnly), EndsOn: ends.Format(time.DateOnly), Note: note, GrantedBy: grantedBy})
}

// Revoke revoca un affidamento ancora valido e ne restituisce fornitore e applicazione.
func Revoke(ctx context.Context, tx pgx.Tx, id, revokedBy, note string) (assignmentID, supplierID, appID string, err error) {
	r, err := vendorsql.New(tx).RevokeAssignment(ctx, vendorsql.RevokeAssignmentParams{ID: id, RevokedBy: revokedBy, Note: note})
	return r.ID, r.SupplierID, r.ApplicationID, err
}

// Perimeter elenca le applicazioni affidate alla persona del fornitore.
func Perimeter(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	return vendorsql.New(tx).Perimeter(ctx, memberID)
}

// SupplierNameOfMember restituisce il nome del fornitore della persona (nil se non ne ha).
func SupplierNameOfMember(ctx context.Context, tx pgx.Tx, memberID string) (*string, error) {
	name, err := vendorsql.New(tx).SupplierOfMember(ctx, memberID)
	if err != nil {
		return nil, err
	}
	return &name, nil
}

// PortalApps elenca le applicazioni del perimetro con le vulnerabilità aperte per gravità.
func PortalApps(ctx context.Context, tx pgx.Tx, memberID string) ([]PortalApp, error) {
	rows, err := vendorsql.New(tx).PortalApps(ctx, memberID)
	if err != nil {
		return nil, err
	}
	apps := make([]PortalApp, 0, len(rows))
	for _, r := range rows {
		apps = append(apps, PortalApp{ID: r.ID, Key: r.Key, Title: r.Title, Criticality: r.Criticality, Team: r.Team, EndsOn: r.EndsOn,
			Critical: int(r.Critical), High: int(r.High), Medium: int(r.Medium), Low: int(r.Low), Overdue: int(r.Overdue), NextDue: r.NextDue})
	}
	return apps, nil
}

// FindingsInPerimeter conta quante delle vulnerabilità indicate sono di applicazioni del perimetro.
func FindingsInPerimeter(ctx context.Context, tx pgx.Tx, memberID string, ids []string) (int, error) {
	n, err := vendorsql.New(tx).CountFindingsInPerimeter(ctx, vendorsql.CountFindingsInPerimeterParams{Ids: ids, MemberID: memberID})
	return int(n), err
}
