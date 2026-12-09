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

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Ondata 3, passo 0: il change autorizzato in Regia basta al gate «change approvato», anche senza
// richiesta di demand (correttivi ed emergenze). Senza autorizzazione il motivo lo dice; la richiesta
// in una fase approvata continua a valere; la certificazione di un change senza elemento resta com'è.
func TestGateChangeAutorizzato(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "chgaut-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Change autorizzato", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "ci@" + slug + ".test", Name: "ci", Password: testPassword, Roles: []string{"pipeline"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "req@" + slug + ".test", Name: "req", Password: testPassword, MemberType: "requester", Roles: []string{"requester"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "dm@" + slug + ".test", Name: "dm", Password: testPassword, Roles: []string{"editor"}, Groups: []string{"Demand management"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	rq := requirements.Register(eng, ap)
	dso := devsecops.Register(eng, rq)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Reviews: rev, Requirements: rq, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
		BaseURL: "https://regia.example.test",
	}).Handler())
	defer srv.Close()
	admin, ci := login(t, srv.URL, "admin@"+slug+".test", testPassword), login(t, srv.URL, "ci@"+slug+".test", testPassword)
	req, dm := login(t, srv.URL, "req@"+slug+".test", testPassword), login(t, srv.URL, "dm@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nPOL;Gestione polizze;alta\n"}, http.StatusOK)
	ciTok := ci.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI"}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, ciTok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	svc := map[string]any{"name": "polizze-core", "repository": "core/polizze", "provider": "gitlab", "application": "POL"}
	push("check-runs", map[string]any{"service": svc, "commit": "abc1234", "run_id": "1", "verdict": "passed", "at": "2026-12-01T08:00:00Z",
		"checks": []any{map[string]any{"name": "test", "mode": "block", "outcome": "passed"}}})
	// Un rilascio in collaudo registra il change CHG-CORR-1 nell'anagrafica, senza richiesta.
	push("releases", map[string]any{"service": map[string]any{"name": "polizze-core", "application": "POL"}, "version": "7.4.5", "commit": "abc1234",
		"environment": "collaudo", "change_number": "CHG-CORR-1", "change_title": "Correzione dell'arrotondamento", "at": "2026-12-01T08:05:00Z"})

	// Regola: basta l'autorizzazione del change (nessuna fase della richiesta). Prima dell'ondata 3 era rifiutata.
	rule := func(params map[string]any) map[string]any {
		return map[string]any{"mode": "block", "override_enabled": true, "override_hours": 24,
			"rules": []any{map[string]any{"kind": "change_approved", "enabled": true, "level": "block", "params": params}}}
	}
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", rule(map[string]any{"phases": []string{}, "require_change": false}), http.StatusUnprocessableEntity)
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", rule(map[string]any{"phases": []string{}, "require_change": true}), http.StatusOK)

	ask := func(change string) (string, string) {
		t.Helper()
		body := map[string]any{"format": "regia.devsecops/v1", "application": "POL", "service": "polizze-core", "environment": "prod", "version": "7.4.5",
			"commit": "abc1234", "change": change}
		g := admin.do("POST", "/api/v1/devsecops/gate/preview", body, http.StatusOK)
		for _, r := range list(g["reasons"]) {
			if obj(r)["kind"] == "change_approved" {
				return obj(r)["status"].(string), obj(r)["message"].(string)
			}
		}
		t.Fatalf("manca il motivo del change: %v", g)
		return "", ""
	}

	// --- Change noto, senza richiesta, non autorizzato: fail, e il motivo non parla più di richieste.
	if st, msg := ask("CHG-CORR-1"); st != "fail" || !strings.Contains(msg, "CHG-CORR-1 non è ancora autorizzato") {
		t.Fatalf("change non autorizzato: %s %q", st, msg)
	}
	// --- Change sconosciuto: fail con il numero.
	if st, msg := ask("CHG-NESSUNO"); st != "fail" || !strings.Contains(msg, "CHG-NESSUNO non è noto a Regia") {
		t.Fatalf("change sconosciuto: %s %q", st, msg)
	}

	// --- Autorizzazione (processo o modello standard): basta da sola; idempotente; revocabile.
	var changeID string
	inTx := func(fn func(tx pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, fn); err != nil {
			t.Fatal(err)
		}
	}
	sys := engine.Actor{MemberID: admin.member}
	inTx(func(tx pgx.Tx) error {
		ca, err := devsecops.ChangeAuthorization(ctx, tx, "chg-corr-1")
		if err != nil || ca == nil || ca.Authorized() || ca.RequestID != nil {
			t.Fatalf("anagrafica prima dell'autorizzazione: %+v %v", ca, err)
		}
		changeID = ca.ID
		if err := devsecops.SetChangeAuthorized(ctx, tx, sys, changeID, "a_voce", ""); err == nil {
			t.Fatal("via sconosciuta accettata")
		}
		if err := devsecops.SetChangeAuthorized(ctx, tx, sys, changeID, devsecops.ChangeViaStandard, "MCS-1"); err != nil {
			return err
		}
		return devsecops.SetChangeAuthorized(ctx, tx, sys, changeID, devsecops.ChangeViaStandard, "MCS-1")
	})
	if st, msg := ask("CHG-CORR-1"); st != "pass" || !strings.Contains(msg, "CHG-CORR-1 è autorizzato (modello standard: MCS-1, il ") {
		t.Fatalf("change autorizzato: %s %q", st, msg)
	}
	var n int
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action = 'devsecops.change.authorized'`, ten.TenantID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit dell'autorizzazione (una volta sola): %d %v", n, err)
	}
	inTx(func(tx pgx.Tx) error {
		return devsecops.ClearChangeAuthorized(ctx, tx, sys, changeID, "change annullato")
	})
	if st, _ := ask("CHG-CORR-1"); st != "fail" {
		t.Fatalf("change revocato: %s", st)
	}

	// --- Con la richiesta in una fase approvata il gate passa come prima, anche se il change non è autorizzato.
	br := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Arrotondamento del premio"}, http.StatusCreated)
	req.do("POST", "/api/v1/elements/"+br["id"].(string)+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	dm.do("POST", "/api/v1/elements/"+br["id"].(string)+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", rule(map[string]any{"phases": []string{"Triage"}, "require_change": true}), http.StatusOK)
	g := admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"format": "regia.devsecops/v1", "application": "POL",
		"environment": "prod", "version": "7.4.5", "request": br["key"]}, http.StatusOK)
	for _, r := range list(g["reasons"]) {
		if obj(r)["kind"] == "change_approved" && (obj(r)["status"] != "pass" || !strings.Contains(obj(r)["message"].(string), "in fase «Triage»")) {
			t.Fatalf("richiesta in fase approvata: %v", r)
		}
	}
	// --- La richiesta non in fase e il change non autorizzato: il motivo offre entrambe le vie.
	if st, msg := ask("CHG-CORR-1"); st != "fail" || !strings.Contains(msg, "CHG-CORR-1 non è ancora autorizzato. In alternativa serve una richiesta collegata in fase «Triage»") {
		t.Fatalf("due vie: %s %q", st, msg)
	}

	// --- Certificazione del change senza elemento: invariata.
	c := admin.do("GET", "/api/v1/devsecops/changes/CHG-CORR-1/certification", nil, http.StatusOK)
	if obj(c["change"])["number"] != "CHG-CORR-1" {
		t.Fatalf("certificazione: %v", c["change"])
	}
}
