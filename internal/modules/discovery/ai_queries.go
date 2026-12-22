package discovery

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
)

// ConfirmedNote è una nota confermata, usata come contesto per l'assistente.
type ConfirmedNote struct {
	Kind    string
	Content Proposal
}

// SourceForAssistant legge l'ultima versione di una fonte.
func SourceForAssistant(ctx context.Context, tx pgx.Tx, id, source string) (version, title, body string, private bool, err error) {
	r, err := discoverysql.New(tx).SourceForAssistant(ctx, discoverysql.SourceForAssistantParams{DiscoveryID: id, ID: source})
	return r.Version, r.Title, r.Body, r.Private, err
}

// ConfirmedNotes elenca le note confermate più utili al contesto, nell'ordine di importanza.
func ConfirmedNotes(ctx context.Context, tx pgx.Tx, id string) ([]ConfirmedNote, error) {
	rows, err := discoverysql.New(tx).ConfirmedNotes(ctx, id)
	if err != nil {
		return nil, err
	}
	var out []ConfirmedNote
	for _, r := range rows {
		n := ConfirmedNote{Kind: r.Kind}
		if err = json.Unmarshal(r.Content, &n.Content); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

// CachedSummary legge una sintesi ancora valida della persona.
func CachedSummary(ctx context.Context, tx pgx.Tx, id, digest string) (string, error) {
	return discoverysql.New(tx).CachedSummary(ctx, discoverysql.CachedSummaryParams{DiscoveryID: id, Digest: digest})
}

// StoreSummary toglie le sintesi scadute della persona e salva quella nuova.
func StoreSummary(ctx context.Context, tx pgx.Tx, id, digest, summary string) error {
	q := discoverysql.New(tx)
	if err := q.DeleteExpiredSummaries(ctx); err != nil {
		return err
	}
	return q.InsertSummary(ctx, discoverysql.InsertSummaryParams{DiscoveryID: id, Digest: digest, Summary: summary})
}

// GithubRepositoryIsUnique controlla che il nome corrisponda a un solo archivio di un collegamento GitHub attivo.
func GithubRepositoryIsUnique(ctx context.Context, tx pgx.Tx, repo string) (bool, error) {
	return discoverysql.New(tx).GithubRepositoryIsUnique(ctx, repo)
}

// RelatedVision è un'altra area di lavoro leggibile da tutte le persone dell'area corrente.
type RelatedVision struct {
	ID, Title, Goal, Vision string
}

// RelatedVisions cerca altre aree sugli stessi temi che ogni persona dell'area corrente può già leggere.
func RelatedVisions(ctx context.Context, tx pgx.Tx, id string, topics []string) ([]RelatedVision, error) {
	rows, err := discoverysql.New(tx).RelatedVisions(ctx, discoverysql.RelatedVisionsParams{ID: id, Topics: topics})
	if err != nil {
		return nil, err
	}
	var out []RelatedVision
	for _, r := range rows {
		out = append(out, RelatedVision(r))
	}
	return out, nil
}
