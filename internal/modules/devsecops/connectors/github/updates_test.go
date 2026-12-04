package github

import (
	"maps"
	"testing"
	"time"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/contract"
)

func TestParseUpdatePull(t *testing.T) {
	const renovateGroup = "This PR contains the following updates:\n\n" +
		"| Package | Change | Age | Confidence |\n|---|---|---|---|\n" +
		"| [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) | `v0.30.0` -> `v0.33.0` | [![age](https://x/age)](https://x) | ![c](https://x/c) |\n" +
		"| [github.com/jackc/pgx/v5](https://github.com/jackc/pgx) ([source](https://github.com/jackc/pgx)) | [`v5.7.1` -> `v5.7.2`](https://renovatebot.com/diffs) | | |\n\n" +
		"---\n\n### Configuration\n\n📅 **Schedule**: Branch creation - At any time.\n\n🚦 **Automerge**: Enabled.\n"
	const renovateTyped = "| Package | Type | Update | Change |\n|---|---|---|---|\n" +
		"| [lodash](https://lodash.com) | dependencies | patch | [`4.17.20` → `4.17.21`](https://renovatebot.com/diffs) |\n" +
		"| [vite](https://vitejs.dev) | devDependencies | major | [`5.4.0` -> `6.0.1`](https://renovatebot.com/diffs) |\n" +
		"| [left-pad](https://x) | overrides | minor |  |\n"
	const dependabotGroup = "Bumps the go_modules group with 2 updates in the / directory: [golang.org/x/net](https://x) and [golang.org/x/crypto](https://y).\n\n" +
		"Updates `golang.org/x/net` from 0.30.0 to 0.33.0\n- [Commits](https://x)\n\n" +
		"Updates `golang.org/x/crypto` from 0.28.0 to 0.28.1.\r\n- [Commits](https://y)\n"
	type pk = contract.DependencyPackage
	cases := []struct {
		name, title, body, branch string
		kind                      string
		pkgs                      []pk
		auto                      bool
	}{
		{"renovate semplice", "Update dependency foo to v1.2.3", "", "renovate/foo-1.x", "other", []pk{{Name: "foo", To: "v1.2.3"}}, false},
		{"renovate con tabella", "Update dependency foo to v1.2.3",
			"| Package | Change | Age |\n|---|---|---|\n| [foo](https://npm/foo) | [`1.2.2` -> `1.2.3`](https://d) | x |\n", "renovate/foo-1.x", "patch",
			[]pk{{Name: "foo", From: "1.2.2", To: "1.2.3"}}, false},
		{"renovate major", "Update dependency foo to v2", "", "renovate/foo-2.x", "major", []pk{{Name: "foo", To: "v2"}}, false},
		{"modulo go", "chore(deps): update module golang.org/x/net to v0.33.0", "", "renovate/golang.org-x-net-0.x", "other",
			[]pk{{Name: "golang.org/x/net", To: "v0.33.0"}}, false},
		{"crate rust", "fix(deps): update rust crate serde to 1.0.200", "", "renovate/serde-1.x", "other", []pk{{Name: "serde", To: "1.0.200"}}, false},
		{"azione", "Update actions/checkout action to v4", "", "renovate/actions-checkout-4.x", "major", []pk{{Name: "actions/checkout", To: "v4"}}, false},
		{"digest", "Update foo digest to abc1234", "", "renovate/foo-digest", "digest", []pk{{Name: "foo", To: "abc1234"}}, false},
		{"pin", "Pin dependencies", "| Package | Type | Update | Change |\n|---|---|---|---|\n| [react](https://x) | dependencies | pin | `^18.2.0` -> `18.2.0` |\n",
			"renovate/pin-dependencies", "pin", []pk{{Name: "react", From: "^18.2.0", To: "18.2.0", DepType: "dependencies"}}, false},
		{"lockfile", "chore(deps): Lock file maintenance", "🔧 This Pull Request updates lock files to use the latest dependency versions.", "renovate/lock-file-maintenance",
			"lockfile", []pk{}, false},
		{"lockfile dal branch", "Aggiorna i lock", "", "renovate/lock-file-maintenance", "lockfile", []pk{}, false},
		{"gruppo non-major", "Update all non-major dependencies", renovateGroup, "renovate/all-minor-patch", "minor",
			[]pk{{Name: "golang.org/x/net", From: "v0.30.0", To: "v0.33.0"}, {Name: "github.com/jackc/pgx/v5", From: "v5.7.1", To: "v5.7.2"}}, true},
		{"gruppo con colonna Type", "chore(deps): update all dependencies", renovateTyped, "renovate/all", "major",
			[]pk{{Name: "lodash", From: "4.17.20", To: "4.17.21", DepType: "dependencies"}, {Name: "vite", From: "5.4.0", To: "6.0.1", DepType: "devDependencies"},
				{Name: "left-pad", DepType: "overrides"}}, false},
		{"autoclosed", "Update dependency foo to v1.2.3 - autoclosed", "", "renovate/foo-1.x", "other", []pk{{Name: "foo", To: "v1.2.3"}}, false},
		{"dependabot", "Bump golang.org/x/net from 0.30.0 to 0.33.0", "Bumps [golang.org/x/net](https://x) from 0.30.0 to 0.33.0.",
			"dependabot/go_modules/golang.org/x/net-0.33.0", "minor", []pk{{Name: "golang.org/x/net", From: "0.30.0", To: "0.33.0"}}, false},
		{"dependabot in cartella", "build(deps): bump lodash from 4.17.20 to 4.17.21 in /web", "", "dependabot/npm_and_yarn/web/lodash-4.17.21", "patch",
			[]pk{{Name: "lodash", From: "4.17.20", To: "4.17.21"}}, false},
		{"dependabot sicurezza major", "[Security] Bump express from 3.21.2 to 4.19.2", "", "dependabot/npm_and_yarn/express-4.19.2", "major",
			[]pk{{Name: "express", From: "3.21.2", To: "4.19.2"}}, false},
		{"dependabot gruppo", "Bump the go_modules group across 1 directory with 2 updates", dependabotGroup, "dependabot/go_modules/go_modules-abc", "minor",
			[]pk{{Name: "golang.org/x/net", From: "0.30.0", To: "0.33.0"}, {Name: "golang.org/x/crypto", From: "0.28.0", To: "0.28.1"}}, false},
		{"sconosciuta", "Qualcosa di diverso", "", "feature/x", "other", []pk{}, false},
	}
	for _, c := range cases {
		kind, pkgs, auto := ParseUpdatePull(c.title, c.body, c.branch)
		if kind != c.kind || auto != c.auto || len(pkgs) != len(c.pkgs) {
			t.Errorf("%s: tipo %q automerge %v pacchetti %+v; atteso %q %v %+v", c.name, kind, auto, pkgs, c.kind, c.auto, c.pkgs)
			continue
		}
		for i := range pkgs {
			if pkgs[i] != c.pkgs[i] {
				t.Errorf("%s: pacchetto %d %+v, atteso %+v", c.name, i, pkgs[i], c.pkgs[i])
			}
		}
	}
}

func TestVersionKind(t *testing.T) {
	for _, c := range []struct{ from, to, want string }{
		{"1.2.3", "1.2.4", "patch"}, {"v1.2.3", "v1.3.0", "minor"}, {"1.9", "2.0", "major"}, {"^1.2.3", "1.2.3", "pin"},
		{"abc1234", "def5678", "digest"}, {"1.0.0-rc.1", "1.0.0", "patch"}, {"", "1.0", ""}, {"latest", "1.0", ""},
	} {
		if got := VersionKind(c.from, c.to); got != c.want {
			t.Errorf("%s -> %s: %q, atteso %q", c.from, c.to, got, c.want)
		}
	}
}

func TestBuildDependencyUpdates(t *testing.T) {
	pr := func(n int, author, title, branch string) ghapi.OpenPull {
		var p ghapi.OpenPull
		p.Number, p.Title, p.HTMLURL, p.CreatedAt = n, title, "https://example.test/pull/"+branch, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		p.User.Login, p.Head.Ref = author, branch
		return p
	}
	svc := contract.Service{Name: "ordini-api"}
	pulls := []ghapi.OpenPull{
		pr(1, "renovate[bot]", "Update dependency foo to v1.2.3", "renovate/foo-1.x"),
		pr(2, "dependabot[bot]", "Bump bar from 1.0.0 to 1.1.0", "dependabot/npm_and_yarn/bar-1.1.0"),
		pr(3, "mario", "Bump baz from 1.0.0 to 2.0.0", "mario/baz"),
		pr(4, "renovate-bot", "Update dependency qux to v3", "renovate/qux-3.x"),
		pr(5, "renovate[bot]", "Senza branch", ""),
	}
	out, fp := BuildDependencyUpdates(svc, pulls, nil)
	if len(out) != 2 || out[0].Engine != "renovate" || len(out[0].Updates) != 1 || out[1].Engine != "dependabot" || len(out[1].Updates) != 1 || len(fp) != 2 {
		t.Fatalf("senza autori in più: %+v %q", out, fp)
	}
	out2, fp2 := BuildDependencyUpdates(svc, pulls, []string{"Renovate-Bot"})
	if len(out2[0].Updates) != 2 || out2[0].Updates[1].Ref != "renovate/qux-3.x" || out2[0].Updates[1].UpdateType != "major" ||
		fp2["renovate"] == fp["renovate"] || fp2["dependabot"] != fp["dependabot"] {
		t.Fatalf("con un autore in più: %+v %q", out2, fp2)
	}
	if _, again := BuildDependencyUpdates(svc, []ghapi.OpenPull{pulls[1], pulls[0]}, nil); !maps.Equal(again, fp) {
		t.Fatalf("l'impronta dipende dall'ordine: %q %q", again, fp)
	}
	empty, fpe := BuildDependencyUpdates(svc, pulls[2:3], nil)
	if fpe != nil || len(empty) != 2 || empty[0].Updates == nil || len(empty[1].Updates) != 0 {
		t.Fatalf("nessun robot: %+v %q", empty, fpe)
	}
}
