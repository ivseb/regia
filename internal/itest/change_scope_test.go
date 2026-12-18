//go:build devtools

package itest

import (
	"strings"
	"testing"
	"time"
)

func TestChangeScopeRevision(t *testing.T) {
	e := newChgEnv(t, "scopechg")
	key := e.keys["CHG-W-1"]
	base := "/api/v1/changes/" + key
	scope := func() map[string]any { return chgObj(e.admin.do("GET", base, nil, 200)["scope"]) }
	submit := func() string {
		e.admin.do("POST", "/api/v1/elements/"+e.eid(key)+"/transitions", map[string]any{"to": "In autorizzazione"}, 200)
		for _, q := range chgList(e.admin.do("GET", "/api/v1/elements/"+key, nil, 200)["approvals"]) {
			if chgObj(q)["status"] == "pending" {
				return chgObj(chgList(chgObj(q)["steps"])[0])["id"].(string)
			}
		}
		t.Fatal("nessun passo aperto")
		return ""
	}
	review := func(confirm bool) map[string]any {
		s := scope()
		return map[string]any{"revision": s["revision"], "stamp": s["stamp"], "confirm": confirm, "reason": "Verificato il perimetro con i responsabili del servizio."}
	}
	e.admin.do("PUT", base+"/applications", map[string]any{"add": []string{"SIN"}}, 200)
	if s := scope(); s["review"] != "apps" || len(chgList(s["targets"])) != 2 || len(chgList(chgObj(chgList(s["history"])[0])["targets"])) != 1 {
		t.Fatalf("confronto: %v", s)
	}
	e.ao.do("POST", base+"/review", review(true), 403)
	input := review(true)
	input["reason"] = " "
	e.admin.do("POST", base+"/review", input, 422)
	e.admin.do("POST", base+"/review", review(false), 200)
	if e.element(key)["state"] != "Registrato" {
		t.Fatal("preparazione")
	}
	step := submit()
	e.admin.do("PUT", base+"/applications", map[string]any{"remove": []string{"SIN"}}, 200)
	e.ao.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, 422)
	detail := e.ao.do("GET", "/api/v1/elements/"+key, nil, 200)
	for _, q := range chgList(detail["approvals"]) {
		for _, raw := range chgList(chgObj(q)["steps"]) {
			if st := chgObj(raw); st["id"] == step && st["can_decide"] == true {
				t.Fatal("comando di firma ancora visibile")
			}
		}
	}
	e.admin.do("POST", base+"/review", review(false), 200)
	step = submit()
	e.ao.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, 204)
	e.admin.do("PUT", base+"/applications", map[string]any{"add": []string{"SIN"}}, 200)
	stale := review(true)
	e.admin.do("PUT", base+"/applications", map[string]any{"remove": []string{"SIN"}}, 200)
	e.admin.do("POST", base+"/review", stale, 422)
	e.admin.do("POST", base+"/review", review(true), 200)
	if s := scope(); s["review"] != nil || len(chgList(s["history"])) != 4 || chgObj(chgList(s["history"])[0])["admin"] != true {
		t.Fatalf("storia %v", s)
	}
	el := e.element(key)
	e.admin.do("PATCH", "/api/v1/elements/"+e.eid(key), map[string]any{"version": el["version"], "fields": map[string]any{"strategia_rollback": "Nuova procedura di ripristino."}}, 200)
	if scope()["review"] != "fields" {
		t.Fatal("strategia modificata")
	}
}

func TestChangeScopeServices(t *testing.T) {
	e := newChgEnv(t, "multichg")
	key := "CHG-W-2"
	base := "/api/v1/changes/" + key
	e.admin.do("PUT", base+"/applications", map[string]any{"add": []string{"SIN"}}, 200)
	// Una versione dalla pipeline, un'altra dal piano, nello stesso change.
	e.release("collaudo", "1.0.0", key)
	e.admin.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "8.4.2", "application": "SIN", "change": key, "environment": "prod", "planned_for": "2026-12-17"}, 201)
	e.admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "rules": []any{map[string]any{"kind": "change_approved", "enabled": true, "level": "block", "params": map[string]any{"phases": []string{}, "require_change": true}}}}, 200)
	if st, msg := e.gate(key); st != "fail" || !strings.Contains(msg, "Perimetro") {
		t.Fatalf("gate superato %s %s", st, msg)
	}
	s := chgObj(e.admin.do("GET", base, nil, 200)["scope"])
	if len(chgList(s["targets"])) != 2 {
		t.Fatalf("versioni %v", s)
	}
	e.admin.do("POST", base+"/review", map[string]any{"stamp": s["stamp"], "revision": s["revision"], "reason": "Finestra per entrambi i sistemi", "confirm": true}, 200)
	if st, msg := e.gate(key); st != "pass" {
		t.Fatalf("promozione: %v", msg)
	}
	for _, x := range []struct{ app, v, want string }{{"SIN", "8.4.2", "pass"}, {"SIN", "1.0.0", "fail"}, {"POL", "8.4.2", "fail"}, {"SIN", "", "fail"}} {
		g := e.admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"format": "regia.devsecops/v1", "application": x.app, "environment": "prod", "version": x.v, "change": key}, 200)
		if g["result"] != x.want {
			t.Fatalf("%v esito %v", x, g)
		}
	}
	e.release("collaudo", "1.1.0", key)
	if chgObj(e.admin.do("GET", base, nil, 200)["scope"])["review"] != "version" {
		t.Fatal("build diversa")
	}
}

func TestChangeScopeVersionFromPipeline(t *testing.T) {
	e := newChgEnv(t, "scopeauto")
	const key = "CHG-W-1"
	scope := func() map[string]any {
		return chgObj(e.admin.do("GET", "/api/v1/changes/"+key, nil, 200)["scope"])
	}
	e.admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "rules": []any{map[string]any{"kind": "change_approved", "enabled": true, "level": "block", "params": map[string]any{"phases": []string{}, "require_change": true}}}}, 200)
	// Approvato il perimetro applicativo prima che la pipeline produca la versione.
	e.release("collaudo", "1.0.0", key)
	s := scope()
	if s["review"] != nil || chgObj(chgList(s["targets"])[0])["version"] != "1.0.0" {
		t.Fatalf("prima versione %v", s)
	}
	h := chgObj(chgList(s["history"])[0])
	if chgObj(chgList(h["targets"])[0])["version"] != nil {
		t.Fatal("la versione arrivata dopo la firma ha alterato lo storico")
	}
	if st, msg := e.gate(key); st != "pass" {
		t.Fatal(msg)
	}
	r := e.admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"format": "regia.devsecops/v1", "application": "POL", "service": "polizze-core", "environment": "prod", "version": "1.0.1", "change": key}, 200)
	if r["result"] != "fail" {
		t.Fatal("il gate ha accettato una versione diversa da quella fissata")
	}
	if scope()["review"] != nil {
		t.Fatal("la sola simulazione ha invalidato la decisione")
	}
	e.release("collaudo", "1.0.1", key)
	if scope()["review"] != "version" {
		t.Fatal("la pubblicazione della nuova versione non ha riaperto il controllo")
	}
}

func TestChangeScopeFingerprint(t *testing.T) {
	e := newChgEnv(t, "scopehash")
	const key = "CHG-W-1"
	e.admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "rules": []any{map[string]any{"kind": "change_approved", "enabled": true, "level": "block", "params": map[string]any{"phases": []string{}, "require_change": true}}}}, 200)
	post := func(digest, env string) {
		e.push("deployments", map[string]any{"service": map[string]any{"name": "polizze-core", "application": "POL"}, "change_number": key, "version": "1.0.0", "environment": env, "status": "succeeded", "digest": digest, "at": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)})
	}
	a, b := "sha256:"+strings.Repeat("a", 64), "sha256:"+strings.Repeat("b", 64)
	post(a, "collaudo")
	for digest, want := range map[string]string{a: "pass", b: "fail"} {
		r := e.admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"format": "regia.devsecops/v1", "application": "POL", "service": "polizze-core", "version": "1.0.0", "environment": "prod", "change": key, "digest": digest}, 200)
		if r["result"] != want {
			t.Fatalf("confronto artefatto %s %v", want, r)
		}
	}
	post(b, "prod")
	if chgObj(e.admin.do("GET", "/api/v1/changes/"+key, nil, 200)["scope"])["review"] != "version" {
		t.Fatal("cambio binario senza revisione")
	}
}
