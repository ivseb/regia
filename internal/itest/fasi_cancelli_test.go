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
	"regia/internal/modules/demand"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Fasi del piano e cancelli (verifica di usabilità B3 e F3): si aggiunge, rinomina, sposta ed elimina una
// fase; il cancello si accende, si chiede e dice chi decide; spegnendolo o eliminando la fase, l'approvazione
// aperta si annulla e sparisce da «Da approvare» dello sponsor.
func TestFasiCancelli(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("fasi-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, work.Provision, projects.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Fasi", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "sponsor@" + slug + ".test", Name: "Sara Sponsor",
		Password: testPassword, Roles: []string{"editor"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	sponsor := login(t, srv.URL, "sponsor@"+slug+".test", testPassword)

	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Fasi e cancelli", "template": "mixed"}, http.StatusCreated)
	key := prj["key"].(string)
	phases := func() []map[string]any {
		t.Helper()
		var out []map[string]any
		for _, p := range admin.do("GET", "/api/v1/projects/"+key+"/plan", nil, http.StatusOK)["phases"].([]any) {
			out = append(out, p.(map[string]any))
		}
		return out
	}
	names := func() string {
		var n []string
		for _, p := range phases() {
			n = append(n, p["name"].(string))
		}
		return strings.Join(n, ",")
	}
	byName := func(name string) map[string]any {
		t.Helper()
		for _, p := range phases() {
			if p["name"] == name {
				return p
			}
		}
		t.Fatalf("fase %q non trovata: %s", name, names())
		return nil
	}
	start := names()
	if start == "" {
		t.Fatal("il modello misto non ha fasi di partenza")
	}

	// --- «+ Fase», rinomina, sposta (anche fuori misura), elimina -----------------------------
	pilot := admin.do("POST", "/api/v1/projects/"+key+"/phases", map[string]any{"name": "Pilota", "gate_enabled": true}, http.StatusCreated)
	if got := names(); got != start+",Pilota" || pilot["gate_enabled"] != true || pilot["gate_status"] != "open" {
		t.Fatalf("nuova fase in fondo: %s %v", got, pilot)
	}
	admin.do("POST", "/api/v1/projects/"+key+"/phases", map[string]any{"name": "  "}, http.StatusUnprocessableEntity)
	pid := pilot["id"].(string)
	admin.do("PATCH", "/api/v1/plan-phases/"+pid, map[string]any{"name": "Pilotaggio"}, http.StatusOK)
	admin.do("PATCH", "/api/v1/plan-phases/"+pid, map[string]any{"ordinal": 0}, http.StatusOK)
	if got := names(); got != "Pilotaggio,"+start {
		t.Fatalf("rinominata e spostata in testa: %s", got)
	}
	admin.do("PATCH", "/api/v1/plan-phases/"+pid, map[string]any{"ordinal": 99}, http.StatusOK)
	if got := names(); got != start+",Pilotaggio" {
		t.Fatalf("spostata oltre la fine resta l'ultima: %s", got)
	}
	for i, p := range phases() {
		if int(p["ordinal"].(float64)) != i {
			t.Fatalf("posizioni senza buchi: %s → %v", names(), p)
		}
	}
	extra := admin.do("POST", "/api/v1/projects/"+key+"/phases", map[string]any{"name": "Da togliere", "ordinal": 0}, http.StatusCreated)
	admin.do("DELETE", "/api/v1/plan-phases/"+extra["id"].(string), nil, http.StatusNoContent)
	if got := names(); got != start+",Pilotaggio" {
		t.Fatalf("eliminata: %s", got)
	}
	for i, p := range phases() {
		if int(p["ordinal"].(float64)) != i {
			t.Fatalf("dopo l'eliminazione le posizioni scorrono: %v", p)
		}
	}

	// --- Chi decide: da chiedere, lo sponsor del progetto; in approvazione, gli approvatori ----
	run := func(fn func(tx pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, fn); err != nil {
			t.Fatal(err)
		}
	}
	run(func(tx pgx.Tx) error {
		return engine.SetStakeholder(ctx, tx, engine.Actor{MemberID: ten.AdminMemberID, Permissions: []string{"*"}}, prj["id"].(string), "sponsor", sponsor.member, "", false)
	})
	if sp, _ := byName("Pilotaggio")["gate_sponsors"].([]any); len(sp) != 1 || sp[0] != "Sara Sponsor" {
		t.Fatalf("chi decide, prima della richiesta: %v", byName("Pilotaggio"))
	}
	inbox := func() []map[string]any {
		var out []map[string]any
		for _, it := range sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if m := it.(map[string]any); m["element_key"] == key {
				out = append(out, m)
			}
		}
		return out
	}
	reqStatus := func(id string) string {
		var st string
		run(func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "select status from approval_requests where id = $1", id).Scan(&st)
		})
		return st
	}
	g := admin.do("POST", "/api/v1/plan-phases/"+pid+"/gate", nil, http.StatusOK)
	firstReq, _ := g["gate_request_id"].(string)
	if g["gate_status"] != "pending" || firstReq == "" {
		t.Fatalf("cancello chiesto: %v", g)
	}
	if dec, _ := byName("Pilotaggio")["gate_deciders"].([]any); len(dec) != 1 || dec[0] != "Sara Sponsor" {
		t.Fatalf("chi decide, in approvazione: %v", byName("Pilotaggio"))
	}
	if len(inbox()) != 1 {
		t.Fatalf("lo sponsor deve trovare il cancello da approvare: %v", inbox())
	}
	admin.do("POST", "/api/v1/plan-phases/"+pid+"/gate", nil, http.StatusUnprocessableEntity) // già in approvazione

	// --- F3: spegnere il cancello annulla l'approvazione aperta ------------------------------
	off := admin.do("PATCH", "/api/v1/plan-phases/"+pid, map[string]any{"gate_enabled": false}, http.StatusOK)
	if off["gate_status"] != "open" || off["gate_request_id"] != nil || off["gate_enabled"] != false {
		t.Fatalf("cancello spento: %v", off)
	}
	if st := reqStatus(firstReq); st != "cancelled" {
		t.Fatalf("approvazione dopo lo spegnimento: %s", st)
	}
	if len(inbox()) != 0 {
		t.Fatalf("approvazione orfana ancora in «Da approvare»: %v", inbox())
	}
	admin.do("POST", "/api/v1/plan-phases/"+pid+"/gate", nil, http.StatusUnprocessableEntity) // spento: niente da chiedere

	// --- F3: eliminare la fase annulla l'approvazione aperta ---------------------------------
	admin.do("PATCH", "/api/v1/plan-phases/"+pid, map[string]any{"gate_enabled": true}, http.StatusOK)
	second := admin.do("POST", "/api/v1/plan-phases/"+pid+"/gate", nil, http.StatusOK)["gate_request_id"].(string)
	if second == firstReq || len(inbox()) != 1 {
		t.Fatalf("seconda richiesta: %s, inbox %v", second, inbox())
	}
	admin.do("DELETE", "/api/v1/plan-phases/"+pid, nil, http.StatusNoContent)
	if st := reqStatus(second); st != "cancelled" {
		t.Fatalf("approvazione dopo l'eliminazione della fase: %s", st)
	}
	if len(inbox()) != 0 {
		t.Fatalf("approvazione della fase eliminata ancora in «Da approvare»: %v", inbox())
	}

	// --- Respinto: chi ha deciso e la motivazione; si chiede di nuovo -------------------------
	first := phases()[0]
	fid := first["id"].(string)
	admin.do("PATCH", "/api/v1/plan-phases/"+fid, map[string]any{"gate_enabled": true}, http.StatusOK)
	admin.do("POST", "/api/v1/plan-phases/"+fid+"/gate", nil, http.StatusOK)
	items := inbox()
	if len(items) != 1 {
		t.Fatalf("inbox per il respingimento: %v", items)
	}
	sponsor.do("POST", "/api/v1/approvals/steps/"+items[0]["step_id"].(string)+"/decision",
		map[string]any{"decision": "rejected", "comment": "Manca il piano dei test"}, http.StatusNoContent)
	rej := byName(first["name"].(string))
	if rej["gate_status"] != "rejected" || rej["gate_decided_by"] != "Sara Sponsor" || rej["gate_comment"] != "Manca il piano dei test" || rej["gate_decided_at"] == nil {
		t.Fatalf("cancello respinto: %v", rej)
	}
	again := admin.do("POST", "/api/v1/plan-phases/"+fid+"/gate", nil, http.StatusOK)
	if again["gate_status"] != "pending" {
		t.Fatalf("richiesta di nuovo dopo il respingimento: %v", again)
	}
	// La Panoramica porta le stesse informazioni sulle fasi.
	ov := admin.do("GET", "/api/v1/projects/"+key+"/overview", nil, http.StatusOK)["phases"].([]any)
	if dec, _ := ov[0].(map[string]any)["gate_deciders"].([]any); len(dec) != 1 {
		t.Fatalf("Panoramica, chi decide: %v", ov[0])
	}

	// --- P1/L3: da quando aspetta il cancello in approvazione (e chi decide) -------------------
	if again["gate_since"] == nil && byName(first["name"].(string))["gate_since"] == nil {
		t.Fatalf("il cancello in approvazione dice da quando aspetta: %v", byName(first["name"].(string)))
	}
	list := admin.do("GET", "/api/v1/projects", nil, http.StatusOK)["items"].([]any)
	var waiting float64
	for _, it := range list {
		if m := it.(map[string]any); m["key"] == key {
			waiting, _ = m["gates_waiting"].(float64)
		}
	}
	if waiting != 1 {
		t.Fatalf("l'elenco dei progetti dice quanti cancelli aspettano: %v", waiting)
	}

	// --- P4: un cancello voluto dal modello non si spegne senza motivazione --------------------
	wf := admin.do("POST", "/api/v1/projects", map[string]any{"title": "A cascata", "template": "waterfall"}, http.StatusCreated)
	var wphases []any
	wphases = admin.do("GET", "/api/v1/projects/"+wf["key"].(string)+"/plan", nil, http.StatusOK)["phases"].([]any)
	first0 := wphases[0].(map[string]any)
	if first0["gate_from_model"] != true {
		t.Fatalf("il cancello della prima fase viene dal modello: %v", first0)
	}
	wid := first0["id"].(string)
	bad := admin.do("PATCH", "/api/v1/plan-phases/"+wid, map[string]any{"gate_enabled": false}, http.StatusUnprocessableEntity)
	if bad["code"] != "validation.reason_required" {
		t.Fatalf("spegnere senza motivazione: %v", bad)
	}
	admin.do("PATCH", "/api/v1/plan-phases/"+wid, map[string]any{"gate_enabled": false, "reason": "   "}, http.StatusUnprocessableEntity)
	ok := admin.do("PATCH", "/api/v1/plan-phases/"+wid, map[string]any{"gate_enabled": false, "reason": "Progetto interno, basta il PM"}, http.StatusOK)
	if ok["gate_enabled"] != false {
		t.Fatalf("spento con motivazione: %v", ok)
	}
	// Un cancello aggiunto a mano non lo chiede.
	hand := admin.do("POST", "/api/v1/projects/"+wf["key"].(string)+"/phases", map[string]any{"name": "A mano", "gate_enabled": true}, http.StatusCreated)
	admin.do("PATCH", "/api/v1/plan-phases/"+hand["id"].(string), map[string]any{"gate_enabled": false}, http.StatusOK)

	// Il routing usa il contesto iniziale e le condizioni del progetto. Anche la
	// deroga risolve lo stesso iter. Le modifiche non cambiano richieste aperte.
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "tech@" + slug + ".test", Name: "Tecnico", Password: testPassword, Roles: []string{"viewer"}}); err != nil {
		t.Fatal(err)
	}
	tech := login(t, srv.URL, "tech@"+slug+".test", testPassword)
	var policy, group string
	run(func(tx pgx.Tx) error {
		if e := tx.QueryRow(ctx, `select id::text from approval_policies where stage=$1`, projects.GatePolicyStage).Scan(&policy); e != nil {
			return e
		}
		if e := tx.QueryRow(ctx, `insert into groups(tenant_id,id,name) values(app_tenant(),gen_random_uuid(),'Test team') returning id::text`).Scan(&group); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `insert into group_members(tenant_id,group_id,member_id) values(app_tenant(),$1,$2)`, group, tech.member)
		return e
	})
	path := "/api/v1/approval-policies/" + policy
	rule := func(condition string, approvers ...map[string]any) map[string]any {
		steps := []any{}
		for _, a := range approvers {
			steps = append(steps, map[string]any{"approvers": []any{a}, "mode": "any"})
		}
		return map[string]any{"when": map[string]any{"if": condition}, "steps": steps}
	}
	save := func(rules ...map[string]any) {
		t.Helper()
		det := admin.do("GET", path, nil, 200)
		admin.do("PUT", path, map[string]any{"version": det["version"], "rules": map[string]any{"rules": rules}}, 200)
	}
	role := map[string]any{"role": "sponsor"}
	member := map[string]any{"member": tech.member}
	save(rule(`fase_piano: "Analisi tecnica" modello: mixed`, member), rule(`fase_piano: "Test e accettazione"`, map[string]any{"group": group}, role), rule(`fase_piano: Deployment change_autorizzato: si`, member), rule("", role))
	newGate := func(name string) string {
		t.Helper()
		return "/api/v1/plan-phases/" + admin.do("POST", "/api/v1/projects/"+key+"/phases", map[string]any{"name": name, "gate_enabled": true}, 201)["id"].(string)
	}
	gTech := newGate("Analisi tecnica")
	gTest := newGate("Test e accettazione")
	newGate("Deployment")
	admin.do("PATCH", gTech, map[string]any{"name": "Fase rinominata"}, 200)
	destinations := func(name string) []any {
		t.Helper()
		return byName(name)["route"].(map[string]any)["entries"].([]any)
	}
	if ds := destinations("Fase rinominata"); len(ds) != 1 || ds[0].(map[string]any)["label"] != "Tecnico" {
		t.Fatalf("iter tecnico: %v", ds)
	}
	if ds := destinations("Test e accettazione"); len(ds) != 2 || ds[0].(map[string]any)["label"] != "Test team" || ds[1].(map[string]any)["role"] != "sponsor" {
		t.Fatalf("iter test: %v", ds)
	}
	if ds := destinations("Deployment"); ds[0].(map[string]any)["role"] != "sponsor" {
		t.Fatal("manca il caso generale")
	}
	// Un'autorizzazione del change è riutilizzabile solo con perimetro univoco
	// e una finestra di produzione valida. L'anteprima non chiude il cancello.
	var cid string
	run(func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, `insert into project_requests(tenant_id,project_id,request_id) values(app_tenant(),$1,$2)`, prj["id"], wf["id"]); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `insert into environments(tenant_id,name,is_production) values(app_tenant(),'produzione',true)`); e != nil {
			return e
		}
		if e := tx.QueryRow(ctx, `insert into changes(tenant_id,number,kind,request_element_id,authorized_at,authorized_via) values(app_tenant(),'CHG004','change',$1,now(),'cab') returning id::text`, wf["id"]).Scan(&cid); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `insert into release_plans(tenant_id,version,change_id,environment,planned_for,application_id) values(app_tenant(),'1.0',$1,'produzione',current_date+1,$2)`, cid, prj["id"])
		return e
	})
	if ds := destinations("Deployment"); ds[0].(map[string]any)["label"] != "Tecnico" || byName("Deployment")["gate_status"] != "open" {
		t.Fatalf("evidenza del change: %v", ds)
	}
	run(func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `update changes set authorized_at=null,authorized_via=null where id=$1`, cid)
		return e
	})
	if ds := destinations("Deployment"); ds[0].(map[string]any)["role"] != "sponsor" {
		t.Fatal("autorizzazione revocata usata nella scelta")
	}
	waiver := admin.do("POST", gTech+"/waiver", map[string]any{"reason": "Eccezione limitata al passaggio"}, 200)
	if !strings.Contains(jsonString(waiver["gate_deciders"]), "Tecnico") {
		t.Fatalf("deroga: %v", waiver)
	}
	testGate := admin.do("POST", gTest+"/gate", nil, 200)
	if testGate["gate_step"] != float64(1) || testGate["gate_steps"] != float64(2) || !strings.Contains(jsonString(testGate["gate_deciders"]), "Test team") {
		t.Fatalf("primo passo: %v", testGate)
	}
	save(rule("", role))
	var step string
	run(func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select id::text from approval_steps where request_id=$1 and ordinal=1`, testGate["gate_request_id"]).Scan(&step)
	})
	tech.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, 204)
	if p := byName("Test e accettazione"); p["gate_step"] != float64(2) || !strings.Contains(jsonString(p["gate_deciders"]), "Sara Sponsor") {
		t.Fatalf("secondo passo: %v", p)
	}
}
