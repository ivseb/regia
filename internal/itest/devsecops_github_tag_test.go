//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"regia/internal/modules/devsecops/contract"
)

// Tag senza Release: un repository che mette il tag a ogni versione ma la Release solo ogni
// tanto. Per difetto il tag non è un rilascio; accesa la scelta sul repository, alla
// sincronizzazione successiva diventa un rilascio con la data del suo commit, una volta sola.
func TestGitHubTagWithoutRelease(t *testing.T) {
	e := newGHEnv(t)
	id, profileID := e.setup()
	e.sync(id, false)
	e.ing.take()

	const repo = "esempio/ordini-api"
	at := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	sha := e.fg.AddCommit(repo, "Versione 9.0.0", "ada", at)
	e.fg.AddTag(repo, "v9.0.0", sha)
	releases := func() []contract.Release {
		var out []contract.Release
		for _, c := range e.ing.take() {
			if r, ok := c.obj.(contract.Release); ok && c.kind == "release" {
				out = append(out, r)
			}
		}
		return out
	}

	// Per difetto i tag senza Release non si leggono.
	e.sync(id, false)
	if got := releases(); len(got) != 0 {
		t.Fatalf("rilasci letti senza la scelta: %+v", got)
	}
	repoID := e.repos(id)[repo]["id"].(string)
	if e.repos(id)[repo]["bare_tags"] != false {
		t.Fatalf("scelta accesa per difetto: %v", e.repos(id)[repo])
	}

	// La scelta è una nuova versione del profilo dell'integrazione.
	api := ghAPI + "/integrations/" + id + "/repositories/"
	e.admin.do("PUT", api+"00000000-0000-0000-0000-000000000000/bare-tags", map[string]any{"enabled": true}, http.StatusNotFound)
	out := e.admin.do("PUT", api+repoID+"/bare-tags", map[string]any{"enabled": true}, http.StatusOK)
	if out["profile_id"] != profileID || out["profile_created"] != false || out["profile_version"].(float64) != 2 {
		t.Fatalf("scelta: %v", out)
	}
	if e.repos(id)[repo]["bare_tags"] != true || e.repos(id)["esempio/pagamenti-api"]["bare_tags"] != false {
		t.Fatalf("la scelta vale per un solo repository: %v", e.repos(id))
	}

	// Il tag diventa un rilascio: versione dal tag, commit e data del commit; i tag che hanno
	// già una Release non si ripetono.
	e.sync(id, false)
	got := releases()
	if len(got) != 1 {
		t.Fatalf("rilasci dai tag: %+v", got)
	}
	if r := got[0]; r.Version != "9.0.0" || r.Commit != sha || !r.At.Equal(at) || !strings.HasSuffix(r.ReleaseURL, "/releases/tag/v9.0.0") || r.Service.Repository != repo {
		t.Fatalf("rilascio dal tag: %+v", r)
	}
	// Una volta sola.
	e.sync(id, false)
	if got := releases(); len(got) != 0 {
		t.Fatalf("tag riletto: %+v", got)
	}

	// Spenta la scelta, un tag nuovo non si legge più.
	e.admin.do("PUT", api+repoID+"/bare-tags", map[string]any{"enabled": false}, http.StatusOK)
	e.fg.AddTag(repo, "v9.0.1", e.fg.AddCommit(repo, "Versione 9.0.1", "ada", at.Add(time.Hour)))
	e.sync(id, false)
	if got := releases(); len(got) != 0 {
		t.Fatalf("tag letto a scelta spenta: %+v", got)
	}
}
