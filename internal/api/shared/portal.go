package shared

import (
	"net/http"
	"unicode/utf8"

	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// PortalOnly: la persona è un richiedente del portale e non ha la lettura degli elementi.
func PortalOnly(p *auth.Principal) bool {
	return p.MemberType == "requester" && !p.Can(rbac.ElementRead)
}

// InternalOnly nega la rotta al richiedente del portale: asset, mappa dei processi, responsabili e impostazioni
// sensibili della configurazione, periodi e albero del budget, spazi di lavoro.
func InternalOnly(h func(http.ResponseWriter, *http.Request, *auth.Principal)) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if PortalOnly(p) {
			WriteProblem(w, r, http.StatusForbidden, "auth.portal_only", "questa pagina non fa parte del portale")
			return
		}
		h(w, r, p)
	}
}

// PortalNamesOnly: per il richiedente gli elenchi di persone, gruppi e team non si sfogliano. Si cerca per nome
// (almeno due lettere, come lo sponsor nel modulo del portale) o si chiede il nome di voci già scelte.
func PortalNamesOnly(p *auth.Principal, q string, ids []string) (restricted, search bool) {
	if !PortalOnly(p) {
		return false, true
	}
	return true, len(ids) > 0 || utf8.RuneCountInString(q) >= 2
}

// NameOnly riduce una voce al nome: id, chiave, codice e nome, senza il resto della scheda.
type NameOnly struct {
	ID   string  `json:"id"`
	Key  string  `json:"key,omitempty"`
	Code *string `json:"code,omitempty"`
	Name string  `json:"name"`
}
