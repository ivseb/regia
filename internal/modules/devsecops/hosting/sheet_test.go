package hosting

import (
	"slices"
	"testing"

	"regia/internal/modules/devsecops/internal/hostingsql"
)

func TestPlanSheet(t *testing.T) {
	all := []install{
		{ID: "1", Application: "Portale clienti", ApplicationKey: "APP-1", Service: "web", Environment: "prod", Url: "https://portale.example.test/", Exposure: "", Addresses: 1},
		{ID: "2", Application: "Portale clienti", ApplicationKey: "APP-1", Service: "jobs", Environment: "prod", Exposure: "internal", PlatformID: "p1", Addresses: 1},
		{ID: "3", Application: "Sinistri", ApplicationKey: "APP-2", Service: "sinistri", Environment: "prod", Exposure: "", Addresses: 0},
		{ID: "4", Application: "Polizze", ApplicationKey: "APP-3", Service: "polizze", Environment: "prod", Url: "https://polizze.example.test", Exposure: "internet", Addresses: 2},
		{ID: "5", Application: "Doppia", ApplicationKey: "APP-4", Service: "a", Environment: "prod", Url: "https://doppio.example.test", Addresses: 1},
		{ID: "6", Application: "Doppia", ApplicationKey: "APP-4", Service: "b", Environment: "prod", Url: "https://doppio.example.test", Addresses: 1},
	}
	platforms := []hostingsql.PlatformsRow{{ID: "p1", Name: "OpenShift interno"}}
	cases := []struct {
		name         string
		row          SheetRow
		problem      string
		same         bool
		exposure     string
		platform     string
		address      string
		newPlatforms []string
	}{
		{name: "by code", row: SheetRow{ID: "1", Exposure: "internet"}, exposure: "internet"},
		{name: "by address, however it is written", row: SheetRow{Address: "PORTALE.example.test", Platform: "openshift  interno"}, platform: "OpenShift interno"},
		{name: "by application key and environment", row: SheetRow{Application: "app-2", Environment: "PROD", Exposure: "internal", Address: "https://sinistri.example.test"}, exposure: "internal", address: "https://sinistri.example.test"},
		{name: "a new platform", row: SheetRow{ID: "3", Platform: "AWS Milano"}, platform: "AWS Milano", newPlatforms: []string{"AWS Milano"}},
		{name: "correcting what is already written", row: SheetRow{ID: "2", Exposure: "isolated"}, exposure: "isolated"},
		{name: "empty cells change nothing", row: SheetRow{ID: "2"}, same: true},
		{name: "same as today", row: SheetRow{ID: "2", Exposure: "internal", Platform: "OpenShift interno"}, same: true},
		{name: "a row about the whole application fills only what is missing", row: SheetRow{Application: "Portale clienti", Environment: "prod", Exposure: "internet"}, exposure: "internet"},
		{name: "the whole application, nothing missing", row: SheetRow{Application: "Portale clienti", Environment: "prod"}, same: true},
		{name: "two services at the same address", row: SheetRow{Address: "https://doppio.example.test"}, problem: "ambiguous"},
		{name: "nothing like it", row: SheetRow{Application: "Ignota", Environment: "prod"}, problem: "unknown"},
		{name: "application without environment", row: SheetRow{Application: "Sinistri"}, problem: "unknown"},
		{name: "another address of a known application", row: SheetRow{Application: "Polizze", Environment: "prod", Address: "https://altro.example.test"}, problem: "unknown"},
		{name: "a word that is not a choice", row: SheetRow{ID: "1", Exposure: "boh"}, problem: "exposure"},
		{name: "several addresses", row: SheetRow{ID: "4", Exposure: "internal"}, problem: "addresses"},
	}
	for _, c := range cases {
		p := planSheet([]SheetRow{c.row}, all, platforms)
		switch {
		case c.problem != "":
			if len(p.Problems) != 1 || p.Problems[0].Code != c.problem || len(p.Changes) != 0 {
				t.Errorf("%s: %+v, atteso il motivo %s", c.name, p, c.problem)
			}
		case c.same:
			if p.Same != 1 || len(p.Changes)+len(p.Problems) != 0 {
				t.Errorf("%s: %+v, atteso niente da cambiare", c.name, p)
			}
		case len(p.Changes) != 1 || p.Changes[0].ExposureTo != c.exposure || p.Changes[0].PlatformTo != c.platform || p.Changes[0].AddressTo != c.address:
			t.Errorf("%s: %+v", c.name, p)
		case !slices.Equal(p.NewPlatforms, append([]string{}, c.newPlatforms...)):
			t.Errorf("%s: piattaforme nuove %v", c.name, p.NewPlatforms)
		}
	}
	if p := planSheet([]SheetRow{{Application: "Doppia", Environment: "prod", Exposure: "restricted", Platform: "Nuova"}}, all, platforms); len(p.Changes) != 2 || len(p.NewPlatforms) != 1 {
		t.Errorf("una riga per tutta l'applicazione: %+v", p)
	}
	if p := planSheet([]SheetRow{{Row: 2, ID: "1", Exposure: "internet"}, {Row: 3, ID: "1", Exposure: "internal"}}, all, platforms); len(p.Changes) != 1 || len(p.Problems) != 1 || p.Problems[0].Code != "repeated" || p.Problems[0].Row != 3 {
		t.Errorf("la stessa installazione due volte: %+v", p)
	}
}
