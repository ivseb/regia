package api

import (
	"slices"
	"testing"
)

func TestDiscoveryAllowedRepositories(t *testing.T) {
	allowed := []string{"a/discovery", "ops/ledger", "org/web", "org/tax", "org/misc"}
	repos, more := chooseRepositories(allowed, []string{"org/TAX", "private/hidden", "ORG/TAX", "org/web", "ops/ledger"}, []string{"discovery"})
	if !slices.Equal(repos, []string{"org/tax", "org/web", "ops/ledger"}) || !more {
		t.Fatal(repos, more)
	}
	if x, _ := chooseRepositories(allowed, []string{"private/misc"}, []string{"different"}); len(x) != 0 {
		t.Fatal(x)
	}
	if x, _ := chooseRepositories(nil, []string{"private/hidden"}, nil); len(x) != 0 {
		t.Fatal(x)
	}
}

func TestDiscoveryIncidentalWord(t *testing.T) {
	topics := []string{"forn", "acquisti", "controlli", "approvazioni"}
	if relevantExcerpt("Denuncia del sinistro", "Il perito esegue i controlli previsti", topics) {
		t.Fatal("incidental match")
	}
	if !relevantExcerpt("Limiti di acquisto", "", topics) || !relevantExcerpt("Intervista", "Le approvazioni e i controlli richiedono due giorni.", topics) || !relevantExcerpt("Registro", "FORN è in manutenzione", topics) {
		t.Fatal("dropped relevant evidence")
	}
}
