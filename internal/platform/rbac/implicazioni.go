package rbac

import "slices"

// Implied sono i permessi che un permesso porta con sé. Servono alla compatibilità quando un
// potere esce da un permesso più ampio e diventa un permesso a sé: chi aveva il permesso di
// prima non perde nulla (process.admin ⇒ requirements.admin, architecture.write ⇒
// devsecops.admin). Si applicano in un solo punto, Expand, quando si calcolano i permessi del
// membro e quelli di un token.
var Implied = map[string][]string{}

// Expand restituisce i permessi con quelli implicati, senza doppioni. "*" resta "*".
func Expand(perms []string) []string {
	if slices.Contains(perms, All) {
		return perms
	}
	out := slices.Clone(perms)
	for i := 0; i < len(out); i++ { // out cresce: le implicazioni a catena valgono anche loro
		for _, q := range Implied[out[i]] {
			if !slices.Contains(out, q) {
				out = append(out, q)
			}
		}
	}
	return out
}
