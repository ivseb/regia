package auth

import (
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Ogni IdP manda gruppi e reparto a modo suo. ClaimSpec dice dove trovarli nell'ID token:
//   - il nome del campo («groups», «cognito:groups», «https://esempio.it/groups»);
//   - un percorso, se il campo sta dentro un altro («realm_access.roles»);
//   - il campo di ogni oggetto di un elenco («groups[].name»; le parentesi si possono omettere).
//
// Un nome che esiste così com'è vince sul percorso: i campi con un punto nel nome restano leggibili.

// jsonObject è un oggetto JSON dell'ID token: i campi li decide l'accesso aziendale. È un alias perché così gli
// oggetti annidati, letti da encoding/json, hanno lo stesso tipo.
type jsonObject = map[string]any

// ClaimSpec è dove sta un valore nell'ID token.
type ClaimSpec struct {
	Path string
	// Separator divide un testo unico in più valori («sicurezza,pmo»); vuoto = il testo è un valore solo.
	Separator string
}

// ClaimStatus è l'esito della lettura di un campo.
type ClaimStatus string

const (
	// ClaimRead: il campo c'è ed è leggibile, anche se vuoto («nessun gruppo»).
	ClaimRead ClaimStatus = "read"
	// ClaimAbsent: il campo manca, è nullo o l'IdP lo ha spostato altrove per le dimensioni.
	ClaimAbsent ClaimStatus = "absent"
	// ClaimUnreadable: il campo c'è, ma non ha la forma attesa. Chi legge non deve trattarlo come vuoto.
	ClaimUnreadable ClaimStatus = "unreadable"
)

const (
	// maxClaimGroups: oltre questo numero i valori del claim dei gruppi si ignorano.
	maxClaimGroups = 500
	maxClaimValue  = 300
	// maxClaimDepth ferma la ricerca dei campi possibili in un token molto annidato.
	maxClaimDepth = 6
)

// Groups legge i gruppi dal campo indicato. Solo con ClaimRead l'elenco vale: negli altri casi i gruppi della persona
// non si toccano.
func (id *Identity) Groups(spec ClaimSpec) ([]string, ClaimStatus) {
	if id == nil || id.Claims == nil || spec.Path == "" {
		return nil, ClaimAbsent
	}
	if id.movedElsewhere(spec.Path) {
		return nil, ClaimAbsent
	}
	v, status := resolveClaim(id.Claims, spec.Path)
	if status != ClaimRead {
		return nil, status
	}
	return claimValues(v, spec.Separator)
}

// Text legge un valore solo, per esempio il reparto; di un elenco prende il primo.
func (id *Identity) Text(path string) (string, ClaimStatus) {
	values, status := id.Groups(ClaimSpec{Path: path})
	if status != ClaimRead || len(values) == 0 {
		return "", status
	}
	return values[0], status
}

// movedElsewhere: l'IdP dichiara in _claim_names i campi che ha tolto dal token perché troppo grandi.
func (id *Identity) movedElsewhere(path string) bool {
	names, ok := id.Claims["_claim_names"].(jsonObject)
	if !ok {
		return false
	}
	for name := range names {
		if path == name || strings.HasPrefix(path, name+".") || strings.HasPrefix(path, name+"[]") {
			return true
		}
	}
	return false
}

// resolveClaim segue il percorso. Da un elenco di oggetti raccoglie il campo di ciascuno: se a uno manca, il valore non
// è leggibile, perché l'elenco che ne esce sarebbe incompleto.
func resolveClaim(v any, path string) (any, ClaimStatus) {
	switch t := v.(type) {
	case nil:
		return nil, ClaimAbsent
	case []any:
		out := []any{}
		for _, x := range t {
			got, status := resolveClaim(x, path)
			if status != ClaimRead {
				return nil, ClaimUnreadable
			}
			if inner, ok := got.([]any); ok {
				out = append(out, inner...)
			} else {
				out = append(out, got)
			}
		}
		return out, ClaimRead
	case jsonObject:
		return resolveField(t, path)
	}
	return nil, ClaimUnreadable
}

// resolveField cerca il campo più lungo che apre il percorso, poi continua con quello che resta.
func resolveField(m jsonObject, path string) (any, ClaimStatus) {
	for end := len(path); end > 0; end = strings.LastIndexByte(path[:end], '.') {
		name, rest := strings.TrimSuffix(path[:end], "[]"), strings.TrimPrefix(path[end:], ".")
		v, ok := m[path[:end]]
		if !ok {
			v, ok = m[name]
		}
		if !ok {
			continue
		}
		if v == nil {
			return nil, ClaimAbsent
		}
		if rest == "" {
			return v, ClaimRead
		}
		return resolveClaim(v, rest)
	}
	return nil, ClaimAbsent
}

// claimValues riduce il valore a un elenco di testi. I numeri valgono come testo (alcuni IdP mandano l'identificativo
// numerico del gruppo); oggetti ed elenchi annidati non sono leggibili.
func claimValues(v any, separator string) ([]string, ClaimStatus) {
	items, ok := v.([]any)
	if !ok {
		items = []any{v}
	}
	out := []string{}
	for _, x := range items {
		var text string
		switch t := x.(type) {
		case string:
			text = t
		case float64:
			text = strconv.FormatFloat(t, 'f', -1, 64)
		case nil:
			continue
		default:
			return nil, ClaimUnreadable
		}
		parts := []string{text}
		if separator != "" {
			parts = strings.Split(text, separator)
		}
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" && len(p) <= maxClaimValue && len(out) < maxClaimGroups {
				out = append(out, p)
			}
		}
	}
	return out, ClaimRead
}

// ClaimCandidate è un campo del token che può contenere i gruppi.
type ClaimCandidate struct {
	Path      string   `json:"path"`
	Separator string   `json:"separator"`
	Values    []string `json:"values"`
}

// standardClaims sono i campi del protocollo e dell'anagrafica: non contengono mai i gruppi.
var standardClaims = []string{"iss", "sub", "aud", "exp", "iat", "nbf", "auth_time", "nonce", "acr", "amr", "azp", "at_hash", "c_hash",
	"s_hash", "sid", "jti", "typ", "ver", "tid", "oid", "email", "email_verified", "name", "given_name", "family_name", "middle_name",
	"nickname", "preferred_username", "profile", "picture", "website", "gender", "birthdate", "zoneinfo", "locale", "phone_number",
	"phone_number_verified", "address", "updated_at", "upn", "unique_name", "_claim_names", "_claim_sources", "session_state", "scope"}

// GroupCandidates elenca i campi del token da cui si ricava un elenco di testi: chi amministra sceglie il suo senza
// conoscere il formato. Prima quelli con «group», «grupp» o «role» nel nome.
func (id *Identity) GroupCandidates() []ClaimCandidate {
	out := []ClaimCandidate{}
	if id == nil {
		return out
	}
	for name, v := range id.Claims {
		if !slices.Contains(standardClaims, name) {
			out = append(out, claimCandidates(name, v, 0)...)
		}
	}
	rank := func(c ClaimCandidate) int {
		path := strings.ToLower(c.Path)
		for i, hint := range []string{"group", "grupp", "role", "ruol"} {
			if strings.Contains(path, hint) {
				return i
			}
		}
		return 9
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := rank(out[i]), rank(out[j]); a != b {
			return a < b
		}
		return out[i].Path < out[j].Path
	})
	return out
}

func claimCandidates(path string, v any, depth int) []ClaimCandidate {
	if depth > maxClaimDepth {
		return nil
	}
	switch t := v.(type) {
	case string:
		return textCandidate(path, t)
	case jsonObject:
		var out []ClaimCandidate
		for name, x := range t {
			out = append(out, claimCandidates(path+"."+name, x, depth+1)...)
		}
		return out
	case []any:
		if values, status := claimValues(t, ""); status == ClaimRead {
			if len(values) == 0 {
				return nil
			}
			return []ClaimCandidate{{Path: path, Values: values}}
		}
		return listCandidates(path, t)
	}
	return nil
}

// textCandidate propone un testo solo se sembra un elenco: con il separatore che lo divide in più parti.
func textCandidate(path, text string) []ClaimCandidate {
	for _, sep := range []string{",", ";", "|"} {
		if values, _ := claimValues(text, sep); len(values) > 1 {
			return []ClaimCandidate{{Path: path, Separator: sep, Values: values}}
		}
	}
	lower := strings.ToLower(path)
	if strings.TrimSpace(text) != "" && (strings.Contains(lower, "group") || strings.Contains(lower, "role")) {
		return []ClaimCandidate{{Path: path, Values: []string{strings.TrimSpace(text)}}}
	}
	return nil
}

// listCandidates guarda i campi degli oggetti di un elenco: valgono solo quelli che ogni oggetto ha.
func listCandidates(path string, items []any) []ClaimCandidate {
	first, ok := items[0].(jsonObject)
	if !ok {
		return nil
	}
	var out []ClaimCandidate
	for name := range first {
		v, status := resolveClaim(items, name)
		if status != ClaimRead {
			continue
		}
		if values, status := claimValues(v, ""); status == ClaimRead && len(values) > 0 {
			out = append(out, ClaimCandidate{Path: path + "[]." + name, Values: values})
		}
	}
	return out
}
