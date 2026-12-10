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
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Portale, ritocchi della verifica di usabilità (C7, C9, B4): chi la segue senza l'amministratore, «Sollecita» al
// massimo una volta al giorno, i campi interni che il richiedente non vede, il prossimo passo con le etichette del portale.
func TestPortaleSollecitaECampiInterni(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("prs-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Sollecito", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"req":  {MemberType: "requester", Roles: []string{"requester"}, Name: "Rita Richiedente"},
		"dm":   {Roles: []string{"editor"}, Groups: []string{"Demand management"}, Name: "Dario Demand"},
		"solo": {MemberType: "requester", Roles: []string{"requester"}, Name: "Sara Solo"},
	} {
		in.TenantSlug, in.Email, in.Password = slug, name+"@"+slug+".test", testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	// L'amministratore sta nel gruppo che segue le richieste.
	if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into group_members (tenant_id, group_id, member_id)
			select app_tenant(), g.id, m.id from groups g, members m where g.name = 'Demand management' and lower(m.email) = $1 on conflict do nothing`,
			"admin@"+slug+".test")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Report: report.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	req := login(t, srv.URL, "req@"+slug+".test", testPassword)
	solo := login(t, srv.URL, "solo@"+slug+".test", testPassword)
	dm := login(t, srv.URL, "dm@"+slug+".test", testPassword)

	dr := req.do("POST", "/api/v1/portal/drafts", map[string]any{"entry": "business_request", "title": "Cruscotto vendite",
		"data": map[string]any{"description": "Serve un cruscotto.", "fields": map[string]any{"benefici_attesi": "Meno carta"}}}, http.StatusCreated)
	el := req.do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusCreated)
	id, key := el["id"].(string), el["key"].(string)
	portalReq := func(u *user) map[string]any {
		t.Helper()
		return u.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusOK)
	}

	// --- C7: tra le persone del gruppo non c'è l'amministratore; c'è «Sollecita» ----------------
	pr := portalReq(req)
	sawDemand := false
	for _, p := range list(pr["followed_by"]) {
		// Il gruppo PMO nasce con il solo amministratore: lì compare lui, piuttosto che nessuno.
		if obj(p)["group"] != true || obj(p)["name"] != "Demand management" {
			continue
		}
		sawDemand = true
		for _, c := range list(obj(p)["contacts"]) {
			if strings.HasPrefix(obj(c)["email"].(string), "admin@") {
				t.Fatalf("l'amministratore compare tra chi si può chiamare: %v", obj(p)["contacts"])
			}
		}
		if len(list(obj(p)["contacts"])) == 0 {
			t.Fatalf("il gruppo non ha nessuna persona da chiamare: %v", obj(p))
		}
	}
	if !sawDemand {
		t.Fatalf("manca il gruppo che segue la richiesta: %v", pr["followed_by"])
	}
	nudge := obj(pr["nudge"])
	if nudge == nil || nudge["last"] != nil || len(list(nudge["to"])) == 0 {
		t.Fatalf("«Sollecita» prima del primo sollecito: %v", pr["nudge"])
	}
	// Chi non l'ha aperta non sollecita; chi non la vede nemmeno.
	dm.do("POST", "/api/v1/portal/requests/"+key+"/nudge", map[string]any{"note": "x"}, http.StatusForbidden)
	solo.do("POST", "/api/v1/portal/requests/"+key+"/nudge", map[string]any{"note": "x"}, http.StatusNotFound)
	if pr := solo.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusNotFound); pr == nil {
		t.Fatal("un'altra persona non vede la richiesta")
	}
	req.do("POST", "/api/v1/portal/requests/"+key+"/nudge", map[string]any{"note": strings.Repeat("a", 1001)}, http.StatusUnprocessableEntity)
	req.do("POST", "/api/v1/portal/requests/"+key+"/nudge", map[string]any{"note": "Mi servirebbe entro fine mese."}, http.StatusOK)
	var got map[string]any
	for _, n := range dm.notes() {
		if p := obj(n["payload"]); n["kind"] == "referent" && p["event"] == "follow_nudge" {
			got = p
		}
	}
	if got == nil || got["quote"] != "Mi servirebbe entro fine mese." {
		t.Fatalf("avviso del sollecito a chi segue la richiesta: %v", dm.notes())
	}
	// Una volta al giorno: il secondo è rifiutato e la pagina dice quando è partito il primo.
	if c := req.do("POST", "/api/v1/portal/requests/"+key+"/nudge", map[string]any{}, http.StatusUnprocessableEntity)["code"]; c != "validation.report.nudge_recent" {
		t.Fatalf("secondo sollecito: %v", c)
	}
	if n := obj(portalReq(req)["nudge"]); n == nil || n["last"] == nil {
		t.Fatalf("«Sollecita» dopo il primo: %v", n)
	}
	// Passato un giorno si può di nuovo.
	if _, err := d.Owner.Exec(ctx, `update notifications set created_at = now() - interval '25 hours' where element_id = $1 and payload->>'event' = 'follow_nudge'`, id); err != nil {
		t.Fatal(err)
	}
	req.do("POST", "/api/v1/portal/requests/"+key+"/nudge", map[string]any{}, http.StatusOK)

	// --- C9: i campi scritti solo da chi lavora la richiesta non si vedono -----------------------
	data := func() map[string]string {
		out := map[string]string{}
		for _, v := range list(portalReq(req)["data"]) {
			out[obj(v)["label"].(string)] = obj(v)["value"].(string)
		}
		return out
	}
	if v := data(); v["Benefici attesi"] != "Meno carta" {
		t.Fatalf("il campo scritto dal richiedente si vede: %v", v)
	}
	ev := dm.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"].(map[string]any)
	dm.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": ev["version"], "fields": map[string]any{"benefici_attesi": "Meno carta e più velocità"}}, http.StatusOK)
	if v := data(); v["Benefici attesi"] == "" {
		t.Fatalf("un campo del richiedente, ritoccato da chi la segue, resta visibile: %v", v)
	}

	// --- B4: il prossimo passo chiama le fasi come la lista dei passi (appena inviata, la prossima è «Triage») ----
	if next, _ := portalReq(req)["next_step"].(string); !strings.Contains(next, "«Prima lettura»") || strings.Contains(next, "Triage") {
		t.Fatalf("prossimo passo con il nome interno della fase: %q", next)
	}
}

// C25: quando una richiesta di approvazione si chiude (qui ritirata), gli avvisi «Aspetta la tua decisione» diventano letti
// per tutti; l'avviso del ritiro resta da leggere.
func TestAvvisoDiFirmaSiChiudeConLaRichiesta(t *testing.T) {
	e := newOndataEnv(t, "avvisofirma")
	key, id := e.request("Portale fornitori", 4_000_000)
	budgetApprovato(t, id)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione", "comment": "pronta per lo sponsor"}, http.StatusOK)
	unread := func(u *user, event string) int {
		n := 0
		for _, it := range u.notes() {
			p, _ := it["payload"].(map[string]any)
			if ev, _ := p["event"].(string); it["kind"] == "approval" && ev == event && it["read_at"] == nil {
				n++
			}
		}
		return n
	}
	if unread(e.sponsor, "") == 0 {
		t.Fatal("lo sponsor non ha l'avviso di firma")
	}
	ar := e.approvals(e.dm, key)[0]
	e.pmo.do("POST", "/api/v1/approvals/requests/"+ar["id"].(string)+"/withdraw", map[string]any{"reason": "manca il budget approvato"}, http.StatusNoContent)
	if n := unread(e.sponsor, ""); n != 0 {
		t.Fatalf("dopo il ritiro l'avviso «aspetta la tua decisione» è ancora da leggere (%d)", n)
	}
	if n := unread(e.sponsor, "withdrawn"); n != 1 {
		t.Fatalf("l'avviso del ritiro deve restare da leggere: %d", n)
	}
}

// C31: il selettore dell'organizzazione dà, per le altre organizzazioni della persona, solo un numero (le notifiche da
// leggere sue) e nulla delle organizzazioni a cui non appartiene né delle notifiche di altri.
func TestSelettoreOrganizzazioneConNumero(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	base := strings.ReplaceAll("sel-"+time.Now().Format("150405.000"), ".", "")
	mail := func(n string) string { return n + "@" + base + ".test" }
	var tenants [3]string
	for i, sfx := range []string{"", "-b", "-c"} {
		ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: base + sfx, Name: "Org" + sfx, AdminEmail: mail("admin" + sfx),
			AdminPassword: testPassword, Provision: api.Provisioners()})
		if err != nil {
			t.Fatal(err)
		}
		tenants[i] = ten.TenantID
	}
	for _, m := range []tenant.MemberInput{
		{TenantSlug: base, Email: mail("doppio"), Name: "Doppio", Password: testPassword, Roles: []string{"editor"}},
		{TenantSlug: base + "-b", Email: mail("doppio"), Name: "Doppio", Roles: []string{"editor"}},
		{TenantSlug: base + "-b", Email: mail("collega"), Name: "Collega", Password: testPassword, Roles: []string{"editor"}},
		{TenantSlug: base + "-c", Email: mail("estraneo"), Name: "Estraneo", Password: testPassword, Roles: []string{"editor"}},
	} {
		if _, err := tenant.AddMember(ctx, d, m); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	doppio := login(t, srv.URL, mail("doppio"), testPassword)
	doppio.do("POST", "/api/v1/me/tenant", map[string]any{"tenant_id": tenants[0]}, http.StatusOK)
	items := doppio.do("GET", "/api/v1/me/da-fare-altrove", nil, http.StatusOK)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("solo l'altra organizzazione della persona: %v", items)
	}
	it := items[0].(map[string]any)
	if n, ok := it["total"].(float64); it["tenant_id"] != tenants[1] || !ok || n < 0 {
		t.Fatalf("numero nell'altra organizzazione: %v", it)
	}
	// Niente titoli né nomi: solo i due campi.
	if len(it) != 2 {
		t.Fatalf("la risposta dà più del numero: %v", it)
	}
	// Chi ha una sola organizzazione non vede nulla.
	if got := login(t, srv.URL, mail("estraneo"), testPassword).do("GET", "/api/v1/me/da-fare-altrove", nil, http.StatusOK)["items"].([]any); len(got) != 0 {
		t.Fatalf("chi ha una sola organizzazione: %v", got)
	}
}
