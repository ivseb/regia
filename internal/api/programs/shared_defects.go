package programs

import (
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	pgx "github.com/jackc/pgx/v5"

	collabhttp "regia/internal/api/collab"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/collab"
	"regia/internal/modules/programs"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) defectRoutes(m *http.ServeMux) {
	const base = "/api/v1/work/defects"
	m.HandleFunc("GET "+base, s.SessionOnly(s.listDefects))
	m.HandleFunc("POST "+base, s.SessionOnly(s.reportDefect))
	m.HandleFunc("POST "+base+"/{id}/updates", s.SessionOnly(s.changeDefect))
	m.HandleFunc("POST "+base+"/{id}/evidence", s.SessionOnly(s.uploadEvidence))
	m.HandleFunc("GET "+base+"/evidence/{id}", s.SessionOnly(s.getEvidence))
}

// listDefects elenca i difetti condivisi visibili a chi chiama, con le azioni che può fare su ciascuno.
func (s *Server) listDefects(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantRawJSON[[]programs.DefectView](s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) {
		return programs.Defects(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// reportDefect segnala un difetto nel team configurato e risponde con il suo id; la chiave della richiesta evita il doppio invio.
func (s *Server) reportDefect(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in programs.Report
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (map[string]string, error) {
		id, err := programs.ReportDefect(r.Context(), tx, s.Engine, shared.ActorOf(r, p), in)
		return map[string]string{"id": id}, err
	})
}

// changeDefect registra un aggiornamento di un difetto (un'azione sulla fase o una nota) e avvisa i partecipanti, tranne che per le note interne.
// Se l'azione cambia fase e la revisione non è più quella letta risponde con un conflitto.
func (s *Server) changeDefect(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in programs.Update
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, programs.ChangeDefect(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// uploadEvidence allega una prova a un difetto, caricando un file (campo file, multipart) con una motivazione facoltativa (reason).
// Serve poter allegare al difetto; se l'archivio dei file non è attivo risponde «non trovato».
func (s *Server) uploadEvidence(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	id := r.PathValue("id")
	ctx := r.Context()
	a := shared.ActorOf(r, p)
	if s.Collab.Files == nil {
		s.EngineError(w, r, engine.ErrNotFound)
		return
	}
	err := s.DB.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error { return programs.MayAttach(ctx, tx, a, id) })
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	limit := s.Collab.MaxUpload
	r.Body = http.MaxBytesReader(w, r.Body, limit+(1<<20))
	file, h, err := r.FormFile("file")
	if err != nil {
		(&collabhttp.Server{State: s.State}).UploadError(w, r, err, limit)
		return
	}
	defer file.Close()
	b, err := s.Collab.Files.Put(file, limit, h.Filename)
	if err != nil {
		(&collabhttp.Server{State: s.State}).UploadError(w, r, err, limit)
		return
	}
	in := programs.Update{Action: "attach", File: collab.CleanName(h.Filename), Hash: b.SHA256, Reason: r.FormValue("reason")}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) { return nil, programs.ChangeDefect(ctx, tx, a, id, in) })
}

// getEvidence scarica una prova allegata a un difetto, come file da salvare; serve poter vedere il difetto.
func (s *Server) getEvidence(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.Collab.Files == nil {
		s.EngineError(w, r, engine.ErrNotFound)
		return
	}
	var name, hash string
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var e error
		name, hash, e = programs.Evidence(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return e
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	f, err := s.Collab.Files.Open(hash)
	if err != nil {
		s.EngineError(w, r, engine.ErrNotFound)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, name, time.Time{}, f)
}
