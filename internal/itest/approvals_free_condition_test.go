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
	"regia/internal/modules/finance"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Condizione libera nelle politiche «Chi approva» e fatti del progetto nelle regole del work package.

type condEnv struct {
	t           *testing.T
	d           *db.DB
	ten         tenant.Created
	slug        string
	srv         *httptest.Server
	admin       *user
	sec         *user
	sponsor, da *user
}

func newCondEnv(t *testing.T, prefix string) *condEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, projects.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Condizioni", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ name, role, group string }{{"sponsor", "editor", ""}, {"da", "viewer", ""}, {"sec", "assessor", "Sicurezza"}, {"arc", "assessor", "Architetture"}} {
		in := tenant.MemberInput{TenantSlug: slug, Email: m.name + "@" + slug + ".test", Name: m.name, Password: testPassword, Roles: []string{m.role}}
		if m.group != "" {
			in.Groups, in.Units = []string{m.group}, reviewUnitOfGroup(m.group)
		}
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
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
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	e := &condEnv{t: t, d: d, ten: ten, slug: slug, srv: srv}
	e.admin = login(t, srv.URL, "admin@"+slug+".test", testPassword)
	e.sponsor = login(t, srv.URL, "sponsor@"+slug+".test", testPassword)
	e.da = login(t, srv.URL, "da@"+slug+".test", testPassword)
	e.sec = login(t, srv.URL, "sec@"+slug+".test", testPassword)
	return e
}

// projectField crea un campo di testo sul tipo progetto.
func (e *condEnv) projectField(key, name string) {
	e.t.Helper()
	e.admin.do("POST", "/api/v1/fields", map[string]any{"key": key, "name": name, "data_type": "string"}, http.StatusCreated)
	e.admin.do("PUT", "/api/v1/fields/"+key+"/types/project", map[string]any{}, http.StatusOK)
}

// progetto crea un progetto con i campi indicati.
func (e *condEnv) progetto(title string, fields map[string]any) (key, id string) {
	e.t.Helper()
	p := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": title, "template": "mixed"}, http.StatusCreated)
	key, id = p["key"].(string), p["id"].(string)
	el := e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"].(map[string]any)
	e.admin.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": el["version"], "fields": fields}, http.StatusOK)
	return key, id
}

// Cancello di fase: «se dimensione: grande approva anche la DA». La politica si scrive dall'API (la stessa
// dell'interfaccia) e un progetto grande chiede due passi, uno piccolo uno solo.
func TestApprovalWithFreeCondition(t *testing.T) {
	e := newCondEnv(t, "cond")
	ctx := context.Background()
	e.projectField("dimensione", "Dimensione")

	var gateID string
	for _, it := range e.admin.do("GET", "/api/v1/approval-policies?area=project_gate", nil, http.StatusOK)["items"].([]any) {
		gateID = it.(map[string]any)["id"].(string)
		if it.(map[string]any)["fact_type"] != "project" {
			t.Fatalf("il tipo dei dati della politica: %v", it)
		}
	}
	if gateID == "" {
		t.Fatal("politica del cancello di fase assente")
	}
	url := "/api/v1/approval-policies/" + gateID
	det := e.admin.do("GET", url, nil, http.StatusOK)
	ver := det["version"]
	step := func(approvers ...map[string]any) map[string]any {
		return map[string]any{"approvers": approvers}
	}
	sponsor := map[string]any{"role": "sponsor"}
	da := map[string]any{"member": e.da.member}
	out := det["rules"].(map[string]any)["outcomes"]
	pol := func(rules ...map[string]any) map[string]any { return map[string]any{"outcomes": out, "rules": rules} }

	// Validazione: condizione illeggibile, ultima regola con condizione, regola senza condizione non ultima.
	codice := func(rules map[string]any) string {
		r := e.admin.doRaw("PUT", url, map[string]any{"version": ver, "rules": rules})
		if r.status == http.StatusOK {
			return ""
		}
		var p struct{ Code string }
		_ = json.Unmarshal([]byte(r.body), &p)
		return p.Code
	}
	grande := map[string]any{"if": "dimensione: grande"}
	if c := codice(pol(map[string]any{"when": map[string]any{"if": "dimensione:"}, "steps": []any{step(sponsor)}}, map[string]any{"when": map[string]any{}, "steps": []any{step(sponsor)}})); c != "validation.who_approves.if_invalid" {
		t.Fatalf("condizione illeggibile: %q", c)
	}
	if c := codice(pol(map[string]any{"when": grande, "steps": []any{step(sponsor, da)}})); c != "validation.who_approves.if_uncovered" {
		t.Fatalf("ultima regola con condizione: %q", c)
	}
	if c := codice(pol(map[string]any{"when": map[string]any{}, "steps": []any{step(sponsor)}}, map[string]any{"when": grande, "steps": []any{step(sponsor, da)}}, map[string]any{"when": map[string]any{}, "steps": []any{step(sponsor)}})); c != "validation.who_approves.if_order" {
		t.Fatalf("regola senza condizione non ultima: %q", c)
	}
	// La politica giusta.
	saved := e.admin.do("PUT", url, map[string]any{"version": ver, "rules": pol(
		map[string]any{"when": grande, "steps": []any{step(sponsor), step(da)}},
		map[string]any{"when": map[string]any{}, "steps": []any{step(sponsor)}})}, http.StatusOK)
	if r := saved["rules"].(map[string]any)["rules"].([]any)[0].(map[string]any)["when"].(map[string]any); r["if"] != "dimensione: grande" {
		t.Fatalf("la condizione non è stata salvata: %v", r)
	}

	// Un progetto grande e uno piccolo chiedono il cancello della prima fase.
	chiedi := func(title, dim string) []any {
		key, id := e.progetto(title, map[string]any{"dimensione": dim})
		if err := e.d.InTenant(ctx, e.ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			return engine.SetStakeholder(ctx, tx, engine.Actor{MemberID: e.ten.AdminMemberID, Permissions: []string{"*"}}, id, "sponsor", e.sponsor.member, "", false)
		}); err != nil {
			t.Fatal(err)
		}
		phase := e.admin.do("GET", "/api/v1/projects/"+key+"/plan", nil, http.StatusOK)["phases"].([]any)[0].(map[string]any)["id"].(string)
		e.admin.do("PATCH", "/api/v1/plan-phases/"+phase, map[string]any{"gate_enabled": true}, http.StatusOK)
		e.admin.do("POST", "/api/v1/plan-phases/"+phase+"/gate", nil, http.StatusOK)
		for _, a := range e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"].([]any) {
			if m := a.(map[string]any); m["status"] == "pending" {
				return m["steps"].([]any)
			}
		}
		t.Fatalf("nessuna richiesta in attesa per %s", title)
		return nil
	}
	if s := chiedi("Progetto grande", "grande"); len(s) != 2 {
		t.Fatalf("il progetto grande chiede sponsor e DA: %v", s)
	}
	if s := chiedi("Progetto piccolo", "piccolo"); len(s) != 1 {
		t.Fatalf("il progetto piccolo chiede solo lo sponsor: %v", s)
	}
}

// Le regole del work package vedono i campi del progetto padre («progetto.metodologia»): un progetto
// correttivo non apre le valutazioni di uno grande. L'editor propone gli stessi fatti.
func TestWorkPackageRuleWithProjectFacts(t *testing.T) {
	e := newCondEnv(t, "wpf")
	ctx := context.Background()
	e.projectField("methodology", "Metodologia")
	if err := tenant.Apply(ctx, e.d, e.slug, func(tx pgx.Tx, adminID string) error {
		_, err := api.ApplyModel(ctx, tx, adminID, api.LeanModelKey)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	// L'editor del processo propone «progetto.metodologia» tra i fatti del work package.
	meta := e.admin.do("GET", "/api/v1/processes/work_package_standard/meta", nil, http.StatusOK)
	var visto bool
	for _, f := range list(meta["facts"]) {
		if obj(f)["key"] == "project.methodology" {
			visto = true
			if !strings.Contains(obj(f)["name"].(string), "Metodologia") {
				t.Fatalf("nome del fatto: %v", f)
			}
		}
	}
	if !visto {
		t.Fatalf("l'editor non propone project.methodology: %v", meta["facts"])
	}

	// Le due regole di apertura valgono solo se il progetto non è correttivo.
	proc := e.admin.do("GET", "/api/v1/processes/work_package_standard", nil, http.StatusOK)
	def := obj(proc["current"])
	for _, r := range list(def["rules"]) {
		m := obj(r)
		if m["key"] != "security_assessment_wp" && m["key"] != "architecture_assessment_wp" {
			continue
		}
		cond := "-project.methodology: correttivo"
		if w, _ := m["when"].(string); w != "" {
			cond = w + " " + cond
		}
		m["when"] = cond
	}
	chk := e.admin.do("POST", "/api/v1/processes/work_package_standard/check", map[string]any{"definition": def}, http.StatusOK)
	if p := list(chk["problems"]); len(p) != 0 {
		t.Fatalf("la condizione sul progetto non è accettata: %v", p)
	}
	e.admin.do("PUT", "/api/v1/processes/work_package_standard/draft", map[string]any{"definition": def, "notes": "Solo se non correttivo"}, http.StatusOK)
	e.admin.do("POST", "/api/v1/processes/work_package_standard/publish", map[string]any{"notes": "Solo se non correttivo"}, http.StatusOK)

	e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": e.sec.member}, http.StatusCreated)
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome,team,criticita\nCRM,CRM clienti,Web,alta\n"}, http.StatusOK)
	app := ""
	for _, a := range list(e.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		app = obj(a)["id"].(string)
	}
	var team string
	for _, tm := range list(e.admin.do("GET", "/api/v1/teams", nil, http.StatusOK)["items"]) {
		if obj(tm)["name"] == "Web" {
			team = obj(tm)["id"].(string)
		}
	}
	valutazioni := func(met string) []string {
		pk, _ := e.progetto("Progetto "+met, map[string]any{"methodology": met})
		wp := e.admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "CRM " + met, "delivery_mode": "agile",
			"team_id": team, "application_id": app, "estimate_effort_days": 5}, http.StatusCreated)
		e.admin.do("POST", "/api/v1/elements/"+wp["id"].(string)+"/transitions", map[string]any{"to": "Proposto"}, http.StatusOK)
		var tipi []string
		for _, it := range list(e.admin.do("GET", "/api/v1/elements/"+wp["key"].(string)+"/reviews", nil, http.StatusOK)["items"]) {
			tipi = append(tipi, obj(it)["type_key"].(string))
		}
		slices.Sort(tipi)
		return tipi
	}
	if got := valutazioni("evolutivo"); !slices.Equal(got, []string{"design_review_wp", "security_review_wp"}) {
		t.Fatalf("un progetto evolutivo apre le valutazioni del work package: %v", got)
	}
	if got := valutazioni("correttivo"); len(got) != 0 {
		t.Fatalf("una manutenzione correttiva non apre le valutazioni: %v", got)
	}
}
