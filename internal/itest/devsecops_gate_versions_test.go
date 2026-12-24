//go:build devtools

package itest

import (
	"context"
	"fmt"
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
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Le regole del gate hanno le versioni («Torna a questa»): ogni cambiamento ne scrive una, un salvataggio identico no,
// togliere le regole non cancella la storia. Le modifiche alla configurazione si leggono a parte dalle decisioni della
// pipeline; il gate nei rilasci dice perché blocca.
func TestGateVersionsAndReleasePages(t *testing.T) {
	d := needDB(t)
	slug := "gv-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(context.Background(), d, tenant.CreateInput{Slug: slug, Name: slug, AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng), Devsecops: devsecops.Register(eng, nil),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})), Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir()})
	work.Register(eng)
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	rule := map[string]any{"kind": "change_approved", "enabled": true, "level": "block", "params": map[string]any{"phases": []string{}, "require_change": true}}
	save := func(mode string, hours int) {
		t.Helper()
		admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": mode, "rules": []any{rule}, "override_enabled": true, "override_hours": hours}, http.StatusOK)
	}
	history := func() []any {
		t.Helper()
		return list(admin.do("GET", "/api/v1/devsecops/gate/policies/prod/history", nil, http.StatusOK)["items"])
	}

	save("block", 24)
	if h := history(); len(h) != 1 || obj(h[0])["current"] != true || obj(h[0])["version"].(float64) != 1 {
		t.Fatalf("prima versione: %v", h)
	}
	save("warn", 24)
	h := history()
	if len(h) != 2 || obj(h[0])["version"].(float64) != 2 || obj(h[0])["mode"] != "warn" || obj(h[1])["current"] != false || obj(h[1])["mode"] != "block" || obj(h[1])["replaced_at"] == nil {
		t.Fatalf("dopo il cambio di modalità: %v", h)
	}
	// Uguale a quella in vigore: nessuna versione nuova.
	save("warn", 24)
	if h := history(); len(h) != 2 {
		t.Fatalf("un salvataggio identico non fa versione: %d", len(h))
	}
	// Togliere le regole: la storia resta, e la numerazione continua alla ricreazione.
	admin.do("DELETE", "/api/v1/devsecops/gate/policies/prod", nil, http.StatusNoContent)
	h = history()
	if len(h) != 2 || obj(h[0])["current"] != false || obj(h[0])["removed"] != true {
		t.Fatalf("dopo aver tolto le regole: %v", h)
	}
	save("block", 12)
	h = history()
	if len(h) != 3 || obj(h[0])["version"].(float64) != 3 || obj(h[0])["current"] != true || obj(h[0])["override_hours"].(float64) != 12 {
		t.Fatalf("regole ricreate: %v", h)
	}

	// La configurazione dice quante applicazioni tocca (nessuna installazione: mappa vuota ma presente).
	if _, ok := admin.do("GET", "/api/v1/devsecops/gate/config", nil, http.StatusOK)["apps_by_env"]; !ok {
		t.Fatal("manca apps_by_env nella configurazione del gate")
	}

	// Le «Ultime modifiche» del gate: solo le modifiche alla configurazione.
	items := list(admin.do("GET", "/api/v1/config-audit?area=devsecops&actions=devsecops.gate_policy,devsecops.gate_policy_delete&limit=20", nil, http.StatusOK)["items"])
	if len(items) < 4 {
		t.Fatalf("modifiche alla configurazione del gate: %d", len(items))
	}
	for _, it := range items {
		if a, _ := obj(it)["action"].(string); !strings.HasPrefix(a, "devsecops.gate_policy") {
			t.Fatalf("azione fuori dalla configurazione del gate: %s", a)
		}
	}
	admin.do("GET", "/api/v1/config-audit?area=devsecops&actions=process.publish", nil, http.StatusBadRequest)

	// Il gate nei rilasci: una versione senza change è bloccata dalla regola, con il suo nome unico.
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nBOT;Bottega;alta\n"}, http.StatusOK)
	var out map[string]any
	silent(t, admin, "gate di un rilascio", func() {
		out = admin.do("POST", "/api/v1/devsecops/gate/release", map[string]any{"items": []any{map[string]any{"application": "BOT", "version": "1.2.0", "environment": "prod"}}}, http.StatusOK)
	})
	gs := list(out["items"])
	if len(gs) != 1 || obj(gs[0])["blocked"] != true || obj(gs[0])["environment"] != "prod" {
		t.Fatalf("gate del rilascio: %v", out)
	}
	rs := list(obj(gs[0])["reasons"])
	if len(rs) == 0 || obj(rs[0])["label"] != "Change autorizzato" {
		t.Fatalf("motivi del blocco: %v", rs)
	}
	if out["can_configure"] != true {
		t.Fatalf("l'amministratore configura il gate: %v", out["can_configure"])
	}
	// Una versione già installata non si valuta «adesso»: non risulta mai bloccata, e dice che la pipeline
	// non ha chiesto il gate (nessuna decisione registrata).
	out = admin.do("POST", "/api/v1/devsecops/gate/release", map[string]any{"items": []any{map[string]any{"application": "BOT", "version": "1.2.0", "environment": "prod", "installed": true}}}, http.StatusOK)
	gs = list(out["items"])
	if len(gs) != 1 || obj(gs[0])["blocked"] == true || len(list(obj(gs[0])["reasons"])) != 0 || obj(obj(gs[0])["accepted"])["how"] != "no_decision" || obj(gs[0])["recorded"] != nil {
		t.Fatalf("versione già installata valutata come adesso: %v", out)
	}
	// Le regole di oggi la fermerebbero: la risposta non ne porta traccia.
	if obj(gs[0])["result"] != "warn" || obj(gs[0])["mode"] != "block" || obj(gs[0])["summary"] != "" {
		t.Fatalf("una versione già installata non si valuta con le regole di oggi: %v", gs[0])
	}
	// Senza ambiente indicato si sceglie la produzione con regole; un'applicazione sconosciuta si salta.
	out = admin.do("POST", "/api/v1/devsecops/gate/release", map[string]any{"items": []any{map[string]any{"application": "BOT", "version": "1.2.0"}, map[string]any{"application": "NESSUNA", "version": "1"}}}, http.StatusOK)
	if len(list(out["items"])) != 0 && len(list(out["items"])) != 1 {
		t.Fatalf("risposta inattesa: %v", out)
	}

	t.Run("esiti espliciti e limite di 60", func(t *testing.T) {
		const path = "/api/v1/devsecops/gate/release"
		checks := make([]devsecops.ReleaseGateItem, 61)
		for i := range checks {
			checks[i] = devsecops.ReleaseGateItem{CheckID: fmt.Sprint(i), Application: "BOT", Environment: "qa", Version: "1.2.0"}
		}
		checks[0].Application, checks[0].Environment = "ASSENTE", "prod"
		checks[58].Environment, checks[59].Environment, checks[60].Environment = "prod", "prod", "prod"
		for _, count := range []int{59, 60} {
			got := list(admin.do("POST", path, map[string]any{"items": checks[:count]}, http.StatusOK)["items"])
			if len(got) != count || obj(got[0])["check_status"] != "unavailable" || obj(got[1])["check_status"] != "no_policy" {
				t.Fatalf("copertura su %d verifiche, ricevute %d", count, len(got))
			}
			last := obj(got[count-1])
			if last["check_id"] != fmt.Sprint(count-1) || last["check_status"] != "evaluated" || last["blocked"] != true {
				t.Fatalf("ultima verifica su %d: %v", count, last)
			}
		}
		admin.do("POST", path, map[string]any{"items": checks}, http.StatusUnprocessableEntity)
		got := list(admin.do("POST", path, map[string]any{"items": checks[60:]}, http.StatusOK)["items"])
		if len(got) != 1 || obj(got[0])["check_id"] != "60" || obj(got[0])["blocked"] != true {
			t.Fatalf("blocco nel secondo lotto: %v", got)
		}
		checks[1].CheckID = checks[0].CheckID
		admin.do("POST", path, map[string]any{"items": checks[:2]}, http.StatusUnprocessableEntity)
	})
}
