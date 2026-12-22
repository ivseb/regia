package portal

import (
	"context"
	"encoding/hex"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/modules/report/status"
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
	rows, err := portalsql.New(tx).DraftFilesOf(ctx, draftIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.DraftID] = append(out[r.DraftID], DraftFile{ID: r.ID, Name: r.Name, Mime: r.MimeType, Size: r.SizeBytes, CreatedAt: r.CreatedAt})
	}
	return out, nil
}

// PrepareDraftUpload verifica, prima di ricevere il file, che la bozza sia di chi carica e che ci sia ancora posto.
func (s *Service) PrepareDraftUpload(ctx context.Context, tx pgx.Tx, actor engine.Actor, draftID string) error {
	if !canPortal(actor) {
		return engine.ErrForbidden
	}
	if !status.UuidOK(draftID) {
		return engine.ErrNotFound
	}
	state, err := portalsql.New(tx).DraftUploadState(ctx, portalsql.DraftUploadStateParams{DraftID: draftID, MemberID: actor.MemberID})
	if err != nil {
		if err == pgx.ErrNoRows {
			return engine.ErrNotFound
		}
		return err
	}
	if state.Files >= MaxDraftFiles {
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
	q := portalsql.New(tx)
	r, err := q.AddDraftFile(ctx, portalsql.AddDraftFileParams{ID: db.NewID(), DraftID: draftID, MemberID: actor.MemberID, Name: name,
		MimeType: b.Mime, SizeBytes: b.Size, Sha256: sum, Width: b.Width, Height: b.Height})
	if err != nil {
		return nil, err
	}
	if err := q.TouchDraft(ctx, draftID); err != nil {
		return nil, err
	}
	return &DraftFile{ID: r.ID, Name: r.Name, Mime: r.MimeType, Size: r.SizeBytes, CreatedAt: r.CreatedAt}, nil
}

// RemoveDraftFile toglie un file dalla bozza (l'archivio non si tocca: può essere lo stesso file di altri allegati).
func (s *Service) RemoveDraftFile(ctx context.Context, tx pgx.Tx, actor engine.Actor, draftID, fileID string) error {
	if !canPortal(actor) {
		return engine.ErrForbidden
	}
	if !status.UuidOK(draftID) || !status.UuidOK(fileID) {
		return engine.ErrNotFound
	}
	n, err := portalsql.New(tx).RemoveDraftFile(ctx, portalsql.RemoveDraftFileParams{ID: fileID, DraftID: draftID, MemberID: actor.MemberID})
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	return nil
}

// attachDraftFiles trasforma i file della bozza negli allegati della richiesta appena creata.
func attachDraftFiles(ctx context.Context, tx pgx.Tx, actor engine.Actor, draftID, elementID string) error {
	q := portalsql.New(tx)
	files, err := q.DraftFilesToAttach(ctx, draftID)
	if err != nil {
		return err
	}
	for _, f := range files {
		id := db.NewID()
		sum := hex.EncodeToString(f.Sha256)
		if err := q.AttachDraftFile(ctx, portalsql.AttachDraftFileParams{ID: id, ElementID: elementID, AuthorID: &actor.MemberID, Name: f.Name,
			MimeType: f.MimeType, SizeBytes: f.SizeBytes, Sha256: f.Sha256, StorageKey: "sha256/" + sum, Width: f.Width, Height: f.Height}); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "attachment", "added", attachmentAdded{AttachmentID: id, Name: f.Name}, nil); err != nil {
			return err
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "attachment.create", EntityType: "attachment", EntityID: id,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
			attachmentAudit{ElementID: elementID, SHA256: sum, Size: f.SizeBytes, Mime: f.MimeType, From: "portal_draft"}); err != nil {
			return err
		}
	}
	return nil
}
