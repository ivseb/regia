//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Valutazioni sul progetto e sul work package (docs/development/project-assessments.md): il modello
// «Demand snello, valutazioni nel progetto» applicato a un'organizzazione esistente (come «regia tenant
// apply-model») pubblica nuove versioni dei processi senza cancellare niente; la regola del work
// package apre le valutazioni per applicazione, il cancello del work package e quello del progetto
// aspettano che siano chiuse; la validazione rifiuta un tipo di valutazione aperto dal processo sbagliato.
func TestProjectAssessments(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("vprj-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Valutazioni nel progetto", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ name, group string }{{"sec", "Sicurezza"}, {"arc", "Architetture"}, {"lead", ""}} {
		in := tenant.MemberInput{TenantSlug: slug, Email: m.name + "@" + slug + ".test", Name: m.name, Password: testPassword, Roles: []string{"viewer"}}
		if m.group != "" {
			in.Roles, in.Groups, in.Units = []string{"assessor"}, []string{m.group}, reviewUnitOfGroup(m.group)
		}
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	// Una richiesta già avviata prima del modello resta sulla sua versione.
	var oldVersion string
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, _ string) error {
		return tx.QueryRow(ctx, `select v.id::text from process_versions v join process_definitions p on p.id = v.process_id
			where p.key = 'demand_standard' and v.status = 'published'`).Scan(&oldVersion)
	}); err != nil {
		t.Fatal(err)
	}

	// --- 1. Il modello da riga di comando: nuove versioni, niente cancellato, idempotente ---------
	apply := func() *reviews.LeanResult {
		t.Helper()
		var res *reviews.LeanResult
		if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, adminID string) error {
			var err error
			res, err = api.ApplyModel(ctx, tx, adminID, api.LeanModelKey)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := apply()
	if len(res.Types) != 4 || len(res.Processes) != 3 || len(res.Skipped) != 0 {
		t.Fatalf("primo apply-model: %+v", res)
	}
	if res = apply(); len(res.Types) != 0 || len(res.Processes) != 0 {
		t.Fatalf("secondo apply-model non idempotente: %+v", res)
	}
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, _ string) error {
		var n int
		// Le versioni precedenti restano (si torna indietro dalla storia); i tipi sulla richiesta pure.
		if err := tx.QueryRow(ctx, `select count(*) from process_versions v join process_definitions p on p.id = v.process_id
			where p.key = 'demand_standard' and v.id::text = $1`, oldVersion).Scan(&n); err != nil || n != 1 {
			t.Fatalf("versione precedente del processo delle richieste: %d %v", n, err)
		}
		if err := tx.QueryRow(ctx, `select count(*) from review_types where key in ('security_review','design_review') and not archived`).Scan(&n); err != nil || n != 2 {
			t.Fatalf("tipi sulla richiesta: %d %v", n, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var audits int
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log a join tenants t on t.id = a.tenant_id
		where t.slug = $1 and a.action = 'setup.model.apply' and a.actor_member_id is null`, slug).Scan(&audits); err != nil || audits != 2 {
		t.Fatalf("audit di sistema: %d %v", audits, err)
	}

	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	sec := login(t, srv.URL, "sec@"+slug+".test", testPassword)
	lead := login(t, srv.URL, "lead@"+slug+".test", testPassword)
	arcUser := login(t, srv.URL, "arc@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	// Il processo delle richieste: la stima di massima al posto della valutazione, nessuna regola open_review.
	cur := obj(admin.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)["current"])
	var phases []string
	for _, p := range list(cur["phases"]) {
		phases = append(phases, obj(p)["name"].(string))
	}
	if !slices.Contains(phases, reviews.LeanEstimatePhase) || slices.Contains(phases, "Valutazione") {
		t.Fatalf("fasi del demand snello: %v", phases)
	}
	for _, r := range list(cur["rules"]) {
		for _, a := range list(obj(r)["actions"]) {
			if obj(a)["kind"] == reviews.ActionOpen {
				t.Fatalf("regola di valutazione rimasta sulla richiesta: %v", r)
			}
		}
	}
	// «Quando si apre» del tipo: la regola del processo del work package.
	cfg := admin.do("GET", "/api/v1/review-config", nil, http.StatusOK)
	found := false
	for _, tr := range list(cfg["triggers"]) {
		if m := obj(tr); m["review_type"] == "design_review_wp" && m["process_key"] == "work_package_standard" && m["on"] == "enter:Proposto" {
			found = true
		}
	}
	if !found {
		t.Fatalf("trigger del work package: %v", cfg["triggers"])
	}

	// --- 2. Validazione: il tipo per work package non si apre dal processo delle richieste ------
	def, _ := json.Marshal(cur)
	var dd map[string]any
	_ = json.Unmarshal(def, &dd)
	dd["rules"] = append(list(dd["rules"]), map[string]any{"key": "sbagliata", "name": "Sbagliata", "on": "create",
		"actions": []any{map[string]any{"kind": "open_review", "ref": "design_review_wp"}}})
	probs := list(admin.do("POST", "/api/v1/processes/demand_standard/check", map[string]any{"definition": dd}, http.StatusOK)["problems"])
	if !slices.ContainsFunc(probs, func(p any) bool { return obj(p)["code"] == "validation.rule.review_scope" }) {
		t.Fatalf("validazione dell'ambito: %v", probs)
	}

	// --- 3. Progetto con due work package su applicazioni diverse -------------------------------
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": lead.member}, http.StatusCreated)
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome,team,criticita\nCRM,CRM clienti,Web,alta\nSITO,Sito pubblico,Web,bassa\n"}, http.StatusOK)
	apps := map[string]string{}
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		apps[obj(a)["code"].(string)] = obj(a)["id"].(string)
	}
	var webTeam string
	for _, tm := range list(admin.do("GET", "/api/v1/teams", nil, http.StatusOK)["items"]) {
		if obj(tm)["name"] == "Web" {
			webTeam = obj(tm)["id"].(string)
		}
	}
	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Nuovo CRM", "template": "mixed"}, http.StatusCreated)
	pk := prj["key"].(string)
	wp := func(title, app string) map[string]any {
		return admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": title, "delivery_mode": "agile",
			"team_id": webTeam, "application_id": apps[app], "estimate_effort_days": 5}, http.StatusCreated)
	}
	crm, site := wp("CRM", "CRM"), wp("Sito", "SITO")
	move := func(u *user, id, to string, status int) map[string]any {
		t.Helper()
		return u.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, status)
	}
	reviewsOf := func(ref string) map[string]any {
		return admin.do("GET", "/api/v1/elements/"+ref+"/reviews", nil, http.StatusOK)
	}
	typesOf := func(v map[string]any) []string {
		var out []string
		for _, it := range list(v["items"]) {
			out = append(out, obj(it)["type_key"].(string))
		}
		slices.Sort(out)
		return out
	}

	// La regola «entra in Proposto»: sul CRM (criticità alta) security e design review, sul sito solo la design review.
	move(admin, crm["id"].(string), "Proposto", http.StatusOK)
	move(admin, site["id"].(string), "Proposto", http.StatusOK)
	crmRev := reviewsOf(crm["key"].(string))
	if got := typesOf(crmRev); !slices.Equal(got, []string{"design_review_wp", "security_review_wp"}) {
		t.Fatalf("valutazioni del work package CRM: %v", got)
	}
	if got := typesOf(reviewsOf(site["key"].(string))); !slices.Equal(got, []string{"design_review_wp"}) {
		t.Fatalf("valutazioni del work package Sito: %v", got)
	}
	// Il progetto le vede tutte, con l'applicazione; il tipo sul progetto si apre a mano.
	prjRev := reviewsOf(pk)
	if len(list(prjRev["items"])) != 3 || obj(prjRev["facts"])["open_mandatory_work_package_assessments"] != 3.0 {
		t.Fatalf("valutazioni del progetto: %v", prjRev)
	}
	var secKey string
	for _, it := range list(crmRev["items"]) {
		if m := obj(it); m["type_key"] == "security_review_wp" {
			secKey = m["key"].(string)
			if m["application"] != "CRM clienti" || m["on_project"] != true || m["request_key"] != pk {
				t.Fatalf("riepilogo della valutazione del work package: %v", m)
			}
		}
	}
	types := list(prjRev["types"])
	if !slices.ContainsFunc(types, func(x any) bool { return obj(x)["key"] == "project_compliance_opinion" }) ||
		slices.ContainsFunc(types, func(x any) bool { return obj(x)["key"] == "security_review" }) {
		t.Fatalf("tipi apribili sul progetto: %v", types)
	}
	opened := admin.do("POST", "/api/v1/elements/"+pk+"/reviews", map[string]any{"type": "project_compliance_opinion"}, http.StatusCreated)
	compKey := obj(opened["review"])["key"].(string)
	// Le valutazioni nate senza project manager sono di chi le ha aperte: quando lo si nomina passano a lui,
	// e quella dell'applicazione resta al responsabile del team, che ha la precedenza.
	ownerOf := func(key string) []string {
		var out []string
		for _, x := range list(admin.do("GET", "/api/v1/reviews/"+key, nil, http.StatusOK)["stakeholders"]) {
			if m := obj(x); m["role"] == "review_owner" {
				out = append(out, m["name"].(string))
			}
		}
		return out
	}
	if got := ownerOf(compKey); slices.Equal(got, []string{"arc"}) {
		t.Fatalf("il parere è già del project manager: %v", got)
	}
	before := ownerOf(secKey)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/project_manager", map[string]any{"member_id": arcUser.member, "reason": "Nomina del project manager"}, http.StatusOK)
	if got := ownerOf(compKey); !slices.Equal(got, []string{"arc"}) {
		t.Fatalf("dopo la nomina il parere lo compila %v, atteso il project manager", got)
	}
	if got := ownerOf(secKey); !slices.Equal(got, before) {
		t.Fatalf("la valutazione dell'applicazione è passata da %v a %v", before, got)
	}
	// Il tipo sulla richiesta non si apre sul progetto.
	admin.do("POST", "/api/v1/elements/"+pk+"/reviews", map[string]any{"type": "security_review"}, http.StatusUnprocessableEntity)

	// La scheda della valutazione: il progetto, il work package e l'applicazione; il team la vede.
	v := sec.do("GET", "/api/v1/reviews/"+secKey, nil, http.StatusOK)
	rv := obj(v["review"])
	if rv["on_project"] != true || obj(rv["request"])["key"] != pk || obj(rv["impact"])["key"] != crm["key"] || rv["application"] != "CRM clienti" {
		t.Fatalf("scheda della valutazione: %v", rv)
	}

	// --- 4. Cancelli: il work package e il progetto aspettano le valutazioni chiuse ---------------
	move(admin, crm["id"].(string), "Accettato", http.StatusOK)
	move(admin, crm["id"].(string), "In corso", http.StatusUnprocessableEntity)
	move(admin, prj["id"].(string), "In esecuzione", http.StatusUnprocessableEntity)
	cancel := func(ref string) {
		t.Helper()
		el := admin.do("GET", "/api/v1/elements/"+ref, nil, http.StatusOK)
		admin.do("POST", "/api/v1/elements/"+obj(el["element"])["id"].(string)+"/transitions", map[string]any{"to": "Annullata", "comment": "non serve in questa prova"}, http.StatusOK)
	}
	for _, it := range list(crmRev["items"]) {
		cancel(obj(it)["key"].(string))
	}
	move(admin, crm["id"].(string), "In corso", http.StatusOK)
	// Il progetto aspetta ancora la design review del sito; il parere compliance non è obbligatorio.
	move(admin, prj["id"].(string), "In esecuzione", http.StatusUnprocessableEntity)
	for _, it := range list(reviewsOf(site["key"].(string))["items"]) {
		cancel(obj(it)["key"].(string))
	}
	if f := obj(reviewsOf(pk)["facts"]); f["open_mandatory_work_package_assessments"] != 0.0 || f["open_assessments"] != 1.0 {
		t.Fatalf("fatti del progetto dopo gli annullamenti: %v", f)
	}
	move(admin, prj["id"].(string), "In esecuzione", http.StatusOK)
	_ = compKey
}
