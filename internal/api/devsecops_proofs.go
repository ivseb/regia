package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

func (s *Server) proofRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/v1/devsecops/vuln/items/{id}/handoff", reads(rbac.VulnRead, s.vulnHandoff))
	mux.HandleFunc("GET /api/v1/devsecops/env-matrix/exposure", reads(rbac.VulnRead, s.serviceExposure))
	mux.HandleFunc("GET /api/v1/devsecops/artifact-evidence", reads(rbac.VulnRead, s.artifactProofs))
	mux.HandleFunc("POST /api/v1/devsecops/artifact-evidence", inTenant(s.addArtifactProof))
	mux.HandleFunc("POST /api/v1/devsecops/artifact-evidence/exceptions", reads(rbac.VulnRead, s.waiveArtifact))
	mux.HandleFunc("GET /api/v1/tenant/cve-gaps", can(rbac.TenantAdmin, s.cveRecoveryHistory))
	mux.HandleFunc("GET /api/v1/tenant/cve-gaps/{id}", can(rbac.TenantAdmin, s.getCVEGap))
}
func (s *Server) vulnHandoff(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.HandoffInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.dso.SetHandoff(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}
func (s *Server) artifactProofs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	key := devsecops.ArtifactKey{Service: q.Get("service"), Version: q.Get("version"), Digest: q.Get("digest"), Commit: q.Get("commit")}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.ArtifactEvidence(r.Context(), tx, actorOf(r, p), key)
	})
}
func (s *Server) addArtifactProof(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ArtifactInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		id, err := s.dso.AddArtifactProof(r.Context(), tx, actorOf(r, p), in)
		return map[string]string{"id": id}, err
	})
}
func (s *Server) waiveArtifact(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ArtifactWaiver
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		id, err := s.dso.WaiveArtifact(r.Context(), tx, actorOf(r, p), in)
		return map[string]string{"id": id}, err
	})
}

func (s *Server) serviceExposure(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.dso.ServiceExposures(r.Context(), tx, actorOf(r, p), r.URL.Query().Get("service"))
		return map[string]any{"items": items}, err
	})
}
