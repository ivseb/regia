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

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Requisiti sul progetto: la valutazione di un progetto con una regola «catalog» accende le voci di un
// catalogo pubblicato; alla conclusione nascono requisiti di progetto (con origine catalogo, una volta
// sola) con una cella su ogni work package; la matrice del progetto ha le colonne dei work package; un
// requisito di work package sta sul progetto con la cella sul work package. Un catalogo inesistente
// non si pubblica nel modello.
func TestRequirementsOnProject(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("rpr-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Requisiti sul progetto", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
		t.Fatal(err)
	}
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, adminID string) error {
		_, err := api.ApplyModel(ctx, tx, adminID, api.LeanModelKey)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	rq := requirements.Register(eng, ap)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Reviews: rev, Requirements: rq,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	// Un catalogo con una baseline di progetto e una di applicazione.
	cat := map[string]any{"name": "Catalogo di prova", "items": []any{
		map[string]any{"key": "P1", "title": "Piano di test", "text": "Il progetto ha un piano di test.", "verification": map[string]any{"method": "manual", "role": "demand_manager"}},
		map[string]any{"key": "P2", "title": "Registro dei rischi", "text": "Il progetto tiene un registro dei rischi.", "verification": map[string]any{"method": "manual", "role": "demand_manager"}},
	}, "baselines": []any{
		map[string]any{"key": "base", "name": "Base", "scope": "project", "items": []any{"P1"}},
	}}
	admin.do("PUT", "/api/v1/requirement-config/catalogs/cat_prj/draft", map[string]any{"definition": cat}, http.StatusOK)
	admin.do("POST", "/api/v1/requirement-config/catalogs/cat_prj/publish", map[string]any{}, http.StatusOK)

	tpl := func(catalog string) map[string]any {
		return map[string]any{"name": "Parere progetto", "sections": []any{map[string]any{"key": "g", "title": "Generale", "questions": []any{
			map[string]any{"key": "dati", "label": "Tratta dati?", "type": "yes_no", "required": true},
		}}}, "derivations": []any{
			map[string]any{"key": "r1", "when": "dati: yes", "kind": "catalog", "catalog": catalog, "baselines": []any{"base"}, "items": []any{"P2"}},
			map[string]any{"key": "r2", "when": "dati: yes", "kind": "catalog", "catalog": catalog, "items": []any{"P2"}},
		}}
	}
	// Un catalogo inesistente si segnala al salvataggio.
	if p := jsonString(admin.do("POST", "/api/v1/review-config/templates/validate", map[string]any{"definition": tpl("non_c_e")}, http.StatusOK)["problems"]); !strings.Contains(p, "non_c_e") {
		t.Fatalf("catalogo inesistente non segnalato: %s", p)
	}
	admin.do("PUT", "/api/v1/review-config/templates/quest_prj/draft", map[string]any{"definition": tpl("cat_prj")}, http.StatusOK)
	admin.do("POST", "/api/v1/review-config/templates/quest_prj/publish", map[string]any{}, http.StatusOK)
	for _, x := range list(admin.do("GET", "/api/v1/review-config", nil, http.StatusOK)["types"]) {
		if obj(x)["key"] == "parere_compliance_progetto" {
			admin.do("PATCH", "/api/v1/review-config/types/"+obj(x)["id"].(string), map[string]any{"template_key": "quest_prj"}, http.StatusOK)
		}
	}

	// Progetto con due work package.
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome,criticita\nCRM,CRM clienti,bassa\nSITO,Sito pubblico,bassa\n"}, http.StatusOK)
	apps := map[string]string{}
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		apps[obj(a)["code"].(string)] = obj(a)["id"].(string)
	}
	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Nuovo CRM", "template": "mixed"}, http.StatusCreated)
	pk := prj["key"].(string)
	wp := func(title, app string) map[string]any {
		return admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": title, "delivery_mode": "agile",
			"application_id": apps[app], "estimate_effort_days": 5}, http.StatusCreated)
	}
	crm, site := wp("CRM", "CRM"), wp("Sito", "SITO")

	opened := admin.do("POST", "/api/v1/elements/"+pk+"/reviews", map[string]any{"type": "parere_compliance_progetto"}, http.StatusCreated)
	rk, rid := obj(opened["review"])["key"].(string), obj(opened["element"])["id"].(string)
	v := admin.do("PUT", "/api/v1/reviews/"+rk+"/answers", map[string]any{"answers": map[string]any{"dati": true}}, http.StatusOK)
	// Le due regole accendono P2: la proposta è una per regola, il requisito nascerà una volta sola.
	if len(list(v["catalog_proposals"])) != 2 {
		t.Fatalf("proposte di catalogo: %v", v["catalog_proposals"])
	}
	admin.do("POST", "/api/v1/elements/"+rid+"/transitions", map[string]any{"to": "Inviata al team"}, http.StatusOK)
	admin.do("POST", "/api/v1/elements/"+rid+"/transitions", map[string]any{"to": "In esame"}, http.StatusOK)
	admin.do("POST", "/api/v1/reviews/"+rk+"/decision", map[string]any{"outcome": firstOutcome(t, v), "note": "Ok"}, http.StatusOK)

	m := admin.do("GET", "/api/v1/elements/"+pk+"/requirements", nil, http.StatusOK)
	page := admin.do("GET", "/api/v1/elements/"+pk+"/requirements?limit=1", nil, http.StatusOK)
	if len(list(page["rows"])) != 1 || page["more"] != true || page["total_rows"] != m["total_rows"] || obj(page["summary"])["requirements"] != obj(m["summary"])["requirements"] {
		t.Fatal("il limite deve ridurre solo le righe del progetto e conservare i totali")
	}
	titles := map[string]int{}
	for _, r := range list(m["rows"]) {
		row := obj(r)
		if row["origin"] == "catalog" {
			titles[row["title"].(string)]++
		}
	}
	if titles["Piano di test"] != 1 || titles["Registro dei rischi"] != 1 {
		t.Fatalf("requisiti di catalogo sul progetto (uno per voce): %v", titles)
	}
	cols := list(m["columns"])
	if len(cols) != 2 {
		t.Fatalf("la matrice del progetto ha le colonne dei work package: %v", m["columns"])
	}
	// Il requisito di progetto ha una cella su ogni work package; uno manuale sul work package ha la sua.
	cov := admin.do("GET", "/api/v1/elements/"+site["key"].(string)+"/requirements", nil, http.StatusOK)
	if len(list(cov["rows"])) != 2 {
		t.Fatalf("requisiti del work package Sito: %v", cov["rows"])
	}
	made := admin.do("POST", "/api/v1/elements/"+crm["key"].(string)+"/requirements", map[string]any{"title": "Test di carico", "text": "Il CRM regge il carico.", "scope": "application", "verifier_role": "demand_manager"}, http.StatusCreated)
	if obj(made["requirement"])["work_package_key"] != crm["key"] || obj(made["requirement"])["project_key"] != pk {
		t.Fatalf("requisito sul work package: %v", made)
	}
	if n := len(list(admin.do("GET", "/api/v1/elements/"+crm["key"].(string)+"/requirements", nil, http.StatusOK)["rows"])); n != 3 {
		t.Fatalf("requisiti del work package CRM: %d", n)
	}
	if n := len(list(admin.do("GET", "/api/v1/elements/"+site["key"].(string)+"/requirements", nil, http.StatusOK)["rows"])); n != 2 {
		t.Fatalf("il requisito del CRM non deve comparire sul Sito: %d", n)
	}

	// Gate senza richiesta: il work package ancora da pianificare non blocca (il suo lavoro non può essere nel
	// rilascio); appena è in corso, i suoi requisiti da verificare bloccano.
	gate := func() map[string]any {
		return admin.do("GET", "/api/v1/release-gate?application=CRM", nil, http.StatusOK)
	}
	if g := gate(); g["allowed"] != true {
		t.Fatalf("work package proposto: il gate non deve bloccare: %v", g)
	}
	admin.do("POST", "/api/v1/elements/"+crm["id"].(string)+"/transitions", map[string]any{"to": "In corso"}, http.StatusOK)
	if g := gate(); g["allowed"] != false || !strings.Contains(jsonString(g["impacts"]), crm["key"].(string)) {
		t.Fatalf("work package in corso: i requisiti bloccano: %v", g)
	}
}

// firstOutcome: il primo esito positivo del tipo di valutazione aperta.
func firstOutcome(t *testing.T, v map[string]any) string {
	t.Helper()
	for _, o := range v["outcomes"].([]any) {
		m := o.(map[string]any)
		if m["polarity"] == "positive" {
			return m["key"].(string)
		}
	}
	t.Fatal("nessun esito positivo")
	return ""
}
