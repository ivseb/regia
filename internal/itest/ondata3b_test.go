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
	"regia/internal/modules/devsecops"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Terza ondata di correzioni di usabilità, sessione 3B: lavoro, tempo e sicurezza.
//   - G2: le ore approvate si correggono senza l'amministrazione (richiesta con motivo, riapertura
//     di chi ha approvato o del referente, nuova approvazione, registro);
//   - F7: il periodo chiuso dice a chi chiedere;
//   - G19: il referente del team in sola lettura gestisce gli sprint del suo team, anche riaprendoli;
//   - G29: il foglio ore e «Mio lavoro» propongono work package e attività di piano dei progetti;
//   - G21: chi fa sicurezza agisce sulle vulnerabilità; una critica la chiude solo sicurezza o il
//     referente del team owner; una chiusa si riapre con il motivo.

type ondata3bEnv struct {
	t     *testing.T
	ten   tenant.Created
	users map[string]*user
}

func newOndata3bEnv(t *testing.T, people map[string]tenant.MemberInput) *ondata3bEnv {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("o3b-"+time.Now().Format("150405.000000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, projects.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Ondata 3B", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range people {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", strings.ToUpper(name[:1])+name[1:], testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	dso := devsecops.Register(eng, nil)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	e := &ondata3bEnv{t: t, ten: ten, users: map[string]*user{"admin": login(t, srv.URL, "admin@"+slug+".test", testPassword)}}
	for name := range people {
		e.users[name] = login(t, srv.URL, name+"@"+slug+".test", testPassword)
	}
	return e
}

// auditPayloads: i payload delle voci del registro con l'azione indicata, dalla più recente.
func (e *ondata3bEnv) auditPayloads(action string) []map[string]any {
	e.t.Helper()
	rows, err := needDB(e.t).Owner.Query(context.Background(), `select payload from audit_log where tenant_id = $1 and action = $2 order by seq desc`, e.ten.TenantID, action)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var p map[string]any
		if err := rows.Scan(&p); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

// timesheetNotes: le notifiche del timesheet della persona con l'evento indicato.
func timesheetNotes(t *testing.T, u *user, event string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, x := range u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any) {
		if m := x.(map[string]any); m["kind"] == "timesheet" && m["payload"].(map[string]any)["event"] == event {
			out = append(out, m)
		}
	}
	return out
}

func TestOreApprovateSiCorreggono(t *testing.T) {
	e := newOndata3bEnv(t, map[string]tenant.MemberInput{
		"lead": {Roles: []string{"viewer"}},
		"dev":  {Roles: []string{"editor"}},
		"dev2": {Roles: []string{"editor"}},
		"fin":  {Roles: []string{"editor", "finance"}},
	})
	u := e.users
	admin, lead, dev, dev2 := u["admin"], u["lead"], u["dev"], u["dev2"]
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": lead.member}, http.StatusCreated)
	teamID := admin.do("GET", "/api/v1/work/teams", nil, http.StatusOK)["items"].([]any)[0].(map[string]any)["id"].(string)
	for _, m := range []*user{dev, dev2} {
		admin.do("PUT", "/api/v1/work/teams/"+teamID+"/members", map[string]any{"member_id": m.member}, http.StatusOK)
	}
	admin.do("PUT", "/api/v1/work/time/settings", map[string]any{"require_approval": true, "approver_mode": "team_lead"}, http.StatusOK)
	k := dev.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Login"}, http.StatusCreated)["key"].(string)

	today := time.Now()
	mon := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	w1 := mon.AddDate(0, 0, -7).Format(time.DateOnly)
	day := func(i int) string {
		t0, _ := time.Parse(time.DateOnly, w1)
		return t0.AddDate(0, 0, i).Format(time.DateOnly)
	}
	cells := func(dur string, status int) map[string]any {
		return dev.do("PUT", "/api/v1/work/timesheet/cells", map[string]any{"week": w1, "cells": []any{map[string]any{"element": k, "date": day(1), "duration": dur}}}, status)
	}
	cells("4", http.StatusOK)
	dev.do("POST", "/api/v1/work/timesheet/submit", map[string]any{"week": w1}, http.StatusOK)
	lead.do("POST", "/api/v1/work/timesheet/decide", map[string]any{"member": dev.member, "week": w1, "approve": true}, http.StatusOK)
	cells("6", http.StatusUnprocessableEntity)

	// La persona chiede la correzione: serve il motivo; solo per una settimana approvata.
	dev.do("POST", "/api/v1/work/timesheet/correction", map[string]any{"week": w1, "reason": " "}, http.StatusUnprocessableEntity)
	dev.do("POST", "/api/v1/work/timesheet/correction", map[string]any{"week": mon.Format(time.DateOnly), "reason": "Ho sbagliato"}, http.StatusUnprocessableEntity)
	ts := dev.do("POST", "/api/v1/work/timesheet/correction", map[string]any{"week": w1, "reason": "Il martedì erano 6 ore"}, http.StatusOK)
	if c, _ := ts["correction"].(map[string]any); c == nil || c["reason"] != "Il martedì erano 6 ore" || ts["can_reopen"] != false {
		t.Fatalf("richiesta di correzione: %v %v", ts["correction"], ts["can_reopen"])
	}
	// La data della richiesta è in RFC3339 («+00:00», non «+00»): il browser la legge e la mostra.
	if at, _ := ts["correction"].(map[string]any)["requested_at"].(string); !isRFC3339(at) {
		t.Fatalf("data della richiesta di correzione non in RFC3339: %q", at)
	}
	// Arriva a chi ha approvato (il referente): notifica e voce tra le cose da decidere.
	if n := timesheetNotes(t, lead, "correction"); len(n) != 1 {
		t.Fatalf("notifica della richiesta al referente: %v", n)
	}
	found := false
	for _, x := range lead.do("GET", "/api/v1/work/timesheet/pending", nil, http.StatusOK)["items"].([]any) {
		if p := x.(map[string]any); p["member_id"] == dev.member && p["week"] == w1 && p["correction"] == "Il martedì erano 6 ore" {
			found = true
			if at, _ := p["submitted_at"].(string); !isRFC3339(at) {
				t.Fatalf("data della richiesta tra le settimane da decidere non in RFC3339: %q", at)
			}
		}
	}
	if !found {
		t.Fatal("la richiesta di correzione non è tra le settimane del referente")
	}
	for _, x := range dev2.do("GET", "/api/v1/work/timesheet/pending", nil, http.StatusOK)["items"].([]any) {
		t.Fatalf("un collega vede la richiesta: %v", x)
	}
	if v := lead.do("GET", "/api/v1/work/timesheet?week="+w1+"&member="+dev.member, nil, http.StatusOK); v["can_reopen"] != true || v["correction"] == nil {
		t.Fatalf("il referente vede la richiesta e può riaprire: %v %v", v["can_reopen"], v["correction"])
	}

	// Lasciarla chiusa: serve il motivo, arriva alla persona, la richiesta si chiude.
	dev2.do("POST", "/api/v1/work/timesheet/correction/decline", map[string]any{"member": dev.member, "week": w1, "reason": "No"}, http.StatusForbidden)
	lead.do("POST", "/api/v1/work/timesheet/correction/decline", map[string]any{"member": dev.member, "week": w1, "reason": ""}, http.StatusUnprocessableEntity)
	if v := lead.do("POST", "/api/v1/work/timesheet/correction/decline", map[string]any{"member": dev.member, "week": w1, "reason": "Le ore tornano con il report del cliente"}, http.StatusOK); v["correction"] != nil || v["status"] != "approved" {
		t.Fatalf("lasciata chiusa: %v", v)
	}
	if n := timesheetNotes(t, dev, "correction_declined"); len(n) != 1 {
		t.Fatalf("notifica alla persona: %v", n)
	}

	// Seconda richiesta; questa volta il referente (che ha approvato) riapre: torna in bozza, la
	// persona corregge e reinvia, la correzione passa da una nuova approvazione.
	dev.do("POST", "/api/v1/work/timesheet/correction", map[string]any{"week": w1, "reason": "Il martedì erano 6 ore, non 4"}, http.StatusOK)
	dev.do("POST", "/api/v1/work/timesheet/reopen", map[string]any{"member": dev.member, "week": w1}, http.StatusForbidden) // non la propria
	dev2.do("POST", "/api/v1/work/timesheet/reopen", map[string]any{"member": dev.member, "week": w1}, http.StatusForbidden)
	lead.do("POST", "/api/v1/work/timesheet/reopen", map[string]any{"member": dev.member, "week": w1, "reason": "Va corretta"}, http.StatusNoContent)
	if r := cells("6", http.StatusOK); r["status"] != "draft" || r["total"].(float64) != 360 {
		t.Fatalf("settimana riaperta: %v %v", r["status"], r["total"])
	}
	dev.do("POST", "/api/v1/work/timesheet/submit", map[string]any{"week": w1}, http.StatusOK)
	if r := lead.do("POST", "/api/v1/work/timesheet/decide", map[string]any{"member": dev.member, "week": w1, "approve": true}, http.StatusOK); r["status"] != "approved" {
		t.Fatalf("nuova approvazione: %v", r)
	}
	// Nel registro: richiesta, rifiuto della richiesta, riapertura con il motivo e la richiesta.
	if n := len(e.auditPayloads("timesheet.correction_request")); n != 2 {
		t.Fatalf("richieste nel registro: %d", n)
	}
	if p := e.auditPayloads("timesheet.correction_declined"); len(p) != 1 || p[0]["reason"] != "Le ore tornano con il report del cliente" || p[0]["request"] != "Il martedì erano 6 ore" {
		t.Fatalf("rifiuto nel registro: %v", p)
	}
	if p := e.auditPayloads("timesheet.reopen"); len(p) != 1 || p[0]["reason"] != "Va corretta" || p[0]["request"] != "Il martedì erano 6 ore, non 4" {
		t.Fatalf("riapertura nel registro: %v", p)
	}
	// Chi amministra il tempo riapre comunque, anche senza richiesta.
	u["fin"].do("POST", "/api/v1/work/timesheet/reopen", map[string]any{"member": dev.member, "week": w1}, http.StatusNoContent)

	// F7: il periodo chiuso dice fino a quando e a chi chiedere.
	admin.do("PUT", "/api/v1/work/time/settings", map[string]any{"locked_until": day(6)}, http.StatusOK)
	v := dev.do("GET", "/api/v1/work/timesheet?week="+w1, nil, http.StatusOK)
	contacts, _ := v["lock_contacts"].([]any)
	if len(contacts) == 0 || contacts[0] != "Admin" && !strings.Contains(strings.ToLower(contacts[0].(string)), "admin") {
		t.Fatalf("a chi chiedere per il periodo chiuso: %v", v["lock_contacts"])
	}
	if v := dev.do("GET", "/api/v1/work/timesheet", nil, http.StatusOK); len(v["lock_contacts"].([]any)) != 0 {
		t.Fatalf("settimana aperta con i contatti del periodo chiuso: %v", v["lock_contacts"])
	}
}

func TestReferenteGestisceGliSprint(t *testing.T) {
	e := newOndata3bEnv(t, map[string]tenant.MemberInput{
		"lead":    {Roles: []string{"viewer"}},
		"lettore": {Roles: []string{"viewer"}},
		"dev":     {Roles: []string{"editor"}},
	})
	u := e.users
	admin, lead, lettore := u["admin"], u["lead"], u["lettore"]
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": lead.member}, http.StatusCreated)
	today := time.Now().Format(time.DateOnly)
	end := time.Now().AddDate(0, 0, 13).Format(time.DateOnly)

	// Chi legge e basta non gestisce gli sprint e gli si dice a chi chiedere.
	if b := lettore.do("GET", "/api/v1/work/spaces/WEB/backlog", nil, http.StatusOK); b["can_manage"] != false || b["lead"] != false || len(b["access_from"].([]any)) == 0 {
		t.Fatalf("lettore: %v %v %v", b["can_manage"], b["lead"], b["access_from"])
	}
	if b := lettore.do("GET", "/api/v1/work/spaces/WEB/board", nil, http.StatusOK); b["can_work"] != false || len(b["access_from"].([]any)) == 0 {
		t.Fatalf("board del lettore: %v %v", b["can_work"], b["access_from"])
	}
	lettore.do("POST", "/api/v1/work/spaces/WEB/sprints", map[string]any{"title": "Sprint 1"}, http.StatusForbidden)

	// Il referente del team, pur con il ruolo di lettura: crea, modifica, avvia, chiude e riapre.
	sp := lead.do("POST", "/api/v1/work/spaces/WEB/sprints", map[string]any{"title": "Sprint 1", "start": today, "end": end}, http.StatusCreated)
	key := sp["key"].(string)
	lead.do("PATCH", "/api/v1/work/sprints/"+key, map[string]any{"goal": "Accesso"}, http.StatusOK)
	lettore.do("POST", "/api/v1/work/sprints/"+key+"/start", nil, http.StatusForbidden)
	lead.do("POST", "/api/v1/work/sprints/"+key+"/start", nil, http.StatusOK)
	lead.do("POST", "/api/v1/work/sprints/"+key+"/reopen", map[string]any{"comment": "Serve ancora"}, http.StatusUnprocessableEntity) // è attivo
	lead.do("POST", "/api/v1/work/sprints/"+key+"/close", map[string]any{"move_to": "backlog"}, http.StatusOK)
	b := lead.do("GET", "/api/v1/work/spaces/WEB/backlog", nil, http.StatusOK)
	// Dalla quinta ondata il referente lavora anche sulle card del suo spazio (can_work).
	if closed := b["closed"].([]any); len(closed) != 1 || closed[0].(map[string]any)["key"] != key || b["can_manage"] != true || b["can_work"] != true {
		t.Fatalf("sprint chiusi da riaprire: %v %v %v", b["closed"], b["can_manage"], b["can_work"])
	}
	lettore.do("POST", "/api/v1/work/sprints/"+key+"/reopen", map[string]any{"comment": "Serve ancora"}, http.StatusForbidden)
	lead.do("POST", "/api/v1/work/sprints/"+key+"/reopen", map[string]any{"comment": " "}, http.StatusUnprocessableEntity)
	if r := lead.do("POST", "/api/v1/work/sprints/"+key+"/reopen", map[string]any{"comment": "Manca la demo al cliente"}, http.StatusOK); r["state_category"] != "in_progress" && r["state"] != "Attivo" {
		t.Fatalf("sprint riaperto: %v", r)
	}
	// Il passaggio porta il nome del referente e il motivo nella storia dello sprint.
	var who, comment string
	if err := needDB(t).Owner.QueryRow(context.Background(), `select coalesce(m.display_name, ''), coalesce(a.added->>'comment', '')
		from activities a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
		left join members m on m.tenant_id = a.tenant_id and m.id = a.actor_id
		where a.tenant_id = $1 and e.title = 'Sprint 1' and a.kind = 'state' order by a.created_at desc, a.id desc limit 1`, e.ten.TenantID).Scan(&who, &comment); err != nil {
		t.Fatal(err)
	}
	if who != "Lead" || comment != "Manca la demo al cliente" {
		t.Fatalf("storia della riapertura: %q %q", who, comment)
	}
	// Le card: dalla quinta ondata il referente riempie lo sprint del suo team; chi legge e basta no.
	lead.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Card"}, http.StatusCreated)
	lettore.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Card"}, http.StatusForbidden)
}

func TestFoglioOreTrovaLeVociDiPiano(t *testing.T) {
	e := newOndata3bEnv(t, map[string]tenant.MemberInput{
		"anna":  {Roles: []string{"viewer"}},
		"altro": {Roles: []string{"viewer"}},
	})
	u := e.users
	admin, anna, altro := u["admin"], u["anna"], u["altro"]
	team := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Integrazioni"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/work/teams/"+team["id"].(string)+"/members", map[string]any{"member_id": anna.member}, http.StatusOK)
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Fatturazione elettronica", "template": "contract", "no_phases": true}, http.StatusCreated)
	pk := pj["key"].(string)
	wp := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "Connettore SDI", "delivery_mode": "waterfall",
		"team_id": team["id"], "estimate_effort_days": 10}, http.StatusCreated)
	act := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "plan_activity", "title": "Analisi dei tracciati", "parent_id": wp["id"]}, http.StatusCreated)
	other := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "Formazione", "delivery_mode": "waterfall"}, http.StatusCreated)

	keys := func(v any) map[string]bool {
		out := map[string]bool{}
		for _, x := range v.([]any) {
			out[x.(map[string]any)["key"].(string)] = true
		}
		return out
	}
	ts := anna.do("GET", "/api/v1/work/timesheet", nil, http.StatusOK)
	got := keys(ts["projects"])
	if !got[wp["key"].(string)] || !got[act["key"].(string)] || got[other["key"].(string)] {
		t.Fatalf("voci di piano nel foglio ore: %v", ts["projects"])
	}
	if n := len(altro.do("GET", "/api/v1/work/timesheet", nil, http.StatusOK)["projects"].([]any)); n != 0 {
		t.Fatalf("voci di piano di un team non suo: %d", n)
	}
	// Anna registra le ore sull'attività dalla settimana, pur con il ruolo di lettura.
	mon := time.Now().AddDate(0, 0, -((int(time.Now().Weekday()) + 6) % 7)).Format(time.DateOnly)
	r := anna.do("PUT", "/api/v1/work/timesheet/cells", map[string]any{"week": mon, "cells": []any{map[string]any{"element": act["key"], "date": mon, "duration": "2"}}}, http.StatusOK)
	if r["total"].(float64) != 120 {
		t.Fatalf("ore sull'attività: %v", r["total"])
	}
	altro.do("PUT", "/api/v1/work/timesheet/cells", map[string]any{"week": mon, "cells": []any{map[string]any{"element": act["key"], "date": mon, "duration": "1"}}}, http.StatusForbidden)
	// «Mio lavoro» le propone anche lui.
	if plan := keys(anna.do("GET", "/api/v1/work/me", nil, http.StatusOK)["plan"]); !plan[wp["key"].(string)] || !plan[act["key"].(string)] {
		t.Fatalf("voci di piano in Mio lavoro: %v", plan)
	}
}

func TestVulnerabilitaChiFaSicurezza(t *testing.T) {
	e := newOndata3bEnv(t, map[string]tenant.MemberInput{
		"sec":     {Roles: []string{"security_ops"}},
		"owner":   {Roles: []string{"editor"}},
		"dev":     {Roles: []string{"editor"}},
		"lettore": {Roles: []string{"viewer"}},
	})
	u := e.users
	admin, sec, owner, dev, lettore := u["admin"], u["sec"], u["owner"], u["dev"], u["lettore"]
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini", "lead_id": owner.member}, http.StatusCreated)
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Vetrina"}, http.StatusCreated)
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;critica;sì;personali;Ordini;Commercio\n" +
		"VET;Vetrina web;media;no;pubblici;Vetrina;Commercio\n"
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	apps := map[string]string{}
	for _, a := range admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		m := a.(map[string]any)
		apps[m["code"].(string)] = m["id"].(string)
	}
	ctx := context.Background()
	d := needDB(t)
	finding := func(cve, sev, app string) string {
		var id string
		if err := d.Owner.QueryRow(ctx, `insert into findings (tenant_id, fingerprint, source, cve, severity, application_element_id)
			values ($1, $2, 'test', $2, $3, $4) returning id::text`, e.ten.TenantID, cve, sev, apps[app]).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	ordCrit, ordHigh, vetCrit, vetMed := finding("CVE-1", "critical", "ORD"), finding("CVE-2", "high", "ORD"), finding("CVE-3", "critical", "VET"), finding("CVE-4", "medium", "VET")
	const V = "/api/v1/devsecops/vuln"
	bulk := func(who *user, action, note string, status int, ids ...string) map[string]any {
		return who.do("POST", V+"/bulk", map[string]any{"ids": ids, "action": action, "note": note}, status)
	}
	stage := func(id string) string { return admin.do("GET", V+"/items/"+id, nil, http.StatusOK)["stage"].(string) }
	num := func(v any) int { f, _ := v.(float64); return int(f) }

	// Chi fa sicurezza agisce senza element.write e senza configurare DevSecOps.
	if dsh := sec.do("GET", V+"/dashboard", nil, http.StatusOK); dsh["can_act"] != true || dsh["can_secure"] != true || dsh["can_configure"] != false {
		t.Fatalf("sicurezza: %v %v %v", dsh["can_act"], dsh["can_secure"], dsh["can_configure"])
	}
	if dsh := dev.do("GET", V+"/dashboard", nil, http.StatusOK); dsh["can_act"] != true || dsh["can_secure"] != false {
		t.Fatalf("sviluppatore: %v %v", dsh["can_act"], dsh["can_secure"])
	}
	sec.do("PUT", V+"/config/policy", map[string]any{}, http.StatusForbidden)
	bulk(lettore, "take", "", http.StatusForbidden, vetMed)
	bulk(sec, "take", "", http.StatusOK, vetMed)

	// Chi modifica e basta: chiude le non critiche, non le critiche, e nessun falso positivo.
	if r := bulk(dev, "resolve", "", http.StatusOK, ordCrit, ordHigh); num(r["changed"]) != 1 || num(r["reserved"]) != 1 {
		t.Fatalf("sviluppatore su una critica: %v", r)
	}
	if stage(ordCrit) != "open" || stage(ordHigh) != "resolved" {
		t.Fatalf("stadi dopo la chiusura dello sviluppatore: %s %s", stage(ordCrit), stage(ordHigh))
	}
	if r := bulk(dev, "false_positive", "Non raggiungibile", http.StatusOK, vetMed); num(r["changed"]) != 0 || num(r["reserved"]) != 1 {
		t.Fatalf("falso positivo dello sviluppatore: %v", r)
	}
	// Il referente del team owner chiude le critiche della sua applicazione, non delle altre.
	if r := bulk(owner, "resolve", "Aggiornata la libreria", http.StatusOK, ordCrit, vetCrit); num(r["changed"]) != 1 || num(r["reserved"]) != 1 || stage(ordCrit) != "resolved" {
		t.Fatalf("referente del team owner: %v", r)
	}
	// Sicurezza chiude la critica dell'altra applicazione e segna il falso positivo.
	bulk(sec, "resolve", "Mitigata dal WAF", http.StatusOK, vetCrit)
	bulk(sec, "false_positive", "Il modulo non è usato", http.StatusOK, vetMed)
	if stage(vetCrit) != "resolved" || stage(vetMed) != "false_positive" {
		t.Fatalf("chiusure di sicurezza: %s %s", stage(vetCrit), stage(vetMed))
	}
	// Riaprire: serve il motivo; finisce nella storia e nel registro.
	bulk(sec, "reopen", "", http.StatusUnprocessableEntity, vetMed)
	bulk(lettore, "reopen", "Ricomparsa", http.StatusForbidden, vetMed)
	if r := bulk(sec, "reopen", "Il modulo è stato attivato", http.StatusOK, vetMed); num(r["changed"]) != 1 || stage(vetMed) != "open" {
		t.Fatalf("riapertura: %v", r)
	}
	det := admin.do("GET", V+"/items/"+vetMed, nil, http.StatusOK)
	if ev := det["events"].([]any)[0].(map[string]any); ev["kind"] != "reopen" || ev["note"] != "Il modulo è stato attivato" {
		t.Fatalf("storia della riapertura: %v", det["events"])
	}
	if p := e.auditPayloads("devsecops.vuln_reopen"); len(p) != 1 || p[0]["note"] != "Il modulo è stato attivato" {
		t.Fatalf("riapertura nel registro: %v", p)
	}
	if p := e.auditPayloads("devsecops.vuln_resolve"); len(p) < 1 || num(p[len(p)-1]["reserved"]) != 1 {
		t.Fatalf("chiusure riservate nel registro: %v", p)
	}
}

// isRFC3339: la data si legge con time.RFC3339 (com'è nel JSON, senza aggiustamenti).
func isRFC3339(s string) bool {
	_, err := time.Parse(time.RFC3339, s)
	return err == nil
}
