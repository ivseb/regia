package profile

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/tenant"
)

// Chiavi ammesse: devono coincidere con web/src/appearance.ts.
var (
	appearanceThemes = []string{"atlante", "petrolio", "nebbia", "contrasto"}
	appearanceFonts  = []string{"atkinson", "plex", "source", "public"}
)

const (
	defaultTheme = "atlante"
	defaultFont  = "atkinson"
)

// appearance è una scelta, anche parziale: nil = nessuna scelta a questo livello.
type appearance struct {
	Theme *string `json:"theme"`
	Font  *string `json:"font"`
}

// EffectiveAppearance è l'aspetto da applicare, sempre completo.
type EffectiveAppearance struct {
	Theme string `json:"theme"`
	Font  string `json:"font"`
}

func resolveAppearance(user, tenant appearance) EffectiveAppearance {
	out := EffectiveAppearance{Theme: defaultTheme, Font: defaultFont}
	for _, a := range []appearance{tenant, user} {
		if a.Theme != nil && slices.Contains(appearanceThemes, *a.Theme) {
			out.Theme = *a.Theme
		}
		if a.Font != nil && slices.Contains(appearanceFonts, *a.Font) {
			out.Font = *a.Font
		}
	}
	return out
}

// normalize toglie le stringhe vuote (= nessuna scelta) e verifica le chiavi.
func (a *appearance) normalize() (field string, ok bool) {
	if a.Theme != nil && *a.Theme == "" {
		a.Theme = nil
	}
	if a.Font != nil && *a.Font == "" {
		a.Font = nil
	}
	if a.Theme != nil && !slices.Contains(appearanceThemes, *a.Theme) {
		return "theme", false
	}
	if a.Font != nil && !slices.Contains(appearanceFonts, *a.Font) {
		return "font", false
	}
	return "", true
}

// userAppearance legge la scelta personale dalle preferenze dell'account.
func (s *Server) userAppearance(ctx context.Context, accountID string) (appearance, error) {
	var a appearance
	var raw []byte
	err := s.DB.Global(ctx, func(tx pgx.Tx) error {
		var err error
		raw, err = tenant.AccountAppearance(ctx, tx, accountID)
		return err
	})
	if err != nil {
		return a, err
	}
	err = json.Unmarshal(raw, &a)
	return a, err
}

type tenantAppearance struct {
	appearance
	UpdatedAt *time.Time `json:"updated_at"`
	UpdatedBy *string    `json:"updated_by"`
}

func readTenantAppearance(ctx context.Context, tx pgx.Tx) (tenantAppearance, error) {
	row, err := tenant.ReadAppearance(ctx, tx)
	if errors.Is(err, pgx.ErrNoRows) {
		return tenantAppearance{}, nil
	}
	t := tenantAppearance{appearance: appearance{Theme: row.Theme, Font: row.Font}, UpdatedAt: row.UpdatedAt, UpdatedBy: row.UpdatedBy}
	return t, err
}

// tenantDefault è il default del tenant attivo; vuoto se non c'è un tenant attivo.
func (s *Server) tenantDefault(ctx context.Context, p *auth.Principal) (tenantAppearance, error) {
	var t tenantAppearance
	if p.TenantID == "" {
		return t, nil
	}
	err := s.DB.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		t, err = readTenantAppearance(ctx, tx)
		return err
	})
	return t, err
}

// appearanceAccount è l'account di cui si legge e si salva l'aspetto: quello di chi è entrato.
// Chi simula un'altra persona (impersonate.go) tiene il suo tema e il suo font, e non cambia quelli
// dell'altra, che valgono in tutte le sue organizzazioni.
func appearanceAccount(p *auth.Principal) string {
	account, _ := p.Real()
	return account
}

// AppearanceFor è l'aspetto effettivo dell'utente nel tenant attivo, per /me.
func (s *Server) AppearanceFor(ctx context.Context, p *auth.Principal) (*EffectiveAppearance, error) {
	u, err := s.userAppearance(ctx, appearanceAccount(p))
	if err != nil {
		return nil, err
	}
	t, err := s.tenantDefault(ctx, p)
	if err != nil {
		return nil, err
	}
	e := resolveAppearance(u, t.appearance)
	return &e, nil
}

type preferencesView struct {
	Appearance    appearance          `json:"appearance"`
	TenantDefault *appearance         `json:"tenant_default"`
	Effective     EffectiveAppearance `json:"effective"`
	Options       map[string][]string `json:"options"`
}

func (s *Server) preferencesView(ctx context.Context, p *auth.Principal) (preferencesView, error) {
	u, err := s.userAppearance(ctx, appearanceAccount(p))
	if err != nil {
		return preferencesView{}, err
	}
	t, err := s.tenantDefault(ctx, p)
	if err != nil {
		return preferencesView{}, err
	}
	out := preferencesView{Appearance: u, Effective: resolveAppearance(u, t.appearance),
		Options: map[string][]string{"themes": appearanceThemes, "fonts": appearanceFonts}}
	if p.TenantID != "" {
		out.TenantDefault = &t.appearance
	}
	return out, nil
}

// getPreferences restituisce l'aspetto scelto dalla persona (tema e font), quello predefinito dell'organizzazione, quello effettivo e le opzioni disponibili.
func (s *Server) getPreferences(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	out, err := s.preferencesView(r.Context(), p)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// setPreferences salva il tema e il font scelti dalla persona; una chiave non indicata segue il predefinito dell'organizzazione.
// Risponde con le preferenze aggiornate; un valore non ammesso è respinto.
func (s *Server) setPreferences(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Appearance appearance `json:"appearance"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if field, ok := in.Appearance.normalize(); !ok {
		shared.ValidationProblem(w, r, field, "valore non ammesso per "+field)
		return
	}
	// Si salvano solo le chiavi scelte: una chiave assente segue il default del tenant.
	stored := map[string]string{}
	if in.Appearance.Theme != nil {
		stored["theme"] = *in.Appearance.Theme
	}
	if in.Appearance.Font != nil {
		stored["font"] = *in.Appearance.Font
	}
	err := s.DB.Global(r.Context(), func(tx pgx.Tx) error {
		return tenant.SetAccountAppearance(r.Context(), tx, appearanceAccount(p), stored)
	})
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	s.getPreferences(w, r, p)
}

// getTenantAppearance restituisce l'aspetto predefinito dell'organizzazione, che vale per chi non ha scelto il proprio.
func (s *Server) getTenantAppearance(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (tenantAppearance, error) {
		return readTenantAppearance(r.Context(), tx)
	})
}

// setTenantAppearance salva tema e font predefiniti dell'organizzazione e lo registra nel registro di audit; riservato a chi amministra.
func (s *Server) setTenantAppearance(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in appearance
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if field, ok := in.normalize(); !ok {
		shared.ValidationProblem(w, r, field, "valore non ammesso per "+field)
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (tenantAppearance, error) {
		ctx := r.Context()
		if err := tenant.SaveAppearance(ctx, tx, in.Theme, in.Font, p.MemberID); err != nil {
			return tenantAppearance{}, err
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "tenant.appearance.update", EntityType: "tenant", EntityID: p.TenantID,
			Payload: map[string]any{"theme": in.Theme, "font": in.Font}, ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: shared.ClientIP(r)}); err != nil {
			return tenantAppearance{}, err
		}
		return readTenantAppearance(ctx, tx)
	})
}

// appearanceRoutes registra le rotte dell'aspetto (chiamata da Handler).
func (s *Server) appearanceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/me/preferences", shared.Authed(s.getPreferences))
	mux.HandleFunc("PUT /api/v1/me/preferences", shared.Authed(s.setPreferences))
	mux.HandleFunc("GET /api/v1/tenant/appearance", shared.InTenant(s.getTenantAppearance))
	mux.HandleFunc("PUT /api/v1/tenant/appearance", shared.Can(rbac.TenantAdmin, s.setTenantAppearance))
}
