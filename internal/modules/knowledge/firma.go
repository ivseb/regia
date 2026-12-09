package knowledge

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// La versione da approvare, letta dal passo (G8, accettazione): chi è assegnato a un passo di revisione o di
// approvazione di un documento controllato legge solo la versione che deve decidere, anche se non legge lo spazio
// (di solito la referente di business ha il solo ruolo «Richiedente»). Chi chiama ha già verificato con
// approval.StepRequest che l'attore possa vedere la richiesta.

// PageToSign è la versione di un documento che aspetta una decisione.
type PageToSign struct {
	Key       string    `json:"key"`
	Title     string    `json:"title"`
	Space     string    `json:"space"`
	Version   int       `json:"version"`
	Author    string    `json:"author"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
	Body      string    `json:"body"` // Markdown
	Stage     string    `json:"stage"`
}

// PageForApproval restituisce la versione corrente della pagina a cui si riferisce la richiesta di approvazione.
func (s *Service) PageForApproval(ctx context.Context, tx pgx.Tx, requestID string) (*PageToSign, error) {
	var p PageToSign
	var raw []byte
	err := tx.QueryRow(ctx, `select e.ref, v.title, sp.key, v.version, coalesce(a.display_name, ''), v.note, v.created_at, v.body, rq.stage
		from approval_requests rq
		join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id and e.deleted_at is null
			and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id and et.key = $2
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		join kb_pages k on k.tenant_id = e.tenant_id and k.element_id = e.id
		join page_versions v on v.tenant_id = e.tenant_id and v.element_id = e.id and v.version = k.version
		left join members a on a.tenant_id = v.tenant_id and a.id = v.author_id
		where rq.id::text = $1`, requestID, TypePage).
		Scan(&p.Key, &p.Title, &p.Space, &p.Version, &p.Author, &p.Note, &p.CreatedAt, &raw, &p.Stage)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Body = readBody(raw).MD
	return &p, nil
}
