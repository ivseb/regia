package api

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/collab"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Allegati del modulo del portale: il file si carica nella bozza (multipart, campo "file") e all'invio diventa
// allegato della richiesta. Come per gli allegati degli elementi i permessi si verificano prima di leggere il file.
func (s *Server) portalDraftFileRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/portal/drafts/{id}/files", inTenant(s.uploadPortalDraftFile))
	mux.HandleFunc("DELETE /api/v1/portal/drafts/{id}/files/{file}", inTenant(s.deletePortalDraftFile))
}

func (s *Server) uploadPortalDraftFile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.collab.Files == nil {
		writeProblem(w, r, http.StatusServiceUnavailable, "attachments.unavailable", "allegati non disponibili su questo server")
		return
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		writeProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve Content-Type: multipart/form-data")
		return
	}
	limit := s.collab.MaxUpload
	if r.ContentLength > limit+(1<<20) {
		writeProblem(w, r, http.StatusRequestEntityTooLarge, "attachment.too_large", tooLarge(limit))
		return
	}
	actor := actorOf(r, p)
	draftID := r.PathValue("id")
	err = s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		return s.report.PrepareDraftUpload(r.Context(), tx, actor, draftID)
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(15 * time.Minute))
	r.Body = http.MaxBytesReader(w, r.Body, limit+(1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "corpo multipart non valido")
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
			s.uploadError(w, r, err, limit)
			return
		}
		if part.FormName() == "file" {
			if blob != nil {
				writeProblem(w, r, http.StatusBadRequest, "attachment.one_file", "un file per richiesta")
				return
			}
			name = collab.CleanName(part.FileName())
			b, err := s.collab.Files.Put(part, limit, name)
			if err != nil {
				s.uploadError(w, r, err, limit)
				return
			}
			blob = &b
		} else {
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 1<<20))
		}
		part.Close()
	}
	if blob == nil {
		writeProblem(w, r, http.StatusBadRequest, "attachment.missing", "manca il file (campo \"file\")")
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*report.DraftFile, error) {
		return s.report.AddDraftFile(r.Context(), tx, actor, draftID, name, report.DraftFileBlob{SHA256: blob.SHA256, Size: blob.Size, Mime: blob.Mime, Width: blob.Width, Height: blob.Height})
	})
}

func (s *Server) deletePortalDraftFile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.report.RemoveDraftFile(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("file"))
	})
}
