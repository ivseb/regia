package devsecops

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
	"regia/internal/platform/xlsx"
)

const (
	maxSheetsUpload = 40 << 20
	maxSheetsFiles  = 10
)

// previewResults legge i fogli Excel dei risultati di Checkmarx (uno o più campi «file», multipart) e dice che cosa c'è
// e in quale parte di applicazione andrebbe, senza scrivere niente. Serve il permesso di sicurezza.
func (s *Server) previewResults(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	sheets, ok := s.uploadedSheets(w, r)
	if !ok {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.PreviewResults(r.Context(), tx, shared.ActorOf(r, p), sheets, shared.RomeTZ())
	})
}

// importResults scrive i progetti scelti dei fogli: gli stessi file dell'anteprima e, nel campo «choices», l'elenco JSON
// dei progetti con la parte e l'applicazione. Serve il permesso di sicurezza; per creare parti nuove anche quello di
// configurazione.
func (s *Server) importResults(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	sheets, ok := s.uploadedSheets(w, r)
	if !ok {
		return
	}
	var choices []devsecops.ResultsChoice
	if err := json.Unmarshal([]byte(r.FormValue("choices")), &choices); err != nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_json", "il campo «choices» non è un elenco JSON")
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.ImportResults(r.Context(), tx, shared.ActorOf(r, p), sheets, choices, shared.RomeTZ())
	})
}

// uploadedSheets legge i fogli caricati; se uno non si legge risponde con l'errore e dà false.
func (s *Server) uploadedSheets(w http.ResponseWriter, r *http.Request) ([]xlsx.Sheet, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetsUpload)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "devsecops.import_too_large", "i fogli superano 40 MB: importali in più volte")
			return nil, false
		}
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "corpo multipart non valido")
		return nil, false
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	files := r.MultipartForm.File["file"]
	if len(files) == 0 || len(files) > maxSheetsFiles {
		shared.WriteProblem(w, r, http.StatusUnprocessableEntity, "devsecops.import_files", "scegli da uno a dieci fogli Excel")
		return nil, false
	}
	out := []xlsx.Sheet{}
	for _, h := range files {
		f, err := h.Open()
		if err != nil {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "corpo multipart non valido")
			return nil, false
		}
		b, err := io.ReadAll(f)
		_ = f.Close()
		if err == nil {
			var sheets []xlsx.Sheet
			if sheets, err = xlsx.Read(b); err == nil {
				out = append(out, sheets...)
				continue
			}
		}
		s.EngineError(w, r, engine.InvalidParam("validation.devsecops.import_unreadable", "file", "file", h.Filename, "%s: %v", h.Filename, err))
		return nil, false
	}
	return out, true
}
