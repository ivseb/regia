package importer

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/importer"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// maxImportUpload: un export di Jira con 50.000 issue e i commenti supera di molto i 16 MB
// dei CSV dei costi.
const maxImportUpload = 512 << 20

// NewImporter riusa il servizio di importazione fornito o lo configura con lo stesso archivio e limite degli allegati della collaborazione.
func NewImporter(o shared.Options, s *Server) *importer.Service {
	if o.Importer != nil {
		return o.Importer
	}
	return importer.New(importer.Options{DB: o.DB, Engine: o.Engine, Files: s.Collab.Files, MaxAttachment: s.Collab.MaxUpload,
		AllowPrivate: o.Dev || o.ImportAllowPrivate, Log: o.Log})
}

func (s *Server) importRoutes(mux *http.ServeMux) {
	ad := func(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
		return shared.Can(rbac.TenantAdmin, h)
	}
	mux.HandleFunc("GET /api/v1/imports", ad(s.listImportRuns))
	mux.HandleFunc("GET /api/v1/imports/catalog", ad(s.importCatalog))
	mux.HandleFunc("POST /api/v1/imports/upload", ad(s.uploadImport))
	mux.HandleFunc("POST /api/v1/imports/connect", ad(s.connectImport))
	mux.HandleFunc("GET /api/v1/import-profiles", ad(s.listWorkImportProfiles))
	mux.HandleFunc("POST /api/v1/import-profiles", ad(s.saveWorkImportProfile))
	mux.HandleFunc("PUT /api/v1/import-profiles/{pid}", ad(s.saveWorkImportProfile))
	mux.HandleFunc("DELETE /api/v1/import-profiles/{pid}", ad(s.deleteWorkImportProfile))
	mux.HandleFunc("GET /api/v1/imports/{id}", ad(s.getImportRun))
	mux.HandleFunc("PUT /api/v1/imports/{id}/mapping", ad(s.saveImportMapping))
	mux.HandleFunc("GET /api/v1/imports/{id}/suggest", ad(s.suggestImportMapping))
	mux.HandleFunc("POST /api/v1/imports/{id}/profile/{pid}", ad(s.applyImportProfile))
	mux.HandleFunc("POST /api/v1/imports/{id}/preview", ad(s.previewImportRun))
	mux.HandleFunc("POST /api/v1/imports/{id}/start", ad(s.startImportRun))
	mux.HandleFunc("POST /api/v1/imports/{id}/rollback", ad(s.rollbackImportRun))
}

// listImportRuns elenca le ultime importazioni dell'organizzazione, senza analisi ed errori; riservato a chi amministra.
func (s *Server) listImportRuns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Importer.Runs(r.Context(), tx, shared.ActorOf(r, p))
		return itemsResponse[importer.Run]{Items: items}, err
	})
}

// importCatalog restituisce i dati dell'organizzazione che servono alla mappatura di un'importazione; riservato a chi amministra.
func (s *Server) importCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*importer.Catalog, error) {
		return s.Importer.GetCatalog(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// getImportRun restituisce una importazione con il suo stato; riservato a chi amministra.
func (s *Server) getImportRun(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*importer.Run, error) {
		return s.Importer.GetRun(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// uploadImport riceve il CSV in multipart/form-data: campi "source" e "delimiter" (facoltativo)
// prima del campo "file". Il file si legge in streaming.
func (s *Server) uploadImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		shared.WriteProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve Content-Type: multipart/form-data")
		return
	}
	if r.ContentLength > maxImportUpload {
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "import.too_large", "file troppo grande (massimo 512 MB): dividi l'export")
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(15 * time.Minute))
	_ = rc.SetWriteDeadline(time.Now().Add(15 * time.Minute))
	r.Body = http.MaxBytesReader(w, r.Body, maxImportUpload)
	mr, err := r.MultipartReader()
	if err != nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "corpo multipart non valido")
		return
	}
	in := importer.UploadInput{}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			shared.WriteProblem(w, r, http.StatusBadRequest, "import.no_file", "manca il campo «file»")
			return
		}
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "import.too_large", "file troppo grande (massimo 512 MB)")
				return
			}
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "corpo multipart non valido")
			return
		}
		switch part.FormName() {
		case "source", "delimiter":
			b, _ := io.ReadAll(io.LimitReader(part, 64))
			if part.FormName() == "source" {
				in.Source = strings.TrimSpace(string(b))
			} else {
				in.Delimiter = string(b)
			}
			continue
		case "file":
			in.FileName = part.FileName()
			run, err := s.Importer.Upload(r.Context(), p.TenantID, shared.ActorOf(r, p), in, part)
			if err != nil {
				var tooBig *http.MaxBytesError
				if errors.As(err, &tooBig) || strings.Contains(err.Error(), "request body too large") {
					shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "import.too_large", "file troppo grande (massimo 512 MB)")
					return
				}
				s.EngineError(w, r, err)
				return
			}
			shared.WriteJSON(w, http.StatusCreated, run)
			return
		default:
			_, _ = io.Copy(io.Discard, part)
		}
	}
}

// connectImport avvia un'importazione leggendo i dati direttamente da un'API esterna, dopo averne verificato le credenziali.
// Risponde con l'importazione, che resta in verifica finché i dati non sono letti e analizzati.
func (s *Server) connectImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in importer.Connection
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	run, err := s.Importer.Connect(r.Context(), p.TenantID, shared.ActorOf(r, p), in)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, run)
}

// saveImportMapping salva la mappatura di un'importazione e ne rifà l'analisi se cambiano i ruoli delle colonne.
// I problemi della mappatura sono restituiti nella risposta; l'anteprima già calcolata decade.
func (s *Server) saveImportMapping(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in importer.Mapping
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*importer.MappingResult, error) {
		return s.Importer.SaveMapping(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// suggestImportMapping ricalcola la mappatura proposta sui dati attuali dell'organizzazione, per esempio dopo aver invitato persone.
func (s *Server) suggestImportMapping(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*importer.Mapping, error) {
		return s.Importer.Suggest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// applyImportProfile applica un profilo di mappatura a un'importazione: le voci del profilo prendono il posto di quelle proposte.
func (s *Server) applyImportProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*importer.MappingResult, error) {
		return s.Importer.ApplyProfile(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("pid"))
	})
}

// previewImportRun calcola il piano completo dell'importazione senza salvare nulla: conteggi, errori e avvisi riga per riga.
func (s *Server) previewImportRun(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Minute))
	run, err := s.Importer.Preview(r.Context(), p.TenantID, shared.ActorOf(r, p), r.PathValue("id"))
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, run)
}

// startImportRun avvia in background l'importazione dopo l'anteprima, oppure riprende una interrotta o fallita.
// Dopo un riavvio per una importazione da API serve inviare di nuovo il token (e l'email).
func (s *Server) startImportRun(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in startInput
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	var conn *importer.Connection
	if strings.TrimSpace(in.Token) != "" {
		// Il token si inserisce di nuovo dopo un riavvio: il resto della connessione è nell'esecuzione.
		c, err := s.reconnect(r, p, in.Token, in.Email)
		if err != nil {
			s.EngineError(w, r, err)
			return
		}
		conn = c
	}
	run, err := s.Importer.Start(r.Context(), p.TenantID, shared.ActorOf(r, p), r.PathValue("id"), conn)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusAccepted, run)
}

func (s *Server) reconnect(r *http.Request, p *auth.Principal, token, email string) (*importer.Connection, error) {
	var c *importer.Connection
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		c, err = s.Importer.Reconnect(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), token, email)
		return err
	})
	return c, err
}

// rollbackImportRun avvia in background l'annullamento di un'importazione completata o interrotta.
// Si annulla solo se non c'è un'altra importazione in corso; gli elementi toccati dopo l'importazione restano.
func (s *Server) rollbackImportRun(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	run, err := s.Importer.Rollback(r.Context(), p.TenantID, shared.ActorOf(r, p), r.PathValue("id"))
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusAccepted, run)
}

// listWorkImportProfiles elenca i profili di mappatura salvati per le importazioni.
func (s *Server) listWorkImportProfiles(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Importer.Profiles(r.Context(), tx, shared.ActorOf(r, p))
		return itemsResponse[importer.Profile]{Items: items}, err
	})
}

// saveWorkImportProfile crea un profilo di mappatura (senza identificativo nel percorso) o ne modifica uno esistente.
func (s *Server) saveWorkImportProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in importer.ProfileInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	status := http.StatusOK
	if r.PathValue("pid") == "" {
		status = http.StatusCreated
	}
	shared.TenantJSON(s.State, w, r, p, false, status, func(tx pgx.Tx) (*importer.Profile, error) {
		return s.Importer.SaveProfile(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("pid"), in)
	})
}

// deleteWorkImportProfile elimina un profilo di mappatura salvato.
func (s *Server) deleteWorkImportProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Importer.DeleteProfile(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("pid"))
	})
}
