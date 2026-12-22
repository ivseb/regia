package knowledge

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/collab"
	"regia/internal/modules/knowledge"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) knowledgePlusRoutes(mux *http.ServeMux) {
	if s.Knowledge != nil && s.Collab != nil && s.Collab.Files != nil {
		s.Knowledge.SetFiles(kbFiles{s: s})
	}
	mux.HandleFunc("GET /api/v1/kb/pages/{ref}/threads", shared.InTenant(s.kbThreads))
	mux.HandleFunc("POST /api/v1/kb/pages/{ref}/threads", shared.InTenant(s.kbCreateThread))
	mux.HandleFunc("POST /api/v1/kb/threads/{id}/comments", shared.InTenant(s.kbReplyThread))
	mux.HandleFunc("DELETE /api/v1/kb/threads/{id}/comments/{cid}", shared.InTenant(s.kbDeleteThreadComment))
	mux.HandleFunc("POST /api/v1/kb/threads/{id}/resolve", shared.InTenant(s.kbResolveThread))
	mux.HandleFunc("POST /api/v1/kb/threads/{id}/reopen", shared.InTenant(s.kbReopenThread))

	mux.HandleFunc("GET /api/v1/kb/audience", shared.InTenant(s.kbAudience))
	mux.HandleFunc("GET /api/v1/kb/pages/{ref}/readings", shared.InTenant(s.kbReadings))
	mux.HandleFunc("POST /api/v1/kb/pages/{ref}/readings", shared.InTenant(s.kbCreateReading))
	mux.HandleFunc("POST /api/v1/kb/pages/{ref}/readings/preview", shared.InTenant(s.kbPreviewReading))
	mux.HandleFunc("PATCH /api/v1/kb/readings/{id}", shared.InTenant(s.kbUpdateReading))
	mux.HandleFunc("POST /api/v1/kb/readings/{id}/confirm", shared.InTenant(s.kbConfirmReading))
	mux.HandleFunc("POST /api/v1/kb/readings/{id}/remind", shared.InTenant(s.kbRemindReading))
	mux.HandleFunc("GET /api/v1/kb/readings/{id}/export", shared.InTenant(s.kbExportReading))

	mux.HandleFunc("GET /api/v1/kb/spaces/{key}/export", shared.InTenant(s.kbExport))
	mux.HandleFunc("POST /api/v1/kb/spaces/{key}/import", shared.InTenant(s.kbImport))
}

// kbFiles collega gli allegati di collaborazione al modulo Knowledge (export e import).
type kbFiles struct{ s *Server }

// Open apre l'allegato con i permessi di chi esporta (Collab.Download) e ne legge il contenuto dal deposito per impronta; restituisce il nome del file.
func (f kbFiles) Open(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (string, io.ReadCloser, error) {
	a, err := f.s.Collab.Download(ctx, tx, actor, id)
	if err != nil {
		return "", nil, err
	}
	file, err := f.s.Collab.Files.Open(a.SHA256)
	if err != nil {
		return "", nil, err
	}
	return a.Name, file, nil
}

// Store salva un file importato come allegato della pagina. Serve il permesso di caricare sull'organizzazione (le pagine dei documenti non hanno un'unità responsabile), altrimenti ErrForbidden; rispetta il limite di dimensione dei caricamenti.
func (f kbFiles) Store(ctx context.Context, tx pgx.Tx, actor engine.Actor, pageID, name string, r io.Reader) (string, error) {
	// Le pagine dei documenti non hanno un'unità responsabile: vale il permesso sull'organizzazione.
	if !collab.CanUpload(actor, nil) {
		return "", engine.ErrForbidden
	}
	blob, err := f.s.Collab.Files.Put(r, f.s.Collab.MaxUpload, name)
	if err != nil {
		return "", err
	}
	att, err := f.s.Collab.SaveAttachment(ctx, tx, actor, pageID, "", name, blob)
	if err != nil {
		return "", err
	}
	return att.ID, nil
}

// kbThreads elenca le discussioni di una pagina.
func (s *Server) kbThreads(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*knowledge.ThreadList, error) {
		return s.Knowledge.Threads(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// kbCreateThread apre una discussione su una pagina.
func (s *Server) kbCreateThread(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.ThreadInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	KbJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*knowledge.ThreadList, error) {
		return s.Knowledge.CreateThread(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// kbReplyThread risponde in una discussione di una pagina.
func (s *Server) kbReplyThread(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Body string `json:"body"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	KbJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*knowledge.ThreadList, error) {
		return s.Knowledge.ReplyThread(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Body)
	})
}

// kbDeleteThreadComment elimina un commento da una discussione di una pagina e restituisce le discussioni aggiornate.
func (s *Server) kbDeleteThreadComment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*knowledge.ThreadList, error) {
		return s.Knowledge.DeleteThreadComment(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("cid"))
	})
}

// kbResolveThread segna come risolta una discussione di una pagina.
func (s *Server) kbResolveThread(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*knowledge.ThreadList, error) {
		return s.Knowledge.SetThreadStatus(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), true)
	})
}

// kbReopenThread riapre una discussione di una pagina risolta.
func (s *Server) kbReopenThread(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*knowledge.ThreadList, error) {
		return s.Knowledge.SetThreadStatus(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), false)
	})
}

// kbAudience elenca i gruppi e i ruoli da scegliere come pubblico di una campagna.
func (s *Server) kbAudience(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	actor := shared.ActorOf(r, p)
	if !actor.Has("element.write") && !actor.Has("tenant.admin") {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (audienceChoices, error) {
		groups, err := knowledge.AudienceGroups(r.Context(), tx)
		if err != nil {
			return audienceChoices{}, err
		}
		roles, err := knowledge.AudienceRoles(r.Context(), tx)
		return audienceChoices{Groups: groups, Roles: roles}, err
	})
}

// kbReadings restituisce le campagne di lettura di un documento controllato.
func (s *Server) kbReadings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*knowledge.Readings, error) {
		return s.Knowledge.Readings(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// kbCreateReading apre una campagna di lettura su un documento controllato.
func (s *Server) kbCreateReading(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.ReadingInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	KbJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*knowledge.Readings, error) {
		return s.Knowledge.CreateReading(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// kbPreviewReading mostra chi verrebbe raggiunto da un pubblico di lettura, senza aprire la campagna.
func (s *Server) kbPreviewReading(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Audience []knowledge.AudienceRef `json:"audience"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*knowledge.AudiencePreview, error) {
		return s.Knowledge.PreviewAudience(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Audience)
	})
}

// kbUpdateReading modifica una campagna di lettura.
func (s *Server) kbUpdateReading(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.ReadingInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	KbJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*knowledge.Readings, error) {
		return s.Knowledge.UpdateReading(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// kbConfirmReading registra «Ho letto e compreso» sulla versione richiesta dalla campagna.
func (s *Server) kbConfirmReading(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Version int `json:"version"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	KbJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*knowledge.Readings, error) {
		return s.Knowledge.ConfirmReading(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Version)
	})
}

// kbRemindReading sollecita subito chi non ha ancora confermato la lettura, al più ogni 12 ore.
func (s *Server) kbRemindReading(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*knowledge.Readings, error) {
		return s.Knowledge.RemindReading(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// kbExportReading scarica in CSV l'esito di una campagna di lettura.
func (s *Server) kbExportReading(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var name string
	var data []byte
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		name, data, err = s.Knowledge.ReadingCSV(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// kbExport scarica uno zip con le pagine di uno spazio; si può limitare a una pagina (parametro page) o alle sole approvate (approved=1) e togliere gli allegati (attachments=0).
func (s *Server) kbExport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	opt := knowledge.ExportOptions{Root: strings.TrimSpace(q.Get("page")), Approved: q.Get("approved") == "1", Attachments: q.Get("attachments") != "0"}
	actor := shared.ActorOf(r, p)
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		plan, err := s.Knowledge.PlanExport(r.Context(), tx, actor, r.PathValue("key"), opt)
		if err != nil {
			return err
		}
		rc := http.NewResponseController(w)
		_ = rc.SetWriteDeadline(time.Now().Add(15 * time.Minute))
		h := w.Header()
		h.Set("Content-Type", "application/zip")
		h.Set("Content-Disposition", `attachment; filename="`+plan.Filename+`"`)
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		return plan.Write(r.Context(), tx, actor, w)
	})
	if err != nil {
		if w.Header().Get("Content-Type") == "application/zip" {
			s.Log.Error("export dello spazio interrotto", "error", err)
			return
		}
		s.EngineError(w, r, err)
	}
}

// kbImport importa in uno spazio le pagine di uno zip caricato come multipart (campo file, fino a 64 MB); con dry=1 mostra solo l'esito, e parent indica sotto quale pagina inserirle.
func (s *Server) kbImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		shared.WriteProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve Content-Type: multipart/form-data")
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(10 * time.Minute))
	r.Body = http.MaxBytesReader(w, r.Body, knowledge.MaxImportBytes+(1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "corpo multipart non valido")
		return
	}
	var data []byte
	opt := knowledge.ImportOptions{}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "import.too_large", "il file supera il limite di caricamento")
			return
		}
		switch part.FormName() {
		case "parent":
			b, _ := io.ReadAll(io.LimitReader(part, 64))
			opt.Parent = strings.TrimSpace(string(b))
		case "dry":
			b, _ := io.ReadAll(io.LimitReader(part, 8))
			opt.Dry = strings.TrimSpace(string(b)) == "1"
		case "file":
			data, err = io.ReadAll(io.LimitReader(part, knowledge.MaxImportBytes+1))
			if err != nil || len(data) > knowledge.MaxImportBytes {
				shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "import.too_large", "lo zip supera il limite di 64 MB")
				return
			}
		default:
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 1<<20))
		}
		part.Close()
	}
	if len(data) == 0 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "import.missing", "manca il file zip (campo \"file\")")
		return
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "import.invalid_zip", "il file non è uno zip valido")
		return
	}
	_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Minute))
	KbJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*knowledge.ImportReport, error) {
		return s.Knowledge.ImportZip(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), zr, opt)
	})
}
