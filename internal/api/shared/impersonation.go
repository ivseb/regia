package shared

import (
	"net/http"

	"regia/internal/platform/auth"
)

// Personal: operazioni sull'identità di chi è entrato (secondo fattore, token API, consensi OAuth,
// cambio di organizzazione). Chi sta simulando un'altra persona non le fa a suo nome: creerebbe un
// accesso che sopravvive alla simulazione. Per il resto vale session (niente token API).
func Personal(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return Session(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.Impersonator != nil {
			WriteProblem(w, r, http.StatusForbidden, "auth.impersonating", auth.ErrImpersonating.Error())
			return
		}
		h(w, r, p)
	})
}

// PersonalTenant: personal con un tenant attivo.
func PersonalTenant(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return Personal(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.TenantID == "" {
			WriteProblem(w, r, http.StatusForbidden, "tenant.required", "nessun tenant attivo")
			return
		}
		h(w, r, p)
	})
}

// ImpersonatorView è chi sta simulando, in /me: l'interfaccia mostra la barra «Stai vedendo Regia come…».
type ImpersonatorView struct {
	ReadOnly    bool   `json:"read_only"`
	MemberID    string `json:"member_id"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
}
