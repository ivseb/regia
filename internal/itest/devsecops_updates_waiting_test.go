//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Gli aggiornamenti in attesa di approvazione (Renovate con dependencyDashboardApproval) arrivano con
// state pending_approval: stesso elemento quando poi diventano pull request, stato sconosciuto rifiutato,
// e una voce che manca dall'invio si chiude.
func TestDevsecopsPendingUpdates(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "att-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	email := slug + "@" + slug + ".test"
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Attesa", AdminEmail: email, AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Risk: risk.Register(eng, ap), Devsecops: devsecops.Register(eng, nil),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	work.Register(eng)
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, email, testPassword)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)

	voce := func(ref, state string) map[string]any {
		v := map[string]any{"ref": ref, "title": "Aggiorna " + ref, "url": "https://git.example.test/configHub/app/issues/1", "update_type": "minor",
			"packages": []map[string]any{{"name": "express", "from": "4.0.0", "to": "4.1.0"}}}
		if state != "" {
			v["state"] = state
		}
		return v
	}
	invia := func(want int, voci ...map[string]any) map[string]any {
		t.Helper()
		return bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/dependency-updates", map[string]any{"format": "regia.devsecops/v1",
			"service": map[string]any{"name": "app-attesa", "repository": "casa/app"}, "engine": "renovate", "updates": voci}, want)
	}
	// ref -> stato (e id, per riconoscere lo stesso elemento).
	leggi := func() (map[string]string, map[string]string) {
		t.Helper()
		stati, ids := map[string]string{}, map[string]string{}
		l, _ := admin.do("GET", "/api/v1/devsecops/dependency-updates?service=app-attesa", nil, http.StatusOK)["items"].([]any)
		for _, it := range l {
			m := it.(map[string]any)
			stati[m["ref"].(string)], ids[m["ref"].(string)] = m["state"].(string), m["id"].(string)
		}
		return stati, ids
	}

	invia(http.StatusAccepted, voce("renovate/a", "pending_approval"), voce("renovate/b", ""))
	stati, ids := leggi()
	if len(stati) != 2 || stati["renovate/a"] != "pending_approval" || stati["renovate/b"] != "open" {
		t.Fatalf("stati dopo il primo invio: %v", stati)
	}

	// La voce in attesa diventa una pull request: stesso elemento, stato cambiato.
	invia(http.StatusAccepted, voce("renovate/a", "open"), voce("renovate/b", "open"))
	statuses2, ids2 := leggi()
	if len(statuses2) != 2 || statuses2["renovate/a"] != "open" || ids2["renovate/a"] != ids["renovate/a"] {
		t.Fatalf("stati dopo il secondo invio: %v (id %v, prima %v)", statuses2, ids2, ids)
	}

	// Uno stato sconosciuto si rifiuta, e non cambia niente.
	r := invia(http.StatusUnprocessableEntity, voce("renovate/a", "approvata"))
	if r["code"] != "validation.devsecops.update_state" {
		t.Fatalf("stato sconosciuto: %v", r)
	}
	if statuses3, _ := leggi(); len(statuses3) != 2 {
		t.Fatalf("un invio rifiutato ha cambiato lo stato: %v", statuses3)
	}

	// Una voce che manca dall'invio si chiude, anche se era in attesa.
	invia(http.StatusAccepted, voce("renovate/a", "pending_approval"))
	if statuses4, _ := leggi(); len(statuses4) != 1 || statuses4["renovate/a"] != "pending_approval" {
		t.Fatalf("stati dopo la chiusura di b: %v", statuses4)
	}
}
