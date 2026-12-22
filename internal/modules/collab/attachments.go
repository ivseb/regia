package collab

import (
	"context"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/collab/internal/collabsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Attachment è un allegato da mostrare.
type Attachment struct {
	ID         string    `json:"id"`
	ElementID  string    `json:"element_id"`
	CommentID  *string   `json:"comment_id"`
	AuthorName string    `json:"author_name"`
	Name       string    `json:"name"`
	MimeType   string    `json:"mime_type"`
	Size       int64     `json:"size_bytes"`
	SHA256     string    `json:"sha256"`
	Width      *int      `json:"width"`
	Height     *int      `json:"height"`
	Preview    bool      `json:"preview"` // immagine mostrabile in linea
	CreatedAt  time.Time `json:"created_at"`
	CanDelete  bool      `json:"can_delete"`
	authorID   *string
}

// Attachments elenca gli allegati non eliminati dell'elemento (anche quelli dei commenti).
func (s *Service) Attachments(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]Attachment, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	return s.listAttachments(ctx, tx, actor, el.ID)
}

func (s *Service) listAttachments(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) ([]Attachment, error) {
	rows, err := collabsql.New(tx).AttachmentsOfElement(ctx, elementID)
	if err != nil {
		return nil, err
	}
	out := make([]Attachment, len(rows))
	for i, r := range rows {
		out[i] = attachmentOf(actor, collabsql.AttachmentByIDRow(r))
	}
	return out, nil
}

func (s *Service) attachmentsOfComment(ctx context.Context, tx pgx.Tx, actor engine.Actor, commentID string) ([]Attachment, error) {
	rows, err := collabsql.New(tx).AttachmentsOfComment(ctx, commentID)
	if err != nil {
		return nil, err
	}
	out := make([]Attachment, len(rows))
	for i, r := range rows {
		out[i] = attachmentOf(actor, collabsql.AttachmentByIDRow(r))
	}
	return out, nil
}

func (s *Service) attachmentByID(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) ([]Attachment, error) {
	rows, err := collabsql.New(tx).AttachmentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Attachment, len(rows))
	for i, r := range rows {
		out[i] = attachmentOf(actor, r)
	}
	return out, nil
}

func attachmentOf(actor engine.Actor, r collabsql.AttachmentByIDRow) Attachment {
	a := Attachment{ID: r.ID, ElementID: r.ElementID, CommentID: r.CommentID, AuthorName: r.AuthorName, Name: r.Name, MimeType: r.MimeType,
		Size: r.SizeBytes, SHA256: hex.EncodeToString(r.Sha256), Width: r.Width, Height: r.Height, CreatedAt: r.CreatedAt, authorID: r.AuthorID}
	a.Preview = InlineImage(a.MimeType)
	a.CanDelete = (a.authorID != nil && *a.authorID == actor.MemberID) || actor.Has("*")
	return a
}

// CanUpload: serve comment.write o element.write, oltre alla lettura dell'elemento; sull'organizzazione
// o sull'unità dell'elemento (unitID), come per commentare e modificare. Senza unità vale solo
// l'organizzazione.
func CanUpload(actor engine.Actor, unitID *string) bool {
	u := sqlval.Deref(unitID)
	return actor.HasOn(permCommentWrite, u) || actor.HasOn(permElementWrite, u)
}

// PrepareUpload verifica, prima di ricevere il file, che l'attore possa allegare
// all'elemento; restituisce l'id dell'elemento.
func (s *Service) PrepareUpload(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (string, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return "", err
	}
	if !CanUpload(actor, el.UnitID) {
		return "", engine.ErrForbidden
	}
	return el.ID, nil
}

// SaveAttachment registra i metadati di un file già salvato su disco.
// commentID (facoltativo) lega l'allegato a un proprio commento dello stesso elemento.
func (s *Service) SaveAttachment(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, commentID, name string, b Blob) (*Attachment, error) {
	el, err := s.eng.Get(ctx, tx, actor, elementID)
	if err != nil {
		return nil, err
	}
	if !CanUpload(actor, el.UnitID) {
		return nil, engine.ErrForbidden
	}
	if commentID != "" {
		var ok bool
		if isUUID(commentID) {
			if ok, err = collabsql.New(tx).OwnCommentExists(ctx, collabsql.OwnCommentExistsParams{ID: commentID, ElementID: el.ID, AuthorID: actor.MemberID}); err != nil {
				return nil, err
			}
		}
		if !ok {
			return nil, engine.NotFound("comment_id", "", "commento inesistente o non tuo")
		}
	}
	sum, err := hex.DecodeString(b.SHA256)
	if err != nil {
		return nil, err
	}
	id := db.NewID()
	name = CleanName(name)
	if err := collabsql.New(tx).InsertAttachment(ctx, collabsql.InsertAttachmentParams{ID: id, ElementID: el.ID, CommentID: sqlval.OptionalString(commentID),
		AuthorID: actor.MemberID, Name: name, MimeType: b.Mime, SizeBytes: b.Size, Sha256: sum, StorageKey: "sha256/" + b.SHA256,
		Width: b.Width, Height: b.Height}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "attachment", "added", attachmentActivity{AttachmentID: id, Name: name}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "attachment.create", EntityType: "attachment", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		attachmentCreateAudit{ElementID: el.ID, SHA256: b.SHA256, Size: b.Size, Mime: b.Mime}); err != nil {
		return nil, err
	}
	atts, err := s.attachmentByID(ctx, tx, actor, id)
	if err != nil || len(atts) == 0 {
		return nil, errors.Join(err, engine.ErrNotFound)
	}
	return &atts[0], nil
}

// Download restituisce i metadati di un allegato leggibile dall'attore.
func (s *Service) Download(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Attachment, error) {
	if !isUUID(id) {
		return nil, engine.ErrNotFound
	}
	atts, err := s.attachmentByID(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if len(atts) == 0 {
		return nil, engine.ErrNotFound
	}
	if _, err := s.eng.Get(ctx, tx, actor, atts[0].ElementID); err != nil {
		return nil, err
	}
	return &atts[0], nil
}

// RemoveAttachment elimina logicamente l'allegato (il file resta: può essere un'evidenza).
func (s *Service) RemoveAttachment(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	a, err := s.Download(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	if !a.CanDelete {
		return engine.ErrForbidden
	}
	n, err := collabsql.New(tx).RemoveAttachment(ctx, a.ID)
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	if err := engine.AddActivity(ctx, tx, a.ElementID, actor.MemberID, "attachment", "removed",
		attachmentActivity{AttachmentID: a.ID, Name: a.Name}, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "attachment.remove", EntityType: "attachment", EntityID: a.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		attachmentRemoveAudit{ElementID: a.ElementID, SHA256: a.SHA256})
}
