package discovery

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	pgx "github.com/jackc/pgx/v5"

	collabhttp "regia/internal/api/collab"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/collab"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/auth"
	"regia/internal/platform/textextract"
)

const maxSourceText = 300000

// uploadForm raccoglie i campi e il file di un caricamento.
type uploadForm struct {
	fields map[string]string
	name   string
	blob   *collab.Blob
}

// uploadSource crea una fonte da un file (`multipart/form-data`): conserva l'originale e ne estrae il testo.
// I campi sono `tenant`, `kind`, `private`, `consent`, `meeting` (facoltativo, l'incontro da cui viene) e `file`. Risponde 413 se il file supera il limite
// e 422 se dal file non si ricava testo.
func (s *Server) uploadSource(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.Quiet(r)
	if s.Collab.Files == nil {
		shared.WriteProblem(w, r, http.StatusServiceUnavailable, "attachments.unavailable", "allegati non disponibili su questo server")
		return
	}
	e, err := s.discoverySession(r, p)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	id := r.PathValue("id")
	// I permessi si verificano prima di ricevere il file.
	err = s.discoveryTx(e, true, func(tx pgx.Tx) error {
		_, err := e.writable(tx, id, false)
		return err
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	form, ok := s.readUpload(w, r)
	if !ok {
		return
	}
	in := discoveryRequest{Action: "source", Tenant: form.fields["tenant"], Kind: fileKind(form.fields["kind"], form.name), Title: clipRunes(fileTitle(form.name), 240),
		Private: form.fields["private"] == "true", Consent: form.fields["consent"] == "true"}
	if in.Tenant != p.TenantID {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	in.Text, err = s.uploadedText(form)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	var out uploadResponse
	err = s.discoveryTx(e, false, func(tx pgx.Tx) error {
		h, err := e.writable(tx, id, true)
		if err != nil {
			return err
		}
		source, err := s.updateDiscovery(tx, e, h, in)
		if err != nil {
			return err
		}
		out = uploadResponse{ID: source.ID, Duplicate: source.Duplicate}
		if source.Duplicate {
			return nil
		}
		meeting := form.fields["meeting"]
		if meeting != "" {
			if !engine.IsUUID(meeting) {
				return engine.ErrNotFound
			}
			if err := writableSource(tx, e, h, meeting, false); err != nil {
				return err
			}
		}
		return dsc.SaveMaterialFile(e.ctx, tx, id, source.ID, meeting, dsc.MaterialFile{Name: form.name, Mime: form.blob.Mime, Size: form.blob.Size, SHA256: form.blob.SHA256})
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, out)
}

// fileKind: un file di sottotitoli è sempre la trascrizione di una call, qualunque cosa si sia scelto per gli altri
// file caricati insieme.
func fileKind(kind, name string) string {
	if strings.EqualFold(filepath.Ext(name), ".vtt") {
		return "minutes"
	}
	return kind
}

// fileTitle rende leggibile il nome di un file: senza estensione e con gli spazi al posto di trattini e sottolineature.
func fileTitle(name string) string {
	title := strings.TrimSuffix(name, filepath.Ext(name))
	if !strings.Contains(title, " ") {
		title = strings.NewReplacer("-", " ", "_", " ").Replace(title)
	}
	if title = strings.Join(strings.Fields(title), " "); title == "" {
		return name
	}
	return title
}

// writable apre la Discovery per una modifica: chi legge soltanto e le Discovery archiviate sono esclusi.
func (e *discoveryEnv) writable(tx pgx.Tx, id string, lock bool) (discoveryHead, error) {
	if !engine.IsUUID(id) {
		return discoveryHead{}, engine.ErrNotFound
	}
	h, err := e.load(tx, id, lock)
	if err == nil && (h.Access == "read" || h.Archived) {
		err = engine.ErrForbidden
	}
	return h, err
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		err = engine.ErrNotFound
	}
	s.EngineError(w, r, err)
}

// readUpload legge campi e file del corpo; false se ha già risposto con un errore.
func (s *Server) readUpload(w http.ResponseWriter, r *http.Request) (form uploadForm, ok bool) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		shared.WriteProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve Content-Type: multipart/form-data")
		return form, false
	}
	limit := min(s.Collab.MaxUpload, textextract.MaxInput)
	uploads := &collabhttp.Server{State: s.State}
	if r.ContentLength > limit+(1<<20) {
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "attachment.too_large", collabhttp.TooLarge(limit))
		return form, false
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(15 * time.Minute))
	r.Body = http.MaxBytesReader(w, r.Body, limit+(1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "corpo multipart non valido")
		return form, false
	}
	form.fields = map[string]string{}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err == nil {
			err = s.readPart(part, limit, &form)
		}
		if err != nil {
			uploads.UploadError(w, r, err, limit)
			return form, false
		}
	}
	if form.blob == nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "attachment.missing", "manca il file (campo \"file\")")
		return form, false
	}
	return form, true
}

func (s *Server) readPart(part interface {
	io.ReadCloser
	FormName() string
	FileName() string
}, limit int64, form *uploadForm) error {
	defer part.Close()
	if part.FormName() != "file" || form.blob != nil {
		value, err := io.ReadAll(io.LimitReader(part, 1024))
		form.fields[part.FormName()] = string(value)
		return err
	}
	form.name = collab.CleanName(part.FileName())
	blob, err := s.Collab.Files.Put(part, limit, form.name)
	form.blob = &blob
	return err
}

// uploadedText estrae il testo del file già archiviato. Un testo oltre il limite si rifiuta: tagliarlo
// in silenzio farebbe credere che la fonte sia intera.
func (s *Server) uploadedText(form uploadForm) (string, error) {
	f, err := s.Collab.Files.Open(form.blob.SHA256)
	if err != nil {
		return "", err
	}
	defer f.Close()
	text := textextract.Extract(f, form.name, form.blob.Mime, maxSourceText+1)
	if strings.TrimSpace(text) == "" {
		return "", engine.InvalidParams("validation.discovery.file_unreadable", "file", nil, "dal file non si ricava testo")
	}
	if utf8.RuneCountInString(text) > maxSourceText {
		return "", engine.InvalidParam("validation.discovery.file_too_long", "file", "max", maxSourceText, "il testo supera %d caratteri", maxSourceText)
	}
	return text, nil
}

func clipRunes(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return string(r[:max])
	}
	return s
}

// downloadSource restituisce il file originale di una fonte a chi può leggerla.
func (s *Server) downloadSource(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.Quiet(r)
	if s.Collab.Files == nil {
		shared.WriteProblem(w, r, http.StatusServiceUnavailable, "attachments.unavailable", "allegati non disponibili su questo server")
		return
	}
	e, err := s.discoverySession(r, p)
	var file dsc.MaterialFile
	if err == nil {
		id, source := r.PathValue("id"), r.PathValue("source")
		err = s.discoveryTx(e, true, func(tx pgx.Tx) error {
			if !engine.IsUUID(id) || !engine.IsUUID(source) {
				return engine.ErrNotFound
			}
			if _, err := e.load(tx, id, false); err != nil {
				return err
			}
			file, err = dsc.LoadMaterialFile(e.ctx, tx, id, source)
			return err
		})
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	f, err := s.Collab.Files.Open(file.SHA256)
	if err != nil {
		shared.WriteProblem(w, r, http.StatusNotFound, "attachment.missing_file", "file non disponibile")
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", collab.ServedType(file.Mime))
	h.Set("Content-Disposition", "attachment; filename=\""+collabhttp.AsciiName(file.Name)+"\"; filename*=UTF-8''"+url.PathEscape(file.Name))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, "", time.Time{}, f)
}
