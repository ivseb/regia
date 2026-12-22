package knowledge

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/sqlval"
)

// storeImportedBody scrive il testo della versione 1 di una pagina appena importata.
func storeImportedBody(ctx context.Context, tx pgx.Tx, pageID string, pb pageBody, plain string) error {
	raw, err := json.Marshal(pb)
	if err != nil {
		return err
	}
	q := knowledgesql.New(tx)
	if err := q.SetImportedElementBody(ctx, knowledgesql.SetImportedElementBodyParams{ID: pageID, Body: raw, BodyText: plain}); err != nil {
		return err
	}
	return q.SetImportedVersionBody(ctx, knowledgesql.SetImportedVersionBodyParams{PageID: pageID, Body: raw})
}

// writeNewVersion registra il nuovo testo come versione n della pagina: elemento, estensione e storico.
func writeNewVersion(ctx context.Context, tx pgx.Tx, pageID, authorID string, title string, pb pageBody, plain, note string, n int) error {
	raw, err := json.Marshal(pb)
	if err != nil {
		return err
	}
	q := knowledgesql.New(tx)
	author := sqlval.OptionalString(authorID)
	if err := q.SavePageElement(ctx, knowledgesql.SavePageElementParams{ID: pageID, Title: title, Body: raw, BodyText: plain, UpdatedBy: author}); err != nil {
		return err
	}
	if err := q.SetPageVersion(ctx, knowledgesql.SetPageVersionParams{PageID: pageID, Version: int32(n)}); err != nil {
		return err
	}
	return q.InsertPageVersion(ctx, knowledgesql.InsertPageVersionParams{PageID: pageID, Version: int32(n), Title: title, Body: raw, AuthorID: author, Note: note})
}

// spaceImportAudit è il dettaglio nel registro di un'importazione.
type spaceImportAudit struct {
	Pages       int    `json:"pages"`
	Attachments int    `json:"attachments"`
	Parent      string `json:"parent"`
}
