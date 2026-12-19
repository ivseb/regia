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
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Il dossier: una domanda legata a un dato della richiesta si precompila dal dato, scrive il dato se è
// vuoto, e se il dato cambia dopo la conclusione la valutazione si segna «da rivedere» (non quella che
// ha scritto il dato); la conferma vuole una nota. Il modello rifiuta un dato inesistente.
func TestAssessmentsDossier(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("dos-"+time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Dossier", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "arch@" + slug + ".test", Name: "arch",
		Password: testPassword, Roles: []string{"assessor"}, Groups: []string{"Architetture"}, Units: []string{"architecture"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Reviews: rev,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	arch := login(t, srv.URL, "arch@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	admin.do("POST", "/api/v1/fields", map[string]any{"key": "uses_cloud", "name": "Usa il cloud", "data_type": "boolean"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/fields/uses_cloud/types/business_request", map[string]any{}, http.StatusOK)
	// I dati che le domande possono usare.
	found := false
	for _, f := range list(admin.do("GET", "/api/v1/review-config/dossier-fields", nil, http.StatusOK)["fields"]) {
		if obj(f)["key"] == "uses_cloud" && obj(f)["source"] == "request" {
			found = true
		}
	}
	if !found {
		t.Fatal("il campo uses_cloud non è tra i dati del dossier")
	}
	tpl := func(dossier string) map[string]any {
		return map[string]any{"name": "Dossier", "sections": []any{map[string]any{"key": "g", "title": "Generale", "questions": []any{
			map[string]any{"key": "cloud", "label": "Usa il cloud?", "type": "yes_no", "required": true, "dossier": dossier},
		}}}}
	}
	// Un dato che non esiste, o non compatibile, non si pubblica.
	probs := admin.do("POST", "/api/v1/review-config/templates/validate", map[string]any{"definition": tpl("inventato")}, http.StatusOK)["problems"]
	if len(list(probs)) == 0 {
		t.Fatal("dato inesistente accettato")
	}
	admin.do("PUT", "/api/v1/review-config/templates/quest_dos/draft", map[string]any{"definition": tpl("uses_cloud")}, http.StatusOK)
	admin.do("POST", "/api/v1/review-config/templates/quest_dos/publish", map[string]any{}, http.StatusOK)
	admin.do("POST", "/api/v1/review-config/types", map[string]any{"key": "dossier_req", "name": "Dossier", "team": "Architetture",
		"scope": "request", "template_key": "quest_dos", "outcomes": []any{
			map[string]any{"key": "ok", "label": "Ok", "polarity": "positive"}}}, http.StatusCreated)

	br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Migrazione", "driver": "regulatory"}, http.StatusCreated)
	brKey, brID := br["key"].(string), br["id"].(string)
	setCloud := func(v any) {
		t.Helper()
		el := admin.do("GET", "/api/v1/elements/"+brID, nil, http.StatusOK)
		admin.do("PATCH", "/api/v1/elements/"+brID, map[string]any{"version": obj(el["element"])["version"], "fields": map[string]any{"uses_cloud": v}}, http.StatusOK)
	}
	open := func() (string, string) {
		rv := admin.do("POST", "/api/v1/elements/"+brKey+"/reviews", map[string]any{"type": "dossier_req"}, http.StatusCreated)
		return obj(rv["review"])["key"].(string), obj(rv["element"])["id"].(string)
	}
	// Dato vuoto: la domanda non si precompila; rispondendo, il dato si compila.
	k1, id1 := open()
	v := admin.do("GET", "/api/v1/reviews/"+k1, nil, http.StatusOK)
	if e := obj(obj(v["dossier"])["cloud"]); e == nil || e["empty"] != true || e["source"] != "request" {
		t.Fatalf("dossier a dato vuoto: %v", v["dossier"])
	}
	admin.do("PUT", "/api/v1/reviews/"+k1+"/answers", map[string]any{"answers": map[string]any{"cloud": true}}, http.StatusOK)
	el := admin.do("GET", "/api/v1/elements/"+brID, nil, http.StatusOK)
	if obj(obj(el["element"])["fields"])["uses_cloud"] != true {
		t.Fatalf("il dato non è stato scritto dalla risposta: %v", obj(el["element"])["fields"])
	}
	// Concludere la valutazione che ha scritto il dato non la segna da rivedere.
	admin.do("POST", "/api/v1/elements/"+id1+"/transitions", map[string]any{"to": "Inviata al team"}, http.StatusOK)
	arch.do("POST", "/api/v1/elements/"+id1+"/transitions", map[string]any{"to": "In esame"}, http.StatusOK)
	arch.do("POST", "/api/v1/reviews/"+k1+"/decision", map[string]any{"outcome": "ok", "note": "Ok"}, http.StatusOK)
	if r := admin.do("GET", "/api/v1/reviews/"+k1, nil, http.StatusOK)["revisit"]; r != nil {
		t.Fatalf("segnata da rivedere dopo la sua stessa scrittura: %v", r)
	}
	// Il dato cambia: la valutazione conclusa va rivista.
	setCloud(false)
	v = admin.do("GET", "/api/v1/reviews/"+k1, nil, http.StatusOK)
	if v["revisit"] == nil || len(list(obj(v["revisit"])["reasons"])) == 0 {
		t.Fatalf("la valutazione doveva risultare da rivedere: %v", v["revisit"])
	}
	if !strings.Contains(jsonString(obj(arch.do("GET", "/api/v1/reviews/inbox", nil, http.StatusOK))["revisit"]), k1) {
		t.Fatal("la valutazione da rivedere non è nella coda del team")
	}
	// La conferma vuole la nota.
	admin.do("POST", "/api/v1/reviews/"+k1+"/revisit/clear", map[string]any{"note": ""}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/reviews/"+k1+"/revisit/clear", map[string]any{"note": "Il cloud non cambia il parere"}, http.StatusOK)
	if r := admin.do("GET", "/api/v1/reviews/"+k1, nil, http.StatusOK)["revisit"]; r != nil {
		t.Fatalf("ancora da rivedere dopo la conferma: %v", r)
	}
	admin.do("POST", "/api/v1/reviews/"+k1+"/revisit/clear", map[string]any{"note": "ancora"}, http.StatusUnprocessableEntity)
	// Una nuova valutazione si precompila dal dato e il riepilogo mostra la fonte.
	k2, _ := open()
	v = admin.do("GET", "/api/v1/reviews/"+k2, nil, http.StatusOK)
	if e := obj(obj(v["dossier"])["cloud"]); e["value"] != false || e["source"] != "request" {
		t.Fatalf("dossier della nuova valutazione: %v", v["dossier"])
	}
	if a := obj(obj(v["answers"])["cloud"]); a["value"] != false {
		t.Fatalf("risposta non precompilata dal dato: %v", v["answers"])
	}
}
