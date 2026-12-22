package suppliers

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/suppliers/internal/vendorsql"
)

// Il lavoro che un fornitore può vedere e modificare: solo le story e i difetti collegati («collegato a»)
// a un'applicazione del suo perimetro, e non riservate a chi non è lui. Il perimetro (perimeter_apps) vale solo per gli affidamenti
// attivi oggi, quindi alla scadenza queste query smettono di restituire righe senza alcun job.

// PortalWorkTypes sono i tipi di elemento che il portale del fornitore ammette.
var PortalWorkTypes = []string{"story", "bug"}

// PortalWork è una riga dell'elenco del lavoro nel portale: dell'assegnatario si dà solo il nome.
type PortalWork struct {
	ID            string    `json:"id"`
	Key           string    `json:"key"`
	Type          string    `json:"type"`
	TypeName      string    `json:"type_name"`
	Title         string    `json:"title"`
	State         string    `json:"state"`
	StateCategory string    `json:"state_category"`
	Assignee      *string   `json:"assignee"`
	AppKey        string    `json:"application_key"`
	AppTitle      string    `json:"application_title"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// PortalWorkItems elenca le story e i difetti delle applicazioni affidate, i più recenti per primi.
func PortalWorkItems(ctx context.Context, tx pgx.Tx, memberID string) ([]PortalWork, error) {
	rows, err := vendorsql.New(tx).PortalWorkItems(ctx, vendorsql.PortalWorkItemsParams{MemberID: memberID, Types: PortalWorkTypes})
	if err != nil {
		return nil, err
	}
	out := make([]PortalWork, 0, len(rows))
	for _, r := range rows {
		out = append(out, PortalWork{ID: r.ID, Key: r.Key, Type: r.Type, TypeName: r.TypeName, Title: r.Title, State: r.State,
			StateCategory: r.StateCategory, Assignee: r.Assignee, AppKey: r.ApplicationKey, AppTitle: r.ApplicationTitle, UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

// PortalWorkID risolve la chiave o l'id di una story o un difetto dell'applicazione affidata. Se l'elemento
// non è nel perimetro risponde pgx.ErrNoRows, come se non esistesse.
func PortalWorkID(ctx context.Context, tx pgx.Tx, memberID, ref string) (id, appKey, appTitle string, err error) {
	r, err := vendorsql.New(tx).PortalWorkRef(ctx, vendorsql.PortalWorkRefParams{MemberID: memberID, Types: PortalWorkTypes, Ref: ref})
	return r.ID, r.ApplicationKey, r.ApplicationTitle, err
}

// CreateSpace dice dove nasce un nuovo difetto dell'applicazione: lo spazio del team proprietario, se c'è, e
// altrimenti quello dove vive già più lavoro collegato all'applicazione. L'applicazione deve essere del perimetro.
func CreateSpace(ctx context.Context, tx pgx.Tx, memberID, appRef string) (appID, spaceKey string, err error) {
	r, err := vendorsql.New(tx).PortalCreateSpace(ctx, vendorsql.PortalCreateSpaceParams{MemberID: memberID, AppRef: appRef, Types: PortalWorkTypes})
	return r.ID, r.SpaceKey, err
}

// LinkToApp collega un elemento a un'applicazione con la relazione «collegato a».
func LinkToApp(ctx context.Context, tx pgx.Tx, elementID, appID, createdBy string) error {
	return vendorsql.New(tx).LinkToApplication(ctx, vendorsql.LinkToApplicationParams{ElementID: elementID, ApplicationID: appID, CreatedBy: createdBy})
}

// ErrNoWorkSpace: l'applicazione non ha ancora uno spazio di lavoro dove creare difetti.
var ErrNoWorkSpace = errors.New("application has no work space")

// MemberName è il nome da mostrare di una persona: l'unico dato personale che il portale dà.
func MemberName(ctx context.Context, tx pgx.Tx, memberID string) (name *string, err error) {
	n, err := vendorsql.New(tx).PortalMemberName(ctx, memberID)
	if err != nil {
		return nil, err
	}
	return &n, nil
}
