package knowledge

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
)

// La versione da approvare, letta dal passo (accettazione): chi è assegnato a un passo di revisione o di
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
	row, err := knowledgesql.New(tx).PageForApproval(ctx, knowledgesql.PageForApprovalParams{PageType: TypePage, RequestID: requestID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p := PageToSign{Key: row.Key, Title: row.Title, Space: row.Space, Version: int(row.Version), Author: row.Author, Note: row.Note,
		CreatedAt: row.CreatedAt, Stage: row.Stage}
	p.Body = readBody(row.Body).MD
	return &p, nil
}
