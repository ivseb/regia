package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Progetti e fornitori, terza ondata di correzioni di usabilità:
//
//	POST /api/v1/progress-claims/{id}/revoke              annulla l'accettazione di un SAL (G24)
//	POST /api/v1/deliverables/{id}/revoke                 annulla l'accettazione di un deliverable (G24)
//	POST /api/v1/plan-items/{id}/supplier/contact-invite  invita il contatto del fornitore (G25)
//	PUT  /api/v1/projects/{ref}/deadline                  scadenza del progetto (G27)
//	GET  /api/v1/projects/{ref}/request-candidates        richieste da collegare al progetto (F4)
func (s *Server) projectFixRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/progress-claims/{id}/revoke", inTenant(s.revokeClaim))
	mux.HandleFunc("POST /api/v1/deliverables/{id}/revoke", inTenant(s.revokeDeliverable))
	mux.HandleFunc("POST /api/v1/plan-items/{id}/supplier/contact-invite", inTenant(s.inviteSupplierContact))
	mux.HandleFunc("PUT /api/v1/projects/{ref}/deadline", inTenant(s.setProjectDeadline))
	mux.HandleFunc("GET /api/v1/projects/{ref}/request-candidates", inTenant(s.projectRequestCandidates))
}

type revokeInput struct {
	Note string `json:"note"`
}

func (s *Server) revokeClaim(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in revokeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.proj.RevokeClaim(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Note)
	})
}

func (s *Server) revokeDeliverable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in revokeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.proj.RevokeDeliverable(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Note)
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
	if !decodeJSON(w, r, &in) {
		return
	}
	ref := r.PathValue("id")
	var chk *projects.InviteCheck
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		chk, err = s.proj.ContactInviteCheck(r.Context(), tx, actorOf(r, p), ref, in.Email, in.Name)
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	memberID, invited, emailed := chk.MemberID, false, false
	if memberID == "" {
		out, err := s.adm.admin.AddMember(r.Context(), adminActor(r, p), admin.NewMember{Email: chk.Email, Name: chk.Name, Type: "standard", Mode: "invite"})
		if err != nil {
			s.adminError(w, r, err)
			return
		}
		memberID, invited = out.MemberID, true
		emailed = s.mailLink(r.Context(), p, out.MemberID, chk.Email, out.Link)
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		v, err := s.proj.LinkInvitedContact(r.Context(), tx, actorOf(r, p), chk.WorkPackageID, memberID, invited)
		return map[string]any{"supplier": v, "invited": invited, "emailed": emailed}, err
	})
}

func (s *Server) setProjectDeadline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Deadline string `json:"deadline"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Plan, error) {
		return s.proj.SetDeadline(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in.Deadline)
	})
}

func (s *Server) projectRequestCandidates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		list, err := s.proj.RequestCandidates(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("q"))
		return map[string]any{"items": list}, err
	})
}
