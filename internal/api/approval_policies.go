package api

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/approval"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// «Chi approva»: politiche di approvazione modificabili (configurazione delegata, seconda ondata;
// docs/sviluppo/chi-approva.md). Leggere serve element.read; modificare il permesso d'area della
// politica (approval.CanAdminister) oppure tenant.admin.
//
//	GET  /api/v1/approval-policies[?process=<chiave>|stage=<stage>|area=<area>]  → {items: [riassunto]}
//	GET  /api/v1/approval-policies/approvers  → {roles: [{key, name}], bodies: [{key, name}]}
//	POST /api/v1/approval-policies            {stage, rules}  crea la politica di un'area che nasce alla prima modifica
//	GET  /api/v1/approval-policies/{id}       → dettaglio con regole, nomi leggibili e fasi
//	GET  /api/v1/approval-policies/{id}/history → {items: [versione]}
//	POST /api/v1/approval-policies/{id}/preview {rules} → {changes, open_requests, version}
//	PUT  /api/v1/approval-policies/{id}       {version, rules} → dettaglio (409 se la versione è cambiata)
func (s *Server) approvalPolicyRoutes(mux *http.ServeMux) {
	const base = "/api/v1/approval-policies"
	mux.HandleFunc("GET "+base, inTenant(s.listApprovalPolicies))
	mux.HandleFunc("POST "+base, inTenant(s.createApprovalPolicy))
	mux.HandleFunc("GET "+base+"/approvers", inTenant(s.approvalPolicyApprovers))
	mux.HandleFunc("GET "+base+"/{id}", inTenant(s.getApprovalPolicy))
	mux.HandleFunc("GET "+base+"/{id}/history", inTenant(s.approvalPolicyHistory))
	mux.HandleFunc("POST "+base+"/{id}/preview", inTenant(s.previewApprovalPolicy))
	mux.HandleFunc("PUT "+base+"/{id}", inTenant(s.saveApprovalPolicy))
}

// policyJSON è tenantJSON con il conflitto di versione tradotto in 409 con il suo code.
func policyJSON[T any](s *Server, w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, fn func(tx pgx.Tx) (T, error)) {
	var out T
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: readOnly}, func(tx pgx.Tx) error {
		var err error
		out, err = fn(tx)
		return err
	})
	switch {
	case errors.Is(err, approval.ErrPolicyChanged):
		writeProblem(w, r, http.StatusConflict, "approval.policy_changed", err.Error())
	case err != nil:
		s.engineError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, out)
	}
}

func (s *Server) listApprovalPolicies(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := approval.PolicyFilter{Process: q.Get("process"), Stage: q.Get("stage"), Area: q.Get("area")}
	policyJSON(s, w, r, p, true, func(tx pgx.Tx) (any, error) {
		items, err := s.approvals.Policies(r.Context(), tx, actorOf(r, p), f)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) approvalPolicyApprovers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	policyJSON(s, w, r, p, true, func(tx pgx.Tx) (any, error) {
		roles, bodies, groups, err := approval.Approvers(r.Context(), tx, actorOf(r, p))
		return map[string]any{"roles": roles, "bodies": bodies, "groups": groups}, err
	})
}

func (s *Server) getApprovalPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	policyJSON(s, w, r, p, true, func(tx pgx.Tx) (*approval.PolicyDetail, error) {
		return s.approvals.PolicyByID(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) approvalPolicyHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	policyJSON(s, w, r, p, true, func(tx pgx.Tx) (any, error) {
		items, err := s.approvals.PolicyHistory(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) previewApprovalPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Rules approval.Policy `json:"rules"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	policyJSON(s, w, r, p, true, func(tx pgx.Tx) (*approval.Preview, error) {
		return s.approvals.PreviewPolicy(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Rules)
	})
}

func (s *Server) saveApprovalPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Version int             `json:"version"`
		Rules   approval.Policy `json:"rules"`
		// RestoredFromVersion: «Torna a questa versione» (docs/sviluppo/torna-versione.md); finisce
		// nell'audit di questo salvataggio, che è quello di sempre.
		RestoredFromVersion int `json:"restored_from_version"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.RestoredFromVersion > 0 {
		// «Torna a questa versione»: il segno finisce nell'audit del salvataggio di sempre.
		r = r.WithContext(audit.WithExtra(r.Context(), "restored_from_version", in.RestoredFromVersion))
	}
	// Modifica sensibile: un responsabile che non amministra la prepara come proposta (quattro occhi).
	s.submitJSON(w, r, p, vApprovalPolicy, r.PathValue("id"), in, http.StatusOK)
}

func (s *Server) createApprovalPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Stage string          `json:"stage"`
		Rules approval.Policy `json:"rules"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	s.submitJSON(w, r, p, vApprovalStage, in.Stage, in, http.StatusOK)
}
