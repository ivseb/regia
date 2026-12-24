package platform

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	pgx "github.com/jackc/pgx/v5"

	adminhttp "regia/internal/api/admin"
	setuphttp "regia/internal/api/setup"
	"regia/internal/api/shared"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/httpwait"
	"regia/internal/platform/i18n"
	"regia/internal/platform/tenant"
)

func (s *Server) platformRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/platform/tenants", s.PlatformAdmin(s.platformTenants))
	mux.HandleFunc("POST /api/v1/platform/tenants", s.PlatformAdmin(s.platformCreateTenant))
	mux.HandleFunc("PATCH /api/v1/platform/tenants/{id}", s.PlatformAdmin(s.platformRenameTenant))
	mux.HandleFunc("POST /api/v1/platform/tenants/{id}/suspend", s.PlatformAdmin(s.platformSetStatus("suspended")))
	mux.HandleFunc("POST /api/v1/platform/tenants/{id}/reactivate", s.PlatformAdmin(s.platformSetStatus("active")))
	mux.HandleFunc("POST /api/v1/platform/tenants/{id}/delete", s.PlatformAdmin(s.platformDeleteTenant))
}

// platformActor è chi agisce nell'audit del tenant: il superamministratore, con il suo membro
// se ne fa parte (altrimenti solo l'account).
func platformActor(p *auth.Principal, tenantID string) tenant.Actor {
	a := tenant.Actor{AccountID: p.AccountID}
	for _, m := range p.Tenants {
		if m.TenantID == tenantID {
			a.MemberID = m.MemberID
		}
	}
	return a
}

// platformRenameTenant cambia il nome (non l'identificativo), con la stessa validazione della creazione.
func (s *Server) platformRenameTenant(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Name string `json:"name"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 {
		shared.ProblemField(w, r, http.StatusUnprocessableEntity, "validation.organizations.name_invalid", "il nome è obbligatorio (massimo 120 caratteri)", "name")
		return
	}
	id := r.PathValue("id")
	err := tenant.Rename(r.Context(), s.DB, id, in.Name, platformActor(p, id))
	if errors.Is(err, tenant.ErrNotFound) {
		shared.WriteProblem(w, r, http.StatusNotFound, "platform.tenant_not_found", "organizzazione inesistente")
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, renamedOut{ID: id, Name: in.Name})
}

// platformSetStatus sospende («suspended») o riattiva («active») un'organizzazione. Quella in cui
// sta lavorando il superamministratore non si sospende: resterebbe senza organizzazione attiva.
func (s *Server) platformSetStatus(status string) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		id := r.PathValue("id")
		if status == "suspended" && p.TenantID == id {
			shared.WriteProblem(w, r, http.StatusConflict, "platform.cannot_suspend_current", "non puoi sospendere l'organizzazione in cui stai lavorando")
			return
		}
		err := tenant.SetStatus(r.Context(), s.DB, id, status, platformActor(p, id))
		if errors.Is(err, tenant.ErrNotFound) {
			shared.WriteProblem(w, r, http.StatusNotFound, "platform.tenant_not_found", "organizzazione inesistente")
			return
		}
		if err != nil {
			s.Internal(w, r, err)
			return
		}
		shared.WriteJSON(w, http.StatusOK, statusOut{ID: id, Status: status})
	}
}

// platformDeleteTenant elimina per sempre un'organizzazione sospesa con tutto ciò che contiene. Chi elimina riscrive
// l'identificativo (confirm): è l'unica conferma che non si dà per abitudine.
func (s *Server) platformDeleteTenant(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Confirm string `json:"confirm"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	// Se il browser smette di aspettare, il lavoro arriva comunque in fondo: a metà non resta mai.
	httpwait.Extend(r.Context(), tenant.DeleteLimit)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), tenant.DeleteLimit)
	defer cancel()
	gone, err := tenant.Delete(ctx, s.DB, id, strings.TrimSpace(in.Confirm), platformActor(p, id))
	switch {
	case errors.Is(err, tenant.ErrNotFound):
		shared.WriteProblem(w, r, http.StatusNotFound, "platform.tenant_not_found", "organizzazione inesistente")
	case errors.Is(err, tenant.ErrNotSuspended):
		shared.WriteProblem(w, r, http.StatusConflict, "platform.delete_requires_suspended", err.Error())
	case errors.Is(err, tenant.ErrConfirmMismatch):
		shared.ProblemField(w, r, http.StatusUnprocessableEntity, "platform.delete_confirm_mismatch", err.Error(), "confirm")
	case err != nil:
		s.Internal(w, r, err)
	default:
		s.Log.Warn("organizzazione eliminata", "tenant_id", id, "slug", gone.Slug, "members", gone.Members, "account_id", p.AccountID,
			"request_id", shared.RequestID(r.Context()))
		w.WriteHeader(http.StatusNoContent)
	}
}

// platformTenants elenca tutte le organizzazioni dell'istanza con il numero di membri, e quelle eliminate; riservato al superamministratore.
func (s *Server) platformTenants(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	rows, err := tenant.List(r.Context(), s.DB)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	deleted, err := tenant.Deletions(r.Context(), s.DB)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, itemsOut{Deleted: deleted, Items: rows})
}

type newTenantBody struct {
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Language string `json:"language"`
	Currency string `json:"base_currency"`
	// AdminEmail è facoltativa: un'altra persona da invitare come amministratore.
	AdminEmail string `json:"admin_email"`
	// Company (di serie vero): la società in cima all'albero con chi entra come Collaboratore
	// (tenant.CreateInput.Company). Falso per un'organizzazione che verrà strutturata subito, come nelle prove.
	Company *bool `json:"company"`
}

// platformCreateTenant crea un'organizzazione; chi la crea ne diventa amministratore con il proprio account.
// Name e slug sono obbligatori, la valuta di base vale EUR se non indicata; con admin_email si invita un'altra persona come amministratore, e se l'invito fallisce l'organizzazione resta creata (invite_error). Uno slug già usato è respinto con conflitto.
func (s *Server) platformCreateTenant(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in newTenantBody
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	in.Name, in.Slug = strings.TrimSpace(in.Name), strings.ToLower(strings.TrimSpace(in.Slug))
	in.Currency, in.AdminEmail = strings.ToUpper(strings.TrimSpace(in.Currency)), strings.ToLower(strings.TrimSpace(in.AdminEmail))
	if in.Currency == "" {
		in.Currency = "EUR"
	}
	bad := func(code, field, msg string) {
		shared.ProblemField(w, r, http.StatusUnprocessableEntity, code, msg, field)
	}
	switch {
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 120:
		bad("validation.organizations.name_invalid", "name", "il nome è obbligatorio (massimo 120 caratteri)")
		return
	case !tenant.ValidSlug(in.Slug):
		bad("validation.organizations.slug_invalid", "slug", "identificativo non valido: minuscole, cifre e trattini, da 2 a 63 caratteri")
		return
	case in.Language != "" && !i18n.OK(in.Language):
		bad("validation.organizations.language_invalid", "language", "lingua non supportata")
		return
	case !setuphttp.CurrencyRe.MatchString(in.Currency):
		bad("validation.organizations.currency_invalid", "base_currency", "valuta non valida: codice di tre lettere, per esempio EUR")
		return
	}
	if in.AdminEmail != "" {
		a, err := mail.ParseAddress(in.AdminEmail)
		if err != nil || a.Address != in.AdminEmail || len(in.AdminEmail) > 254 {
			bad("validation.organizations.admin_email_invalid", "admin_email", "indirizzo email non valido")
			return
		}
	}
	// Chi crea diventa amministratore con il proprio account: nessuna password nuova.
	name := p.DisplayName
	if name == "" {
		name = p.Email
	}
	out, err := tenant.Create(r.Context(), s.DB, tenant.CreateInput{Company: in.Company == nil || *in.Company, Slug: in.Slug, Name: in.Name, AdminEmail: p.Email, AdminName: name,
		BaseCurrency: in.Currency, Language: in.Language, Provision: setuphttp.BaseProvisioners()})
	if errors.Is(err, tenant.ErrSlugTaken) {
		shared.ProblemField(w, r, http.StatusConflict, "validation.organizations.slug_taken", "esiste già un'organizzazione con questo identificativo", "slug")
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	res := createdOut{TenantID: out.TenantID, Slug: in.Slug, Name: in.Name}
	if in.AdminEmail != "" && in.AdminEmail != strings.ToLower(p.Email) {
		inv, err := s.inviteFirstAdmin(r, p, out, in)
		if err != nil {
			// L'organizzazione c'è: l'invito si può rifare da Configurazione → Persone.
			s.Log.Warn("organizzazioni: invito del primo amministratore non riuscito", "error", err, "request_id", shared.RequestID(r.Context()))
			res.InviteError = true
		} else {
			res.Invite = inv
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusCreated, res)
}

// inviteFirstAdmin invita un'altra persona nell'organizzazione appena creata, con il ruolo di amministratore.
func (s *Server) inviteFirstAdmin(r *http.Request, p *auth.Principal, out tenant.Created, in newTenantBody) (*inviteOut, error) {
	ctx := r.Context()
	var roleID string
	if err := s.DB.InTenant(ctx, out.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		roleID, err = tenant.AdminRoleID(ctx, tx)
		return err
	}); err != nil {
		return nil, err
	}
	actor := admin.Actor{TenantID: out.TenantID, AccountID: p.AccountID, MemberID: out.AdminMemberID, SessionID: p.SessionID, IP: shared.ClientIP(r)}
	c, err := s.Administration.Admin.AddMember(ctx, actor, admin.NewMember{Email: in.AdminEmail, Mode: "invite", RoleIDs: []string{roleID}})
	if err != nil {
		return nil, err
	}
	// Il testo dell'email nomina la nuova organizzazione, non quella attiva.
	pc := *p
	pc.TenantID = out.TenantID
	pc.Tenants = append(append([]auth.Membership{}, p.Tenants...), auth.Membership{TenantID: out.TenantID, Slug: in.Slug, Name: in.Name, Status: "active"})
	ah := &adminhttp.Server{State: s.State}
	return &inviteOut{Email: in.AdminEmail, Link: ah.LinkView(c.Link), Emailed: ah.MailLink(ctx, &pc, c.MemberID, in.AdminEmail, c.Link)}, nil
}
