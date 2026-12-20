package api

import (
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/report"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/tenant"
)

// Organizzazioni (tenant) dall'interfaccia: elenco e creazione, riservati al superamministratore
// dell'istanza (accounts.is_platform_admin, che si dà con «regia platform-admin grant»).
// Le stesse regole di «regia tenant create»: stesse funzioni, stessi moduli di partenza.
// Vedi docs/development/organizations.md.

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

// Provisioners sono le configurazioni iniziali dei moduli di un tenant nuovo: un punto solo,
// usato dal comando «regia tenant create» e dall'interfaccia.
func Provisioners() []tenant.Provisioner {
	out := make([]tenant.Provisioner, 0, 10)
	for _, p := range setupProvisioners() {
		out = append(out, p)
	}
	// Indicatori: il pacchetto di partenza.
	out = append(out, report.ProvisionIndicators)
	return out
}

// platformAdmin richiede una sessione con cookie e il ruolo di superamministratore.
func (s *Server) platformAdmin(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return session(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if !p.IsPlatformAdmin {
			s.log.Warn("organizzazioni: accesso negato, non è superamministratore", "account", p.AccountID, "request_id", requestID(r.Context()))
			writeProblem(w, r, http.StatusForbidden, "platform.admin_required", "riservato al superamministratore dell'istanza")
			return
		}
		h(w, r, p)
	})
}

func (s *Server) platformRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/platform/tenants", s.platformAdmin(s.platformTenants))
	mux.HandleFunc("POST /api/v1/platform/tenants", s.platformAdmin(s.platformCreateTenant))
	mux.HandleFunc("PATCH /api/v1/platform/tenants/{id}", s.platformAdmin(s.platformRenameTenant))
	mux.HandleFunc("POST /api/v1/platform/tenants/{id}/suspend", s.platformAdmin(s.platformSetStatus("suspended")))
	mux.HandleFunc("POST /api/v1/platform/tenants/{id}/reactivate", s.platformAdmin(s.platformSetStatus("active")))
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
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 {
		problemField(w, r, http.StatusUnprocessableEntity, "validation.organizations.name_invalid", "il nome è obbligatorio (massimo 120 caratteri)", "name")
		return
	}
	id := r.PathValue("id")
	err := tenant.Rename(r.Context(), s.db, id, in.Name, platformActor(p, id))
	if errors.Is(err, tenant.ErrNotFound) {
		writeProblem(w, r, http.StatusNotFound, "platform.tenant_not_found", "organizzazione inesistente")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "name": in.Name})
}

// platformSetStatus sospende («suspended») o riattiva («active») un'organizzazione. Quella in cui
// sta lavorando il superamministratore non si sospende: resterebbe senza organizzazione attiva.
func (s *Server) platformSetStatus(status string) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		id := r.PathValue("id")
		if status == "suspended" && p.TenantID == id {
			writeProblem(w, r, http.StatusConflict, "platform.cannot_suspend_current", "non puoi sospendere l'organizzazione in cui stai lavorando")
			return
		}
		err := tenant.SetStatus(r.Context(), s.db, id, status, platformActor(p, id))
		if errors.Is(err, tenant.ErrNotFound) {
			writeProblem(w, r, http.StatusNotFound, "platform.tenant_not_found", "organizzazione inesistente")
			return
		}
		if err != nil {
			s.internal(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": status})
	}
}

func (s *Server) platformTenants(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	rows, err := tenant.List(r.Context(), s.db)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows})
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

func (s *Server) platformCreateTenant(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in newTenantBody
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name, in.Slug = strings.TrimSpace(in.Name), strings.ToLower(strings.TrimSpace(in.Slug))
	in.Currency, in.AdminEmail = strings.ToUpper(strings.TrimSpace(in.Currency)), strings.ToLower(strings.TrimSpace(in.AdminEmail))
	if in.Currency == "" {
		in.Currency = "EUR"
	}
	bad := func(code, field, msg string) {
		problemField(w, r, http.StatusUnprocessableEntity, code, msg, field)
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
	case !currencyRe.MatchString(in.Currency):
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
	out, err := tenant.Create(r.Context(), s.db, tenant.CreateInput{Company: in.Company == nil || *in.Company, Slug: in.Slug, Name: in.Name, AdminEmail: p.Email, AdminName: name,
		BaseCurrency: in.Currency, Language: in.Language, Provision: Provisioners()})
	if errors.Is(err, tenant.ErrSlugTaken) {
		problemField(w, r, http.StatusConflict, "validation.organizations.slug_taken", "esiste già un'organizzazione con questo identificativo", "slug")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	res := map[string]any{"tenant_id": out.TenantID, "slug": in.Slug, "name": in.Name}
	if in.AdminEmail != "" && in.AdminEmail != strings.ToLower(p.Email) {
		inv, err := s.inviteFirstAdmin(r, p, out, in)
		if err != nil {
			// L'organizzazione c'è: l'invito si può rifare da Configurazione → Persone.
			s.log.Warn("organizzazioni: invito del primo amministratore non riuscito", "error", err, "request_id", requestID(r.Context()))
			res["invite_error"] = true
		} else {
			res["invite"] = inv
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, res)
}

// inviteFirstAdmin invita un'altra persona nell'organizzazione appena creata, con il ruolo di amministratore.
func (s *Server) inviteFirstAdmin(r *http.Request, p *auth.Principal, out tenant.Created, in newTenantBody) (map[string]any, error) {
	ctx := r.Context()
	var roleID string
	if err := s.db.InTenant(ctx, out.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		roleID, err = tenant.AdminRoleID(ctx, tx)
		return err
	}); err != nil {
		return nil, err
	}
	actor := admin.Actor{TenantID: out.TenantID, AccountID: p.AccountID, MemberID: out.AdminMemberID, SessionID: p.SessionID, IP: clientIP(r)}
	c, err := s.adm.admin.AddMember(ctx, actor, admin.NewMember{Email: in.AdminEmail, Mode: "invite", RoleIDs: []string{roleID}})
	if err != nil {
		return nil, err
	}
	// Il testo dell'email nomina la nuova organizzazione, non quella attiva.
	pc := *p
	pc.TenantID = out.TenantID
	pc.Tenants = append(append([]auth.Membership{}, p.Tenants...), auth.Membership{TenantID: out.TenantID, Slug: in.Slug, Name: in.Name, Status: "active"})
	return map[string]any{"email": in.AdminEmail, "link": s.linkView(c.Link), "emailed": s.mailLink(ctx, &pc, c.MemberID, in.AdminEmail, c.Link)}, nil
}
