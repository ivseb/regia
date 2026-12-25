package auth

import (
	"slices"
	"strings"
	"testing"
)

func obj(kv ...any) map[string]any {
	m := map[string]any{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

func TestIdentityGroups(t *testing.T) {
	list := func(v ...any) []any { return v }
	named := list(obj("id", "1", "name", "Sicurezza"), obj("id", "2", "name", "PMO"))
	cases := []struct {
		name   string
		claims map[string]any
		spec   ClaimSpec
		want   []string
		status ClaimStatus
	}{
		{"elenco, con un numero", obj("groups", list("a", " b ", "", 3.0)), ClaimSpec{Path: "groups"}, []string{"a", "b", "3"}, ClaimRead},
		{"stringa singola", obj("roles", "admin"), ClaimSpec{Path: "roles"}, []string{"admin"}, ClaimRead},
		{"vuoto ma presente", obj("groups", list()), ClaimSpec{Path: "groups"}, nil, ClaimRead},
		{"assente", obj("email", "x"), ClaimSpec{Path: "groups"}, nil, ClaimAbsent},
		{"nullo", obj("groups", nil), ClaimSpec{Path: "groups"}, nil, ClaimAbsent},
		{"overage di Entra", obj("_claim_names", obj("groups", "src1"), "groups", list("a")), ClaimSpec{Path: "groups"}, nil, ClaimAbsent},
		{"overage su un campo annidato", obj("_claim_names", obj("groups", "src1")), ClaimSpec{Path: "groups[].name"}, nil, ClaimAbsent},
		{"valore troppo lungo", obj("groups", list(strings.Repeat("x", 301), "ok")), ClaimSpec{Path: "groups"}, []string{"ok"}, ClaimRead},
		{"dentro un altro campo", obj("realm_access", obj("roles", list("a", "b"))), ClaimSpec{Path: "realm_access.roles"}, []string{"a", "b"}, ClaimRead},
		{"elenco di oggetti", obj("groups", named), ClaimSpec{Path: "groups[].name"}, []string{"Sicurezza", "PMO"}, ClaimRead},
		{"elenco di oggetti senza parentesi", obj("groups", named), ClaimSpec{Path: "groups.name"}, []string{"Sicurezza", "PMO"}, ClaimRead},
		{"elenco di oggetti vuoto", obj("groups", list()), ClaimSpec{Path: "groups[].name"}, nil, ClaimRead},
		{"elenchi dentro un elenco", obj("orgs", list(obj("groups", list("a")), obj("groups", list("b")))), ClaimSpec{Path: "orgs[].groups"}, []string{"a", "b"}, ClaimRead},
		{"nome con i punti", obj("https://esempio.it/groups", list("a")), ClaimSpec{Path: "https://esempio.it/groups"}, []string{"a"}, ClaimRead},
		{"nome con i punti e un campo", obj("https://esempio.it/x", obj("groups", list("a"))), ClaimSpec{Path: "https://esempio.it/x.groups"}, []string{"a"}, ClaimRead},
		{"testo con separatore", obj("groups", "sicurezza, pmo,"), ClaimSpec{Path: "groups", Separator: ","}, []string{"sicurezza", "pmo"}, ClaimRead},
		{"testo senza separatore scelto", obj("groups", "a,b"), ClaimSpec{Path: "groups"}, []string{"a,b"}, ClaimRead},
		// Il campo c'è ma non si capisce: mai «nessun gruppo».
		{"oggetti letti col solo nome", obj("groups", named), ClaimSpec{Path: "groups"}, nil, ClaimUnreadable},
		{"un oggetto invece di un elenco", obj("groups", obj("a", 1.0)), ClaimSpec{Path: "groups"}, nil, ClaimUnreadable},
		{"a un oggetto manca il nome", obj("groups", list(obj("name", "a"), obj("id", "2"))), ClaimSpec{Path: "groups[].name"}, nil, ClaimUnreadable},
		{"testi dove si aspettano oggetti", obj("groups", list("a")), ClaimSpec{Path: "groups[].name"}, nil, ClaimUnreadable},
	}
	for _, c := range cases {
		got, status := (&Identity{Claims: c.claims}).Groups(c.spec)
		if status != c.status || !slices.Equal(got, c.want) {
			t.Errorf("%s: %v %v, atteso %v %v", c.name, got, status, c.want, c.status)
		}
	}
	many := make([]any, maxClaimGroups+10)
	for i := range many {
		many[i] = "g"
	}
	if got, _ := (&Identity{Claims: obj("groups", many)}).Groups(ClaimSpec{Path: "groups"}); len(got) != maxClaimGroups {
		t.Errorf("tetto dei gruppi: %d", len(got))
	}
	if _, status := (*Identity)(nil).Groups(ClaimSpec{Path: "groups"}); status != ClaimAbsent {
		t.Error("identità nulla")
	}
}

func TestGroupCandidates(t *testing.T) {
	id := &Identity{Claims: obj("email", "a@b.it", "sub", "1", "amr", []any{"pwd"}, "lingue", []any{"it"},
		"realm_access", obj("roles", []any{"x"}), "memberGroups", []any{obj("id", "7", "name", "PMO")}, "gruppi", "a;b")}
	var got []string
	for _, c := range id.GroupCandidates() {
		got = append(got, c.Path+"|"+c.Separator+"|"+strings.Join(c.Values, "+"))
		if v, status := id.Groups(ClaimSpec{Path: c.Path, Separator: c.Separator}); status != ClaimRead || !slices.Equal(v, c.Values) {
			t.Errorf("%s: la proposta non si rilegge uguale: %v %v", c.Path, v, status)
		}
	}
	want := []string{"memberGroups[].id||7", "memberGroups[].name||PMO", "gruppi|;|a+b", "realm_access.roles||x", "lingue||it"}
	if !slices.Equal(got, want) {
		t.Errorf("campi proposti: %v", got)
	}
}
