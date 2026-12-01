package sonar

import (
	"slices"
	"testing"

	ghconn "regia/internal/modules/devsecops/connectors/github"
)

func TestCandidates(t *testing.T) {
	for key, want := range map[string][]string{
		"acme_ordini-web":           {"acme_ordini-web", "ordini-web"},
		"com.acme:ordini-api":       {"com.acme:ordini-api", "ordini-api"},
		"pagamenti-gateway":         {"pagamenti-gateway"},
		"Digitale/Clienti-API":      {"digitale/clienti-api", "clienti-api"},
		"org_gruppo:modulo_interno": {"org_gruppo:modulo_interno", "modulo_interno", "gruppo:modulo_interno"},
	} {
		if got := candidates(key); !slices.Equal(got, want) {
			t.Errorf("candidates(%q) = %v, atteso %v", key, got, want)
		}
	}
}

func TestMatch(t *testing.T) {
	apps := []ghconn.App{{ID: "a1", Key: "APP-1", Name: "Catalogo prodotti", Code: "CAT"}, {ID: "a2", Key: "APP-2", Name: "Vendite online", Code: "VEN"}}
	refs := []codeRef{{name: "ordini-web", label: "servizio", app: apps[1]}, {name: "digitale/catalogo", label: "repository", app: apps[0]}}
	if sg := match("acme_ordini-web", "Ordini web", refs, apps); sg == nil || sg.App.ID != "a2" || sg.Score < 0.9 {
		t.Fatalf("per chiave del servizio: %+v", sg)
	}
	if sg := match("digitale/catalogo", "Qualcosa", refs, apps); sg == nil || sg.App.ID != "a1" {
		t.Fatalf("per repository: %+v", sg)
	}
	if sg := match("acme_xyz", "Catalogo prodotti", refs, apps); sg == nil || sg.App.ID != "a1" {
		t.Fatalf("per nome: %+v", sg)
	}
	if sg := match("acme_niente", "Niente di simile", refs, apps); sg != nil {
		t.Fatalf("nessuna proposta attesa: %+v", sg)
	}
}
