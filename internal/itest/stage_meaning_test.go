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

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Significato della fase (mossa 1): un'organizzazione che ribattezza «Pianificazione» in «In portafoglio»
// e lo dichiara (meaning: approvata) vede la richiesta approvata come prima, e il progetto nascere
// senza l'errore request_not_approved; due fasi del percorso con lo stesso significato si rifiutano
// alla pubblicazione.
func TestSignificatoFase(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("sig-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, projects.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Significato", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "sponsor@" + slug + ".test", Name: "Sponsor",
		Password: testPassword, Roles: []string{"editor"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	sponsor := login(t, srv.URL, "sponsor@"+slug+".test", testPassword)

	const proc = "/api/v1/processes/demand_standard"
	// Il processo con «Pianificazione» ribattezzata «In portafoglio» (con il significato dichiarato) in ogni
	// punto in cui è citata, compreso l'esito «approvato» della politica di approvazione.
	cur, err := json.Marshal(admin.do("GET", proc, nil, http.StatusOK)["current"])
	if err != nil {
		t.Fatal(err)
	}
	var def map[string]any
	if err := json.Unmarshal([]byte(strings.ReplaceAll(string(cur), `"Pianificazione"`, `"In portafoglio"`)), &def); err != nil {
		t.Fatal(err)
	}
	named := func(def map[string]any, name string) map[string]any {
		for _, p := range def["phases"].([]any) {
			if m := p.(map[string]any); m["name"] == name {
				return m
			}
		}
		t.Fatalf("la fase %q non c'è", name)
		return nil
	}
	named(def, "In portafoglio")["meaning"] = engine.MeaningApprovata

	// Due fasi del percorso con lo stesso significato: rifiutato alla pubblicazione.
	bad, _ := json.Marshal(def)
	var dup map[string]any
	_ = json.Unmarshal(bad, &dup)
	named(dup, "Approvazione")["meaning"] = engine.MeaningApprovata
	admin.do("PUT", proc+"/draft", map[string]any{"definition": dup, "notes": "doppio significato"}, http.StatusOK)
	if r := admin.do("POST", proc+"/publish", map[string]any{"notes": "doppio significato"}, http.StatusUnprocessableEntity); r == nil {
		t.Fatal("pubblicazione con due fasi dello stesso significato")
	}
	// Un significato fuori dal vocabolario è rifiutato.
	var out map[string]any
	_ = json.Unmarshal(bad, &out)
	named(out, "Approvazione")["meaning"] = "inventato"
	admin.do("PUT", proc+"/draft", map[string]any{"definition": out, "notes": "fuori vocabolario"}, http.StatusOK)
	admin.do("POST", proc+"/publish", map[string]any{"notes": "fuori vocabolario"}, http.StatusUnprocessableEntity)

	// Il processo giusto si pubblica; la politica di approvazione segue il nuovo nome.
	admin.do("PUT", proc+"/draft", map[string]any{"definition": def, "notes": "In portafoglio"}, http.StatusOK)
	admin.do("POST", proc+"/publish", map[string]any{"notes": "In portafoglio"}, http.StatusOK)
	if _, err := d.Owner.Exec(ctx, `update approval_policies set rules = jsonb_set(rules, '{outcomes,approve}', '"In portafoglio"')
		where tenant_id = (select id from tenants where slug = $1) and rules->'outcomes'->>'approve' = 'Pianificazione'`, slug); err != nil {
		t.Fatal(err)
	}

	br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Fase ribattezzata", "sponsor_id": sponsor.member,
		"regulatory_deadline": "2027-06-30", "estimate_high_cents": 1000000}, http.StatusCreated)
	reqKey := br["key"].(string)
	admin.do("POST", "/api/v1/demand/requests/"+reqKey+"/project", nil, http.StatusUnprocessableEntity)
	budgetApprovato(t, br["id"].(string))
	for _, to := range []string{"Inviata", "Triage", "Valutazione", "Prioritizzazione", "Approvazione"} {
		admin.do("POST", "/api/v1/elements/"+br["id"].(string)+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	inbox := sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any)
	if len(inbox) != 1 {
		t.Fatalf("inbox dello sponsor: %v", inbox)
	}
	sponsor.do("POST", "/api/v1/approvals/steps/"+inbox[0].(map[string]any)["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	if s := state(t, admin, reqKey); s != "In portafoglio" {
		t.Fatalf("stato della richiesta: %s", s)
	}
	got := admin.do("GET", "/api/v1/demand/requests/"+reqKey+"/project", nil, http.StatusOK)
	if got["approved"] != true || got["project"] == nil {
		t.Fatalf("la richiesta in «In portafoglio» non risulta approvata: %v", got)
	}

	// Senza l'esito «approvato» nella politica vale il significato: un'altra richiesta, portata a mano
	// nella fase con il significato «approvata», risulta approvata.
	if _, err := d.Owner.Exec(ctx, `update approval_policies set rules = rules #- '{outcomes,approve}'
		where tenant_id = (select id from tenants where slug = $1)`, slug); err != nil {
		t.Fatal(err)
	}
	b2 := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Solo significato"}, http.StatusCreated)
	k2 := b2["key"].(string)
	if g := admin.do("GET", "/api/v1/demand/requests/"+k2+"/project", nil, http.StatusOK); g["approved"] != false {
		t.Fatalf("richiesta in bozza approvata: %v", g)
	}
	if _, err := d.Owner.Exec(ctx, `update elements set state_id = (select o.id from options o where o.tenant_id = elements.tenant_id and o.name = 'In portafoglio' limit 1)
		where id::text = $1`, b2["id"]); err != nil {
		t.Fatal(err)
	}
	if g := admin.do("GET", "/api/v1/demand/requests/"+k2+"/project", nil, http.StatusOK); g["approved"] != true {
		t.Fatalf("la fase con significato «approvata» non vale come approvata: %v", g)
	}
}
