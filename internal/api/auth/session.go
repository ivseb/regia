package auth

import (
	"errors"
	"maps"
	"net/http"
	"slices"

	profilehttp "regia/internal/api/profile"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// login accede con email e password.
// Se serve il secondo fattore non apre la sessione: risponde 200 con `mfa_required` e una sfida da completare con `POST /auth/mfa/verify` (o con la configurazione). Altrimenti imposta il cookie di sessione e restituisce i dati della persona; le credenziali sbagliate danno 401 e troppi tentativi 429.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in loginRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	token, err := s.Auth.Login(r.Context(), in.Email, in.Password, shared.ClientIP(r), r.UserAgent())
	// Password giusta ma serve il secondo fattore (mfa.go): niente sessione, una sfida.
	if s.mfaChallengeResponse(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		shared.WriteProblem(w, r, http.StatusUnauthorized, "auth.invalid_credentials", err.Error())
		return
	case errors.Is(err, auth.ErrPasswordDisabled):
		shared.WriteProblem(w, r, http.StatusForbidden, "auth.password_disabled", err.Error())
		return
	case errors.Is(err, auth.ErrRateLimited):
		w.Header().Set("Retry-After", "900")
		shared.WriteProblem(w, r, http.StatusTooManyRequests, "auth.rate_limited", err.Error())
		return
	case err != nil:
		s.Internal(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: shared.SessionCookie, Value: token, Path: "/",
		HttpOnly: true, Secure: !s.Dev, SameSite: http.SameSiteLaxMode,
		MaxAge: int(s.SessionTTL.Seconds()),
	})
	p, err := s.Auth.Authenticate(r.Context(), token)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	out := meView(p)
	s.decorateLanguage(r, p, &out)
	s.decorateMe(r.Context(), p, &out)
	shared.WriteJSON(w, http.StatusOK, out)
}

// logout chiude la sessione della persona che chiama e cancella il cookie.
func (s *Server) logout(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Auth.Logout(r.Context(), p); err != nil {
		s.Internal(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: shared.SessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: !s.Dev, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}

type me struct {
	AccountID   string            `json:"account_id"`
	Email       string            `json:"email"`
	DisplayName string            `json:"display_name"`
	Tenants     []auth.Membership `json:"tenants"`
	// IsPlatformAdmin: superamministratore dell'istanza (può creare organizzazioni).
	IsPlatformAdmin bool `json:"is_platform_admin"`
	// OtherTenants: solo per il superamministratore, le organizzazioni attive di cui non fa
	// (ancora) parte. Sceglierne una lo fa entrare d'ufficio come amministratore (switchTenant).
	OtherTenants []tenant.OpenTenant `json:"other_tenants,omitempty"`
	Active       *activeTenant       `json:"active_tenant"`
	// Appearance è l'aspetto effettivo (tema e font); solo in GET /me.
	Appearance *profilehttp.EffectiveAppearance `json:"appearance,omitempty"`
	// Language è la lingua effettiva dell'interfaccia (membro, tenant, Accept-Language).
	Language *profilehttp.LanguageView `json:"language,omitempty"`
	// ImpersonatedBy: chi amministra sta simulando questa persona (impersonate.go); assente altrimenti.
	ImpersonatedBy *shared.ImpersonatorView `json:"impersonated_by,omitempty"`
}

type activeTenant struct {
	TenantID    string   `json:"tenant_id"`
	MemberID    string   `json:"member_id"`
	MemberType  string   `json:"member_type"`
	Permissions []string `json:"permissions"`
	// UnitPermissions: permessi dati solo da incarichi su unità, validi nel loro perimetro.
	UnitPermissions []string `json:"unit_permissions,omitempty"`
	// Modules: chiave del modulo → acceso (tutti accesi se il tenant non ha scelto).
	Modules map[string]bool `json:"modules"`
	// MenuProfile: «auditor» per il revisore (menu ridotto ai moduli di controllo), vuoto altrimenti.
	MenuProfile string   `json:"menu_profile"`
	CVEOnly     bool     `json:"cve_only,omitempty"`
	CVEFeatures []string `json:"cve_features"`
	// Config: aree e oggetti di configurazione di cui la persona è responsabile (incarichi di gestore e
	// permessi d'area). Vuoto per chi amministra, che vede tutto: serve al menu e all'indice.
	Config []engine.ConfigMineArea `json:"config"`
	// Committees: la persona siede in un organo (presidente, segretario o membro): il menu ha «Comitati».
	Committees bool `json:"committees"`
	Discovery  bool `json:"discovery,omitempty"`
	// OwnRisks: la persona è titolare, segnalatore o assegnataria di almeno un rischio o incidente. Il menu le
	// lascia «Rischi e incidenti» anche se non legge i registri (lettura per modulo): lì trova i suoi.
	OwnRisks bool `json:"own_risks"`
	// LeadsTeam: la persona è referente di almeno un team. Il menu le lascia «Vulnerabilità» anche se non le
	// legge tutte: lì trova quelle del suo team.
	LeadsTeam bool `json:"leads_team"`
	// ManagesUnits: la persona guida almeno un'unità. Il menu le dà «Il mio reparto», dove assegna gli
	// incarichi delegabili del suo sottoalbero.
	ManagesUnits bool `json:"manages_units,omitempty"`
	// LedUnitKinds: il tipo di ognuna delle unità che guida; il nome della voce di menu segue quante e quali sono.
	LedUnitKinds []string `json:"led_unit_kinds,omitempty"`
	// RequestUnits: dove apre richieste chi modifica solo per incarico su unità (demand/request_units.go).
	RequestUnits []demand.RequestUnit `json:"request_units,omitempty"`
	// OwnerUnits: le unità da proporre quando si crea un elemento; assente dove non ci sono divisioni o reparti.
	OwnerUnits *demand.OwnerUnits `json:"owner_units,omitempty"`
}

func meView(p *auth.Principal) me {
	out := me{AccountID: p.AccountID, Email: p.Email, DisplayName: p.DisplayName, Tenants: p.Tenants, IsPlatformAdmin: p.IsPlatformAdmin}
	if out.Tenants == nil {
		out.Tenants = []auth.Membership{}
	}
	if p.TenantID != "" {
		out.Active = &activeTenant{TenantID: p.TenantID, MemberID: p.MemberID, MemberType: p.MemberType, Permissions: p.Permissions,
			UnitPermissions: slices.Sorted(maps.Keys(p.UnitPermissions))}
	}
	if i := p.Impersonator; i != nil {
		out.ImpersonatedBy = &shared.ImpersonatorView{MemberID: i.MemberID, DisplayName: i.DisplayName, Email: i.Email, ReadOnly: p.Preview}
	}
	return out
}

// me restituisce i dati della persona che chiama e della sua sessione, con aspetto e lingua.
func (s *Server) me(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	out := meView(p)
	if a, err := (&profilehttp.Server{State: s.State}).AppearanceFor(r.Context(), p); err != nil {
		s.Log.Warn("aspetto non disponibile", "error", err, "request_id", shared.RequestID(r.Context()))
	} else {
		out.Appearance = a
	}
	s.decorateLanguage(r, p, &out)
	s.decorateMe(r.Context(), p, &out)
	shared.WriteJSON(w, http.StatusOK, out)
}

// decorateLanguage aggiunge a /me la lingua effettiva; se manca, il client usa quella del browser.
func (s *Server) decorateLanguage(r *http.Request, p *auth.Principal, out *me) {
	if l, err := (&profilehttp.Server{State: s.State}).LanguageFor(r, p); err != nil {
		s.Log.Warn("lingua non disponibile", "error", err, "request_id", shared.RequestID(r.Context()))
	} else {
		out.Language = &l
	}
}

// switchTenant passa a un'altra organizzazione della persona e restituisce i suoi dati aggiornati.
// Risponde 403 se non ne fa parte o è sospesa; l'amministratore dell'istanza entra d'ufficio in qualunque organizzazione, con una voce nel registro dell'organizzazione.
func (s *Server) switchTenant(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		TenantID string `json:"tenant_id"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	// L'amministratore dell'istanza amministra ogni organizzazione: se non ne fa parte, o non ne è
	// amministratore, ci entra d'ufficio (con la voce nell'audit dell'organizzazione).
	if p.IsPlatformAdmin {
		_, err := tenant.JoinAsPlatformAdmin(r.Context(), s.DB, in.TenantID, p.AccountID)
		switch {
		case errors.Is(err, tenant.ErrNotFound):
			shared.WriteProblem(w, r, http.StatusNotFound, "platform.tenant_not_found", "organizzazione inesistente")
			return
		case errors.Is(err, tenant.ErrSuspended):
			shared.WriteProblem(w, r, http.StatusForbidden, "tenant.suspended", auth.ErrTenantSuspended.Error())
			return
		case err != nil:
			s.Internal(w, r, err)
			return
		}
		if err := s.Auth.ReloadTenants(r.Context(), p); err != nil {
			s.Internal(w, r, err)
			return
		}
	}
	err := s.Auth.SwitchTenant(r.Context(), p, in.TenantID)
	if errors.Is(err, auth.ErrNotMember) {
		shared.WriteProblem(w, r, http.StatusForbidden, "tenant.not_member", err.Error())
		return
	}
	if errors.Is(err, auth.ErrTenantSuspended) {
		shared.WriteProblem(w, r, http.StatusForbidden, "tenant.suspended", err.Error())
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	out := meView(p)
	s.decorateLanguage(r, p, &out)
	s.decorateMe(r.Context(), p, &out)
	shared.WriteJSON(w, http.StatusOK, out)
}
