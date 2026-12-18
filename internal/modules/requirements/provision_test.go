package requirements

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParsePackage(t *testing.T) {
	p, err := ParsePackage([]byte(`{"format":"` + PackageFormat + `","name":"x","catalogs":[]}`))
	if err != nil || p.Name != "x" {
		t.Fatalf("pacchetto valido: %+v, %v", p, err)
	}
	cases := map[string]struct{ raw, field string }{
		"JSON rotto":          {`{"format":`, "package"},
		"campo sconosciuto":   {`{"format":"` + PackageFormat + `","altro":1}`, "package"},
		"formato mancante":    {`{"catalogs":[]}`, "format"},
		"formato sconosciuto": {`{"format":"regia.requirements/v0","catalogs":[]}`, "format"},
	}
	for name, c := range cases {
		_, err := ParsePackage([]byte(c.raw))
		if err == nil {
			t.Errorf("%s: senza errore", name)
			continue
		}
		if ve := validationOf(t, err); ve.Field != c.field || ve.Code != "validation.invalid_value" {
			t.Errorf("%s: campo %q, codice %q", name, ve.Field, ve.Code)
		}
	}
}

// Il pacchetto di partenza che si installa con il modulo deve essere sempre valido: una voce
// sbagliata si scoprirebbe solo alla prima installazione.
func TestStarterPackageIsValid(t *testing.T) {
	raw, err := starters.ReadFile("starter/requirements_standard.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := ParsePackage(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Catalogs) == 0 {
		t.Fatal("il pacchetto di partenza non ha cataloghi")
	}
	if p.Settings != nil {
		if n := len(p.Settings.RiskLevels); n < 2 || n > 10 {
			t.Errorf("livelli di rischio: %d (da 2 a 10)", n)
		}
	}
	seen := map[string]bool{}
	for _, c := range p.Catalogs {
		if !keyRe.MatchString(c.Key) || seen[c.Key] {
			t.Errorf("chiave del catalogo %q non valida o ripetuta", c.Key)
		}
		seen[c.Key] = true
		d, err := DecodeDefinition(c.Definition)
		if err != nil {
			t.Errorf("catalogo %s: %v", c.Key, err)
			continue
		}
		for _, pr := range d.Validate() {
			t.Errorf("catalogo %s: %s %s: %s", c.Key, pr.Level, pr.Path, pr.Msg)
		}
	}
}

// I file dei processi di partenza sono JSON ben formato con un formato dichiarato.
func TestStarterProcessesAreWellFormed(t *testing.T) {
	entries, err := starters.ReadDir("starter")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		raw, err := starters.ReadFile("starter/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		var head struct {
			Format string `json:"format"`
			Key    string `json:"key"`
		}
		if err := json.Unmarshal(raw, &head); err != nil {
			t.Errorf("%s: %v", e.Name(), err)
			continue
		}
		if !strings.HasPrefix(head.Format, "regia.") {
			t.Errorf("%s: formato %q", e.Name(), head.Format)
		}
	}
}
