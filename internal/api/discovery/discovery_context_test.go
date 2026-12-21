package discovery

import (
	"slices"
	"testing"

	guidedhttp "regia/internal/api/guided"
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
		found, _ := chooseRepositories(allowed, nil, []string{"ordini"}, []guidedhttp.GuideMatch{{Key: tc.ref}}, targets)
		if len(found) != tc.want {
			t.Fatal(tc, found)
		}
	}
}

func TestDiscoveryEnvironmentIsNotAnApplication(t *testing.T) {
	for _, q := range []string{"Rilascio in collaudo e in produzione", "Regole nell’ambiente di collaudo", "Deployment to staging"} {
		if slices.ContainsFunc(guidedhttp.GuideTokens(applicationQuery(q)), func(term string) bool { return term == "collaud" || term == "produzion" || term == "staging" }) {
			t.Fatal(q)
		}
	}
	if !slices.Contains(guidedhttp.GuideTokens(applicationQuery("Portale Collaudo Sinistri")), "collaud") {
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

func TestDiscoveryCodeNamesOnlyItsCatalogApplication(t *testing.T) {
	const public = "https://github.com/example/core"
	targets := []github.SourceTarget{
		{Name: public, Ref: "ARC-1"},
		{Name: "example/core", Ref: "ARC-2"},
		{Name: "example/legacy"},
	}
	for repo, want := range map[string]string{
		public:           "catalog_application=ARC-1\nrule",
		"example/core":   "catalog_application=ARC-2\nrule",
		"example/legacy": "rule",
		"other/core":     "rule",
	} {
		if got := codeWithCatalog(repo, "rule", targets...); got != want {
			t.Fatalf("%s: %q", repo, got)
		}
	}
	v := discoveryEvidence{Targets: targets}
	before := v.digest("preview")
	v.Targets[0].Ref = "ARC-3"
	if before == v.digest("preview") {
		t.Fatal("reassigned application reused preview")
	}
}

func TestDiscoveryRepositoryRolePriority(t *testing.T) {
	list := []string{"team/ci", "team/infra", "team/docs", "team/product"}
	targets := github.Targets{
		list[0]: {Name: list[0], Ref: "APP-1", Role: "pipeline"},
		list[1]: {Name: list[1], Ref: "APP-1", Role: "infrastructure"},
		list[2]: {Name: list[2], Ref: "APP-1", Role: "documentation"},
		list[3]: {Name: list[3], Ref: "APP-1", Role: "application"},
	}
	got, more := chooseRepositories(list, nil, nil, []guidedhttp.GuideMatch{{Key: "APP-1"}}, targets)
	if !more || len(got) != 3 || got[0] != list[3] {
		t.Fatal(got)
	}
	if codeWithCatalog(list[0], "job", targets[list[0]]) != "catalog_application=APP-1\nrepository_role=pipeline\njob" {
		t.Fatal("missing role")
	}
}
