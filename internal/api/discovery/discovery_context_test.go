package discovery

import (
	"slices"
	"testing"

	guidedhttp "regia/internal/api/guided"
	"regia/internal/modules/devsecops/connectors/github"
)

func TestDiscoveryAllowedRepositories(t *testing.T) {
	allowed := []string{"a/discovery", "ops/ledger", "org/web", "org/tax", "org/misc"}
	if repos := chooseRepositories(allowed, []string{"discovery", "tax"}, nil, nil); !slices.Equal(repos, []string{"a/discovery", "org/tax"}) {
		t.Fatal(repos)
	}
	if repos := chooseRepositories(allowed, []string{"different"}, nil, nil); len(repos) != 0 {
		t.Fatal(repos)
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

func TestDiscoveryRepositoryRolePriority(t *testing.T) {
	list := []string{"team/ci", "team/infra", "team/docs", "team/product", "https://github.com/team/other"}
	targets := github.Targets{
		list[0]: {Name: list[0], Ref: "APP-1", Role: "pipeline"},
		list[1]: {Name: list[1], Ref: "APP-1", Role: "infrastructure"},
		list[2]: {Name: list[2], Ref: "APP-1", Role: "documentation"},
		list[3]: {Name: list[3], Ref: "APP-1", Role: "application"},
		list[4]: {Name: list[4], Ref: "APP-2"},
	}
	if got := chooseRepositories(list, nil, []guidedhttp.GuideMatch{{Key: "APP-1"}}, targets); len(got) != 3 || got[0] != list[3] {
		t.Fatal(got)
	}
	if got := chooseRepositories(list, nil, []guidedhttp.GuideMatch{{Key: "APP-2"}}, targets); !slices.Equal(got, list[4:]) {
		t.Fatal(got)
	}
}
