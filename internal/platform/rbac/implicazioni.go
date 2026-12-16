package rbac

import "slices"

// Implied raccoglie i permessi impliciti, per esempio process.admin ⇒ requirements.admin.
// Expand applica le stesse regole ai membri e ai token. La configurazione DevSecOps
// resta separata dalla modifica del catalogo di architettura.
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
