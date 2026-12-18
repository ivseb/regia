package discovery

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Publication è l'ultima pubblicazione di una proposta come richiesta di demand.
type Publication struct {
	ID          string
	Version     int
	Request     string
	Fingerprint string
}

// LinkDecision è l'esito di un cancello di una richiesta nata da una proposta.
type LinkDecision struct {
	Version  int    `json:"version"`
	Decision string `json:"decision"`
	Matches  bool   `json:"matches"`
	Open     bool   `json:"open"`
}

// LatestPublications elenca l'ultima pubblicazione di ogni proposta.
func LatestPublications(ctx context.Context, tx pgx.Tx, id string) ([]Publication, error) {
	rows, err := tx.Query(ctx, `select distinct on(candidate_id) candidate_id::text,version,request_id::text,fingerprint from discovery_publications where discovery_id=$1 order by candidate_id,version desc`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Publication])
}

// RequestDecisions elenca gli esiti dei cancelli della richiesta, dal più recente.
func RequestDecisions(ctx context.Context, tx pgx.Tx, request string) ([]LinkDecision, error) {
	rows, err := tx.Query(ctx, `select coalesce(g.version,0),a.status,coalesce(g.unchanged,false),exists(select from approval_conditions c where c.request_id=a.id and c.tenant_id=a.tenant_id and c.status='open') from approval_requests a left join discovery_gates g on g.tenant_id=a.tenant_id and g.approval_id=a.id where a.element_id=$1 and a.subject='stage_gate' order by a.requested_at desc,a.id desc limit 25`, request)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[LinkDecision])
}

// ProjectIDOfRequest restituisce il progetto nato dalla richiesta; senza progetto restituisce pgx.ErrNoRows.
func ProjectIDOfRequest(ctx context.Context, tx pgx.Tx, request string) (string, error) {
	var pid string
	err := tx.QueryRow(ctx, `select project_id::text from project_requests where request_id=$1`, request).Scan(&pid)
	return pid, err
}

// TransferExists dice se il contenuto è già stato trasferito nel progetto.
func TransferExists(ctx context.Context, tx pgx.Tx, request, project string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists(select from discovery_transfers where request_id=$1 and project_id=$2)`, request, project).Scan(&ok)
	return ok, err
}

// CandidateRecord legge una proposta (l'ultima versione, o quella indicata se diversa da zero).
func CandidateRecord(ctx context.Context, tx pgx.Tx, discovery, id string, version int) (Record, error) {
	rows, err := tx.Query(ctx, recordQuery+`and n.kind='candidate' and n.id=$2 and ($3::int=0 or n.version=$3) order by n.version desc limit 1`, discovery, id, version)
	if err != nil {
		return Record{}, err
	}
	return pgx.CollectOneRow(rows, pgx.RowToStructByPos[Record])
}

// LastPublication legge l'ultima pubblicazione di una proposta; senza pubblicazioni restituisce pgx.ErrNoRows.
func LastPublication(ctx context.Context, tx pgx.Tx, discovery, candidate string) (Publication, error) {
	var prev Publication
	err := tx.QueryRow(ctx, `select version,request_id::text,fingerprint from discovery_publications where discovery_id=$1 and candidate_id=$2 order by version desc limit 1`, discovery, candidate).Scan(&prev.Version, &prev.Request, &prev.Fingerprint)
	return prev, err
}

// LockElement blocca un elemento fino alla fine della transazione.
func LockElement(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `select id from elements where id=$1 for update`, id)
	return err
}

// LockElements blocca due elementi sempre nello stesso ordine, per evitare stalli.
func LockElements(ctx context.Context, tx pgx.Tx, a, b string) error {
	_, err := tx.Exec(ctx, `select id from elements where id in($1,$2) order by id for update`, a, b)
	return err
}

// RequestBlocked dice se la richiesta ha già un progetto o un cancello che non ammette più modifiche.
func RequestBlocked(ctx context.Context, tx pgx.Tx, request string) (bool, error) {
	var blocked bool
	err := tx.QueryRow(ctx, `select exists(select from project_requests where request_id=$1) or coalesce((select status not in('deferred','cancelled') from approval_requests where element_id=$1 and subject='stage_gate' order by requested_at desc,id desc limit 1),false)`, request).Scan(&blocked)
	return blocked, err
}

// InsertPublication registra la pubblicazione di una versione della proposta.
func InsertPublication(ctx context.Context, tx pgx.Tx, discovery, candidate string, version int, request string, requestVersion int, fingerprint string) error {
	_, err := tx.Exec(ctx, `insert into discovery_publications(discovery_id,candidate_id,version,request_id,request_version,fingerprint) values($1,$2,$3,$4,$5,$6)`, discovery, candidate, version, request, requestVersion, fingerprint)
	return err
}

// LockProjectBriefs serializza le scritture dei documenti di sintesi dei progetti dell'organizzazione.
func LockProjectBriefs(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('project-brief:'||app_tenant()::text,0))`)
	return err
}

// BriefOwner trova il progetto che ha già un documento con la stessa impronta.
func BriefOwner(ctx context.Context, tx pgx.Tx, digest, extract string) (string, error) {
	var known string
	err := tx.QueryRow(ctx, `select project_id::text from project_briefs where digest=$1 or extract_digest=$2 order by revision desc limit 1`, digest, extract).Scan(&known)
	return known, err
}

// InsertBrief aggiunge una revisione del documento di sintesi del progetto.
func InsertBrief(ctx context.Context, tx pgx.Tx, project string, revision int, digest, extract string, signature []int64, content []byte) error {
	_, err := tx.Exec(ctx, `insert into project_briefs(tenant_id,project_id,revision,digest,extract_digest,signature,content,created_by) values(app_tenant(),$1,$2,$3,$4,$5,$6,app_member())`, project, revision, digest, extract, signature, content)
	return err
}

// InsertTransfer registra il trasferimento della proposta nel progetto.
func InsertTransfer(ctx context.Context, tx pgx.Tx, request, project string, version int, mapping map[string]string) error {
	_, err := tx.Exec(ctx, `insert into discovery_transfers(request_id,project_id,version,mapping) values($1,$2,$3,$4)`, request, project, version, mapping)
	return err
}
