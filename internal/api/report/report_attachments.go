package report

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	pgx "github.com/jackc/pgx/v5"

	collabhttp "regia/internal/api/collab"
	"regia/internal/api/shared"
	"regia/internal/modules/collab"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Allegati del modulo del portale: il file si carica nella bozza (multipart, campo "file") e all'invio diventa
// allegato della richiesta. Come per gli allegati degli elementi i permessi si verificano prima di leggere il file.
func (s *Server) portalDraftFileRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/portal/drafts/{id}/files", shared.InTenant(s.uploadPortalDraftFile))
	mux.HandleFunc("DELETE /api/v1/portal/drafts/{id}/files/{file}", shared.InTenant(s.deletePortalDraftFile))
}

// uploadPortalDraftFile allega un file a una bozza del portale (`multipart/form-data`, campo `file`, un file per richiesta).
// Risponde 413 se il file supera il limite e 503 se gli allegati non sono disponibili.
func (s *Server) uploadPortalDraftFile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.Collab.Files == nil {
		shared.WriteProblem(w, r, http.StatusServiceUnavailable, "attachments.unavailable", "allegati non disponibili su questo server")
		return
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		shared.WriteProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve Content-Type: multipart/form-data")
		return
	}
	limit := s.Collab.MaxUpload
	if r.ContentLength > limit+(1<<20) {
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "attachment.too_large", collabhttp.TooLarge(limit))
		return
	}
	actor := shared.ActorOf(r, p)
	draftID := r.PathValue("id")
	err = s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		return s.Report.PrepareDraftUpload(r.Context(), tx, actor, draftID)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(15 * time.Minute))
	r.Body = http.MaxBytesReader(w, r.Body, limit+(1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "corpo multipart non valido")
		return
	}
	var name string
	var blob *collab.Blob
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			(&collabhttp.Server{State: s.State}).UploadError(w, r, err, limit)
			return
		}
		if part.FormName() == "file" {
			if blob != nil {
				shared.WriteProblem(w, r, http.StatusBadRequest, "attachment.one_file", "un file per richiesta")
				return
			}
			name = collab.CleanName(part.FileName())
			b, err := s.Collab.Files.Put(part, limit, name)
			if err != nil {
				(&collabhttp.Server{State: s.State}).UploadError(w, r, err, limit)
				return
			}
			blob = &b
		} else {
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 1<<20))
		}
		part.Close()
	}
	if blob == nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "attachment.missing", "manca il file (campo \"file\")")
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*report.DraftFile, error) {
		return s.Report.AddDraftFile(r.Context(), tx, actor, draftID, name, report.DraftFileBlob{SHA256: blob.SHA256, Size: blob.Size, Mime: blob.Mime, Width: blob.Width, Height: blob.Height})
	})
}

// deletePortalDraftFile toglie un file allegato a una bozza del portale.
func (s *Server) deletePortalDraftFile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Report.RemoveDraftFile(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("file"))
	})
}
