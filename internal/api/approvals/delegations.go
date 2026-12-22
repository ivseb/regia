package approvals

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine/approval"
	"regia/internal/platform/auth"
)

// Sostituti per assenza: a tempo, delle sole approvazioni o di tutti gli incarichi del titolare (docs/development/substitutes.md). Le regole stanno nel motore (approval/substitutes.go):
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
	mux.HandleFunc("GET /api/v1/me/delegations", shared.InTenant(s.listDelegations))
	mux.HandleFunc("POST /api/v1/me/delegations", shared.InTenant(s.createDelegation))
	mux.HandleFunc("DELETE /api/v1/me/delegations/{did}", shared.InTenant(s.revokeDelegation))
	mux.HandleFunc("GET /api/v1/members/{id}/delegations", shared.InTenant(s.listDelegations))
	mux.HandleFunc("POST /api/v1/members/{id}/delegations", shared.InTenant(s.createDelegation))
	mux.HandleFunc("DELETE /api/v1/members/{id}/delegations/{did}", shared.InTenant(s.revokeDelegation))
	// Prima di salvare: il sostituto scelto decide già passi delle stesse approvazioni (?to=<membro>).
	mux.HandleFunc("GET /api/v1/me/delegations/check", shared.InTenant(s.checkDelegation))
	mux.HandleFunc("GET /api/v1/members/{id}/delegations/check", shared.InTenant(s.checkDelegation))
}

// checkDelegation dice, prima di salvare una sostituzione, se il sostituto scelto (`to`) decide già passi delle stesse approvazioni di chi si assenta.
func (s *Server) checkDelegation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	member, ok := delegationMember(w, r, p, false)
	if !ok {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (delegationCheckResponse, error) {
		ws, err := s.Approvals.CheckDelegation(r.Context(), tx, shared.ActorOf(r, p), member, r.URL.Query().Get("to"))
		return delegationCheckResponse{ws}, err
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
		shared.WriteProblem(w, r, http.StatusForbidden, "auth.session_required", "operazione non consentita con un token API")
		return "", false
	}
	return id, true
}

// listDelegations elenca le assenze di una persona e chi sostituisce. Senza `{id}` è chi chiama.
func (s *Server) listDelegations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	member, ok := delegationMember(w, r, p, false)
	if !ok {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (approval.DelegationList, error) {
		return s.Approvals.Delegations(r.Context(), tx, shared.ActorOf(r, p), member)
	})
}

// createDelegation nomina il sostituto di una persona per un periodo di assenza, per le sole approvazioni o per tutti gli incarichi.
// Ognuno nomina il proprio sostituto; chi amministra le persone (`tenant.admin`) anche quello degli altri, e per gli altri serve una sessione, non un token API.
func (s *Server) createDelegation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	member, ok := delegationMember(w, r, p, true)
	if !ok {
		return
	}
	var in approval.NewDelegation
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (approval.CreatedDelegation, error) {
		return s.Approvals.CreateDelegation(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), member, in)
	})
}

// revokeDelegation revoca una sostituzione: se è in corso la chiude adesso, se è futura la cancella. Per un'altra persona servono gli stessi permessi della nomina.
func (s *Server) revokeDelegation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	member, ok := delegationMember(w, r, p, true)
	if !ok {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Approvals.RevokeDelegation(r.Context(), tx, shared.ActorOf(r, p), member, r.PathValue("did"))
	})
}
