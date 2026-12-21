package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	adminhttp "regia/internal/api/admin"
	"regia/internal/api/shared"
	"regia/internal/modules/projects"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Progetti e fornitori:
//
//	POST /api/v1/progress-claims/{id}/revoke              annulla l'accettazione di un SAL
//	POST /api/v1/deliverables/{id}/revoke                 annulla l'accettazione di un deliverable
//	POST /api/v1/plan-items/{id}/supplier/contact-invite  invita il contatto del fornitore
//	PUT  /api/v1/projects/{ref}/deadline                  scadenza del progetto
//	GET  /api/v1/projects/{ref}/request-candidates        richieste da collegare al progetto
func (s *Server) projectFixRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/progress-claims/{id}/revoke", shared.InTenant(s.revokeClaim))
	mux.HandleFunc("POST /api/v1/deliverables/{id}/revoke", shared.InTenant(s.revokeDeliverable))
	mux.HandleFunc("POST /api/v1/plan-items/{id}/supplier/contact-invite", shared.InTenant(s.inviteSupplierContact))
	mux.HandleFunc("PUT /api/v1/projects/{ref}/deadline", shared.InTenant(s.setProjectDeadline))
	mux.HandleFunc("GET /api/v1/projects/{ref}/request-candidates", shared.InTenant(s.projectRequestCandidates))
}

type revokeInput struct {
	Note string `json:"note"`
}

func (s *Server) revokeClaim(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in revokeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.RevokeClaim(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}

func (s *Server) revokeDeliverable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in revokeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.RevokeDeliverable(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}

// inviteSupplierContact: il controllo (chi invita, email), l'invito vero e proprio con il pacchetto
// admin (membro invitato, nessun ruolo d'organizzazione, link per email se la posta è configurata)
// e il collegamento al work package. Il link non torna mai a chi invita: se la posta manca, lo
// rimanda l'amministratore, che riceve l'avviso.
func (s *Server) inviteSupplierContact(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Email string `json:"email"`
		Name  string `json:"display_name"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ref := r.PathValue("id")
	var chk *projects.InviteCheck
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		chk, err = s.Projects.ContactInviteCheck(r.Context(), tx, shared.ActorOf(r, p), ref, in.Email, in.Name)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	memberID, invited, emailed := chk.MemberID, false, false
	if memberID == "" {
		out, err := s.Administration.Admin.AddMember(r.Context(), shared.AdminActor(r, p), admin.NewMember{Email: chk.Email, Name: chk.Name, Type: "standard", Mode: "invite"})
		if err != nil {
			s.AdminError(w, r, err)
			return
		}
		memberID, invited = out.MemberID, true
		emailed = (&adminhttp.Server{State: s.State}).MailLink(r.Context(), p, out.MemberID, chk.Email, out.Link)
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		v, err := s.Projects.LinkInvitedContact(r.Context(), tx, shared.ActorOf(r, p), chk.WorkPackageID, memberID, invited)
		return map[string]any{"supplier": v, "invited": invited, "emailed": emailed}, err
	})
}

func (s *Server) setProjectDeadline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Deadline string `json:"deadline"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Plan, error) {
		return s.Projects.SetDeadline(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Deadline)
	})
}

func (s *Server) projectRequestCandidates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		list, err := s.Projects.RequestCandidates(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("q"))
		return map[string]any{"items": list}, err
	})
}
