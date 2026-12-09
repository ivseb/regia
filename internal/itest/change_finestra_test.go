package itest

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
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

func newChgEnv(t *testing.T, prefix string) *chgEnv {
	d := needDB(t)
	ctx := context.Background()
	slug := prefix + "-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Finestra del change", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "ci@" + slug + ".test", Name: "ci", Password: testPassword, Roles: []string{"pipeline"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "req@" + slug + ".test", Name: "req", Password: testPassword, MemberType: "requester", Roles: []string{"requester"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	rq := requirements.Register(eng, ap)
	dso := devsecops.Register(eng, rq)
	rome, _ := time.LoadLocation("Europe/Rome")
	var clock atomic.Int64
	setClock := func(y int, m time.Month, day, h, mi int) {
		clock.Store(time.Date(y, m, day, h, mi, 0, 0, rome).Unix())
	}
	setClock(2026, 12, 1, 9, 0) // martedì
	dso.Now = func() time.Time { return time.Unix(clock.Load(), 0).UTC() }
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Reviews: rev, Requirements: rq, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
		BaseURL: "https://regia.example.test",
	}).Handler())
	t.Cleanup(srv.Close)
	admin, ci, req := login(t, srv.URL, "admin@"+slug+".test", testPassword), login(t, srv.URL, "ci@"+slug+".test", testPassword), login(t, srv.URL, "req@"+slug+".test", testPassword)
	list, obj := cList, cObj
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Owner.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	// --- Catalogo, un rilascio con tre change noti, e i campi del change definiti con le API dei campi.
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nPOL;Gestione polizze;alta\nSIN;Sinistri;alta\n"}, http.StatusOK)
	ciTok := ci.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI"}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, ciTok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	svc := map[string]any{"name": "polizze-core", "repository": "core/polizze", "provider": "gitlab", "application": "POL"}
	push("check-runs", map[string]any{"service": svc, "commit": "abc1234", "run_id": "1", "verdict": "passed", "at": "2026-12-01T08:00:00Z",
		"checks": []any{map[string]any{"name": "test", "mode": "block", "outcome": "passed"}}})
	for i, n := range []string{"CHG-W-1", "CHG-W-2", "CHG-W-3"} {
		push("releases", map[string]any{"service": map[string]any{"name": "polizze-core", "application": "POL"}, "version": "7.4." + string(rune('0'+i)), "commit": "abc1234",
			"environment": "collaudo", "change_number": n, "change_title": "Change " + n, "at": "2026-12-01T08:05:00Z"})
	}
	cls := admin.do("POST", "/api/v1/fields", map[string]any{"key": devsecops.FieldChangeClass, "name": "Classe del change", "data_type": "enum",
		"options": []map[string]any{{"name": "Standard"}, {"name": "Normale"}, {"name": "Emergenza"}}}, http.StatusCreated)
	class := map[string]string{}
	for _, o := range list(cls["options"]) {
		class[obj(o)["name"].(string)] = obj(o)["id"].(string)
	}
	admin.do("POST", "/api/v1/fields", map[string]any{"key": devsecops.FieldChangeStart, "name": "Inizio della finestra", "data_type": "datetime"}, http.StatusCreated)
	admin.do("POST", "/api/v1/fields", map[string]any{"key": devsecops.FieldChangeEnd, "name": "Fine della finestra", "data_type": "datetime"}, http.StatusCreated)
	admin.do("POST", "/api/v1/fields", map[string]any{"key": devsecops.FieldChangeModel, "name": "Modello standard", "data_type": "string"}, http.StatusCreated)
	for _, k := range []string{devsecops.FieldChangeClass, devsecops.FieldChangeStart, devsecops.FieldChangeEnd, devsecops.FieldChangeModel} {
		admin.do("PUT", "/api/v1/fields/"+k+"/types/business_request", map[string]any{}, http.StatusOK)
	}
	// Un elemento per ogni change (richieste di demand che fanno da elemento del change).
	el := map[string]string{}
	for _, n := range []string{"CHG-W-1", "CHG-W-2", "CHG-W-3"} {
		br := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Elemento di " + n}, http.StatusCreated)
		el[n] = br["id"].(string)
		exec(`update changes set element_id = $1 where tenant_id = $2 and number = $3`, el[n], ten.TenantID, n)
	}
	// setChange scrive i campi (come li scrive l'API dei campi) e, se serve, l'autorizzazione.
	setChange := func(n, cl, start, end, model string, authorized bool) {
		t.Helper()
		f := map[string]any{}
		if cl != "" {
			f[devsecops.FieldChangeClass] = class[cl]
		}
		if start != "" {
			f[devsecops.FieldChangeStart] = start
		}
		if end != "" {
			f[devsecops.FieldChangeEnd] = end
		}
		if model != "" {
			f[devsecops.FieldChangeModel] = model
		}
		raw, _ := json.Marshal(f)
		exec(`update elements set fields = fields || $2::jsonb where tenant_id = $3 and id = $1`, el[n], string(raw), ten.TenantID)
		if authorized {
			exec(`update changes set authorized_at = now(), authorized_via = 'responsabile' where tenant_id = $1 and number = $2`, ten.TenantID, n)
		} else {
			exec(`update changes set authorized_at = null, authorized_via = null where tenant_id = $1 and number = $2`, ten.TenantID, n)
		}
	}

	return &chgEnv{t: t, d: d, ctx: ctx, ten: ten, srv: srv, admin: admin, ci: ci, req: req, dso: dso, rome: rome, setClock: setClock, exec: exec, el: el, setChange: setChange}
}

type chgEnv struct {
	t        *testing.T
	d        *db.DB
	ctx      context.Context
	ten      tenant.Created
	srv      *httptest.Server
	admin    *user
	ci, req  *user
	dso      *devsecops.Service
	rome     *time.Location
	setClock func(y int, m time.Month, day, h, mi int)
	exec     func(sql string, args ...any)
	el       map[string]string
	// setChange scrive i campi del change (classe, finestra, modello) e la sua autorizzazione.
	setChange func(n, cl, start, end, model string, authorized bool)
}

// Ondata 3, agente C: la finestra del change nel gate, le condizioni del CAB, i blocchi condivisi e il
// calendario. Il legame col change è changes.element_id; qui punta a una richiesta di demand su cui sono
// definiti i campi classe_change, finestra_inizio, finestra_fine e modello_standard.
func TestChangeFinestraEGate(t *testing.T) {
	e := newChgEnv(t, "chgwin")
	d, ctx, ten, srv, admin, ci := e.d, e.ctx, e.ten, e.srv, e.admin, e.ci
	setClock, setChange := e.setClock, e.setChange
	list, obj := cList, cObj
	_ = srv

	// --- La regola: lunedì-venerdì 8-18 a Roma; i tre interruttori del change sono parametri validati.
	rule := func(extra map[string]any, kinds ...string) {
		t.Helper()
		p := map[string]any{"days": []int{1, 2, 3, 4, 5}, "from": "08:00", "to": "18:00", "timezone": "Europe/Rome", "blackouts": []any{}}
		for k, v := range extra {
			p[k] = v
		}
		admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": true, "override_hours": 24,
			"rules": []any{map[string]any{"kind": "window", "enabled": true, "level": "block", "params": p}}}, http.StatusOK)
	}
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "rules": []any{map[string]any{"kind": "window", "enabled": true, "level": "block",
		"params": map[string]any{"days": []int{1}, "from": "08:00", "to": "18:00", "timezone": "Europe/Rome", "use_change_window": "si"}}}}, http.StatusUnprocessableEntity)
	ask := func(change string) (string, string) {
		t.Helper()
		g := admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"format": "regia.devsecops/v1", "application": "POL", "service": "polizze-core",
			"environment": "prod", "version": "7.4.0", "commit": "abc1234", "change": change}, http.StatusOK)
		for _, r := range list(g["reasons"]) {
			if obj(r)["kind"] == "window" {
				return obj(r)["status"].(string), obj(r)["message"].(string)
			}
		}
		t.Fatalf("manca il motivo della finestra: %v", g)
		return "", ""
	}
	want := func(label, change, status, part string) {
		t.Helper()
		if st, msg := ask(change); st != status || !strings.Contains(msg, part) {
			t.Fatalf("%s: %s %q, atteso %s con %q", label, st, msg, status, part)
		}
	}

	// --- Finestra del change: giovedì 10/12 20:00-23:00 (Roma), fuori dalle ore standard.
	rule(map[string]any{"use_change_window": true})
	setChange("CHG-W-1", "Normale", "2026-12-10T19:00:00Z", "2026-12-10T22:00:00Z", "", true)
	want("martedì mattina, fuori dalla finestra del change anche se l'ora è standard", "CHG-W-1", "fail", "Fuori dalla finestra autorizzata del change CHG-W-1 (gio 10/12, 20:00–23:00): sono le 09:00")
	setClock(2026, 12, 10, 20, 30)
	want("giovedì sera, dentro la finestra", "CHG-W-1", "pass", "Dentro la finestra autorizzata del change CHG-W-1 (gio 10/12, 20:00–23:00)")
	setClock(2026, 12, 10, 23, 30)
	want("dopo la fine della finestra", "CHG-W-1", "fail", "Fuori dalla finestra autorizzata")
	// Il sabato, nella sua finestra: passa anche fuori dai giorni standard.
	setChange("CHG-W-1", "Normale", "2026-12-12T09:00:00+01:00", "2026-12-12T12:00:00+01:00", "", true)
	setClock(2026, 12, 12, 10, 0)
	want("sabato nella finestra", "CHG-W-1", "pass", "sab 12/12, 09:00–12:00")
	// Finestra a cavallo di due giorni (campo senza fuso: UTC) e lettura tollerante.
	setChange("CHG-W-1", "Normale", "2026-12-12T21:00", "2026-12-13T02:00", "", true)
	setClock(2026, 12, 13, 2, 30)
	want("finestra su due giorni", "CHG-W-1", "pass", "dal sab 12/12 22:00 al dom 13/12 03:00")
	// Un change non autorizzato non usa la sua finestra: vale la regola standard (domenica: fuori).
	setChange("CHG-W-1", "Normale", "2026-12-12T21:00", "2026-12-13T02:00", "", false)
	want("change non autorizzato", "CHG-W-1", "fail", "Fuori dalla finestra di rilascio")
	// Autorizzato ma senza finestra: regola standard.
	setChange("CHG-W-2", "Normale", "", "", "", true)
	setClock(2026, 12, 1, 9, 0)
	want("autorizzato senza finestra", "CHG-W-2", "pass", "Dentro la finestra di rilascio")
	// Con l'interruttore spento la finestra del change non conta.
	rule(nil)
	setClock(2026, 12, 10, 20, 30)
	setChange("CHG-W-1", "Normale", "2026-12-10T19:00:00Z", "2026-12-10T22:00:00Z", "", true)
	want("interruttore spento", "CHG-W-1", "fail", "Fuori dalla finestra di rilascio")

	// --- Emergenza: a qualsiasi ora; il blocco solo se si accende il secondo interruttore.
	setChange("CHG-W-2", "Emergenza", "", "", "", true)
	setClock(2026, 12, 13, 3, 0) // domenica notte
	want("emergenza senza interruttore", "CHG-W-2", "fail", "Fuori dalla finestra di rilascio")
	rule(map[string]any{"emergency_ignores_window": true})
	want("emergenza autorizzata", "CHG-W-2", "pass", "Il change CHG-W-2 è un'emergenza autorizzata")
	setChange("CHG-W-2", "Emergenza", "", "", "", false)
	want("emergenza non autorizzata", "CHG-W-2", "fail", "Fuori dalla finestra di rilascio")
	setChange("CHG-W-2", "Normale", "", "", "", true)
	want("change normale, non emergenza", "CHG-W-2", "fail", "Fuori dalla finestra di rilascio")
	setChange("CHG-W-2", "Emergenza", "", "", "", true)
	rule(map[string]any{"emergency_ignores_window": true, "blackouts": []any{map[string]any{"from": "2026-12-13", "to": "2026-12-14", "label": "Inventario"}}})
	want("emergenza dentro un blocco", "CHG-W-2", "fail", "Inventario")
	rule(map[string]any{"emergency_ignores_window": true, "emergency_ignores_blackout": true, "blackouts": []any{map[string]any{"from": "2026-12-13", "to": "2026-12-14", "label": "Inventario"}}})
	want("emergenza che ignora il blocco", "CHG-W-2", "pass", "Il blocco dei rilasci (Inventario) non vale per l'emergenza")

	// --- Blocchi condivisi: li legge la regola insieme ai propri; li configura chi configura il gate.
	rule(nil)
	setClock(2026, 12, 1, 9, 0)
	want("senza blocchi", "CHG-W-2", "pass", "Dentro la finestra di rilascio")
	ci.do("POST", "/api/v1/changes/blackouts", map[string]any{"from": "2026-12-01", "to": "2026-12-02", "label": "x"}, http.StatusForbidden)
	admin.do("POST", "/api/v1/changes/blackouts", map[string]any{"from": "2026-12-03", "to": "2026-12-02"}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/changes/blackouts", map[string]any{"from": "2026-12-01", "to": "oggi"}, http.StatusUnprocessableEntity)
	other := admin.do("POST", "/api/v1/changes/blackouts", map[string]any{"from": "2026-12-01", "to": "2026-12-02", "label": "Solo collaudo", "environments": []string{"Collaudo"}}, http.StatusCreated)
	if e := list(other["environments"]); len(e) != 1 || e[0] != "collaudo" {
		t.Fatalf("ambienti normalizzati: %v", other)
	}
	want("blocco di un altro ambiente", "CHG-W-2", "pass", "Dentro la finestra di rilascio")
	bo := admin.do("POST", "/api/v1/changes/blackouts", map[string]any{"from": "2026-12-01", "to": "2026-12-02", "label": "Chiusura contabile"}, http.StatusCreated)
	want("blocco di tutti gli ambienti", "CHG-W-2", "fail", "Oggi c'è un blocco dei rilasci: Chiusura contabile (dal 01/12/2026 al 02/12/2026)")
	admin.do("PUT", "/api/v1/changes/blackouts/"+bo["id"].(string), map[string]any{"from": "2026-12-01", "to": "2026-12-02", "label": "Chiusura contabile", "environments": []string{"collaudo"}}, http.StatusOK)
	want("blocco spostato su collaudo", "CHG-W-2", "pass", "Dentro la finestra di rilascio")
	admin.do("PUT", "/api/v1/changes/blackouts/"+bo["id"].(string), map[string]any{"from": "2026-12-01", "to": "2026-12-02", "label": "Chiusura contabile", "environments": []string{"prod"}}, http.StatusOK)
	want("blocco su prod", "CHG-W-2", "fail", "Chiusura contabile")
	if n := len(list(admin.do("GET", "/api/v1/changes/blackouts", nil, http.StatusOK)["items"])); n != 2 {
		t.Fatalf("elenco dei blocchi: %d", n)
	}
	// L'emergenza, con il secondo interruttore, passa anche nel blocco condiviso.
	rule(map[string]any{"emergency_ignores_window": true, "emergency_ignores_blackout": true})
	want("emergenza nel blocco condiviso", "CHG-W-2", "pass", "non vale per l'emergenza")
	admin.do("DELETE", "/api/v1/changes/blackouts/"+bo["id"].(string), nil, http.StatusNoContent)
	admin.do("DELETE", "/api/v1/changes/blackouts/"+other["id"].(string), nil, http.StatusNoContent)
	admin.do("DELETE", "/api/v1/changes/blackouts/"+other["id"].(string), nil, http.StatusNotFound)
	rule(nil)
	want("blocchi tolti", "CHG-W-2", "pass", "Dentro la finestra di rilascio")
	var n int
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action like 'devsecops.blackout.%'`, ten.TenantID).Scan(&n); err != nil || n != 6 {
		t.Fatalf("audit dei blocchi: %d %v", n, err)
	}

	// --- Finestra del modello standard, per un change standard senza finestra propria (l'aggancio lo imposta il tipo dei modelli).
	prev := devsecops.ModelWindow
	defer func() { devsecops.ModelWindow = prev }()
	devsecops.ModelWindow = func(_ context.Context, _ pgx.Tx, model string) (*devsecops.WindowSpec, error) {
		if model != "MCS-1" {
			return nil, nil
		}
		return &devsecops.WindowSpec{Days: []int{4}, From: "20:00", To: "23:00", Timezone: "Europe/Rome"}, nil
	}
	rule(map[string]any{"use_change_window": true})
	setChange("CHG-W-3", "Standard", "", "", "MCS-1", true)
	setClock(2026, 12, 10, 21, 0)
	want("modello standard, dentro la sua finestra", "CHG-W-3", "pass", "Dentro la finestra del modello standard MCS-1 (gio 20:00–23:00, Europe/Rome)")
	setClock(2026, 12, 1, 9, 0)
	want("modello standard, fuori dal giorno", "CHG-W-3", "fail", "Fuori dalla finestra del modello standard MCS-1")
	setChange("CHG-W-3", "Standard", "", "", "MCS-2", true)
	want("modello senza finestra: regola standard", "CHG-W-3", "pass", "Dentro la finestra di rilascio")

	// --- Inglese: i motivi composti in Go hanno la loro frase.
	g := admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"format": "regia.devsecops/v1", "application": "POL", "environment": "prod",
		"version": "7.4.0", "change": "CHG-W-3"}, http.StatusOK)
	if len(list(g["reasons"])) == 0 {
		t.Fatalf("anteprima senza motivi: %v", g)
	}
}

// Le condizioni poste dal CAB restano da soddisfare: finché una è aperta il gate non passa, anche se il change è autorizzato.
func TestChangeCondizioniCABNelGate(t *testing.T) {
	e := newChgEnv(t, "chgcab")
	admin := e.admin
	list, obj := cList, cObj
	e.setChange("CHG-W-1", "Normale", "", "", "", true)
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "rules": []any{map[string]any{"kind": "change_approved", "enabled": true, "level": "block",
		"params": map[string]any{"phases": []string{}, "require_change": true}}}}, http.StatusOK)
	ask := func() []map[string]any {
		t.Helper()
		g := admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"format": "regia.devsecops/v1", "application": "POL", "service": "polizze-core",
			"environment": "prod", "version": "7.4.0", "commit": "abc1234", "change": "CHG-W-1"}, http.StatusOK)
		out := []map[string]any{}
		for _, r := range list(g["reasons"]) {
			if obj(r)["kind"] == "change_approved" {
				out = append(out, obj(r))
			}
		}
		return out
	}
	if rs := ask(); len(rs) != 1 || rs[0]["status"] != "pass" {
		t.Fatalf("senza richieste di approvazione: %v", rs)
	}
	// Una decisione del CAB «con condizioni» sull'elemento del change: una condizione aperta con responsabile e scadenza, una già soddisfatta.
	var reqID, stepID string
	if err := e.d.Owner.QueryRow(e.ctx, `insert into approval_requests (tenant_id, element_id, stage, status, requested_by, closed_at)
		values ($1, $2, 'In autorizzazione', 'approved_with_conditions', $3, now()) returning id::text`, e.ten.TenantID, e.el["CHG-W-1"], admin.member).Scan(&reqID); err != nil {
		t.Fatal(err)
	}
	if err := e.d.Owner.QueryRow(e.ctx, `insert into approval_steps (tenant_id, request_id, ordinal, approver_member_id, decision, decided_by, decided_at)
		values ($1, $2, 1, $3, 'approved_with_conditions', $3, now()) returning id::text`, e.ten.TenantID, reqID, admin.member).Scan(&stepID); err != nil {
		t.Fatal(err)
	}
	var open string
	if err := e.d.Owner.QueryRow(e.ctx, `insert into approval_conditions (tenant_id, request_id, step_id, ordinal, text, owner_id, due_date)
		values ($1, $2, $3, 1, 'rollback provato in collaudo', $4, '2026-12-15') returning id::text`, e.ten.TenantID, reqID, stepID, admin.member).Scan(&open); err != nil {
		t.Fatal(err)
	}
	e.exec(`insert into approval_conditions (tenant_id, request_id, step_id, ordinal, text, status, met_at, met_note)
		values ($1, $2, $3, 2, 'avviso ai clienti', 'met', now(), 'fatto')`, e.ten.TenantID, reqID, stepID)
	rs := ask()
	if len(rs) != 2 || rs[0]["status"] != "pass" || rs[1]["status"] != "fail" ||
		!strings.HasPrefix(rs[1]["message"].(string), "Condizione del CAB aperta: rollback provato in collaudo (responsabile ") ||
		!strings.Contains(rs[1]["message"].(string), ", entro 15/12/2026).") {
		t.Fatalf("condizione aperta: %v", rs)
	}
	// Soddisfatta, non blocca più.
	e.exec(`update approval_conditions set status = 'met', met_at = now() where tenant_id = $1 and id = $2`, e.ten.TenantID, open)
	if rs := ask(); len(rs) != 1 || rs[0]["status"] != "pass" {
		t.Fatalf("condizione soddisfatta: %v", rs)
	}
	// Una condizione aperta di una richiesta rifiutata o più vecchia non conta: vale l'ultima approvata.
	e.exec(`insert into approval_requests (tenant_id, element_id, stage, status, closed_at) values ($1, $2, 'In autorizzazione', 'rejected', now())`, e.ten.TenantID, e.el["CHG-W-1"])
	if rs := ask(); len(rs) != 1 || rs[0]["status"] != "pass" {
		t.Fatalf("richiesta rifiutata più recente: %v", rs)
	}
}
