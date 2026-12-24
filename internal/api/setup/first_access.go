package setup

import (
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"regia/internal/api/shared"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

var setupSlug = regexp.MustCompile("^[a-z0-9][a-z0-9-]{1,62}$")

// initialSetup configura la prima organizzazione di un'istanza appena installata e ne crea l'amministratore.
// Serve il codice di avvio (campo code); con i campi non validi risponde 422 e, se l'istanza è già configurata, il codice è respinto.
func (s *Server) initialSetup(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code, Name, Slug, Language, Currency, Email, Password string }
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.WithSetupCode(w, r, in.Code, func(invalidate, deny func()) {
		in.Email = strings.TrimSpace(in.Email)
		in.Name = strings.TrimSpace(in.Name)
		addr, err := mail.ParseAddress(in.Email)
		if err != nil || addr.Address != in.Email || in.Name == "" || utf8.RuneCountInString(in.Name) > 120 || !setupSlug.MatchString(in.Slug) || !CurrencyRe.MatchString(in.Currency) || (in.Language != "it" && in.Language != "en") || auth.ValidatePassword(in.Password) != nil {
			shared.WriteProblem(w, r, 422, "auth.setup_fields", "controlla nome, identificativo, lingua, valuta, email e password")
			return
		}
		_, err = tenant.Create(r.Context(), s.DB, tenant.CreateInput{FirstInstance: true, Company: true, Slug: in.Slug, Name: in.Name, Language: in.Language, BaseCurrency: in.Currency, AdminEmail: in.Email, AdminPassword: in.Password, Provision: BaseProvisioners()})
		if errors.Is(err, tenant.ErrInitialized) {
			invalidate()
			deny()
			return
		}
		if err != nil {
			s.Internal(w, r, err)
			return
		}
		invalidate()
		w.WriteHeader(http.StatusNoContent)
	})
}
