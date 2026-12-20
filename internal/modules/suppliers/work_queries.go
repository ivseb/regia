package suppliers

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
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

const workItemsFrom = `
	from relations r
	join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'relates'
	join elements e on e.tenant_id = r.tenant_id and e.deleted_at is null
	     and (e.id = r.source_id or e.id = r.target_id) and conf_can_see(e.confidential_root_id, $1::uuid)
	join elements ap on ap.tenant_id = r.tenant_id and ap.deleted_at is null
	     and ap.id = case when e.id = r.source_id then r.target_id else r.source_id end
	     and ap.id in (select perimeter_apps($1::uuid))
	join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = any($2::text[])
	left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
	left join members m on m.tenant_id = e.tenant_id and m.id = e.assignee_id`

// PortalWorkItems elenca le story e i difetti delle applicazioni affidate, i più recenti per primi.
func PortalWorkItems(ctx context.Context, tx pgx.Tx, memberID string) ([]PortalWork, error) {
	rows, err := tx.Query(ctx, `select e.id::text, coalesce(e.ref, ''), t.key, t.name, e.title, coalesce(o.name, ''), coalesce(o.category, ''),
			m.display_name, coalesce(ap.ref, ''), ap.title, e.updated_at`+workItemsFrom+`
		order by e.updated_at desc, e.id limit 500`, memberID, PortalWorkTypes)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (PortalWork, error) {
		var w PortalWork
		err := r.Scan(&w.ID, &w.Key, &w.Type, &w.TypeName, &w.Title, &w.State, &w.StateCategory, &w.Assignee, &w.AppKey, &w.AppTitle, &w.UpdatedAt)
		return w, err
	})
	if out == nil {
		out = []PortalWork{}
	}
	return out, err
}

// PortalWorkID risolve la chiave o l'id di una story o un difetto dell'applicazione affidata. Se l'elemento
// non è nel perimetro risponde pgx.ErrNoRows, come se non esistesse.
func PortalWorkID(ctx context.Context, tx pgx.Tx, memberID, ref string) (id, appKey, appTitle string, err error) {
	err = tx.QueryRow(ctx, `select e.id::text, coalesce(ap.ref, ''), ap.title`+workItemsFrom+`
		where e.ref = $3 or e.id::text = $3 limit 1`, memberID, PortalWorkTypes, ref).Scan(&id, &appKey, &appTitle)
	return
}

// CreateSpace dice dove nasce un nuovo difetto dell'applicazione: lo spazio del team proprietario, se c'è, e
// altrimenti quello dove vive già più lavoro collegato all'applicazione. L'applicazione deve essere del perimetro.
func CreateSpace(ctx context.Context, tx pgx.Tx, memberID, appRef string) (appID, spaceKey string, err error) {
	err = tx.QueryRow(ctx, `select ap.id::text, coalesce(
			(select s.key from ext_application a join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
			   join spaces s on s.tenant_id = t.tenant_id and s.id = t.space_id
			  where a.tenant_id = ap.tenant_id and a.element_id = ap.id),
			(select s.key from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'relates'
			   join elements e on e.tenant_id = r.tenant_id and e.deleted_at is null and e.id = case when r.source_id = ap.id then r.target_id else r.source_id end
			   join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id and et.key = any($3::text[])
			   join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
			  where (r.source_id = ap.id or r.target_id = ap.id)
			  group by s.key order by count(*) desc, s.key limit 1), '')
		from elements ap
		where ap.deleted_at is null and ap.id in (select perimeter_apps($1::uuid)) and (ap.ref = $2 or ap.id::text = $2)`,
		memberID, appRef, PortalWorkTypes).Scan(&appID, &spaceKey)
	return
}

// LinkToApp collega un elemento a un'applicazione con la relazione «collegato a».
func LinkToApp(ctx context.Context, tx pgx.Tx, elementID, appID, createdBy string) error {
	_, err := tx.Exec(ctx, `insert into relations (tenant_id, type_id, source_id, target_id, created_by)
		select app_tenant(), rt.id, $1::uuid, $2::uuid, $3::uuid from relation_types rt where rt.key = 'relates'`, elementID, appID, createdBy)
	return err
}

// ErrNoWorkSpace: l'applicazione non ha ancora uno spazio di lavoro dove creare difetti.
var ErrNoWorkSpace = errors.New("application has no work space")

// MemberName è il nome da mostrare di una persona: l'unico dato personale che il portale dà.
func MemberName(ctx context.Context, tx pgx.Tx, memberID string) (name *string, err error) {
	err = tx.QueryRow(ctx, "select display_name from members where id = $1::uuid", memberID).Scan(&name)
	return
}
