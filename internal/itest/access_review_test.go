//go:build devtools

package itest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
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
	"regia/internal/modules/grc"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Revisione degli accessi (migrazioni 0140-0141): scadenze, campagne su Regia e sulle
// applicazioni, revoche con le regole di escalation, segnalazioni all'IdP, import dei conti,
// promemoria ed evidenza della conformità.

type accEnv struct {
	*adminEnv
	d   *db.DB
	srv *api.Server
	ctx context.Context
}

func newAccEnv(t *testing.T) *accEnv {
	d := needDB(t)
	ctx := context.Background()
	adminSeq++
	slug := fmt.Sprintf("acc%d-%s", adminSeq, strings.ReplaceAll(time.Now().Format("150405.000000"), ".", ""))
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Accessi " + slug, AdminEmail: "admin@" + slug + ".test", AdminName: "Amministratrice", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, grc.Provision},
	})
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	svc := auth.NewService(d, time.Hour)
	srv := api.New(api.Options{
		DB: d, Auth: svc, Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, BaseURL: "https://regia.test",
	})
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	t.Cleanup(srv.Close)
	e := &accEnv{adminEnv: &adminEnv{t: t, base: hs.URL, slug: slug, ten: ten, auth: svc, eng: eng}, d: d, srv: srv, ctx: ctx}
	e.admin = login(t, hs.URL, "admin@"+slug+".test", testPassword)
	return e
}

// owner esegue SQL con il ruolo di piattaforma (per simulare il tempo che passa o l'IdP).
func (e *accEnv) owner(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Owner.Exec(e.ctx, sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *accEnv) run() {
	e.t.Helper()
	if _, err := e.srv.Access().RunOnce(e.ctx); err != nil {
		e.t.Fatal(err)
	}
}

func roleAssignment(m map[string]any, roleID string) string {
	for _, r := range cList(m["roles"]) {
		if x := cObj(r); x["id"] == roleID && x["via_group"] == nil {
			return x["assignment_id"].(string)
		}
	}
	return ""
}

func itemsOf(u *user, ref string, query string) []map[string]any {
	out := []map[string]any{}
	for _, it := range cList(u.do("GET", "/api/v1/access-reviews/"+ref+"/items"+query, nil, http.StatusOK)["items"]) {
		out = append(out, cObj(it))
	}
	return out
}

func findItem(items []map[string]any, kind, subject, target string) map[string]any {
	for _, it := range items {
		if it["kind"] == kind && it["subject"] == subject && (target == "" || it["target"] == target) {
			return it
		}
	}
	return nil
}

func TestScadenzeAccessi(t *testing.T) {
	e := newAccEnv(t)
	gina := e.createMember("gina", "editor")
	editor := e.roleID("editor")
	adminRole := e.roleID("tenant_admin")
	domani := time.Now().Add(26 * time.Hour).UTC().Format(time.RFC3339)

	// Scadenza del membro: nel futuro sì, nel passato no, a sé stessi no.
	e.admin.do("PUT", "/api/v1/admin/members/"+gina.member+"/expiry", map[string]any{"access_until": domani}, http.StatusNoContent)
	if m := e.memberDetail(gina.member); m["access_until"] == nil {
		t.Fatalf("scadenza del membro: %v", m["access_until"])
	}
	if c := errCode(t, e.admin, "PUT", "/api/v1/admin/members/"+gina.member+"/expiry", map[string]any{"access_until": "2001-01-01"}, http.StatusUnprocessableEntity); c != "validation.access.expiry_past" {
		t.Fatalf("scadenza passata: %s", c)
	}
	errCode(t, e.admin, "PUT", "/api/v1/admin/members/"+e.admin.member+"/expiry", map[string]any{"access_until": domani}, http.StatusConflict)

	// L'unico amministratore non può avere un ruolo che scade.
	adminAsg := roleAssignment(e.memberDetail(e.admin.member), adminRole)
	if c := errCode(t, e.admin, "PUT", "/api/v1/admin/role-assignments/"+adminAsg+"/expiry", map[string]any{"expires_at": domani}, http.StatusConflict); c != "admin.no_lasting_admin" {
		t.Fatalf("ultimo amministratore senza scadenza: %s", c)
	}

	// Ruolo e gruppo con scadenza; un gruppo governato dall'IdP no.
	asg := roleAssignment(e.memberDetail(gina.member), editor)
	e.admin.do("PUT", "/api/v1/admin/role-assignments/"+asg+"/expiry", map[string]any{"expires_at": domani}, http.StatusNoContent)
	g := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Consulenti"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/groups/"+g+"/members", map[string]any{"member_id": gina.member}, http.StatusNoContent)
	e.admin.do("PUT", "/api/v1/admin/groups/"+g+"/members/"+gina.member+"/expiry", map[string]any{"expires_at": time.Now().AddDate(0, 0, 3).Format(time.DateOnly)}, http.StatusNoContent)
	gIdP := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Dall'IdP"}, http.StatusCreated)["id"].(string)
	idg := e.admin.do("POST", "/api/v1/admin/idp/groups", map[string]any{"external_id": "idp-ext", "display_name": "Esterni IdP"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/idp/mappings", map[string]any{"idp_group_id": idg, "group_id": gIdP}, http.StatusCreated)
	e.owner(`insert into group_members (tenant_id, group_id, member_id) values ($1, $2, $3)`, e.ten.TenantID, gIdP, gina.member)
	if c := errCode(t, e.admin, "PUT", "/api/v1/admin/groups/"+gIdP+"/members/"+gina.member+"/expiry", map[string]any{"expires_at": domani}, http.StatusConflict); c != "group.idp_managed" {
		t.Fatalf("scadenza in un gruppo dell'IdP: %s", c)
	}
	exp := cList(e.admin.do("GET", "/api/v1/admin/expiring?days=30", nil, http.StatusOK)["items"])
	if len(exp) != 3 {
		t.Fatalf("in scadenza: %s", jsonString(exp))
	}

	// Il giro avvisa una volta chi ha impostato la scadenza e la persona.
	e.run()
	e.run()
	n := 0
	for _, it := range gina.notes() {
		if it["kind"] == "access" {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("promemoria delle scadenze a gina: %d", n)
	}

	// Il tempo passa: ruolo e gruppo scaduti si tolgono, con l'audit; il membro scaduto non entra.
	e.owner(`update role_assignments set expires_at = now() - interval '1 minute' where id = $1`, asg)
	e.owner(`update group_members set expires_at = now() - interval '1 minute' where tenant_id = $1 and group_id = $2`, e.ten.TenantID, g)
	e.run()
	m := e.memberDetail(gina.member)
	if roleAssignment(m, editor) != "" {
		t.Fatalf("ruolo scaduto ancora presente: %v", m["roles"])
	}
	for _, x := range cList(m["groups"]) {
		if cObj(x)["id"] == g {
			t.Fatalf("appartenenza scaduta ancora presente")
		}
	}
	expired := 0
	for _, it := range cList(e.admin.do("GET", "/api/v1/audit?limit=200", nil, http.StatusOK)["items"]) {
		if cObj(it)["action"] == "access.expired" {
			expired++
		}
	}
	if expired != 2 {
		t.Fatalf("audit delle scadenze: %d", expired)
	}
	e.owner(`update members set access_until = now() - interval '1 minute' where id = $1`, gina.member)
	gina.do("GET", "/api/v1/access-reviews/mine", nil, http.StatusForbidden)
}

func TestRevisioneAccessiRegia(t *testing.T) {
	e := newAccEnv(t)
	ciso := e.createMember("ciso", "access_manager")
	lead := e.createMember("lead", "editor")
	gina := e.createMember("gina", "editor")
	view := e.createMember("vista", "viewer")
	esterno := e.createMember("esterno")
	adminRole := e.roleID("tenant_admin")

	fornitori := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Fornitori"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/groups/"+fornitori+"/members", map[string]any{"member_id": gina.member}, http.StatusNoContent)
	gIdP := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Dipendenti"}, http.StatusCreated)["id"].(string)
	idg := e.admin.do("POST", "/api/v1/admin/idp/groups", map[string]any{"external_id": "staff", "display_name": "Staff"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/idp/mappings", map[string]any{"idp_group_id": idg, "group_id": gIdP}, http.StatusCreated)
	e.owner(`insert into group_members (tenant_id, group_id, member_id) values ($1, $2, $3)`, e.ten.TenantID, gIdP, view.member)

	// Solo chi gestisce le revisioni crea le campagne.
	lead.do("POST", "/api/v1/access-reviews", map[string]any{"kind": "regia", "title": "No"}, http.StatusForbidden)
	c := ciso.do("POST", "/api/v1/access-reviews", map[string]any{"kind": "regia", "title": "Revisione semestrale",
		"due_on": time.Now().AddDate(0, 0, 14).Format(time.DateOnly), "default_reviewer_id": lead.member,
		"reviewers": map[string]string{"group:" + fornitori: lead.member}}, http.StatusCreated)
	ref := fmt.Sprint(c["number"])
	if c["status"] != "draft" {
		t.Fatalf("bozza: %v", c["status"])
	}
	lead.do("GET", "/api/v1/access-reviews/"+ref, nil, http.StatusNotFound)
	c = ciso.do("POST", "/api/v1/access-reviews/"+ref+"/launch", nil, http.StatusOK)
	if c["status"] != "open" || cObj(c["counts"])["total"].(float64) < 8 {
		t.Fatalf("lancio: %s", jsonString(c))
	}
	view.do("GET", "/api/v1/access-reviews/"+ref, nil, http.StatusNotFound)

	all := itemsOf(ciso, ref, "")
	// Nessuno rivede sé stesso: il ruolo del revisore predefinito va a chi ha lanciato.
	if it := findItem(all, "role", "Lead", "Editor"); it == nil || cObj(it["reviewer"])["id"] != ciso.member {
		t.Fatalf("voce del revisore: %v", it)
	}
	if it := findItem(all, "membership", "Esterno", ""); it == nil {
		t.Fatalf("l'esterno non è nella campagna: %s", jsonString(all))
	}
	if it := findItem(all, "group", "Vista", "Dipendenti"); it == nil || cObj(it["snapshot"])["idp_managed"] != true {
		t.Fatalf("gruppo dell'IdP: %v", it)
	}
	mine := itemsOf(lead, ref, "")
	for _, it := range mine {
		if cObj(it["reviewer"])["id"] != lead.member {
			t.Fatalf("il revisore vede solo le sue voci: %v", it)
		}
	}
	if n := len(cList(lead.do("GET", "/api/v1/access-reviews/mine", nil, http.StatusOK)["items"])); n != len(mine) {
		t.Fatalf("le mie revisioni: %d contro %d", n, len(mine))
	}
	foundAssigned := false
	for _, n := range lead.notes() {
		if n["kind"] == "access" && cObj(n["payload"])["event"] == "review_assigned" {
			foundAssigned = true
		}
	}
	if !foundAssigned {
		t.Fatal("il revisore non è stato avvisato")
	}

	decide := func(u *user, it map[string]any, decision, note string, want int) map[string]any {
		return u.do("POST", "/api/v1/access-reviews/"+ref+"/decide", map[string]any{"ids": []string{it["id"].(string)}, "decision": decision, "note": note}, want)
	}
	// La revoca vuole la nota; chi ha i permessi la applica subito.
	ginaEditor := findItem(all, "role", "Gina", "Editor")
	decide(lead, ginaEditor, "revoke", "", http.StatusUnprocessableEntity)
	if r := decide(lead, ginaEditor, "revoke", "non lavora più sui progetti", http.StatusOK); cObj(r["outcomes"])["applied"] != 1.0 {
		t.Fatalf("revoca applicata: %v", r)
	}
	if roleAssignment(e.memberDetail(gina.member), e.roleID("editor")) != "" {
		t.Fatal("il ruolo revocato è ancora lì")
	}
	// Il ruolo di amministratore: il revisore non lo potrebbe dare, la revoca resta da applicare.
	adminItem := findItem(all, "role", "Amministratrice", "")
	if adminItem == nil {
		t.Fatalf("voce dell'amministratrice: %s", jsonString(all))
	}
	if r := decide(lead, adminItem, "revoke", "prova", http.StatusOK); cObj(r["outcomes"])["to_apply"] != 1.0 {
		t.Fatalf("revoca senza permessi: %v", r)
	}
	if roleAssignment(e.memberDetail(e.admin.member), adminRole) == "" {
		t.Fatal("il revisore ha tolto un ruolo che non ha")
	}
	ciso.do("POST", "/api/v1/access-reviews/"+ref+"/apply", map[string]any{"ids": []string{adminItem["id"].(string)}}, http.StatusOK)
	if roleAssignment(e.memberDetail(e.admin.member), adminRole) == "" {
		t.Fatal("chi gestisce senza essere amministratore ha tolto l'amministratore")
	}
	decide(lead, adminItem, "keep", "", http.StatusOK) // ci ripensa: si può finché la revoca non ha effetto
	// Nessuno decide sui propri accessi.
	decide(ciso, findItem(all, "role", "Ciso", ""), "keep", "", http.StatusUnprocessableEntity)
	// L'esterno revocato è sospeso (sospensione unica, fonte admin).
	decide(lead, findItem(all, "membership", "Esterno", ""), "revoke", "contratto finito", http.StatusOK)
	if m := e.memberDetail(esterno.member); m["status"] != "suspended" || m["suspended_source"] != "admin" {
		t.Fatalf("esterno revocato: %v %v", m["status"], m["suspended_source"])
	}
	// Gruppo dell'IdP: segnalazione, che si chiude quando l'IdP toglie la persona.
	idpItem := findItem(all, "group", "Vista", "Dipendenti")
	if r := decide(lead, idpItem, "revoke", "non è più nel reparto", http.StatusOK); cObj(r["outcomes"])["idp_todo"] != 1.0 {
		t.Fatalf("revoca su gruppo dell'IdP: %v", r)
	}
	e.run()
	if it := findItem(itemsOf(ciso, ref, "?outcome=open"), "group", "Vista", "Dipendenti"); it == nil {
		t.Fatal("la segnalazione all'IdP si è chiusa da sola")
	}
	e.owner(`delete from group_members where tenant_id = $1 and group_id = $2 and member_id = $3`, e.ten.TenantID, gIdP, view.member)
	e.run()
	if it := findItem(itemsOf(ciso, ref, ""), "group", "Vista", "Dipendenti"); it["outcome"] != "idp_done" {
		t.Fatalf("segnalazione verificata: %v", it["outcome"])
	}

	// Promemoria: dopo i giorni scelti il revisore riceve un sollecito.
	e.owner(`update access_review_items set reminded_at = now() - interval '8 days' where tenant_id = $1`, e.ten.TenantID)
	e.run()
	rem := 0
	for _, n := range lead.notes() {
		if n["kind"] == "access" && cObj(n["payload"])["event"] == "review_reminder" {
			rem++
		}
	}
	if rem != 1 {
		t.Fatalf("promemoria al revisore: %d", rem)
	}

	// Chiusura: le voci non decise si mantengono, l'evidenza va alla conformità.
	c = ciso.do("POST", "/api/v1/access-reviews/"+ref+"/close", nil, http.StatusOK)
	ev := cList(c["evidence"])
	if c["status"] != "closed" || cObj(c["counts"])["pending"] != 0.0 || len(ev) != 1 {
		t.Fatalf("chiusura: %s", jsonString(c))
	}
	key := cObj(ev[0])["key"].(string)
	if el := e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK); !strings.Contains(jsonString(el), "Revisione semestrale") {
		t.Fatalf("evidenza: %s", jsonString(el))
	}
	decide(lead, ginaEditor, "keep", "", http.StatusUnprocessableEntity)
	status, hdr, body := ciso.get("/api/v1/access-reviews/" + ref + "/export.csv")
	if status != http.StatusOK || !strings.HasPrefix(hdr.Get("Content-Type"), "text/csv") || !strings.Contains(string(body), "non lavora più sui progetti") {
		t.Fatalf("esportazione: %d %s", status, body)
	}
	// L'auditor legge, ma non gestisce.
	aud := e.createMember("auditor", "auditor")
	aud.do("GET", "/api/v1/access-reviews/"+ref, nil, http.StatusOK)
	aud.do("POST", "/api/v1/access-reviews", map[string]any{"kind": "regia", "title": "No"}, http.StatusForbidden)
}

func uploadCSV(u *user, path, csv, mode string, want int) map[string]any {
	u.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "conti.csv")
	_, _ = io.WriteString(fw, csv)
	if mode != "" {
		_ = mw.WriteField("mode", mode)
	}
	_ = mw.Close()
	req, _ := http.NewRequest("POST", u.base+path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := u.c.Do(req)
	if err != nil {
		u.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		u.t.Fatalf("import: stato %d, atteso %d: %s", resp.StatusCode, want, raw)
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func TestRevisioneAccessiApplicazioni(t *testing.T) {
	e := newAccEnv(t)
	ciso := e.createMember("ciso", "access_manager")
	lead := e.createMember("lead", "editor")
	gina := e.createMember("gina", "editor")
	esterno := e.createMember("esterno")
	e.admin.do("POST", "/api/v1/admin/members/"+esterno.member+"/suspend", nil, http.StatusNoContent)

	e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Pagamenti", "lead_id": lead.member}, http.StatusCreated)
	if rep := e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;team\nPAY;Pagamenti online;Pagamenti\n"}, http.StatusOK); rep["created"].(float64) != 1 {
		t.Fatalf("catalogo: %v", rep)
	}
	apps := cList(ciso.do("GET", "/api/v1/access/applications", nil, http.StatusOK)["items"])
	if len(apps) != 1 || cObj(cObj(apps[0])["owner"])["id"] != lead.member {
		t.Fatalf("applicazioni: %s", jsonString(apps))
	}
	app := cObj(apps[0])["key"].(string)
	base := "/api/v1/access/applications/" + app

	// Import da CSV: un conto di una persona di Regia, uno di una persona sospesa, uno sconosciuto.
	lead.do("POST", base+"/accounts", map[string]any{"accounts": []any{}}, http.StatusForbidden)
	csv := "utente;email;nome;ruoli;privilegiato;ultimo_accesso\n" +
		"gina;" + e.email("gina") + ";Gina;operatore|admin;sì;2026-11-01\n" +
		"est;" + e.email("esterno") + ";Esterno;operatore;;\n" +
		"mrossi;mario@altrove.test;Mario Rossi;lettore;;\n"
	r := uploadCSV(ciso, base+"/accounts", csv, "", http.StatusOK)
	if r["added"] != 3.0 || r["unmatched"] != 1.0 {
		t.Fatalf("primo import: %v", r)
	}
	sum := cObj(cList(ciso.do("GET", "/api/v1/access/applications", nil, http.StatusOK)["items"])[0])
	if sum["accounts"] != 3.0 || sum["suspended"] != 1.0 || sum["privileged"] != 1.0 {
		t.Fatalf("riepilogo dei conti: %v", sum)
	}
	// L'owner vede i conti della sua applicazione.
	if v := lead.do("GET", base+"/accounts", nil, http.StatusOK); len(cList(v["accounts"])) != 3 {
		t.Fatalf("conti per l'owner: %v", v)
	}
	gina.do("GET", base+"/accounts", nil, http.StatusNotFound)

	c := ciso.do("POST", "/api/v1/access-reviews", map[string]any{"kind": "applications", "title": "Accessi a Pagamenti",
		"scope": map[string]any{"applications": []string{app}}, "undecided": "revoke"}, http.StatusCreated)
	ref := fmt.Sprint(c["number"])
	c = ciso.do("POST", "/api/v1/access-reviews/"+ref+"/launch", nil, http.StatusOK)
	if cObj(c["counts"])["total"] != 4.0 {
		t.Fatalf("voci: %s", jsonString(c["counts"]))
	}
	items := itemsOf(lead, ref, "")
	if len(items) != 4 {
		t.Fatalf("all'owner tutte le voci: %d", len(items))
	}
	adminRole := findItem(items, "app_role", "Gina", "Pagamenti online · admin")
	if adminRole == nil || cObj(adminRole["snapshot"])["privileged"] != true {
		t.Fatalf("voce privilegiata: %s", jsonString(items))
	}
	lead.do("POST", "/api/v1/access-reviews/"+ref+"/decide", map[string]any{"ids": []string{adminRole["id"].(string)}, "decision": "revoke", "note": "basta operatore"}, http.StatusOK)
	keep := []string{findItem(items, "app_role", "Gina", "Pagamenti online · operatore")["id"].(string)}
	lead.do("POST", "/api/v1/access-reviews/"+ref+"/decide", map[string]any{"ids": keep, "decision": "keep"}, http.StatusOK)
	// Chiusura con «revoca»: le voci non decise diventano richieste all'applicazione.
	c = ciso.do("POST", "/api/v1/access-reviews/"+ref+"/close", nil, http.StatusOK)
	if cObj(c["counts"])["app_requested"] != 3.0 || len(cList(c["evidence"])) != 1 || cObj(cList(c["evidence"])[0])["application"] != app {
		t.Fatalf("chiusura: %s", jsonString(c))
	}

	// Il secondo import (dall'API, JSON) verifica le revoche eseguite nell'applicazione.
	r = ciso.do("POST", base+"/accounts", map[string]any{"accounts": []map[string]any{
		{"account": "gina", "email": e.email("gina"), "name": "Gina", "roles": []string{"operatore"}},
		{"account": "est", "email": e.email("esterno"), "name": "Esterno", "roles": []string{"operatore"}},
	}}, http.StatusOK)
	if r["removed"] != 1.0 || r["verified"] != 2.0 || r["changed"] != 1.0 {
		t.Fatalf("secondo import: %v", r)
	}
	left := itemsOf(ciso, ref, "?outcome=app_requested")
	if len(left) != 1 || left[0]["subject"] != "Esterno" {
		t.Fatalf("revoche ancora da eseguire: %s", jsonString(left))
	}
	ciso.do("POST", "/api/v1/access-reviews/"+ref+"/resolve", map[string]any{"ids": []string{left[0]["id"].(string)}}, http.StatusUnprocessableEntity)
	ciso.do("POST", "/api/v1/access-reviews/"+ref+"/resolve", map[string]any{"ids": []string{left[0]["id"].(string)}, "note": "tolto a mano, ticket 42"}, http.StatusOK)

	events := map[string]int{}
	for _, ev := range cList(ciso.do("GET", base+"/history", nil, http.StatusOK)["items"]) {
		events[cObj(ev)["event"].(string)]++
	}
	if events["added"] != 3 || events["removed"] != 1 || events["roles_removed"] != 1 || events["revoke_requested"] != 3 ||
		events["revoke_verified"] != 2 || events["revoke_done"] != 1 {
		t.Fatalf("storico: %v", events)
	}
	// Un import completo vuoto non svuota l'applicazione.
	ciso.do("POST", base+"/accounts", map[string]any{"accounts": []any{}}, http.StatusUnprocessableEntity)
}
