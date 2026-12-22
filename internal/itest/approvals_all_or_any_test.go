//go:build devtools

package itest

import (
	"context"
	"encoding/json"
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
	"regia/internal/modules/knowledge"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// «Devono firmare tutti» / «ne basta uno» su ogni passo, un gruppo
// come approvatore, l'avviso di «Chi approva» per un passo che nessuno può fare e il messaggio dell'invio
// che dice dove si rimedia.
func TestApprovalAllOrOne(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	prov := []tenant.Provisioner{demand.Provision, knowledge.Provision}
	slug := strings.ReplaceAll("tut-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Tutti o uno", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ name, roles string }{{"Autore", "editor"}, {"Revisore", "viewer"}, {"Prima", "viewer"}, {"Seconda", "viewer"}, {"Fuori", "viewer"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: strings.ToLower(m.name) + "@" + slug + ".test",
			Name: m.name, Password: testPassword, Roles: strings.Split(m.roles, ",")}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	kb := knowledge.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Knowledge: kb,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	in := func(name string) *user {
		return login(t, srv.URL, strings.ToLower(name)+"@"+slug+".test", testPassword)
	}
	admin, autore, revisore, prima, seconda, fuori := in("admin"), in("Autore"), in("Revisore"), in("Prima"), in("Seconda"), in("Fuori")
	inTen := func(fn func(tx pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, fn); err != nil {
			t.Fatal(err)
		}
	}
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	code := func(r rawResp) string {
		var p struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal([]byte(r.body), &p)
		return p.Code
	}

	autore.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documenti"}, http.StatusCreated)
	// La politica dei documenti controllati: dopo la migrazione ogni passo dice «tutti».
	var polID string
	for _, it := range list(admin.do("GET", "/api/v1/approval-policies", nil, http.StatusOK)["items"]) {
		if obj(it)["type"] == knowledge.TypePage {
			polID = obj(it)["id"].(string)
		}
	}
	if polID == "" {
		t.Fatal("politica dei documenti controllati assente")
	}
	polURL := "/api/v1/approval-policies/" + polID
	setMode := func(mode string) {
		t.Helper()
		det := admin.do("GET", polURL, nil, http.StatusOK)
		rules := obj(det["rules"])
		rules["rules"] = []any{map[string]any{"when": map[string]any{}, "steps": []any{
			map[string]any{"approvers": []any{map[string]any{"role": knowledge.RoleReviewer}}, "mode": mode},
			map[string]any{"approvers": []any{map[string]any{"role": knowledge.RoleApprover}}, "mode": mode},
		}}}
		admin.do("PUT", polURL, map[string]any{"version": det["version"], "rules": rules}, http.StatusOK)
	}

	// newDoc crea un documento controllato con due approvatori e lo manda in revisione.
	n := 0
	newDocWith := func(send bool) (id, key string) {
		n++
		pg := autore.do("POST", "/api/v1/kb/spaces/DOC/pages", map[string]any{"title": "Procedura " + string(rune('A'+n))}, http.StatusCreated)["page"].(map[string]any)
		id, key = pg["id"].(string), pg["key"].(string)
		autore.do("PUT", "/api/v1/kb/pages/"+key+"/control", map[string]any{"controlled": true, "review_months": 12,
			"reviewers": []string{revisore.member}, "approvers": []string{prima.member, seconda.member}}, http.StatusOK)
		if send {
			autore.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "In revisione"}, http.StatusOK)
		}
		return id, key
	}
	newDoc := func() (string, string) { return newDocWith(true) }
	stepFor := func(u *user, key string) string {
		for _, it := range list(u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"]) {
			if obj(it)["element_key"] == key {
				return obj(it)["step_id"].(string)
			}
		}
		return ""
	}
	decide := func(u *user, step string, status int) {
		t.Helper()
		u.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, status)
	}
	state := func(key string) string {
		return obj(admin.do("GET", "/api/v1/kb/pages/"+key, nil, http.StatusOK)["page"])["state"].(string)
	}
	activeStep := func(id string) map[string]any {
		for _, r := range list(admin.do("GET", "/api/v1/kb/pages/"+id, nil, http.StatusOK)["approvals"]) {
			if obj(r)["status"] == "pending" {
				for _, s := range list(obj(r)["steps"]) {
					if obj(s)["decision"] == "pending" {
						return obj(s)
					}
				}
			}
		}
		return nil
	}

	// --- «tutti» (la scelta iniziale e quella dei passi già esistenti) --------------------
	if det := admin.do("GET", polURL, nil, http.StatusOK); obj(list(obj(list(obj(det["rules"])["rules"])[0])["steps"])[1])["mode"] != "all" {
		t.Fatalf("la politica dei documenti non dice «tutti»: %v", det["rules"])
	}
	_, key := newDoc()
	decide(revisore, stepFor(revisore, key), http.StatusNoContent)
	decide(prima, stepFor(prima, key), http.StatusNoContent)
	if s := state(key); s != "In revisione" {
		t.Fatalf("con la sola firma di uno il documento è «%s», doveva restare in revisione", s)
	}
	if st := activeStep(key); st == nil || st["mode"] != "all" || st["missing"] != float64(1) || len(list(st["signed"])) != 1 {
		t.Fatalf("il passo non dice chi ha firmato e quanti mancano: %v", st)
	}
	if stepFor(prima, key) != "" || stepFor(seconda, key) == "" {
		t.Fatal("chi ha firmato esce dal suo elenco, chi manca no")
	}
	decide(prima, stepFor(seconda, key), http.StatusForbidden) // la stessa persona non firma due volte, né un'altra per lei
	decide(fuori, stepFor(seconda, key), http.StatusForbidden)
	decide(seconda, stepFor(seconda, key), http.StatusNoContent)
	if s := state(key); s != "Approvata" {
		t.Fatalf("firmato da entrambi il documento è «%s»", s)
	}

	// --- «Ne basta uno» ------------------------------------------------------------------------
	setMode("any")
	_, key = newDoc()
	decide(revisore, stepFor(revisore, key), http.StatusNoContent)
	decide(prima, stepFor(prima, key), http.StatusNoContent)
	if s := state(key); s != "Approvata" {
		t.Fatalf("con «ne basta uno» la prima firma doveva approvare: «%s»", s)
	}

	// --- Richiesta aperta prima della scelta: si chiude con una firma --------------------------
	setMode("all")
	_, key = newDoc()
	inTen(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update approval_steps set mode = null where request_id in (select id from approval_requests where status = 'pending')`)
		return err
	})
	decide(revisore, stepFor(revisore, key), http.StatusNoContent)
	decide(seconda, stepFor(seconda, key), http.StatusNoContent)
	if s := state(key); s != "Approvata" {
		t.Fatalf("una richiesta aperta prima della scelta si chiude con una firma: «%s»", s)
	}

	// --- Gruppo come approvatore -----------------------------------------------------------
	var gid, gEmpty string
	inTen(func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `insert into groups (tenant_id, id, name) values (app_tenant(), gen_random_uuid(), 'Ufficio progetti') returning id::text`).Scan(&gid); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `insert into groups (tenant_id, id, name) values (app_tenant(), gen_random_uuid(), 'Gruppo vuoto') returning id::text`).Scan(&gEmpty); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into group_members (tenant_id, group_id, member_id) values (app_tenant(), $1, $2)`, gid, prima.member)
		return err
	})
	groupRules := func(approver map[string]any) map[string]any {
		det := admin.do("GET", polURL, nil, http.StatusOK)
		rules := obj(det["rules"])
		rules["rules"] = []any{map[string]any{"when": map[string]any{}, "steps": []any{
			map[string]any{"approvers": []any{map[string]any{"role": knowledge.RoleReviewer}}, "mode": "all"},
			map[string]any{"approvers": []any{approver}, "mode": "all"},
		}}}
		return map[string]any{"version": det["version"], "rules": rules}
	}
	// Validazione: un gruppo che non esiste.
	if r := admin.doRaw("PUT", polURL, groupRules(map[string]any{"group": "00000000-0000-4000-8000-000000000999"})); r.status != http.StatusUnprocessableEntity || code(r) != "validation.who_approves.group_unknown" {
		t.Fatalf("gruppo inesistente: %d %s", r.status, r.body)
	}
	if r := admin.doRaw("PUT", polURL, groupRules(map[string]any{"group": gid, "role": knowledge.RoleApprover})); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("gruppo e ruolo insieme: %d %s", r.status, r.body)
	}
	if g := list(admin.do("GET", "/api/v1/approval-policies/approvers", nil, http.StatusOK)["groups"]); len(g) < 2 {
		t.Fatalf("i gruppi si scelgono nella tendina del passo: %v", g)
	}

	// Anteprima: un gruppo senza membri sui documenti già aperti avvisa, con il conteggio.
	preview := func(body map[string]any) []any {
		return list(admin.do("POST", polURL+"/preview", map[string]any{"rules": body["rules"]}, http.StatusOK)["changes"])
	}
	changesOf := func(chs []any, code string) []map[string]any {
		var out []map[string]any
		for _, c := range chs {
			if obj(c)["code"] == code {
				out = append(out, obj(obj(c)["params"]))
			}
		}
		return out
	}
	// Un documento controllato aperto (in bozza) a cui la regola si applica.
	newDocWith(false)
	emptyGaps := changesOf(preview(groupRules(map[string]any{"group": gEmpty})), "step_without_people")
	if len(emptyGaps) != 1 || emptyGaps[0]["step"] != float64(2) || emptyGaps[0]["name"] != "Gruppo vuoto" || emptyGaps[0]["count"].(float64) < 1 {
		t.Fatalf("avviso del passo senza nessuno: %v", emptyGaps)
	}
	if g := changesOf(preview(groupRules(map[string]any{"group": gid})), "step_without_people"); len(g) != 0 {
		t.Fatalf("un gruppo con membri non deve avvisare: %v", g)
	}
	// All'invio un gruppo senza membri attivi dice quale.
	admin.do("PUT", polURL, groupRules(map[string]any{"group": gEmpty}), http.StatusOK)
	eid, _ := newDocWith(false)
	if r := autore.doRaw("POST", "/api/v1/elements/"+eid+"/transitions", map[string]any{"to": "In revisione"}); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("un gruppo senza membri attivi non deve aprire la richiesta: %d %s", r.status, r.body)
	}

	// Il gruppo decide: un membro sì, un non membro no.
	admin.do("PUT", polURL, groupRules(map[string]any{"group": gid}), http.StatusOK)
	_, key = newDoc()
	decide(revisore, stepFor(revisore, key), http.StatusNoContent)
	stp := stepFor(prima, key)
	if stp == "" || stepFor(seconda, key) != "" {
		t.Fatalf("il passo del gruppo arriva ai membri: prima=%q seconda=%q", stp, stepFor(seconda, key))
	}
	decide(seconda, stp, http.StatusForbidden)
	decide(prima, stp, http.StatusNoContent)
	if s := state(key); s != "Approvata" {
		t.Fatalf("il membro del gruppo ha deciso ma il documento è «%s»", s)
	}

	// --- Il messaggio dell'invio dice dove si rimedia ---------------------------------------
	inTen(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into roles (tenant_id, id, key, name, scopes) values (app_tenant(), gen_random_uuid(), 'pmo_k9', 'PMO K9', '{object}')`)
		return err
	})
	det := admin.do("GET", polURL, nil, http.StatusOK)
	rules := obj(det["rules"])
	rules["rules"] = []any{map[string]any{"when": map[string]any{}, "steps": []any{
		map[string]any{"approvers": []any{map[string]any{"role": "pmo_k9"}}, "mode": "all"}}}}
	admin.do("PUT", polURL, map[string]any{"version": det["version"], "rules": rules}, http.StatusOK)
	pg := autore.do("POST", "/api/v1/kb/spaces/DOC/pages", map[string]any{"title": "Senza PMO"}, http.StatusCreated)["page"].(map[string]any)
	autore.do("PUT", "/api/v1/kb/pages/"+pg["key"].(string)+"/control", map[string]any{"controlled": true,
		"reviewers": []string{revisore.member}, "approvers": []string{prima.member}}, http.StatusOK)
	r := autore.doRaw("POST", "/api/v1/elements/"+pg["id"].(string)+"/transitions", map[string]any{"to": "In revisione"})
	if r.status != http.StatusUnprocessableEntity || code(r) != "validation.approval.role_unassignable" {
		t.Fatalf("ruolo che su un documento non si assegna: %d %s", r.status, r.body)
	}

	// Il passo successivo è a scelta. La persona che ha firmato per delega
	// nel passo intermedio non può scegliere di firmare anche il successivo.
	inTen(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into delegations (tenant_id, from_member_id, to_member_id, valid_from, valid_to)
			values (app_tenant(),$1,$2,now()-interval '1 day',now()+interval '1 day')`, prima.member, fuori.member)
		return err
	})
	steps := []any{
		map[string]any{"approvers": []any{map[string]any{"role": knowledge.RoleReviewer}}},
		map[string]any{"approvers": []any{map[string]any{"role": knowledge.RoleApprover}}, "mode": "all"},
		map[string]any{"approvers": []any{map[string]any{"member": fuori.member}, map[string]any{"member": prima.member}, map[string]any{"member": autore.member}}, "mode": "any"},
	}
	saveSteps := func(items []any) {
		t.Helper()
		policy := admin.do("GET", polURL, nil, http.StatusOK)
		body := obj(policy["rules"])
		body["rules"] = []any{map[string]any{"when": map[string]any{}, "steps": items}}
		admin.do("PUT", polURL, map[string]any{"version": policy["version"], "rules": body}, http.StatusOK)
	}
	saveSteps(steps)
	admin.do("POST", "/api/v1/admin/responsibilities", map[string]any{"action": "rules", "rules": map[string]bool{"coverage": true, "controlled_docs": true}, "note": "Prova firme e deleghe"}, http.StatusOK)
	_, key = newDoc()
	decide(revisore, stepFor(revisore, key), http.StatusNoContent)
	decide(fuori, stepFor(fuori, key), http.StatusNoContent)
	if signed := list(activeStep(key)["signed"]); len(signed) != 1 || signed[0] != "Fuori" {
		t.Fatalf("manca il firmatario effettivo nella firma intermedia: %v", signed)
	}
	decide(seconda, stepFor(seconda, key), http.StatusNoContent)
	if stepFor(fuori, key) != "" || stepFor(prima, key) == "" {
		t.Fatal("il delegato ha già firmato, il titolare resta disponibile per l’altro passo")
	}
	decide(prima, stepFor(prima, key), http.StatusNoContent)
	if state(key) != "Approvata" {
		t.Fatal("firma alternativa non registrata")
	}

	// Chi ha firmato per sé non firma anche per chi gli ha delegato: in un passo «tutti» servono mani diverse.
	inTen(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into delegations (tenant_id, from_member_id, to_member_id, valid_from, valid_to)
			values (app_tenant(),$1,$2,now()-interval '1 day',now()+interval '1 day')`, seconda.member, prima.member)
		return err
	})
	saveSteps(steps[:2])
	_, key = newDoc()
	decide(revisore, stepFor(revisore, key), http.StatusNoContent)
	stp = stepFor(seconda, key)
	decide(prima, stp, http.StatusNoContent)
	if r := prima.doRaw("POST", "/api/v1/approvals/steps/"+stp+"/decision", map[string]any{"decision": "approved"}); r.status != http.StatusUnprocessableEntity || code(r) != "validation.approval.already_signed" {
		t.Fatalf("il delegato ha firmato due volte lo stesso passo: %d %s", r.status, r.body)
	}
	decide(seconda, stp, http.StatusNoContent)
	if s := state(key); s != "Approvata" {
		t.Fatalf("dopo la firma della titolare il documento è «%s»", s)
	}

	// Il sostituto di chi è escluso non decide al suo posto: l'autore, titolare anche del ruolo che approva, non
	// si fa approvare il documento da una persona a cui ha delegato.
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "sostituto@" + slug + ".test",
		Name: "Sostituto", Password: testPassword, Roles: []string{"viewer"}}); err != nil {
		t.Fatal(err)
	}
	sostituto := in("Sostituto")
	inTen(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into delegations (tenant_id, from_member_id, to_member_id, valid_from, valid_to)
			values (app_tenant(),$1,$2,now()-interval '1 day',now()+interval '1 day')`, autore.member, sostituto.member)
		return err
	})
	saveSteps([]any{steps[0], map[string]any{"mode": "any", "approvers": []any{map[string]any{"role": knowledge.RoleApprover}}}})
	pg = autore.do("POST", "/api/v1/kb/spaces/DOC/pages", map[string]any{"title": "Procedura delegata"}, http.StatusCreated)["page"].(map[string]any)
	key = pg["key"].(string)
	autore.do("PUT", "/api/v1/kb/pages/"+key+"/control", map[string]any{"controlled": true, "review_months": 12,
		"reviewers": []string{revisore.member}, "approvers": []string{autore.member, prima.member}}, http.StatusOK)
	autore.do("POST", "/api/v1/elements/"+pg["id"].(string)+"/transitions", map[string]any{"to": "In revisione"}, http.StatusOK)
	decide(revisore, stepFor(revisore, key), http.StatusNoContent)
	stp = stepFor(prima, key)
	if r := sostituto.doRaw("POST", "/api/v1/approvals/steps/"+stp+"/decision", map[string]any{"decision": "approved"}); r.status != http.StatusForbidden {
		t.Fatalf("il sostituto del richiedente approva al suo posto: %d %s", r.status, r.body)
	}
	decide(prima, stp, http.StatusNoContent)
	if s := state(key); s != "Approvata" {
		t.Fatalf("con la firma di chi non è escluso il documento è «%s»: %v", s, activeStep(key))
	}
	saveSteps([]any{map[string]any{"mode": "any", "approvers": []any{map[string]any{"role": knowledge.RoleReviewer}, map[string]any{"role": knowledge.RoleApprover}}}})
	eid, _ = newDocWith(false)
	autore.do("POST", "/api/v1/elements/"+eid+"/transitions", map[string]any{"to": "In revisione"}, http.StatusUnprocessableEntity)
}
