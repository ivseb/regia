package api

import (
	"net/http"
	"unicode/utf8"

	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// Letture del richiedente (portale). Chi entra solo dal portale non sfoglia i registri dell'organizzazione:
// gli restano i nomi che servono a compilare e a leggere le sue richieste. Le rotte qui sotto prima rispondevano
// a chiunque fosse dentro; il portale non le usa.

// portalOnly: la persona è un richiedente del portale e non ha la lettura degli elementi.
func portalOnly(p *auth.Principal) bool {
	return p.MemberType == "requester" && !p.Can(rbac.ElementRead)
}

// internalOnly nega la rotta al richiedente del portale: asset, mappa dei processi, responsabili e impostazioni
// sensibili della configurazione, periodi e albero del budget, spazi di lavoro.
func internalOnly(h func(http.ResponseWriter, *http.Request, *auth.Principal)) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if portalOnly(p) {
			writeProblem(w, r, http.StatusForbidden, "auth.portal_only", "questa pagina non fa parte del portale")
			return
		}
		h(w, r, p)
	}
}

// portalNamesOnly: per il richiedente gli elenchi di persone, gruppi e team non si sfogliano. Si cerca per nome
// (almeno due lettere, come lo sponsor nel modulo del portale) o si chiede il nome di voci già scelte.
func portalNamesOnly(p *auth.Principal, q string, ids []string) (restricted, search bool) {
	if !portalOnly(p) {
		return false, true
	}
	return true, len(ids) > 0 || utf8.RuneCountInString(q) >= 2
}

// nameOnly riduce una voce al nome: id, chiave, codice e nome, senza il resto della scheda.
type nameOnly struct {
	ID   string  `json:"id"`
	Key  string  `json:"key,omitempty"`
	Code *string `json:"code,omitempty"`
	Name string  `json:"name"`
}
