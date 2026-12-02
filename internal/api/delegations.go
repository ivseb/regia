package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/approval"
	"regia/internal/platform/auth"
)

// Sostituti per assenza: deleghe a tempo delle approvazioni (configurazione delegata, seconda
// ondata; docs/sviluppo/sostituti.md). Le regole stanno nel motore (approval/sostituti.go):
// ognuno nomina il proprio sostituto, chi amministra le persone (tenant.admin) anche quello degli
// altri, e per gli altri serve una sessione con cookie, non un token API.
//
//	GET    /api/v1/me/delegations                   le mie assenze e chi sostituisco
//	POST   /api/v1/me/delegations                   nomina il mio sostituto {to_member_id, scope, from, to, note}
//	DELETE /api/v1/me/delegations/{id}              revoca (in corso: chiude adesso; futura: cancella)
//	GET    /api/v1/members/{id}/delegations         le stesse cose di un'altra persona
//	POST   /api/v1/members/{id}/delegations         nomina il sostituto di un'altra persona
//	DELETE /api/v1/members/{id}/delegations/{did}   revoca una sostituzione di un'altra persona
func (s *Server) delegationRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/me/delegations", inTenant(s.listDelegations))
	mux.HandleFunc("POST /api/v1/me/delegations", inTenant(s.createDelegation))
	mux.HandleFunc("DELETE /api/v1/me/delegations/{did}", inTenant(s.revokeDelegation))
	mux.HandleFunc("GET /api/v1/members/{id}/delegations", inTenant(s.listDelegations))
	mux.HandleFunc("POST /api/v1/members/{id}/delegations", inTenant(s.createDelegation))
	mux.HandleFunc("DELETE /api/v1/members/{id}/delegations/{did}", inTenant(s.revokeDelegation))
	// Prima di salvare: il sostituto scelto decide già passi delle stesse approvazioni (?to=<membro>).
	mux.HandleFunc("GET /api/v1/me/delegations/check", inTenant(s.checkDelegation))
	mux.HandleFunc("GET /api/v1/members/{id}/delegations/check", inTenant(s.checkDelegation))
}

func (s *Server) checkDelegation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	member, ok := delegationMember(w, r, p, false)
	if !ok {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string]any, error) {
		ws, err := s.approvals.CheckDelegation(r.Context(), tx, actorOf(r, p), member, r.URL.Query().Get("to"))
		return map[string]any{"warnings": ws}, err
	})
}

// delegationMember è la persona della rotta: {id}, oppure chi chiama per /me. Per un'altra persona
// le modifiche vogliono una sessione con cookie (come la gestione delle persone).
func delegationMember(w http.ResponseWriter, r *http.Request, p *auth.Principal, write bool) (string, bool) {
	id := r.PathValue("id")
	if id == "" || id == p.MemberID {
		return p.MemberID, true
	}
	if write && p.TokenID != "" {
		writeProblem(w, r, http.StatusForbidden, "auth.session_required", "operazione non consentita con un token API")
		return "", false
	}
	return id, true
}

func (s *Server) listDelegations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	member, ok := delegationMember(w, r, p, false)
	if !ok {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (approval.DelegationList, error) {
		return s.approvals.Delegations(r.Context(), tx, actorOf(r, p), member)
	})
}

func (s *Server) createDelegation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	member, ok := delegationMember(w, r, p, true)
	if !ok {
		return
	}
	var in approval.NewDelegation
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (approval.CreatedDelegation, error) {
		return s.approvals.CreateDelegation(langCtx(r.Context(), tx, p), tx, actorOf(r, p), member, in)
	})
}

func (s *Server) revokeDelegation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	member, ok := delegationMember(w, r, p, true)
	if !ok {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.approvals.RevokeDelegation(r.Context(), tx, actorOf(r, p), member, r.PathValue("did"))
	})
}
