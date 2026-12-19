package api

import (
	"slices"
	"testing"

	"regia/internal/modules/devsecops/connectors/github"
)

func TestDiscoveryAllowedRepositories(t *testing.T) {
	allowed := []string{"a/discovery", "ops/ledger", "org/web", "org/tax", "org/misc"}
	repos, more := chooseRepositories(allowed, []string{"org/TAX", "private/hidden", "ORG/TAX", "org/web", "ops/ledger"}, []string{"discovery"}, nil, nil)
	if !slices.Equal(repos, []string{"org/tax", "org/web", "ops/ledger"}) || !more {
		t.Fatal(repos, more)
	}
	if x, _ := chooseRepositories(allowed, []string{"private/misc"}, []string{"different"}, nil, nil); len(x) != 0 {
		t.Fatal(x)
	}
	if x, _ := chooseRepositories(nil, []string{"private/hidden"}, nil, nil, nil); len(x) != 0 {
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

func TestDiscoverySingleRepositoryBelongsToAnotherApplication(t *testing.T) {
	const repo = "https://github.com/example/core"
	allowed := []string{repo}
	targets := github.Targets{repo: {Ref: "ARC-1"}}
	for _, tc := range []struct {
		ref  string
		want int
	}{{"ARC-2", 0}, {"ARC-1", 1}} {
		found, _ := chooseRepositories(allowed, nil, []string{"ordini"}, []guideMatch{{Key: tc.ref}}, targets)
		if len(found) != tc.want {
			t.Fatal(tc, found)
		}
	}
}

func TestDiscoveryEnvironmentIsNotAnApplication(t *testing.T) {
	for _, q := range []string{"Rilascio in collaudo e in produzione", "Regole nell’ambiente di collaudo", "Deployment to staging"} {
		if slices.ContainsFunc(guideTokens(applicationQuery(q)), func(term string) bool { return term == "collaud" || term == "produzion" || term == "staging" }) {
			t.Fatal(q)
		}
	}
	if !slices.Contains(guideTokens(applicationQuery("Portale Collaudo Sinistri")), "collaud") {
		t.Fatal("application name suppressed")
	}
	topics := []string{"rilascio", "rilasci", "regia"}
	if relevantExcerpt("Motore tariffario", "Aggiorna le tariffe senza rilasci", topics) {
		t.Fatal("incidental release reference")
	}
	if !relevantExcerpt("Finestra di rilascio", "", topics) || !relevantExcerpt("Verbale", "Rilascio di Regia", topics) {
		t.Fatal("lost relevant release evidence")
	}
}
