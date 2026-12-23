package shared

import (
	"testing"
)

func TestModuleForRequest(t *testing.T) {
	for _, c := range []struct{ method, path, want string }{
		{"GET", "/api/v1/kb/spaces", "knowledge"},
		{"POST", "/api/v1/devsecops/vuln/exceptions", "devsecops"},
		{"GET", "/api/v1/risks.csv", "grc"},
		{"GET", "/api/v1/incidents/INC-1", "grc"},
		{"GET", "/api/v1/work/spaces/X/board", "work"},
		{"GET", "/api/v1/dashboard/portfolio", "demand"},
		{"GET", "/api/v1/architecture/capabilities", "architecture"},
		// catalogo condiviso: solo in lettura
		{"GET", "/api/v1/architecture/applications", ""},
		{"GET", "/api/v1/architecture/assets", ""},
		{"POST", "/api/v1/architecture/applications", "architecture"},
		// piattaforma e rotte condivise
		{"GET", "/api/v1/me", ""},
		{"GET", "/api/v1/elements", ""},
		{"GET", "/api/v1/tenant/modules", ""},
		{"GET", "/api/v1/teams", ""},
		{"GET", "/healthz", ""},
	} {
		if got := ModuleForRequest(c.method, c.path); got != c.want {
			t.Errorf("%s %s: modulo %q, atteso %q", c.method, c.path, got, c.want)
		}
	}
	// Ogni prefisso appartiene a un solo modulo.
	seen := map[string]string{}
	for _, m := range ModuleDefs {
		for _, p := range m.prefixes {
			if prev, dup := seen[p]; dup {
				t.Errorf("prefisso %q in %s e in %s", p, prev, m.Key)
			}
			seen[p] = m.Key
		}
	}
}

// Le aree comuni restano finché serve a un modulo acceso: a demand spento le valutazioni di un
// progetto devono restare apribili, altrimenti il suo controllo non si supera più.
func TestRequestOffSharedAreas(t *testing.T) {
	for _, c := range []struct {
		name, path string
		off        []string
		want       bool
	}{
		{"valutazioni senza demand", "/api/v1/reviews/REV-1", []string{"demand"}, false},
		{"valutazioni senza demand né progetti", "/api/v1/reviews/REV-1", []string{"demand", "projects"}, true},
		{"organi con il solo devsecops", "/api/v1/governance/bodies", []string{"demand", "projects", "grc"}, false},
		{"richieste senza demand", "/api/v1/demand/requests", []string{"demand"}, true},
		{"portale fornitori senza devsecops", "/api/v1/supplier-portal/work", []string{"devsecops"}, false},
		{"piattaforma", "/api/v1/me", []string{"demand"}, false},
	} {
		off := map[string]bool{}
		for _, m := range c.off {
			off[m] = true
		}
		if got := RequestOff(off, "GET", c.path); got != c.want {
			t.Errorf("%s: spenta %v, atteso %v", c.name, got, c.want)
		}
	}
	for p, mods := range sharedPrefixes {
		if first := ModuleForRequest("GET", "/api/v1/"+p); first != mods[0] {
			t.Errorf("area %s: il primo modulo è %q, il catalogo dice %q", p, mods[0], first)
		}
	}
}
