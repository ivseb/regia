package shared

import (
	"strings"
	"testing"
)

func TestModuleForRequest(t *testing.T) {
	for _, c := range []struct{ method, path, want string }{
		{"GET", "/api/v1/kb/spaces", "knowledge"},
		{"POST", "/api/v1/devsecops/vuln/exceptions", "devsecops"},
		{"GET", "/api/v1/risks.csv", "grc"},
		{"GET", "/api/v1/incidents/INC-1", "grc"},
		{"GET", "/api/v1/work/spaces/X/board", "work"},
		// il timesheet si spegne da solo; team, assenze e capacità restano al delivery
		{"PUT", "/api/v1/work/timesheet/cells", "timesheet"},
		{"GET", "/api/v1/work/time/report", "timesheet"},
		{"POST", "/api/v1/work/elements/WEB-1/time", "timesheet"},
		{"GET", "/api/v1/work/elements/WEB-1/delivery", "work"},
		{"GET", "/api/v1/work/teams", "work"},
		{"GET", "/api/v1/work/absences", "work"},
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
	const almPath = "/api/v1/devsecops/alm/integrations"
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
		{"strumento dei test con i due moduli", almPath, nil, false},
		{"strumento dei test senza devsecops", almPath, []string{"devsecops"}, false},
		{"strumento dei test senza gestione dei test", almPath, []string{"testing"}, false},
		{"strumento dei test senza nessuno dei due", almPath, []string{"devsecops", "testing"}, true},
		{"gli altri strumenti senza devsecops", "/api/v1/devsecops/github/integrations", []string{"devsecops"}, true},
		{"gli altri strumenti senza gestione dei test", "/api/v1/devsecops/github/integrations", []string{"testing"}, false},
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

// Chi sceglie se spegnere un modulo legge che cosa sparisce, non che cosa rispondono le API.
func TestModuleEffectIsPlain(t *testing.T) {
	for _, m := range ModuleDefs {
		if m.Effect == "" || strings.Contains(m.Effect, "404") || strings.Contains(m.Effect, "API") {
			t.Errorf("%s: %q", m.Key, m.Effect)
		}
	}
}
