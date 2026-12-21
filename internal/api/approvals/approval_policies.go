package approvals

import (
	"errors"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	configurationhttp "regia/internal/api/configuration"
	"regia/internal/api/shared"
	"regia/internal/engine/approval"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// «Chi approva»: politiche di approvazione modificabili (configurazione delegata; docs/development/who-approves.md). Leggere serve element.read; modificare il permesso d'area della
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
	mux.HandleFunc("GET "+base, shared.InTenant(s.listApprovalPolicies))
	mux.HandleFunc("POST "+base, shared.InTenant(s.createApprovalPolicy))
	mux.HandleFunc("GET "+base+"/approvers", shared.InTenant(s.approvalPolicyApprovers))
	mux.HandleFunc("GET "+base+"/{id}", shared.InTenant(s.getApprovalPolicy))
	mux.HandleFunc("GET "+base+"/{id}/history", shared.InTenant(s.approvalPolicyHistory))
	mux.HandleFunc("POST "+base+"/{id}/preview", shared.InTenant(s.previewApprovalPolicy))
	mux.HandleFunc("PUT "+base+"/{id}", shared.InTenant(s.saveApprovalPolicy))
}

// policyJSON è tenantJSON con il conflitto di versione tradotto in 409 con il suo code.
func policyJSON[T any](s *Server, w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, fn func(tx pgx.Tx) (T, error)) {
	var out T
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: readOnly}, func(tx pgx.Tx) error {
		var err error
		out, err = fn(tx)
		return err
	})
	switch {
	case errors.Is(err, approval.ErrPolicyChanged):
		shared.WriteProblem(w, r, http.StatusConflict, "approval.policy_changed", err.Error())
	case err != nil:
		s.EngineError(w, r, err)
	default:
		shared.WriteJSON(w, http.StatusOK, out)
	}
}

func (s *Server) listApprovalPolicies(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := approval.PolicyFilter{Process: q.Get("process"), Stage: q.Get("stage"), Area: q.Get("area")}
	policyJSON(s, w, r, p, true, func(tx pgx.Tx) (policyListResponse, error) {
		items, err := s.Approvals.Policies(r.Context(), tx, shared.ActorOf(r, p), f)
		return policyListResponse{items}, err
	})
}

func (s *Server) approvalPolicyApprovers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	policyJSON(s, w, r, p, true, func(tx pgx.Tx) (policyApproversResponse, error) {
		roles, bodies, groups, err := approval.Approvers(r.Context(), tx, shared.ActorOf(r, p))
		return policyApproversResponse{roles, bodies, groups}, err
	})
}

func (s *Server) getApprovalPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	policyJSON(s, w, r, p, true, func(tx pgx.Tx) (*approval.PolicyDetail, error) {
		return s.Approvals.PolicyByID(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) approvalPolicyHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	policyJSON(s, w, r, p, true, func(tx pgx.Tx) (policyHistoryResponse, error) {
		items, err := s.Approvals.PolicyHistory(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return policyHistoryResponse{items}, err
	})
}

func (s *Server) previewApprovalPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Rules approval.Policy `json:"rules"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	policyJSON(s, w, r, p, true, func(tx pgx.Tx) (*approval.Preview, error) {
		return s.Approvals.PreviewPolicy(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Rules)
	})
}

func (s *Server) saveApprovalPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Version int             `json:"version"`
		Rules   approval.Policy `json:"rules"`
		// RestoredFromVersion: «Torna a questa versione» (docs/development/restore-version.md); finisce
		// nell'audit di questo salvataggio, che è quello di sempre.
		RestoredFromVersion int `json:"restored_from_version"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.RestoredFromVersion > 0 {
		// «Torna a questa versione»: il segno finisce nell'audit del salvataggio di sempre.
		r = r.WithContext(audit.WithExtra(r.Context(), "restored_from_version", in.RestoredFromVersion))
	}
	// Modifica sensibile: un responsabile che non amministra la prepara come proposta (quattro occhi).
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VApprovalPolicy, r.PathValue("id"), in, http.StatusOK)
}

func (s *Server) createApprovalPolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Stage string          `json:"stage"`
		Rules approval.Policy `json:"rules"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VApprovalStage, in.Stage, in, http.StatusOK)
}
