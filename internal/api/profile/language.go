package profile

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/tenant"
)

var supportedLangs = []string{"it", "en"}

const defaultLang = "it"

// languageChoice è una scelta, anche assente: nil o stringa vuota = nessuna scelta.
type languageChoice struct {
	Locale *string `json:"locale"`
}

// LanguageView è la lingua effettiva di chi chiede, con da dove viene.
type LanguageView struct {
	Effective string   `json:"effective"`
	Source    string   `json:"source"` // member, tenant, browser, default
	Member    *string  `json:"member"`
	Tenant    *string  `json:"tenant"`
	Options   []string `json:"options"`
}

func okLang(v string) bool { return slices.Contains(supportedLangs, v) }

// parseAcceptLanguage sceglie la prima lingua supportata per preferenza (q) tra quelle
// dell'intestazione, anche come sottolingua ("en-GB" → "en"). Vuoto se nessuna è supportata.
func parseAcceptLanguage(h string) string {
	type tag struct {
		lang string
		q    float64
	}
	var tags []tag
	for _, part := range strings.Split(h, ",") {
		fields := strings.Split(strings.TrimSpace(part), ";")
		name := strings.ToLower(strings.TrimSpace(fields[0]))
		if name == "" || name == "*" {
			continue
		}
		q := 1.0
		for _, f := range fields[1:] {
			if v, ok := strings.CutPrefix(strings.TrimSpace(f), "q="); ok {
				if x, err := strconv.ParseFloat(v, 64); err == nil {
					q = x
				}
			}
		}
		if q <= 0 {
			continue
		}
		base, _, _ := strings.Cut(name, "-")
		tags = append(tags, tag{base, q})
	}
	sort.SliceStable(tags, func(i, j int) bool { return tags[i].q > tags[j].q })
	for _, t := range tags {
		if okLang(t.lang) {
			return t.lang
		}
	}
	return ""
}

// resolveLanguage applica la precedenza; member e tenant nil = nessuna scelta.
func resolveLanguage(member, tenant *string, accept string) LanguageView {
	v := LanguageView{Effective: defaultLang, Source: "default", Member: member, Tenant: tenant, Options: supportedLangs}
	switch {
	case member != nil && okLang(*member):
		v.Effective, v.Source = *member, "member"
	case tenant != nil && okLang(*tenant):
		v.Effective, v.Source = *tenant, "tenant"
	default:
		if l := parseAcceptLanguage(accept); l != "" {
			v.Effective, v.Source = l, "browser"
		}
	}
	return v
}

func readTenantLanguage(ctx context.Context, tx pgx.Tx) (*string, error) {
	l, err := tenant.Language(ctx, tx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &l, err
}

// LanguageFor è la lingua effettiva dell'utente nel tenant attivo (o solo dal browser).
func (s *Server) LanguageFor(r *http.Request, p *auth.Principal) (LanguageView, error) {
	var member, tenantLang *string
	if p.TenantID != "" {
		err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
			var err error
			if tenantLang, err = readTenantLanguage(r.Context(), tx); err != nil {
				return err
			}
			member, err = tenant.MemberLanguage(r.Context(), tx, p.MemberID)
			return err
		})
		if err != nil {
			return LanguageView{}, err
		}
	}
	return resolveLanguage(member, tenantLang, r.Header.Get("Accept-Language")), nil
}

// getLanguage restituisce la lingua effettiva della persona, da dove deriva (scelta personale, organizzazione, browser o predefinita) e le lingue supportate.
func (s *Server) getLanguage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	v, err := s.LanguageFor(r, p)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, v)
}

// normalizeLocale: stringa vuota o assente = nessuna scelta; il resto deve essere supportato.
func normalizeLocale(in *string) (*string, bool) {
	if in == nil || *in == "" {
		return nil, true
	}
	return in, okLang(*in)
}

// setMyLanguage salva la lingua scelta dalla persona; un valore vuoto toglie la scelta e si torna a quella dell'organizzazione o del browser.
// Risponde con la lingua effettiva aggiornata; una lingua non supportata è respinta.
func (s *Server) setMyLanguage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in languageChoice
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	loc, ok := normalizeLocale(in.Locale)
	if !ok {
		shared.ValidationProblem(w, r, "locale", "lingua non supportata")
		return
	}
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return tenant.SetMemberLanguage(r.Context(), tx, p.MemberID, loc)
	})
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	s.getLanguage(w, r, p)
}

// setTenantLanguage imposta la lingua dell'organizzazione, o con un valore vuoto la toglie, e lo registra nel registro di audit; riservato a chi amministra.
// Risponde con la lingua effettiva aggiornata.
func (s *Server) setTenantLanguage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in languageChoice
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	loc, ok := normalizeLocale(in.Locale)
	if !ok {
		shared.ValidationProblem(w, r, "locale", "lingua non supportata")
		return
	}
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		ctx := r.Context()
		if loc == nil {
			if err := tenant.ClearLanguage(ctx, tx); err != nil {
				return err
			}
		} else if err := tenant.SetLanguage(ctx, tx, *loc, p.MemberID); err != nil {
			return err
		}
		return audit.Append(ctx, tx, audit.Event{Action: "tenant.language.update", EntityType: "tenant", EntityID: p.TenantID,
			Payload: map[string]any{"locale": loc}, ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: shared.ClientIP(r)})
	})
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	s.getLanguage(w, r, p)
}

// WithBrowserLang porta nel contesto la lingua del browser, per chi non ne ha mai scelta una (langCtx).
func WithBrowserLang(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if l := parseAcceptLanguage(r.Header.Get("Accept-Language")); l != "" {
			r = r.WithContext(i18n.WithBrowser(r.Context(), l))
		}
		next.ServeHTTP(w, r)
	})
}

// languageRoutes registra le rotte della lingua (chiamata da Handler).
func (s *Server) languageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/me/language", shared.InTenant(s.getLanguage))
	mux.HandleFunc("PUT /api/v1/me/language", shared.InTenant(s.setMyLanguage))
	mux.HandleFunc("PUT /api/v1/tenant/language", shared.Can(rbac.TenantAdmin, s.setTenantLanguage))
}
