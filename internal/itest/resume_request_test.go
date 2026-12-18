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
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// «Riprendi» una richiesta ritirata per errore. I processi nati prima del passaggio non ce l'hanno: la
// richiesta ritirata lo offre a chi amministra i processi, che lo abilita da lì (nuova versione e
// spostamento delle richieste ferme in quella fase). Se la versione in vigore lo ha già e la richiesta
// è rimasta su una vecchia, l'abilitazione sposta soltanto. I processi nuovi lo hanno dal pacchetto di partenza.
func TestRiprendiRichiestaRitirata(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("rip-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Riprendi", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"req": {MemberType: "requester", Roles: []string{"requester"}},
		"dm":  {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	admin, req, man := login(t, srv.URL, "admin@"+slug+".test", testPassword), login(t, srv.URL, "req@"+slug+".test", testPassword), login(t, srv.URL, "dm@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	const proc = "/api/v1/processes/demand_standard"
	versions := func() int { return len(list(admin.do("GET", proc, nil, http.StatusOK)["versions"])) }
	fromRitirata := func(tr any) bool {
		for _, f := range list(obj(tr)["from"]) {
			if f == "Ritirata" {
				return true
			}
		}
		return false
	}
	// Pubblica il processo con o senza «Riprendi», come fa l'editor (nessuno spostamento delle richieste).
	publish := func(withResume bool) {
		def := obj(admin.do("GET", proc, nil, http.StatusOK)["current"])
		var trs []any
		has := false
		for _, tr := range list(def["transitions"]) {
			if fromRitirata(tr) {
				has = true
				if !withResume {
					continue
				}
			}
			trs = append(trs, tr)
		}
		if withResume && !has {
			trs = append(trs, map[string]any{"from": []string{"Ritirata"}, "to": "Bozza", "label": "Riprendi", "roles": []string{"requester", "sponsor"}})
		}
		def["transitions"] = trs
		admin.do("PUT", proc+"/draft", map[string]any{"definition": def, "notes": "prova"}, http.StatusOK)
		admin.do("POST", proc+"/publish", map[string]any{"notes": "prova"}, http.StatusOK)
	}
	withdrawn := func(title string) string {
		br := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": title}, http.StatusCreated)
		id := br["id"].(string)
		req.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Ritirata"}, http.StatusOK)
		return id
	}
	offer := func(u *user, key string) map[string]any {
		return obj(u.do("GET", "/api/v1/elements/"+key+"/path", nil, http.StatusOK)["resume_offer"])
	}
	canGo := func(u *user, key, to string) bool {
		for _, tr := range list(u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["transitions"]) {
			if obj(tr)["to"] == to {
				return true
			}
		}
		return false
	}

	// I processi nuovi lo hanno già: la richiesta ritirata torna in bozza senza offerte.
	k0 := withdrawn("Ritirata in un processo nuovo")
	if offer(req, k0) != nil || !canGo(req, k0, "Bozza") {
		t.Fatalf("processo nuovo: offerta %v, Riprendi %v", offer(req, k0), canGo(req, k0, "Bozza"))
	}

	// Un processo di prima: la fase «Ritirata» è senza uscita.
	publish(false)
	a, b := withdrawn("Ritirata per errore"), withdrawn("Ritirata anche questa")
	if canGo(req, a, "Bozza") {
		t.Fatal("senza il passaggio la richiesta ritirata non deve poter tornare in bozza")
	}
	o := offer(req, a)
	if o == nil || o["phase"] != "Ritirata" || o["to"] != "Bozza" || o["label"] != "Riprendi" || o["ready"] != false || o["can_enable"] != false {
		t.Fatalf("offerta al richiedente: %v", o)
	}
	// Chi può ritirare può riprendere: il richiedente e lo sponsor («Ritira»), il demand manager e il PMO
	// («Ritira» su richiesta del richiedente).
	if r := list(o["roles"]); len(r) != 4 || r[0] != "requester" || r[1] != "sponsor" || r[2] != "demand_manager" || r[3] != "pmo" {
		t.Fatalf("ruoli di «Riprendi»: %v (attesi quelli dei passaggi verso Ritirata)", r)
	}
	if offer(admin, a)["can_enable"] != true {
		t.Fatal("l'amministratore dei processi può abilitarlo")
	}

	// Solo chi amministra i processi; non sopra una bozza aperta di qualcun altro.
	req.do("POST", "/api/v1/elements/"+a+"/resume/enable", nil, http.StatusForbidden)
	man.do("POST", "/api/v1/elements/"+a+"/resume/enable", nil, http.StatusForbidden)
	def := admin.do("GET", proc, nil, http.StatusOK)["current"]
	admin.do("PUT", proc+"/draft", map[string]any{"definition": def, "notes": "bozza di un altro"}, http.StatusOK)
	if e := admin.do("POST", "/api/v1/elements/"+a+"/resume/enable", nil, http.StatusUnprocessableEntity); e["code"] != "validation.process.resume_draft_open" {
		t.Fatalf("bozza aperta: %v", e)
	}
	admin.do("DELETE", proc+"/draft", nil, http.StatusNoContent)

	// Abilitato: nuova versione, e le due richieste ritirate la usano subito.
	n := versions()
	res := admin.do("POST", "/api/v1/elements/"+a+"/resume/enable", nil, http.StatusOK)
	if int(res["version"].(float64)) != n+1 || versions() != n+1 || int(res["moved"].(float64)) < 2 {
		t.Fatalf("abilitazione: %v (versioni prima %d, dopo %d)", res, n, versions())
	}
	for _, k := range []string{a, b} {
		if offer(req, k) != nil || !canGo(req, k, "Bozza") {
			t.Fatalf("%s: dopo l'abilitazione deve poter tornare in bozza (offerta %v)", k, offer(req, k))
		}
	}
	req.do("POST", "/api/v1/elements/"+a+"/transitions", map[string]any{"to": "Bozza"}, http.StatusOK)
	if s := state(t, req, a); s != "Bozza" {
		t.Fatalf("dopo «Riprendi» la richiesta è in %q", s)
	}
	admin.do("POST", "/api/v1/elements/"+a+"/resume/enable", nil, http.StatusUnprocessableEntity)

	// La versione in vigore lo ha già ma la richiesta è rimasta su una vecchia: si sposta soltanto.
	publish(false)
	c := withdrawn("Ritirata su una versione vecchia")
	publish(true)
	if o := offer(admin, c); o == nil || o["ready"] != true {
		t.Fatalf("versione vecchia: offerta %v", o)
	}
	n = versions()
	res = admin.do("POST", "/api/v1/elements/"+c+"/resume/enable", nil, http.StatusOK)
	if versions() != n || int(res["version"].(float64)) != n {
		t.Fatalf("se il passaggio c'è già non serve una versione nuova: %v (versioni %d → %d)", res, n, versions())
	}
	if !canGo(req, c, "Bozza") {
		t.Fatal("spostata sulla versione in vigore, deve poter tornare in bozza")
	}
}
