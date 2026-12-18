package api

import (
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http"
	"net/url"
	"regia/internal/engine"
	"regia/internal/modules/collab"
	"regia/internal/modules/workareas"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"time"
)

func (s *Server) areaSession(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return inTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.MemberID == "" || p.TokenID != "" || p.AuthMethod == "oauth" {
			s.engineError(w, r, engine.ErrForbidden)
			return
		}
		h(w, r, p)
	})
}
func (s *Server) defectRoutes(m *http.ServeMux) {
	const base = "/api/v1/work/defects"
	m.HandleFunc("GET "+base, s.areaSession(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (json.RawMessage, error) { return workareas.Defects(r.Context(), tx, actorOf(r, p)) })
	}))
	m.HandleFunc("POST "+base, s.areaSession(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in workareas.Report
		if !decodeJSON(w, r, &in) {
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (map[string]string, error) {
			id, err := workareas.ReportDefect(r.Context(), tx, s.eng, actorOf(r, p), in)
			return map[string]string{"id": id}, err
		})
	}))
	m.HandleFunc("POST "+base+"/{id}/updates", s.areaSession(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in workareas.Update
		if !decodeJSON(w, r, &in) {
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
			return nil, workareas.ChangeDefect(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
		})
	}))
	m.HandleFunc("POST "+base+"/{id}/evidence", s.areaSession(s.uploadEvidence))
	m.HandleFunc("GET "+base+"/evidence/{id}", s.areaSession(s.getEvidence))
}

func (s *Server) uploadEvidence(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	id := r.PathValue("id")
	ctx := r.Context()
	a := actorOf(r, p)
	if s.collab.Files == nil {
		s.engineError(w, r, engine.ErrNotFound)
		return
	}
	err := s.db.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error { return workareas.MayAttach(ctx, tx, a, id) })
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	limit := s.collab.MaxUpload
	r.Body = http.MaxBytesReader(w, r.Body, limit+(1<<20))
	file, h, err := r.FormFile("file")
	if err != nil {
		s.uploadError(w, r, err, limit)
		return
	}
	defer file.Close()
	b, err := s.collab.Files.Put(file, limit, h.Filename)
	if err != nil {
		s.uploadError(w, r, err, limit)
		return
	}
	in := workareas.Update{Action: "attach", File: collab.CleanName(h.Filename), Hash: b.SHA256, Reason: r.FormValue("reason")}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) { return nil, workareas.ChangeDefect(ctx, tx, a, id, in) })
}

func (s *Server) getEvidence(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.collab.Files == nil {
		s.engineError(w, r, engine.ErrNotFound)
		return
	}
	var name, hash string
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var e error
		name, hash, e = workareas.Evidence(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		return e
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	f, err := s.collab.Files.Open(hash)
	if err != nil {
		s.engineError(w, r, engine.ErrNotFound)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, name, time.Time{}, f)
}
