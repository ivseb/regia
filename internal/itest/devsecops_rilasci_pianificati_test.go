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
	"regia/internal/modules/devsecops"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Rilasci pianificati (verifica per compiti, tema «Rilasci»; docs/rilasci.md): il ruolo di
// sistema «Release manager» (senza i permessi della pipeline), l'elenco dei rilasci con i
// filtri, la pianificazione con la richiesta collegata, gli elementi collegati e tolti a mano
// con il motivo e l'audit, la certificazione del change pianificato, l'aggancio quando la
// pipeline dichiara la stessa versione (il change e gli elementi restano), chi ha inviato il
// rilascio, l'annullamento, i permessi e l'isolamento fra tenant.
func TestRilasciPianificati(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	stamp := strings.ReplaceAll(time.Now().Format("150405.000000"), ".", "")
	slug, slugB := "rp-"+stamp, "rpb-"+stamp
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, work.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Rilasci pianificati", AdminEmail: "admin@" + slug + ".test", AdminName: "Amministratrice",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slugB, Name: "Altro", AdminEmail: "admin@" + slugB + ".test", AdminPassword: testPassword, Provision: prov}); err != nil {
		t.Fatal(err)
	}
	for name, roles := range map[string][]string{"rm": {"release_manager"}, "lettore": {"viewer"}, "ci": {"pipeline"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: roles}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rq := requirements.Register(eng, ap)
	dso := devsecops.Register(eng, rq)
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	srv := api.New(api.Options{DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Requirements: rq, Devsecops: dso,
		Log: log, Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir()})
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	t.Cleanup(srv.Close)
	u := func(name string) *user { return login(t, hs.URL, name+"@"+slug+".test", testPassword) }
	admin, rm, reader, ci := u("admin"), u("rm"), u("lettore"), u("ci")
	adminB := login(t, hs.URL, "admin@"+slugB+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	audits := func(action string) int {
		var n int
		if err := d.Owner.QueryRow(ctx, "select count(*) from audit_log where tenant_id = $1 and action = $2", ten.TenantID, action).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// --- Il ruolo di sistema: pianifica, collega e certifica, ma non ha i permessi delle macchine.
	var perms []string
	if err := d.Owner.QueryRow(ctx, "select permissions from roles where tenant_id = $1 and key = 'release_manager'", ten.TenantID).Scan(&perms); err != nil ||
		strings.Join(perms, ",") != "element.read,comment.write,release.manage,incident.read,vuln.read" {
		t.Fatalf("permessi del ruolo Release manager: %v %v", perms, err)
	}

	// --- Catalogo, richiesta e due story nello spazio del team.
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": admin.member}, http.StatusCreated)
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome,team\nWEB-AR,Frontend area riservata,Web\n"}, http.StatusOK)
	req := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Portale clienti B2B"}, http.StatusCreated)
	reqKey := req["key"].(string)
	item := func(title string) string {
		return admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": title}, http.StatusCreated)["key"].(string)
	}
	s1, s2 := item("Login con SPID"), item("Elenco contratti")

	// --- Elenco: chi non ha il ruolo legge chi lo concede; chi ce l'ha può pianificare.
	if l := reader.do("GET", "/api/v1/devsecops/releases", nil, http.StatusOK); l["can_plan"] != false || !strings.Contains(jsonString(l["grantors"]), "Amministratrice") {
		t.Fatalf("elenco del lettore: %v", l)
	}
	if l := rm.do("GET", "/api/v1/devsecops/releases", nil, http.StatusOK); l["can_plan"] != true || len(list(l["items"])) != 0 {
		t.Fatalf("elenco del release manager: %v", l)
	}

	// --- Pianificare: il lettore e il token della pipeline no; il release manager sì.
	plan := map[string]any{"version": "2.0.0", "application": "WEB-AR", "request": reqKey, "planned_for": "2026-12-15"}
	reader.do("POST", "/api/v1/devsecops/release-plans", plan, http.StatusForbidden)
	ciTok := ci.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI"}, http.StatusCreated)["token"].(string)
	bearerDo(t, hs.URL, ciTok, "POST", "/api/v1/devsecops/release-plans", plan, http.StatusForbidden)
	if r := rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "2.0.0"}, http.StatusUnprocessableEntity); r["code"] != "validation.required" {
		t.Fatalf("piano senza applicazione: %v", r)
	}
	p := rm.do("POST", "/api/v1/devsecops/release-plans", plan, http.StatusCreated)
	planID := obj(p["plan"])["id"].(string)
	if obj(p["plan"])["status"] != "planned" || obj(p["plan"])["planned_for"] != "2026-12-15" || obj(p["plan"])["environment"] != "prod" ||
		obj(p["plan"])["production"] != true || obj(p["plan"])["created_by"] != "rm" {
		t.Fatalf("piano: %v", p["plan"])
	}
	// Con la sola richiesta il numero del change è la sua chiave, già collegata.
	if ch := obj(obj(p["release"])["change"]); ch["number"] != reqKey || ch["request_key"] != reqKey || p["can_manage"] != true {
		t.Fatalf("change del piano: %v", p["release"])
	}
	if r := rm.do("POST", "/api/v1/devsecops/release-plans", plan, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.plan_duplicate" {
		t.Fatalf("piano doppio: %v", r)
	}
	if audits("devsecops.release_plan.create") != 1 {
		t.Fatal("audit della pianificazione")
	}

	// --- Elementi a mano: con il motivo, una volta sola, non dal lettore.
	add := func(who *user, target, key, reason string, want int) map[string]any {
		return who.do("POST", "/api/v1/devsecops/releases/"+target+"/items", map[string]any{"element": key, "reason": reason}, want)
	}
	if r := add(rm, planID, s1, " ", http.StatusUnprocessableEntity); r["code"] != "validation.reason_required" {
		t.Fatalf("elemento senza motivo: %v", r)
	}
	add(reader, planID, s1, "serve", http.StatusForbidden)
	det := add(rm, planID, s1, "Il commit non citava la chiave", http.StatusCreated)
	items := list(det["items"])
	if len(items) != 1 || obj(items[0])["key"] != s1 || obj(obj(items[0])["manual"])["by"] != "rm" ||
		obj(obj(items[0])["manual"])["reason"] != "Il commit non citava la chiave" {
		t.Fatalf("elemento a mano: %v", det["items"])
	}
	if r := add(rm, planID, s1, "di nuovo", http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.item_already_linked" {
		t.Fatalf("elemento doppio: %v", r)
	}
	add(rm, planID, s2, "Correzione inclusa nel pacchetto", http.StatusCreated)
	if l := rm.do("GET", "/api/v1/devsecops/releases?status=planned", nil, http.StatusOK); len(list(l["items"])) != 1 ||
		obj(list(l["items"])[0])["manual_items"] != float64(2) || obj(list(l["items"])[0])["request_key"] != reqKey {
		t.Fatalf("elenco dei pianificati: %v", l["items"])
	}

	// --- Certificazione del change pianificato: il lettore legge chi concede il ruolo e non genera.
	certPath := "/api/v1/devsecops/changes/" + reqKey + "/certification"
	if c := reader.do("GET", certPath, nil, http.StatusOK); c["can_generate"] != false || !strings.Contains(jsonString(c["grantors"]), "Amministratrice") {
		t.Fatalf("certificazione del lettore: %v", c["can_generate"])
	}
	reader.do("POST", certPath, nil, http.StatusForbidden)
	c := rm.do("GET", certPath, nil, http.StatusOK)
	if c["can_generate"] != true || len(list(c["plans"])) != 1 || len(list(c["items"])) != 2 || len(list(c["releases"])) != 0 {
		t.Fatalf("certificazione dal vivo: %v", c)
	}
	if v := rm.do("POST", certPath, nil, http.StatusCreated); obj(v["version"])["version"] != float64(1) || len(list(v["items"])) != 2 {
		t.Fatalf("certificazione generata: %v", v["version"])
	}

	// --- Togliere: serve il motivo; la riga resta, con l'audit.
	var s2Link string
	det = rm.do("GET", "/api/v1/devsecops/releases/"+planID, nil, http.StatusOK)
	for _, it := range list(det["items"]) {
		if obj(it)["key"] == s2 {
			s2Link = obj(obj(it)["manual"])["id"].(string)
		}
	}
	rm.do("POST", "/api/v1/devsecops/release-items/"+s2Link+"/remove", map[string]any{"reason": ""}, http.StatusUnprocessableEntity)
	reader.do("POST", "/api/v1/devsecops/release-items/"+s2Link+"/remove", map[string]any{"reason": "no"}, http.StatusForbidden)
	det = rm.do("POST", "/api/v1/devsecops/release-items/"+s2Link+"/remove", map[string]any{"reason": "Rimandata al prossimo rilascio"}, http.StatusOK)
	if len(list(det["items"])) != 1 || audits("devsecops.release_item.add") != 2 || audits("devsecops.release_item.remove") != 1 {
		t.Fatalf("elemento tolto: %v", det["items"])
	}
	var removedReason string
	if err := d.Owner.QueryRow(ctx, "select removed_reason from release_manual_items where tenant_id = $1 and id = $2", ten.TenantID, s2Link).Scan(&removedReason); err != nil ||
		removedReason != "Rimandata al prossimo rilascio" {
		t.Fatalf("riga dell'elemento tolto: %q %v", removedReason, err)
	}

	// --- La pipeline dichiara la 2.0.0 in produzione, senza change: si aggancia al piano, prende
	// il change del piano e tiene l'elemento collegato a mano; si sa chi l'ha inviata.
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI admin", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	rel := bearerDo(t, hs.URL, tok, "POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": "portale", "application": "WEB-AR"}, "environment": "prod", "version": "2.0.0",
		"approved_by": "Paolo Conti", "release_url": "https://ci.example.test/run/42", "at": time.Now().UTC().Format(time.RFC3339)}, http.StatusAccepted)
	relID := obj(rel["result"])["id"].(string)
	det = rm.do("GET", "/api/v1/devsecops/releases/"+relID, nil, http.StatusOK)
	r := obj(det["release"])
	if obj(det["plan"])["id"] != planID || obj(det["plan"])["status"] != "released" || obj(r["change"])["number"] != reqKey ||
		r["received_by"] != "Amministratrice" || len(list(det["items"])) != 1 || obj(list(det["items"])[0])["key"] != s1 {
		t.Fatalf("rilascio agganciato: %v", det)
	}
	// Dal piano si arriva al rilascio della pipeline.
	if again := rm.do("GET", "/api/v1/devsecops/releases/"+planID, nil, http.StatusOK); obj(again["release"])["id"] != relID {
		t.Fatalf("piano agganciato: %v", again["release"])
	}
	if audits("devsecops.release_plan.attach") != 1 {
		t.Fatal("audit dell'aggancio")
	}
	// Elenco con i filtri: change, ambiente, stato.
	l := rm.do("GET", "/api/v1/devsecops/releases?change="+reqKey+"&environment=PROD&status=production", nil, http.StatusOK)
	if len(list(l["items"])) != 1 || obj(list(l["items"])[0])["kind"] != "release" || obj(list(l["items"])[0])["plan_id"] != planID ||
		obj(list(l["items"])[0])["application_code"] != "WEB-AR" || obj(list(l["items"])[0])["manual_items"] != float64(1) {
		t.Fatalf("elenco filtrato: %v", l["items"])
	}
	if l := rm.do("GET", "/api/v1/devsecops/releases?status=planned", nil, http.StatusOK); len(list(l["items"])) != 0 {
		t.Fatalf("piani aperti dopo l'aggancio: %v", l["items"])
	}
	rm.do("GET", "/api/v1/devsecops/releases?status=boh", nil, http.StatusUnprocessableEntity)
	// Elementi anche sul rilascio della pipeline.
	add(rm, relID, s2, "Ripristinata dopo il collaudo", http.StatusCreated)

	// --- Annullare: con il motivo; l'annullato esce dall'elenco predefinito.
	p3 := rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "3.0.0", "space": "WEB", "change": "chg0099"}, http.StatusCreated)
	p3ID := obj(p3["plan"])["id"].(string)
	if obj(obj(p3["release"])["change"])["number"] != "CHG0099" || obj(p3["plan"])["space_key"] != "WEB" {
		t.Fatalf("piano per spazio: %v", p3)
	}
	rm.do("POST", "/api/v1/devsecops/release-plans/"+p3ID+"/cancel", map[string]any{"reason": ""}, http.StatusUnprocessableEntity)
	if x := rm.do("POST", "/api/v1/devsecops/release-plans/"+p3ID+"/cancel", map[string]any{"reason": "Slitta a gennaio"}, http.StatusOK); obj(x["plan"])["status"] != "cancelled" ||
		obj(x["plan"])["cancel_reason"] != "Slitta a gennaio" {
		t.Fatalf("piano annullato: %v", x["plan"])
	}
	add(rm, p3ID, s1, "troppo tardi", http.StatusUnprocessableEntity)
	if l := rm.do("GET", "/api/v1/devsecops/releases", nil, http.StatusOK); strings.Contains(jsonString(l["items"]), p3ID) {
		t.Fatal("il piano annullato resta nell'elenco predefinito")
	}
	if l := rm.do("GET", "/api/v1/devsecops/releases?status=cancelled", nil, http.StatusOK); len(list(l["items"])) != 1 {
		t.Fatalf("annullati: %v", l["items"])
	}

	// --- Il release manager collega il change a una richiesta senza esserne il demand manager.
	rm.do("PATCH", "/api/v1/devsecops/changes/CHG0099", map[string]any{"request": reqKey}, http.StatusOK)

	// La selezione è atomica, il consolidamento richiede una motivazione per le variazioni.
	const scope = "/api/v1/devsecops/scope"
	next := func(version string) string {
		d := rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": version, "application": "WEB-AR"}, 201)
		return obj(d["plan"])["id"].(string)
	}
	one, two := next("4.0"), next("4.1")
	rm.do("POST", scope, map[string]any{"action": "assign", "keys": []string{s1, "WEB-987654"}, "plan": one}, 404)
	if x := rm.do("GET", scope, nil, 200); strings.Contains(jsonString(x), s1) {
		t.Fatal(x)
	}
	rm.do("POST", scope, map[string]any{"action": "assign", "keys": []string{s1, s2}, "plan": one}, 200)
	duty := map[string]any{"action": "duty", "plan": one, "duty": "executor", "member": rm.member, "backup": reader.member}
	reader.do("POST", scope, duty, 403)
	rm.do("POST", scope, duty, 200)
	duty["duty"] = "acceptance"
	rm.do("POST", scope, duty, 422)
	duty["member"] = admin.member
	duty["backup"] = ""
	rm.do("POST", scope, duty, 200)
	if x := rm.do("GET", "/api/v1/devsecops/releases/"+one, nil, 200); len(list(x["duties"])) != 2 {
		t.Fatal(x)
	}
	reader.do("POST", scope, map[string]any{"action": "freeze", "plan": one}, 403)
	rm.do("POST", scope, map[string]any{"action": "freeze", "plan": one}, 200)
	move := map[string]any{"action": "move", "keys": []string{s1}, "plan": two, "from": one}
	rm.do("POST", scope, move, 422)
	move["reason"] = "In attesa di collaudo"
	rm.do("POST", scope, move, 200)
	if x := rm.do("GET", scope, nil, 200); len(list(x["plans"])) != 2 || !strings.Contains(jsonString(x), s1) || !strings.Contains(jsonString(x), s2) {
		t.Fatal(x)
	}
	rm.do("POST", scope, map[string]any{"action": "confirm", "keys": []string{s1}, "plan": relID, "reason": "Verbale di consegna"}, 200)
	if x := rm.do("GET", "/api/v1/devsecops/releases/"+relID, nil, 200); !strings.Contains(jsonString(x["items"]), "attested") {
		t.Fatal(x["items"])
	}

	// Una lista esplicita distingue le mancanze dal caso di una pipeline senza distinta.
	manifest := bearerDo(t, hs.URL, tok, "POST", "/api/v1/devsecops/releases", map[string]any{
		"format": "regia.devsecops/v1", "service": map[string]any{"name": "portale", "application": "WEB-AR"},
		"environment": "prod", "version": "4.0", "included_keys": []string{s1}, "at": time.Now().UTC().Format(time.RFC3339)}, http.StatusAccepted)
	delivered := obj(manifest["result"])["id"].(string)
	published := rm.do("GET", "/api/v1/devsecops/releases/"+delivered, nil, 200)
	proofs := map[string]any{}
	for _, v := range list(published["items"]) {
		item := obj(v)
		proofs[item["key"].(string)] = item["proof"]
	}
	if proofs[s1] != "manifest" || proofs[s2] != "absent" {
		t.Fatal(proofs)
	}
	// Risultati dell'investimento, soglie temporali e decisioni non sovrascrivibili.
	path := "/api/v1/elements/" + reqKey + "/outcome"
	admin.do("GET", path, nil, 200)
	goal := map[string]any{"action": "plan", "metric": "Durata istruttoria", "baseline": 8, "target": 2, "unit": "giorni", "owner": admin.member, "source": "Registro"}
	reader.do("POST", path, goal, 403)
	admin.do("POST", path, goal, 200)
	obs := map[string]any{"action": "measure", "actual": 3.5, "checkpoint": 30, "revision": 1, "evidence": "Campione di 80 pratiche"}
	admin.do("POST", path, obs, 422)
	goal["start"] = time.Now().UTC().AddDate(0, 0, -91).Format(time.DateOnly)
	goal["revision"] = 1
	admin.do("POST", path, goal, 200)
	if x := admin.do("GET", "/api/v1/portfolio/checkpoints", nil, 200); !strings.Contains(jsonString(x), reqKey) {
		t.Fatal(x)
	}
	obs["revision"] = 2
	admin.do("POST", path, obs, 200)
	admin.do("POST", path, obs, 422)
	goal["revision"] = 2
	admin.do("POST", path, goal, 422)
	decision := map[string]any{"action": "decide", "checkpoint": 30, "decision": "Confermare il percorso"}
	admin.do("POST", path, decision, 200)
	admin.do("POST", path, decision, 422)

	// La misura successiva apre un passo vero per lo sponsor. Il vecchio modulo non lo chiude.
	admin.do("POST", "/api/v1/admin/responsibilities", map[string]any{"action": "rules", "note": "Validazione dei benefici", "rules": map[string]bool{"benefits": true}}, 200)
	if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return engine.SetStakeholder(ctx, tx, engine.Actor{MemberID: admin.member, Permissions: []string{"*"}}, req["id"].(string), "sponsor", rm.member, "", false)
	}); err != nil {
		t.Fatal(err)
	}
	obs["checkpoint"] = 60
	admin.do("POST", path, obs, 200)
	decision["checkpoint"] = 60
	admin.do("POST", path, decision, 422)
	var step string
	if err := d.Owner.QueryRow(ctx, `select st.id from approval_steps st join value_observations o on st.tenant_id=o.tenant_id and o.approval_id=st.request_id where o.tenant_id=$1 and o.request_id=$2 and o.checkpoint=60`, ten.TenantID, req["id"]).Scan(&step); err != nil {
		t.Fatal(err)
	}
	rm.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved", "comment": "Dati confermati"}, 204)
	if x := admin.do("GET", path, nil, 200); !strings.Contains(jsonString(x), "Dati confermati") {
		t.Fatal(x)
	}

	// --- Isolamento.
	adminB.do("GET", "/api/v1/devsecops/releases/"+planID, nil, http.StatusNotFound)
	if l := adminB.do("GET", "/api/v1/devsecops/releases", nil, http.StatusOK); len(list(l["items"])) != 0 {
		t.Fatalf("elenco dell'altro tenant: %v", l["items"])
	}
}
