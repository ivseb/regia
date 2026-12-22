//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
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

// Pubblicazione dall'editor: le richieste ferme in «Ritirata», anche su versioni vecchie, passano alla
// versione nuova se la bozza aggiunge un'uscita da lì. L'editor lo dice prima (check → moving),
// l'anteprima lo propone (auto) e la pubblicazione con la regola dell'anteprima le sposta.
func TestPublicationChangedOutputs(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("usc-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Uscite", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}}); err != nil {
		t.Fatal(err)
	}
	in := tenant.MemberInput{TenantSlug: slug, Email: "req@" + slug + ".test", Name: "req", Password: testPassword, MemberType: "requester", Roles: []string{"requester"}}
	if _, err := tenant.AddMember(ctx, d, in); err != nil {
		t.Fatal(err)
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
	admin, req := login(t, srv.URL, "admin@"+slug+".test", testPassword), login(t, srv.URL, "req@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	const proc = "/api/v1/processes/demand_standard"
	fromWithdrawn := func(tr any) bool { return slices.Contains(list(obj(tr)["from"]), any("Ritirata")) }
	// Definizione in vigore, con o senza l'uscita da «Ritirata».
	definition := func(withResume bool) map[string]any {
		def := obj(admin.do("GET", proc, nil, http.StatusOK)["current"])
		var trs []any
		for _, tr := range list(def["transitions"]) {
			if !fromWithdrawn(tr) {
				trs = append(trs, tr)
			}
		}
		if withResume {
			trs = append(trs, map[string]any{"from": []string{"Ritirata"}, "to": "Bozza", "label": "Riprendi", "roles": []string{"requester", "sponsor"}})
		}
		def["transitions"] = trs
		return def
	}
	publishPlain := func(def map[string]any) {
		admin.do("PUT", proc+"/draft", map[string]any{"definition": def, "notes": "prova"}, http.StatusOK)
		admin.do("POST", proc+"/publish", map[string]any{"notes": "prova"}, http.StatusOK)
	}
	newRequest := func(title, to string) string {
		id := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": title}, http.StatusCreated)["id"].(string)
		req.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
		return id
	}
	procVersion := func(id string) int {
		return int(admin.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["process"].(map[string]any)["version"].(float64))
	}

	// Due versioni senza uscita da «Ritirata»: una richiesta ritirata su ciascuna, una in triage sull'ultima.
	publishPlain(definition(false))
	a := newRequest("Ritirata su una versione vecchia", "Ritirata")
	publishPlain(definition(false))
	b := newRequest("Ritirata sulla versione in vigore", "Ritirata")
	c := newRequest("In triage", "Inviata")
	admin.do("POST", "/api/v1/elements/"+c+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	va, vb := procVersion(a), procVersion(b)
	if va == vb {
		t.Fatalf("le due ritirate dovrebbero stare su versioni diverse: %d %d", va, vb)
	}

	// L'editor: con la definizione in vigore non si sposta nulla; con «Riprendi» le due ritirate.
	if m := list(admin.do("POST", proc+"/check", map[string]any{"definition": definition(false)}, http.StatusOK)["moving"]); len(m) != 0 {
		t.Fatalf("senza modifiche nessuno spostamento: %v", m)
	}
	m := list(admin.do("POST", proc+"/check", map[string]any{"definition": definition(true)}, http.StatusOK)["moving"])
	if len(m) != 1 || obj(m[0])["phase"] != "Ritirata" || obj(m[0])["count"].(float64) != 2 {
		t.Fatalf("avviso dell'editor: %v", m)
	}
	req.do("POST", proc+"/check", map[string]any{"definition": definition(true)}, http.StatusForbidden)

	// Anteprima: Ritirata passa alla nuova (su entrambe le versioni), Triage resta; la fase è segnalata.
	admin.do("PUT", proc+"/draft", map[string]any{"definition": definition(true), "notes": "Riprendi"}, http.StatusOK)
	pv := admin.do("POST", proc+"/publish/preview", map[string]any{}, http.StatusOK)
	if ch := list(pv["exits_changed"]); len(ch) != 1 || ch[0] != "Ritirata" {
		t.Fatalf("fasi con le uscite cambiate: %v", pv["exits_changed"])
	}
	plan := obj(pv["plan"])
	withdrawnF, triage := 0, false
	for _, g := range list(plan["groups"]) {
		g := obj(g)
		switch g["phase"] {
		case "Ritirata":
			if g["mode"] != engine.ModeAuto || g["target_phase"] != "Ritirata" {
				t.Fatalf("Ritirata v%v: %v", g["from_version"], g)
			}
			withdrawnF += int(g["count"].(float64))
		case "Triage":
			triage = true
			if g["mode"] != engine.ModeStay {
				t.Fatalf("Triage ha le stesse uscite, deve restare: %v", g)
			}
		}
	}
	if withdrawnF != 2 || !triage {
		t.Fatalf("ritirate nell'anteprima: %d (%v)", withdrawnF, plan["groups"])
	}

	// Pubblicazione con la regola dell'anteprima (come fa l'interfaccia): le ritirate passano e si riprendono.
	admin.do("POST", proc+"/publish", map[string]any{"notes": "Riprendi", "transition": plan["rule"]}, http.StatusOK)
	nv := int(pv["version"].(float64))
	if procVersion(a) != nv || procVersion(b) != nv || procVersion(c) == nv {
		t.Fatalf("dopo la pubblicazione: a=v%d b=v%d c=v%d (nuova v%d)", procVersion(a), procVersion(b), procVersion(c), nv)
	}
	req.do("POST", "/api/v1/elements/"+a+"/transitions", map[string]any{"to": "Bozza"}, http.StatusOK)
	if s := state(t, req, a); s != "Bozza" {
		t.Fatalf("ripresa: la richiesta è in %q", s)
	}
}
