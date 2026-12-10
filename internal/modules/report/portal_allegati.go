package report

import (
	"context"
	"encoding/hex"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
)

// Allegati del modulo del portale: si aggiungono nel passo «Documenti» anche con la richiesta ancora in bozza. Il file
// è già nell'archivio degli allegati (per hash); qui si registrano i suoi dati legati alla bozza, e all'invio diventano
// allegati della richiesta.

// MaxDraftFiles: quanti file al massimo per bozza.
const MaxDraftFiles = 10

// DraftFile è un file allegato a una bozza.
type DraftFile struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Mime      string    `json:"mime_type"`
	Size      int64     `json:"size_bytes"`
	CreatedAt time.Time `json:"created_at"`
}

// DraftFileBlob sono i dati del file già salvato nell'archivio.
type DraftFileBlob struct {
	SHA256 string
	Size   int64
	Mime   string
	Width  *int
	Height *int
}

func (s *Service) draftFiles(ctx context.Context, tx pgx.Tx, draftIDs []string) (map[string][]DraftFile, error) {
	out := map[string][]DraftFile{}
	if len(draftIDs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `select draft_id::text, id::text, name, mime_type, size_bytes, created_at from portal_draft_files
		where draft_id = any($1::uuid[]) order by created_at, id`, draftIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var did string
		var f DraftFile
		if err := rows.Scan(&did, &f.ID, &f.Name, &f.Mime, &f.Size, &f.CreatedAt); err != nil {
			return nil, err
		}
		out[did] = append(out[did], f)
	}
	return out, rows.Err()
}

// PrepareDraftUpload verifica, prima di ricevere il file, che la bozza sia di chi carica e che ci sia ancora posto.
func (s *Service) PrepareDraftUpload(ctx context.Context, tx pgx.Tx, actor engine.Actor, draftID string) error {
	if !canPortal(actor) {
		return engine.ErrForbidden
	}
	if !uuidOK(draftID) {
		return engine.ErrNotFound
	}
	var n int
	var found bool
	if err := tx.QueryRow(ctx, `select true, (select count(*) from portal_draft_files f where f.draft_id = d.id)
		from portal_drafts d where d.id = $1 and d.member_id = $2`, draftID, actor.MemberID).Scan(&found, &n); err != nil {
		if err == pgx.ErrNoRows {
			return engine.ErrNotFound
		}
		return err
	}
	if n >= MaxDraftFiles {
		return engine.InvalidParams("validation.portal.too_many_files", "file", map[string]any{"max": MaxDraftFiles}, "al massimo %d allegati per richiesta", MaxDraftFiles)
	}
	return nil
}

// AddDraftFile registra il file caricato nella bozza.
func (s *Service) AddDraftFile(ctx context.Context, tx pgx.Tx, actor engine.Actor, draftID, name string, b DraftFileBlob) (*DraftFile, error) {
	if err := s.PrepareDraftUpload(ctx, tx, actor, draftID); err != nil {
		return nil, err
	}
	sum, err := hex.DecodeString(b.SHA256)
	if err != nil {
		return nil, err
	}
	var f DraftFile
	if err := tx.QueryRow(ctx, `insert into portal_draft_files (tenant_id, id, draft_id, member_id, name, mime_type, size_bytes, sha256, width, height)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9) returning id::text, name, mime_type, size_bytes, created_at`,
		db.NewID(), draftID, actor.MemberID, name, b.Mime, b.Size, sum, b.Width, b.Height).Scan(&f.ID, &f.Name, &f.Mime, &f.Size, &f.CreatedAt); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update portal_drafts set updated_at = now() where id = $1`, draftID); err != nil {
		return nil, err
	}
	return &f, nil
}

// RemoveDraftFile toglie un file dalla bozza (l'archivio non si tocca: può essere lo stesso file di altri allegati).
func (s *Service) RemoveDraftFile(ctx context.Context, tx pgx.Tx, actor engine.Actor, draftID, fileID string) error {
	if !canPortal(actor) {
		return engine.ErrForbidden
	}
	if !uuidOK(draftID) || !uuidOK(fileID) {
		return engine.ErrNotFound
	}
	tag, err := tx.Exec(ctx, `delete from portal_draft_files where id = $1 and draft_id = $2 and member_id = $3`, fileID, draftID, actor.MemberID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return engine.ErrNotFound
	}
	return nil
}

// attachDraftFiles trasforma i file della bozza negli allegati della richiesta appena creata.
func attachDraftFiles(ctx context.Context, tx pgx.Tx, actor engine.Actor, draftID, elementID string) error {
	rows, err := tx.Query(ctx, `select name, mime_type, size_bytes, sha256, width, height from portal_draft_files where draft_id = $1 order by created_at, id`, draftID)
	if err != nil {
		return err
	}
	type file struct {
		name, mime string
		size       int64
		sum        []byte
		w, h       *int
	}
	files, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (file, error) {
		var f file
		err := r.Scan(&f.name, &f.mime, &f.size, &f.sum, &f.w, &f.h)
		return f, err
	})
	if err != nil {
		return err
	}
	for _, f := range files {
		id := db.NewID()
		if _, err := tx.Exec(ctx, `insert into attachments (tenant_id, id, element_id, author_id, name, mime_type, size_bytes, sha256, storage_key, width, height)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			id, elementID, actor.MemberID, f.name, f.mime, f.size, f.sum, "sha256/"+hex.EncodeToString(f.sum), f.w, f.h); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "attachment", "added", map[string]any{"attachment_id": id, "name": f.name}, nil); err != nil {
			return err
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "attachment.create", EntityType: "attachment", EntityID: id,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
			Payload: map[string]any{"element_id": elementID, "sha256": hex.EncodeToString(f.sum), "size": f.size, "mime": f.mime, "from": "portal_draft"}}); err != nil {
			return err
		}
	}
	return nil
}
