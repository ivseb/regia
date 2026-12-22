//go:build devtools

package itest

import (
	"context"
	"fmt"
	"log/slog"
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
	"regia/internal/modules/finance"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/projects"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

func TestDiscoveryIsolationAndPublication(t *testing.T) {
	e := newSGEnv(t, "discover")
	a := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	owner := e.member("anna", tenant.MemberInput{Roles: []string{"editor"}})
	reader := e.member("luca", tenant.MemberInput{Roles: []string{"viewer"}})
	stranger := e.member("ignoto", tenant.MemberInput{Roles: []string{"editor"}})
	const path = "/api/v1/discovery"
	set := func(on bool) {
		a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": on}}, 200)
	}
	post := func(u *user, url string, rev int, action string, body map[string]any, status int) map[string]any {
		if body == nil {
			body = map[string]any{}
		}
		body["action"] = action
		body["rev"] = rev
		body["tenant"] = e.tenantID
		return u.do("POST", url, body, status)
	}
	owner.do("GET", path, nil, 404)
	set(true)
	create := map[string]any{"title": "Visione riservata", "text": "Ridurre tempi e rilavorazioni"}
	post(owner, path, 0, "create", create, 403)
	post(a, path, 0, "grant", map[string]any{"member": owner.member}, 200)
	id := post(owner, path, 0, "create", create, 200)["id"].(string)
	url := path + "/" + id
	stranger.do("GET", url, nil, 404)
	a.do("GET", url, nil, 404)
	post(owner, url, 1, "invite", map[string]any{"member": reader.member, "access": "read", "reason": "Prova di accesso"}, 200)
	post(owner, url, 1, "archive", nil, 409)
	post(reader, url, 2, "seen", nil, 200)
	doc := map[string]any{"kind": "interview", "title": "Private 7171", "text": "Nota riservata A-3435", "private": true}
	source := post(owner, url, 2, "source", doc, 200)["id"].(string)
	if post(owner, url, 2, "source", doc, 200)["duplicate"] != true {
		t.Fatal("mancata deduplicazione")
	}
	post(reader, url, 2, "source", doc, 403)
	reader.do("GET", url+"/history/"+source, nil, 404)
	if reader.do("GET", url, nil, 200)["space"].(map[string]any)["unread"] != false || strings.Contains(reader.raw(url, 200), "7171") || strings.Contains(stranger.raw(path, 200), "Visione") {
		t.Fatal("fonte o titolo riservato")
	}
	draft := func(body map[string]any) map[string]any { return map[string]any{"kind": "candidate", "content": body} }
	post(owner, url, 2, "note", draft(map[string]any{"title": "Bozza", "body": "Una sintesi", "evidence": []string{source + ":1"}}), 403)
	// Le voci della forma precedente non si scrivono più.
	post(owner, url, 2, "note", map[string]any{"kind": "vision", "content": map[string]any{"title": "Vision", "body": "Una sintesi"}}, 422)
	share := map[string]any{"kind": "minutes", "title": "Verbale", "text": "Prova condivisa", "consent": true}
	pub := post(owner, url, 2, "source", share, 200)["id"].(string)
	reader.do("GET", url+"/history/"+pub, nil, 200)
	post(owner, url, 3, "note", draft(map[string]any{"title": "Bozza", "body": "Una sintesi", "confirmed": true, "evidence": []string{pub + ":1"}}), 200)
	ids := []string{}
	for i, key := range []string{"Correlazione CVE", "BR guidati"} {
		item := post(owner, url, 4+i, "note", map[string]any{"kind": "candidate", "content": map[string]any{"title": key, "body": "Pilota · " + key, "confirmed": true}}, 200)
		ids = append(ids, item["id"].(string))
	}
	batch := map[string]any{"selected": ids, "consent": true, "private": true}
	post(reader, url, 6, "publish", batch, 403)
	keys := post(owner, url, 6, "publish", batch, 200)["requests"].([]any)
	if len(keys) != 2 || keys[0] == keys[1] {
		t.Fatal(keys)
	}
	post(owner, url, 6, "publish", batch, 409)
	again := post(owner, url, 7, "publish", batch, 200)["requests"].([]any)
	if keys[0] != again[0] || keys[1] != again[1] {
		t.Fatal("pubblicazioni duplicate")
	}
	if strings.Contains(stranger.raw("/api/v1/elements/"+keys[0].(string), 404), "Pilota") {
		t.Fatal("richiesta esposta")
	}
	post(owner, url, 8, "revoke", map[string]any{"member": reader.member, "reason": "Prova di revoca"}, 200)
	reader.do("GET", url, nil, 404)
	reader.do("GET", url+"/history/"+pub, nil, 404)
	post(reader, url+"/assist", 9, "ask", map[string]any{"consent": true, "selected": []string{pub + ":1"}}, 404)
	post(a, url, 0, "override", map[string]any{"text": "Verifica accessi su richiesta del titolare"}, 200)
	a.do("GET", url+"/history/"+source, nil, 200)
	post(a, url, 9, "end_override", nil, 200)
	a.do("GET", url, nil, 404)
	set(false)
	owner.do("GET", url, nil, 404)
	set(true)
	rev := int(owner.do("GET", url, nil, 200)["space"].(map[string]any)["rev"].(float64))
	// Chi manda una bozza conferma proprio la versione che ha riletto: una diversa o non dichiarata non esce.
	item := post(owner, url, rev, "note", draft(map[string]any{"title": "Riletta", "body": "Prima stesura"}), 200)["id"].(string)
	one := func(version int) map[string]any {
		return map[string]any{"selected": []string{item}, "version": version, "consent": true, "private": true}
	}
	post(owner, url, rev+1, "publish", one(0), 409)
	post(owner, url, rev+1, "publish", one(2), 409)
	post(owner, url, rev+1, "publish", one(1), 200)
	records := owner.do("GET", url+"/history/"+item, nil, 200)["records"].([]any)
	if v := records[0].(map[string]any); len(records) != 2 || v["version"] != 2.0 || v["content"].(map[string]any)["confirmed"] != true {
		t.Fatalf("versione confermata all'invio: %v", records)
	}
}

func TestDiscoveryBranches(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("dspr-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, projects.Provision, knowledge.Provision, reviews.Provision, requirements.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Progetti", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ email, roles string }{{"sponsor", "editor"}, {"lead", "viewer"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: m.email + "@" + slug + ".test", Name: strings.ToUpper(m.email[:1]) + m.email[1:],
			Password: testPassword, Roles: strings.Split(m.roles, ",")}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Knowledge: knowledge.Register(eng, ap),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	sponsor := login(t, srv.URL, "sponsor@"+slug+".test", testPassword)

	const path = "/api/v1/discovery"
	admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": true}}, 200)
	post := func(url string, rev int, action string, body map[string]any, status int) map[string]any {
		t.Helper()
		body["action"] = action
		body["rev"] = rev
		body["tenant"] = ten.TenantID
		return admin.do("POST", url, body, status)
	}
	url := path + "/" + post(path, 0, "create", map[string]any{"title": "Industrializzazione", "text": "Ridurre i tempi di verifica"}, 200)["id"].(string)
	ids := []string{}
	for i, title := range []string{"Vulnerabilità", "Requisiti guidati"} {
		c := map[string]any{"title": title, "body": "Pilota per l'organizzazione", "confirmed": true, "requirements": []string{"Mostrare gli esiti al responsabile"}, "criteria": "Esito leggibile", "tasks": []map[string]any{{"title": "Verificare il flusso", "start": "2027-01-11", "end": "2027-01-15", "days": 3}}}
		ids = append(ids, post(url, i+1, "note", map[string]any{"kind": "candidate", "content": c}, 200)["id"].(string))
	}
	post(url, 3, "publish", map[string]any{"selected": ids, "consent": true}, 200)
	links := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, v := range admin.do("GET", url, nil, 200)["links"].([]any) {
			l := v.(map[string]any)
			out[l["id"].(string)] = l
		}
		return out
	}
	initial := links()
	lead := login(t, srv.URL, "lead@"+slug+".test", testPassword)
	for i, decision := range []string{"approved", "deferred"} {
		k := initial[ids[i]]["demand"].(string)
		id := admin.do("GET", "/api/v1/elements/"+k, nil, 200)["element"].(map[string]any)["id"].(string)
		admin.do("PUT", "/api/v1/elements/"+id+"/stakeholders/sponsor", map[string]any{"member_id": sponsor.member, "reason": "Nomina del referente"}, 200)
		if i == 0 {
			admin.do("PUT", "/api/v1/elements/"+id+"/confidential", map[string]any{"on": true}, 200)
			lead.do("GET", "/api/v1/elements/"+k, nil, 404)
		}
		admin.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"estimate_low_cents": 500000, "estimate_high_cents": 1000000}, 204)
		budgetApprovato(t, id)
		for _, to := range []string{"Inviata", "Triage", "Valutazione", "Prioritizzazione", "Approvazione"} {
			admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, 200)
		}
		inbox := sponsor.do("GET", "/api/v1/approvals/inbox", nil, 200)["items"].([]any)
		if len(inbox) != 1 {
			t.Fatal(inbox)
		}
		sponsor.do("POST", "/api/v1/approvals/steps/"+inbox[0].(map[string]any)["step_id"].(string)+"/decision", map[string]any{"decision": decision, "comment": "Verifica dei dati di progetto"}, 204)
	}
	now := links()
	a, b := now[ids[0]], now[ids[1]]
	if a["project"] == nil || a["decision"] != "approved" || b["decision"] != "deferred" || b["project"] != nil {
		t.Fatalf("Rami non distinti %v", now)
	}
	post(url, 4, "project", map[string]any{"id": ids[1], "version": 1, "consent": true}, 409)
	preview := post(url, 4, "preview", map[string]any{"id": ids[0], "version": 1}, 200)
	save := map[string]any{"id": ids[0], "version": 1, "project": a["project"], "consent": true, "mapping": map[string]string{"Verificare il flusso": "create"}, "text": "superata"}
	post(url, 4, "transfer", save, 409)
	save["text"] = preview["check"]
	post(url, 4, "transfer", save, 200)
	post(url, 5, "transfer", save, 409)
	if links()[ids[0]]["transferred"] != true {
		t.Fatal("manca trasferimento")
	}
	if a["confidential"] != true {
		t.Fatal("manca avviso di riservatezza")
	}
	public := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto condiviso", "template": "mixed"}, 201)
	admin.do("POST", "/api/v1/projects/"+public["key"].(string)+"/requests", map[string]any{"request": a["demand"]}, 422)
	project := a["project"].(string)
	plan := "/api/v1/projects/" + project + "/plan"
	items := admin.do("GET", plan, nil, 200)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("work package dopo il secondo consolidamento: %v", items)
	}
	wp := items[0].(map[string]any)["key"].(string)
	for _, key := range []string{project, wp} {
		lead.do("GET", "/api/v1/elements/"+key, nil, 404)
		conf := sponsor.do("GET", "/api/v1/elements/"+key, nil, 200)["confidential"].(map[string]any)
		if conf["root_key"] != a["demand"] || conf["inherited"] != true {
			t.Fatalf("%s non eredita la riservatezza del Demand: %v", key, conf)
		}
	}
	lead.do("GET", plan, nil, 404)
	post(url, 5, "note", map[string]any{"id": ids[1], "version": 1, "kind": "candidate", "content": map[string]any{"title": "Requisiti guidati", "body": "Pilota integrato", "confirmed": true}}, 200)
	post(url, 6, "publish", map[string]any{"selected": []string{ids[1]}, "consent": true}, 200)
	after := links()
	if after[ids[1]]["demand"] != b["demand"] || after[ids[1]]["version"] != float64(2) || after[ids[0]]["project"] != a["project"] {
		t.Fatal(after)
	}
}

// A reader can compare two workspaces only until access to the second is revoked.
// Even before revocation, source text and unconfirmed drafts stay local to it.
func TestDiscoveryContextRevocation(t *testing.T) {
	e := newSGEnv(t, "cross")
	admin := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	reader := e.member("editor", tenant.MemberInput{Roles: []string{"editor"}})
	admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": true}}, 200)
	provider := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Context test"}, 201)
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": provider["id"], "model": "fake-deep"}}, 200)
	const path = "/api/v1/discovery"
	post := func(u *user, url string, rev int, action string, body map[string]any, status int) map[string]any {
		body["action"] = action
		body["tenant"] = e.tenantID
		body["rev"] = rev
		return u.do("POST", url, body, status)
	}
	create := func(title string) string {
		return path + "/" + post(admin, path, 0, "create", map[string]any{"title": title, "text": "fatturazione elettronica"}, 200)["id"].(string)
	}
	one, two := create("Fatturazione"), create("Fatturazione accordi")
	grant := func(url string) {
		post(admin, url, 1, "invite", map[string]any{"member": reader.member, "access": "read", "reason": "Prova di accesso"}, 200)
	}
	grant(one)
	preview := func() map[string]any {
		return post(reader, one+"/assist", 2, "explore", map[string]any{"kind": "auto", "private": true}, 200)
	}
	if strings.Contains(fmt.Sprint(preview()), "accordi") {
		t.Fatal("uninvited discovery")
	}
	grant(two)
	post(admin, two, 2, "source", map[string]any{"kind": "note", "private": true, "title": "Hidden", "text": "fatturazione SEGRETO"}, 200)
	post(admin, two, 2, "topic", map[string]any{"notebook": map[string]any{"topic": map[string]any{"title": "Accordi", "known": "CONFERMATO", "state": "clear"}}}, 200)
	snapshot := preview()
	if out := fmt.Sprint(snapshot); !strings.Contains(out, "CONFERMATO") || strings.Contains(out, "SEGRETO") {
		t.Fatal(out)
	}
	run := map[string]any{"kind": "auto", "private": true, "consent": true, "mapping": map[string]string{"snapshot": snapshot["snapshot"].(string)}}
	post(reader, one+"/assist", 2, "vision", run, 200)
	post(reader, one+"/assist", 2, "explore", map[string]any{"kind": "auto", "private": true, "mapping": map[string]string{"repo": "@auto"}}, 403)
	post(admin, two, 3, "revoke", map[string]any{"member": reader.member, "reason": "Prova di revoca"}, 200)
	post(reader, one+"/assist", 2, "vision", run, 409)
	if out := fmt.Sprint(preview()); strings.Contains(out, "accordi") || strings.Contains(out, "CONFERMATO") {
		t.Fatal(out)
	}

	sponsor := e.member("sponsor", tenant.MemberInput{Roles: []string{"editor"}})
	request := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Fatturazione pagamenti", "sponsor_id": sponsor.member}, 201)
	url := "/api/v1/elements/" + request["id"].(string)
	admin.do("POST", url+"/transitions", map[string]any{"to": "Inviata"}, 200)
	before := preview()
	if !strings.Contains(fmt.Sprint(before), "Fatturazione pagamenti") {
		t.Fatal("missing visible demand", before)
	}
	run["mapping"] = map[string]string{"snapshot": before["snapshot"].(string)}
	admin.do("PUT", url+"/confidential", map[string]any{"on": true, "members": []string{admin.member}}, 200)
	post(reader, one+"/assist", 2, "vision", run, 409)
	if strings.Contains(fmt.Sprint(preview()), "Fatturazione pagamenti") {
		t.Fatal("restricted demand disclosed")
	}

	// Ciò che è chiaro in un'altra Discovery entra solo se tutte le persone di questo la possono già leggere.
	rev := func(url string) int {
		return int(admin.do("GET", url, nil, 200)["space"].(map[string]any)["rev"].(float64))
	}
	post(admin, two, rev(two), "invite", map[string]any{"member": reader.member, "access": "read", "reason": "Prova di accesso"}, 200)
	look := func() string {
		return fmt.Sprint(post(reader, one+"/assist", rev(one), "explore", map[string]any{"kind": "auto", "private": true}, 200))
	}
	if !strings.Contains(look(), "CONFERMATO") {
		t.Fatal("la Vision condivisa da tutti non entra nel contesto")
	}
	other := e.member("altro", tenant.MemberInput{Roles: []string{"editor"}})
	post(admin, one, rev(one), "invite", map[string]any{"member": other.member, "access": "read", "reason": "Prova di accesso"}, 200)
	if strings.Contains(look(), "CONFERMATO") {
		t.Fatal("la Vision di un Discovery che un membro non vede entra nella bozza comune")
	}
}

func TestDiscoveryWithoutCatalogCode(t *testing.T) {
	e := newTracEnv(t)
	admin := e.admin
	admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": true, "architecture": true}}, 200)
	provider := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Catalog test"}, 201)
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": provider["id"], "model": "fake-deep"}}, 200)
	const title = "Fatturazione elettronica"
	project := admin.do("POST", "/api/v1/projects", map[string]any{"title": title, "template": "mixed", "no_phases": true}, 201)
	// Riproduciamo anche un progetto storico senza riferimento leggibile.
	if _, err := testDB.Owner.Exec(t.Context(), "update elements set ref = null where tenant_id=$1 and id=$2", e.tenantID, project["id"]); err != nil {
		t.Fatal(err)
	}
	app := admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": title}, 201)
	const path = "/api/v1/discovery"
	space := admin.do("POST", path, map[string]any{"tenant": e.tenantID, "rev": 0, "action": "create", "title": title, "text": title}, 200)
	preview := admin.do("POST", path+"/"+space["id"].(string)+"/assist", map[string]any{
		"tenant": e.tenantID, "rev": 1, "action": "explore", "kind": "auto", "private": true,
	}, 200)
	apps := cList(cObj(preview["evidence"])["applications"])
	if len(apps) != 1 || cObj(apps[0])["code"] != app["key"] || cObj(apps[0])["app"] != title || preview["snapshot"] == nil {
		t.Fatal("manca il riscontro dal catalogo")
	}
}
