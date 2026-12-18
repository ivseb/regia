//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

func TestDemoAccesses(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("prova dello script demo disponibile con python3")
	}
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("demo-accessi-"+time.Now().Format("150405.000"), ".", "")
	email := "admin@" + slug + ".test"
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Demo accessi", AdminEmail: email, AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	service := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	defer service.Close()
	srv := httptest.NewServer(service.Handler())
	defer srv.Close()
	admin := login(t, srv.URL, email, testPassword)
	run := func(apply bool) string {
		t.Helper()
		args := []string{"../../scripts/demo-accessi.py", "--url", srv.URL, "--slug", slug, "--admin", email}
		if apply {
			args = append(args, "--apply")
		}
		cmd := exec.CommandContext(ctx, python, args...)
		cmd.Env = append(os.Environ(), "REGIA_DEMO_PASSWORD="+testPassword)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	before := run(false)
	if !strings.Contains(before, "continuity_write 0") {
		t.Fatalf("manca il caso negativo: %s", before)
	}
	first, second := run(true), run(true)
	for _, expected := range []string{"continuity_write 1", "continuity_approve 1", "incident_manage 1", "grc_admin 1", "votanti disponibili 2 quorum 2", "Progetto pm PRJ-1", "Progetto cumulativo PRJ-2"} {
		if !strings.Contains(first, expected) || !strings.Contains(second, expected) {
			t.Fatalf("risultato non ripetibile, manca %q nei rapporti %s / %s", expected, first, second)
		}
	}
	if !strings.Contains(second, "Profili da creare nessuno") {
		t.Fatal("il secondo passaggio ricrea profili")
	}
	ids := map[string]string{}
	count := 0
	for _, row := range cList(admin.do("GET", "/api/v1/admin/members", nil, http.StatusOK)["items"]) {
		m := cObj(row)
		if !strings.HasPrefix(m["email"].(string), "accessi.") {
			continue
		}
		id, _, _ := strings.Cut(strings.TrimPrefix(m["email"].(string), "accessi."), "@")
		ids[id] = m["id"].(string)
		count++
		if m["admin"] == true {
			t.Fatal("profilo amministratore inatteso")
		}
	}
	if count != 10 {
		t.Fatalf("profili creati: %d", count)
	}

	// Il confronto avviene con i permessi della persona. Il PM opera sul suo progetto,
	// il mandato di release manager compare soltanto sui due profili che lo prevedono.
	for _, key := range []string{"pm", "release", "cumulativo", "richiedente", "cab", "bia", "approvatore", "incidenti", "controlli"} {
		admin.do("POST", "/api/v1/admin/impersonation", map[string]any{"member_id": ids[key], "read_only": true}, http.StatusNoContent)
		me := cObj(admin.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"])
		got := map[string]bool{}
		for _, p := range cList(me["permissions"]) {
			got[p.(string)] = true
		}
		if got["*"] || got["tenant.admin"] || got["release.manage"] != (key == "release" || key == "cumulativo") || got["continuity.write"] != (key == "bia") || got["continuity.approve"] != (key == "approvatore") || got["incident.manage"] != (key == "incidenti") || got["grc.admin"] != (key == "controlli") || got["portal.submit"] != (key == "richiedente") || (key == "cab" && me["committees"] != true) {
			t.Fatalf("profilo %s non isolato: %v", key, me)
		}
		admin.do("DELETE", "/api/v1/admin/impersonation", nil, http.StatusNoContent)
	}
}
