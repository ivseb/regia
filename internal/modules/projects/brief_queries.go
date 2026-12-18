package projects

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

// BriefMatch è un documento già importato che somiglia a quello in arrivo: l'impronta esatta, quella
// dell'estratto e la firma per il confronto approssimato.
type BriefMatch struct {
	ProjectID, Digest, Extract string
	Signature                  []int64
}

// BriefsMatching legge i documenti importati con la stessa impronta, lo stesso estratto o una firma che si
// sovrappone a quella indicata.
func BriefsMatching(ctx context.Context, tx pgx.Tx, digest, extract string, signature []int64) ([]BriefMatch, error) {
	rows, err := tx.Query(ctx, `select project_id::text,digest,extract_digest,signature from project_briefs
 where digest=$1 or extract_digest=$2 or signature && $3::bigint[]`, digest, extract, signature)
	if err != nil {
		return nil, err
	}
	var out []BriefMatch
	for rows.Next() {
		var m BriefMatch
		if err := rows.Scan(&m.ProjectID, &m.Digest, &m.Extract, &m.Signature); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, m)
	}
	rows.Close()
	return out, rows.Err()
}

// ProjectsOfOrigin dà i progetti che portano già quel riferimento di origine: nei documenti importati o come
// progetto nato da una richiesta di Demand con quella chiave.
func ProjectsOfOrigin(ctx context.Context, tx pgx.Tx, origin string) ([]string, error) {
	rows, err := tx.Query(ctx, `select project_id::text from project_briefs where upper(content->>'origin')=upper($1)
   union select pr.project_id::text from project_requests pr join elements e on e.id=pr.request_id and e.tenant_id=pr.tenant_id where e.ref=upper($1) and e.deleted_at is null`, origin)
	if err != nil {
		return nil, err
	}
	var out []string
	for rows.Next() {
		var pid string
		if err := rows.Scan(&pid); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, pid)
	}
	rows.Close()
	return out, rows.Err()
}

// ProjectTitle è un progetto con il suo titolo.
type ProjectTitle struct{ ID, Title string }

// LiveProjectTitles elenca i progetti non eliminati né in bozza, per riconoscere quelli nati prima dell'importatore.
func LiveProjectTitles(ctx context.Context, tx pgx.Tx) ([]ProjectTitle, error) {
	rows, err := tx.Query(ctx, `select e.id::text,e.title from ext_project p
 join elements e on e.id=p.element_id and e.tenant_id=p.tenant_id
 where e.deleted_at is null and not e.is_draft`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProjectTitle
	for rows.Next() {
		var p ProjectTitle
		if err := rows.Scan(&p.ID, &p.Title); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// LatestBrief dà la revisione più recente del documento importato del progetto e il suo contenuto in JSON;
// found è falso se il progetto non ha documenti.
func LatestBrief(ctx context.Context, tx pgx.Tx, projectID string) (revision int, content json.RawMessage, found bool, err error) {
	err = tx.QueryRow(ctx, `select revision,content from project_briefs where project_id=$1 order by revision desc limit 1`, projectID).Scan(&revision, &content)
	if err == pgx.ErrNoRows {
		return 0, nil, false, nil
	}
	return revision, content, err == nil, err
}

// LockBriefImport serializza, tra tutte le istanze dell'API, la decisione finale dell'importazione.
func LockBriefImport(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('project-brief:'||app_tenant()::text,0))`)
	return err
}

// SaveBrief registra una nuova revisione del documento importato del progetto.
func SaveBrief(ctx context.Context, tx pgx.Tx, projectID string, revision int, digest, extract string, signature []int64, content []byte, createdBy string) error {
	_, err := tx.Exec(ctx, `insert into project_briefs(tenant_id,project_id,revision,digest,extract_digest,signature,content,created_by)
 values(app_tenant(),$1,$2,$3,$4,$5,$6,$7)`, projectID, revision, digest, extract, signature, content, createdBy)
	return err
}

// ProjectHasRequirementText dice se il progetto ha già un requisito con quel testo (senza badare a maiuscole e spazi ai bordi).
func ProjectHasRequirementText(ctx context.Context, tx pgx.Tx, projectID, text string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `select exists(select 1 from ext_requirement x join elements e on e.id=x.element_id and e.tenant_id=x.tenant_id where x.project_id=$1 and e.deleted_at is null and lower(trim(e.body_text))=lower(trim($2)))`, projectID, text).Scan(&exists)
	return exists, err
}

// ProjectHasWorkPackageFor dice se il progetto ha già un work package per quell'applicazione.
func ProjectHasWorkPackageFor(ctx context.Context, tx pgx.Tx, projectID, applicationID string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `select exists(select 1 from ext_work_package w join elements e on e.id=w.element_id and e.tenant_id=w.tenant_id where w.project_id=$1 and w.application_id=$2 and e.deleted_at is null)`, projectID, applicationID).Scan(&exists)
	return exists, err
}

// BriefRevision è una revisione del documento importato, con chi l'ha caricata e quando.
type BriefRevision struct {
	Revision int
	When     time.Time
	Who      string
	Content  json.RawMessage
}

// BriefHistory elenca le ultime 25 revisioni del documento importato del progetto, dalla più recente.
func BriefHistory(ctx context.Context, tx pgx.Tx, projectID string) ([]BriefRevision, error) {
	rows, err := tx.Query(ctx, `select b.revision,b.created_at,coalesce(m.display_name,''),b.content
   from project_briefs b left join members m on m.tenant_id=b.tenant_id and m.id=b.created_by
   where project_id=$1 order by revision desc limit 25`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BriefRevision
	for rows.Next() {
		var r BriefRevision
		if err := rows.Scan(&r.Revision, &r.When, &r.Who, &r.Content); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
