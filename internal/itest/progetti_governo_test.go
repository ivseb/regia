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
	"regia/internal/modules/finance"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Simulazione Voltaria, governo dei progetti: la change request che chiede una nuova scadenza (e
// dichiara un nuovo budget) la applica all'approvazione; la scadenza passata senza date di piano
// è rossa con i giorni di ritardo; chi riceve il ruolo di PM dalla richiesta ne è avvisato; lo
// sponsor con la sola lettura non modifica il piano (e non vede il link alle tolleranze).
func TestGovernoProgetti(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("prg-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, projects.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Governo", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ email, roles string }{{"sponsor", "editor"}, {"lettore", "viewer"}, {"pm", "viewer"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: m.email + "@" + slug + ".test", Name: m.email,
			Password: testPassword, Roles: strings.Split(m.roles, ",")}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	sponsor := login(t, srv.URL, "sponsor@"+slug+".test", testPassword)
	lettore := login(t, srv.URL, "lettore@"+slug+".test", testPassword)
	pm := login(t, srv.URL, "pm@"+slug+".test", testPassword)
	sysAdmin := engine.Actor{MemberID: ten.AdminMemberID, Permissions: []string{"*"}}
	run := func(fn func(tx pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, fn); err != nil {
			t.Fatal(err)
		}
	}
	decide := func(pk, decision string) {
		t.Helper()
		for _, it := range sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if m := it.(map[string]any); m["element_key"] == pk {
				sponsor.do("POST", "/api/v1/approvals/steps/"+m["step_id"].(string)+"/decision", map[string]any{"decision": decision, "comment": "ok"}, http.StatusNoContent)
				return
			}
		}
		t.Fatal("nessuna approvazione per lo sponsor")
	}
	numbers := func(pk string) map[string]any {
		t.Helper()
		return admin.do("GET", "/api/v1/projects/"+pk+"/overview", nil, http.StatusOK)["numbers"].(map[string]any)
	}

	// --- G14: la change request cambia la scadenza -----------------------------------------
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Seconda finanziaria", "template": "agile", "no_phases": true, "deadline": "2027-01-15"}, http.StatusCreated)
	pk := pj["key"].(string)
	admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "Sviluppo", "delivery_mode": "agile",
		"estimate_effort_days": 10, "start": "2027-01-04", "end": "2027-01-15"}, http.StatusCreated)
	admin.do("POST", "/api/v1/projects/"+pk+"/baselines", map[string]any{"note": "Piano approvato"}, http.StatusCreated)
	run(func(tx pgx.Tx) error {
		return engine.SetStakeholder(ctx, tx, sysAdmin, pj["id"].(string), "sponsor", sponsor.member, "", false)
	})
	if n := numbers(pk); n["target"] != "2027-01-15" || n["target_kind"] != "project" {
		t.Fatalf("scadenza di partenza: %v %v", n["target"], n["target_kind"])
	}
	// Dati non validi.
	admin.do("POST", "/api/v1/projects/"+pk+"/change-requests", map[string]any{"reason": "x", "proposed_end": "22/01/2027"}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/projects/"+pk+"/change-requests", map[string]any{"reason": "x", "proposed_budget_cents": -5}, http.StatusUnprocessableEntity)

	cr := admin.do("POST", "/api/v1/projects/"+pk+"/change-requests", map[string]any{"title": "Seconda finanziaria", "reason": "Seconda finanziaria e fine lavori al 22 gennaio",
		"proposed_end": "2027-01-22", "proposed_budget_cents": 5000000}, http.StatusCreated)
	if cr["status"] != "pending" || cr["proposed_end"] != "2027-01-22" || cr["current_target"] != "2027-01-15" ||
		i64(cr["proposed_budget_cents"]) != 5000000 || cr["reason"] != "Seconda finanziaria e fine lavori al 22 gennaio" {
		t.Fatalf("change request con scadenza e budget: %v", cr)
	}
	// Finché non è approvata la scadenza resta quella di prima.
	if n := numbers(pk); n["target"] != "2027-01-15" {
		t.Fatalf("scadenza prima dell'approvazione: %v", n["target"])
	}
	// Chi decide la legge in «Da fare»: motivo, scadenza e budget proposti accanto a quelli in vigore.
	var inTodo map[string]any
	for _, it := range sponsor.do("GET", "/api/v1/todo", nil, http.StatusOK)["decisions"].([]any) {
		if m := it.(map[string]any); m["approval_subject"] == "change_request" {
			inTodo, _ = m["change"].(map[string]any)
		}
	}
	if inTodo == nil || inTodo["reason"] != "Seconda finanziaria e fine lavori al 22 gennaio" || inTodo["proposed_end"] != "2027-01-22" ||
		inTodo["current_target"] != "2027-01-15" || i64(inTodo["proposed_budget_cents"]) != 5000000 {
		t.Fatalf("change request in «Da fare»: %v", inTodo)
	}
	decide(pk, "approved")
	cr = admin.do("GET", "/api/v1/change-requests/"+cr["id"].(string), nil, http.StatusOK)
	if cr["status"] != "approved" || cr["new_baseline"] != 2.0 || i64(cr["proposed_budget_cents"]) != 5000000 {
		t.Fatalf("change request approvata: %v", cr)
	}
	if n := numbers(pk); n["target"] != "2027-01-22" || n["target_kind"] != "project" {
		t.Fatalf("la scadenza del progetto è la nuova: %v %v", n["target"], n["target_kind"])
	}
	// Il budget non si cambia da qui.
	if n := numbers(pk); n["budget"] != nil && n["budget"].(map[string]any)["approved_cents"] != nil {
		t.Fatalf("il budget non deve cambiare con la change request: %v", n["budget"])
	}
	// Respinta, la scadenza non si muove.
	rej := admin.do("POST", "/api/v1/projects/"+pk+"/change-requests", map[string]any{"reason": "Ancora più tardi", "proposed_end": "2027-06-30"}, http.StatusCreated)
	decide(pk, "rejected")
	if n := numbers(pk); n["target"] != "2027-01-22" {
		t.Fatalf("scadenza dopo il rifiuto: %v (%v)", n["target"], rej["id"])
	}
	// Chi legge la change request vede il motivo e la scadenza chiesta.
	var seen map[string]any
	for _, it := range lettore.do("GET", "/api/v1/projects/"+pk+"/change-requests", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["id"] == rej["id"] {
			seen = m
		}
	}
	if seen != nil && (seen["reason"] != "Ancora più tardi" || seen["proposed_end"] != "2027-06-30") {
		t.Fatalf("change request vista da un altro: %v", seen)
	}

	// --- Tolleranze: lo sponsor con la sola lettura non vede il link --------------------------
	run(func(tx pgx.Tx) error {
		return engine.SetStakeholder(ctx, tx, sysAdmin, pj["id"].(string), "sponsor", lettore.member, "", false)
	})
	// Chi può solo leggere non modifica il piano: l'interfaccia gli nasconde il link alle tolleranze
	// (can_edit falso), anche se come sponsor le tolleranze potrebbe cambiarle.
	if plan := lettore.do("GET", "/api/v1/projects/"+pk+"/plan", nil, http.StatusOK); plan["can_edit"] != false {
		t.Fatalf("il lettore non modifica il piano: %v", plan["can_edit"])
	}
	if plan := sponsor.do("GET", "/api/v1/projects/"+pk+"/plan", nil, http.StatusOK); plan["can_edit"] != true || plan["can_edit_tolerance"] != true {
		t.Fatalf("lo sponsor con scrittura modifica il piano e le tolleranze: %v %v", plan["can_edit"], plan["can_edit_tolerance"])
	}

	// --- F58: scadenza passata, nessuna data di piano --------------------------------------
	late := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Scaduto senza piano", "template": "agile", "no_phases": true, "deadline": "2026-01-15"}, http.StatusCreated)
	lk := late["key"].(string)
	checkLate := func(label string) {
		t.Helper()
		n := numbers(lk)
		md, _ := n["margin_days"].(float64)
		if n["signal"] != "red" || !strings.Contains(strings.Join(toStrings(n["reasons"]), ","), "past_target") || md >= 0 {
			t.Fatalf("%s: scadenza passata deve essere rossa con ritardo: %v %v %v", label, n["signal"], n["reasons"], n["margin_days"])
		}
	}
	checkLate("senza voci")
	admin.do("POST", "/api/v1/projects/"+lk+"/items", map[string]any{"kind": "work_package", "title": "Da fare", "delivery_mode": "agile"}, http.StatusCreated)
	checkLate("con una voce senza date")

	// --- F58/F51: dalla richiesta con data desiderata nasce un progetto con la sua scadenza ---
	req := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuova app clienti", "sponsor_id": sponsor.member,
		"desired_date": "2026-10-31", "estimate_high_cents": 1000000}, http.StatusCreated)
	reqKey := req["key"].(string)
	run(func(tx pgx.Tx) error {
		return engine.SetStakeholder(ctx, tx, sysAdmin, req["id"].(string), "project_manager", pm.member, "", false)
	})
	budgetApprovato(t, req["id"].(string))
	for _, to := range []string{"Inviata", "Triage", "Valutazione", "Prioritizzazione", "Approvazione"} {
		admin.do("POST", "/api/v1/elements/"+req["id"].(string)+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	decide(reqKey, "approved")
	got := admin.do("GET", "/api/v1/demand/requests/"+reqKey+"/project", nil, http.StatusOK)
	proj, _ := got["project"].(map[string]any)
	if proj == nil {
		t.Fatalf("la richiesta approvata non è diventata un progetto: %v", got)
	}
	rk := proj["key"].(string)
	if n := numbers(rk); n["target"] != "2026-10-31" || n["target_kind"] != "desired" {
		t.Fatalf("la data desiderata arriva al progetto come scadenza: %v %v", n["target"], n["target_kind"])
	}
	if n := numbers(rk); n["signal"] != "red" || !strings.Contains(strings.Join(toStrings(n["reasons"]), ","), "past_target") {
		t.Fatalf("il progetto nato da una scadenza passata è rosso: %v %v", n["signal"], n["reasons"])
	}
	// F51: il PM ereditato dalla richiesta riceve la notifica di ruolo sul progetto.
	found := false
	for _, it := range pm.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any) {
		m := it.(map[string]any)
		if p, _ := m["payload"].(map[string]any); m["kind"] == "role" && m["element_key"] == rk && p["role"] == "project_manager" {
			found = true
		}
	}
	if !found {
		t.Fatalf("il PM non è stato avvisato del ruolo sul progetto %s", rk)
	}
}
