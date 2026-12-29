package discovery

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
)

// Publication è l'ultima pubblicazione di una proposta come richiesta di demand.
type Publication struct {
	ID          string
	Version     int
	Request     string
	Fingerprint string
	// Fields sono i campi della richiesta scritti dalla pubblicazione: l'impronta comprende anche loro.
	Fields []string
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
	rows, err := discoverysql.New(tx).LatestPublications(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Publication, 0, len(rows))
	for _, r := range rows {
		out = append(out, Publication{ID: r.ID, Version: int(r.Version), Request: r.Request, Fingerprint: r.Fingerprint, Fields: r.Fields})
	}
	return out, nil
}

// RequestDecisions elenca gli esiti dei cancelli della richiesta, dal più recente.
func RequestDecisions(ctx context.Context, tx pgx.Tx, request string) ([]LinkDecision, error) {
	rows, err := discoverysql.New(tx).RequestDecisions(ctx, request)
	if err != nil {
		return nil, err
	}
	out := make([]LinkDecision, 0, len(rows))
	for _, r := range rows {
		out = append(out, LinkDecision{Version: int(r.Version), Decision: r.Decision, Matches: r.Matches, Open: r.Open})
	}
	return out, nil
}

// ProjectIDOfRequest restituisce il progetto nato dalla richiesta; senza progetto restituisce pgx.ErrNoRows.
func ProjectIDOfRequest(ctx context.Context, tx pgx.Tx, request string) (string, error) {
	return discoverysql.New(tx).ProjectIDOfRequest(ctx, request)
}

// TransferExists dice se il contenuto è già stato trasferito nel progetto.
func TransferExists(ctx context.Context, tx pgx.Tx, request, project string) (bool, error) {
	return discoverysql.New(tx).TransferExists(ctx, discoverysql.TransferExistsParams{Request: request, Project: project})
}

// CandidateRecord legge una proposta (l'ultima versione, o quella indicata se diversa da zero).
func CandidateRecord(ctx context.Context, tx pgx.Tx, discovery, id string, version int) (Record, error) {
	r, err := discoverysql.New(tx).CandidateRecord(ctx, discoverysql.CandidateRecordParams{DiscoveryID: discovery, ID: id, Version: int32(version)})
	if err != nil {
		return Record{}, err
	}
	return recordOf(discoverysql.RecordVersionsRow(r))
}

// LastPublication legge l'ultima pubblicazione di una proposta; senza pubblicazioni restituisce pgx.ErrNoRows.
func LastPublication(ctx context.Context, tx pgx.Tx, discovery, candidate string) (Publication, error) {
	r, err := discoverysql.New(tx).LastPublication(ctx, discoverysql.LastPublicationParams{DiscoveryID: discovery, CandidateID: candidate})
	return Publication{Version: int(r.Version), Request: r.Request, Fingerprint: r.Fingerprint, Fields: r.Fields}, err
}

// LockElement blocca un elemento fino alla fine della transazione.
func LockElement(ctx context.Context, tx pgx.Tx, id string) error {
	return discoverysql.New(tx).LockElement(ctx, id)
}

// LockElements blocca due elementi sempre nello stesso ordine, per evitare stalli.
func LockElements(ctx context.Context, tx pgx.Tx, a, b string) error {
	return discoverysql.New(tx).LockElements(ctx, discoverysql.LockElementsParams{First: a, Second: b})
}

// RequestBlocked dice se la richiesta ha già un progetto o un cancello che non ammette più modifiche.
func RequestBlocked(ctx context.Context, tx pgx.Tx, request string) (bool, error) {
	return discoverysql.New(tx).RequestBlocked(ctx, request)
}

// InsertPublication registra la pubblicazione di una versione della proposta.
func InsertPublication(ctx context.Context, tx pgx.Tx, discovery, candidate string, requestVersion int, p Publication) error {
	fields := p.Fields
	if fields == nil {
		fields = []string{}
	}
	return discoverysql.New(tx).InsertPublication(ctx, discoverysql.InsertPublicationParams{DiscoveryID: discovery, CandidateID: candidate,
		Version: int32(p.Version), RequestID: p.Request, RequestVersion: int32(requestVersion), Fingerprint: p.Fingerprint, Fields: fields})
}

// LockProjectBriefs serializza le scritture dei documenti di sintesi dei progetti dell'organizzazione.
func LockProjectBriefs(ctx context.Context, tx pgx.Tx) error {
	return discoverysql.New(tx).LockProjectBriefs(ctx)
}

// BriefOwner trova il progetto che ha già un documento con la stessa impronta.
func BriefOwner(ctx context.Context, tx pgx.Tx, digest, extract string) (string, error) {
	return discoverysql.New(tx).BriefOwner(ctx, discoverysql.BriefOwnerParams{Digest: digest, Extract: extract})
}

// InsertBrief aggiunge una revisione del documento di sintesi del progetto.
func InsertBrief(ctx context.Context, tx pgx.Tx, project string, revision int, digest, extract string, signature []int64, content []byte) error {
	return discoverysql.New(tx).InsertBrief(ctx, discoverysql.InsertBriefParams{Project: project, Revision: int32(revision), Digest: digest, Extract: extract, Signature: signature, Content: content})
}

// InsertTransfer registra il trasferimento della proposta nel progetto; la corrispondenza è un dizionario libero scelto da chi trasferisce.
func InsertTransfer(ctx context.Context, tx pgx.Tx, request, project string, version int, mapping map[string]string) error {
	// Senza corrispondenza si scrive NULL, come faceva il driver con un dizionario nullo.
	var doc []byte
	if mapping != nil {
		var err error
		if doc, err = json.Marshal(mapping); err != nil {
			return err
		}
	}
	return discoverysql.New(tx).InsertTransfer(ctx, discoverysql.InsertTransferParams{Request: request, Project: project, Version: int32(version), Mapping: doc})
}
