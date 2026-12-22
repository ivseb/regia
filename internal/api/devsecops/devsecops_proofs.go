package devsecops

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

func (s *Server) proofRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/v1/devsecops/vuln/items/{id}/handoff", shared.Reads(rbac.VulnRead, s.vulnHandoff))
	mux.HandleFunc("GET /api/v1/devsecops/env-matrix/exposure", shared.Reads(rbac.VulnRead, s.serviceExposure))
	mux.HandleFunc("GET /api/v1/devsecops/artifact-evidence", shared.Reads(rbac.VulnRead, s.artifactProofs))
	mux.HandleFunc("POST /api/v1/devsecops/artifact-evidence", shared.InTenant(s.addArtifactProof))
	mux.HandleFunc("POST /api/v1/devsecops/artifact-evidence/exceptions", shared.Reads(rbac.VulnRead, s.waiveArtifact))
	mux.HandleFunc("GET /api/v1/tenant/cve-gaps", shared.Can(rbac.TenantAdmin, s.cveRecoveryHistory))
	mux.HandleFunc("GET /api/v1/tenant/cve-gaps/{id}", shared.Can(rbac.TenantAdmin, s.getCVEGap))
}

// vulnHandoff registra un passaggio di consegne su una vulnerabilità: la assegna al titolare indicato, con un
// sostituto; risponde 204. Titolare e sostituto devono essere diversi e attivi.
func (s *Server) vulnHandoff(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.HandoffInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.DevSecOps.SetHandoff(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// artifactProofs restituisce le prove di un artefatto, individuato da servizio, versione, digest e commit; se
// non individuano un solo rilascio risponde con errore.
func (s *Server) artifactProofs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	key := devsecops.ArtifactKey{Service: q.Get("service"), Version: q.Get("version"), Digest: q.Get("digest"), Commit: q.Get("commit")}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.ArtifactEvidence(r.Context(), tx, shared.ActorOf(r, p), key)
	})
}

// addArtifactProof registra una prova su un artefatto e la scrive nel registro (201). Le prove API le
// inserisce solo chi cura la sicurezza o l'architettura.
func (s *Server) addArtifactProof(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ArtifactInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		id, err := s.DevSecOps.AddArtifactProof(r.Context(), tx, shared.ActorOf(r, p), in)
		return map[string]string{"id": id}, err
	})
}

// waiveArtifact concede una deroga a una prova API bloccante (201). Solo chi cura la sicurezza.
func (s *Server) waiveArtifact(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ArtifactWaiver
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		id, err := s.DevSecOps.WaiveArtifact(r.Context(), tx, shared.ActorOf(r, p), in)
		return map[string]string{"id": id}, err
	})
}

// serviceExposure elenca per ambiente l'ultima installazione riuscita di un servizio con le CVE dei rapporti
// recenti.
func (s *Server) serviceExposure(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.DevSecOps.ServiceExposures(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("service"))
		return itemsOut{Items: items}, err
	})
}
