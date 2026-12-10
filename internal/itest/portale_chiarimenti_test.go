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
	"regia/internal/modules/demand"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Verifica di usabilità, portale del richiedente: chiarimenti chiesti da chi segue la richiesta (C11, C12), risposta
// al rimando in bozza (C13), correzione dopo l'invio (C15), sponsor che vede la richiesta (B10), date dei passi (B7)
// e che cosa serve da chi guarda (B1).
func TestPortaleChiarimenti(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("chi-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Chiarimenti", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"req":   {MemberType: "requester", Roles: []string{"requester"}, Name: "Rita Richiedente"},
		"altro": {MemberType: "requester", Roles: []string{"requester"}, Name: "Aldo Altro"},
		"spons": {MemberType: "requester", Roles: []string{"requester"}, Name: "Sara Sponsor"},
		"dm":    {Roles: []string{"editor"}, Groups: []string{"Demand management"}, Name: "Dario Demand"},
	} {
		in.TenantSlug, in.Email, in.Password = slug, name+"@"+slug+".test", testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	rep := report.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Report: rep,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	req := login(t, srv.URL, "req@"+slug+".test", testPassword)
	altro := login(t, srv.URL, "altro@"+slug+".test", testPassword)
	spons := login(t, srv.URL, "spons@"+slug+".test", testPassword)
	man := login(t, srv.URL, "dm@"+slug+".test", testPassword)

	submit := func(title string) (string, string) {
		t.Helper()
		dr := req.do("POST", "/api/v1/portal/drafts", map[string]any{"entry": "business_request", "title": title, "data": map[string]any{"description": "Serve."}}, http.StatusCreated)
		el := req.do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusCreated)
		return el["id"].(string), el["key"].(string)
	}
	portalReq := func(u *user, key string) map[string]any {
		t.Helper()
		return u.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusOK)
	}
	notified := func(u *user, event string) bool {
		for _, n := range list(u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
			if obj(obj(n)["payload"])["event"] == event {
				return true
			}
		}
		return false
	}
	home := func(u *user, key string) map[string]any {
		t.Helper()
		for _, r := range list(u.do("GET", "/api/v1/portal", nil, http.StatusOK)["requests"]) {
			if obj(r)["key"] == key {
				return obj(r)
			}
		}
		return nil
	}

	// --- C15: inviata, il blocco «richiedente» dell'organizzazione tiene: dal modulo non si corregge, si segnala ---
	id, key := submit("Cruscotto vendite")
	pr := portalReq(req, key)
	if pr["edit"] != nil || pr["withdraw"] == nil {
		t.Fatalf("inviata con il blocco del richiedente: niente modulo, ma «Non mi serve più» sì: %v", pr["edit"])
	}
	req.do("PUT", "/api/v1/portal/requests/"+key, map[string]any{"title": "Cruscotto 2", "data": map[string]any{}, "version": 1}, http.StatusUnprocessableEntity)
	// B7: i passi fatti hanno la data, quello corrente da quando c'è. B1: cosa serve da lui.
	path := list(pr["path"])
	if obj(path[0])["state"] != "done" || obj(path[0])["at"] == nil || obj(path[1])["state"] != "current" || obj(path[1])["at"] == nil {
		t.Fatalf("date dei passi: %v", path)
	}
	if pr["next_ask"] == "" || pr["next_ask"] == nil {
		t.Fatalf("cosa serve da te: %v", pr["next_ask"])
	}
	if strings.Contains(pr["text"].(string), "Potremmo chiederti") {
		t.Fatalf("la fase non deve promettere chiarimenti senza dire dove: %v", pr["text"])
	}
	// B10: lo sponsor la legge dal portale, ne ha il ruolo accanto, non può agire.
	man.do("PUT", "/api/v1/elements/"+id+"/stakeholders/sponsor", map[string]any{"reason": "prova", "member_id": spons.member}, http.StatusOK)
	if r := home(spons, key); r == nil || r["role"] == "" || r["role"] == nil {
		t.Fatalf("le richieste dello sponsor comprendono questa, con il ruolo: %v", r)
	}
	sp := portalReq(spons, key)
	if sp["my_role"] == nil || sp["edit"] != nil || len(list(sp["actions"])) != 0 || sp["withdraw"] != nil || sp["can_answer"] != false {
		t.Fatalf("lo sponsor la legge soltanto: %v", sp)
	}
	spons.do("PUT", "/api/v1/portal/requests/"+key, map[string]any{"title": "x", "data": map[string]any{}, "version": 1}, http.StatusNotFound)
	if r := home(req, key); r == nil || r["role"] != nil {
		t.Fatalf("il richiedente non ha un ruolo accanto: %v", r)
	}
	// Chi non c'entra non la apre.
	altro.doRaw("GET", "/api/v1/portal/requests/"+key, nil).expect(t, http.StatusNotFound)

	// --- C11: il demand manager chiede un chiarimento, in Triage e anche in Valutazione ------------------
	man.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	ask := "/api/v1/portal/requests/" + key + "/clarifications"
	if v := req.do("GET", ask, nil, http.StatusOK); v["can_ask"] != false {
		t.Fatalf("il richiedente non fa domande a se stesso: %v", v)
	}
	req.doRaw("POST", ask, map[string]any{"question": "Provo."}).expect(t, http.StatusForbidden)
	man.do("POST", ask, map[string]any{"question": "  "}, http.StatusUnprocessableEntity)
	q1 := man.do("POST", ask, map[string]any{"question": "Quante persone useranno il cruscotto?"}, http.StatusCreated)
	if q1["asked_by"] != "Dario Demand" || q1["kind"] != "ask" {
		t.Fatalf("domanda: %v", q1)
	}
	man.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Valutazione"}, http.StatusOK)
	man.do("POST", ask, map[string]any{"question": "E da quale data?"}, http.StatusCreated) // in Valutazione, non solo «Rimanda indietro»
	// C12: la home la mette in evidenza e la pagina ha la domanda, con chi può rispondere.
	if r := home(req, key); r == nil || r["asked"] != true {
		t.Fatalf("la home segnala la domanda: %v", r)
	}
	pr = portalReq(req, key)
	if pr["can_answer"] != true || len(list(pr["clarifications"])) != 2 {
		t.Fatalf("domande sulla pagina: %v", pr["clarifications"])
	}
	if !notified(req, "clarify_asked") {
		t.Fatal("il richiedente non è avvisato della domanda")
	}
	ans := "/api/v1/portal/clarifications/" + q1["id"].(string) + "/answer"
	altro.doRaw("POST", ans, map[string]any{"answer": "Io."}).expect(t, http.StatusNotFound)
	spons.doRaw("POST", ans, map[string]any{"answer": "Io."}).expect(t, http.StatusForbidden)
	req.do("POST", ans, map[string]any{"answer": " "}, http.StatusUnprocessableEntity)
	a := req.do("POST", ans, map[string]any{"answer": "Circa 40 persone."}, http.StatusOK)
	if a["answer"] != "Circa 40 persone." || a["answered_by"] != "Rita Richiedente" {
		t.Fatalf("risposta: %v", a)
	}
	req.do("POST", ans, map[string]any{"answer": "Due volte."}, http.StatusUnprocessableEntity)
	if !notified(man, "clarify_answered") {
		t.Fatal("chi ha chiesto non è avvisato della risposta")
	}
	if v := man.do("GET", ask, nil, http.StatusOK); v["can_ask"] != true || len(list(v["items"])) != 2 || obj(list(v["items"])[0])["answer"] != "Circa 40 persone." {
		t.Fatalf("elenco di chi segue: %v", v)
	}
	// L'amministratore chiede d'ufficio; la richiesta chiusa non ammette più domande.
	admin.do("POST", ask, map[string]any{"question": "Domanda dell'amministrazione."}, http.StatusCreated)

	// --- C13: rimandata in bozza con una domanda, si risponde per reinviare; resta tutto -------------------
	id, key = submit("Registro firme")
	man.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	man.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Bozza", "comment": "Manca il budget stimato."}, http.StatusOK)
	pr = portalReq(req, key)
	if obj(pr["returned"])["kind"] != "back" {
		t.Fatalf("rimandata: %v", pr["returned"])
	}
	ra := "/api/v1/portal/requests/" + key + "/return-answer"
	req.do("POST", ra, map[string]any{"answer": "  "}, http.StatusUnprocessableEntity)
	altro.doRaw("POST", ra, map[string]any{"answer": "Io."}).expect(t, http.StatusNotFound)
	rr := req.do("POST", ra, map[string]any{"answer": "Budget: 20.000 euro."}, http.StatusCreated)
	if rr["kind"] != "return" || rr["question"] != "Manca il budget stimato." || rr["answer"] != "Budget: 20.000 euro." || rr["asked_by"] != "Dario Demand" {
		t.Fatalf("risposta al rimando: %v", rr)
	}
	req.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	pr = portalReq(req, key)
	if pr["returned"] != nil {
		t.Fatalf("reinviata: il riquadro del rimando non c'è più: %v", pr["returned"])
	}
	found := false
	for _, c := range list(pr["clarifications"]) {
		if obj(c)["kind"] == "return" && obj(c)["answer"] == "Budget: 20.000 euro." {
			found = true
		}
	}
	if !found {
		t.Fatalf("domanda e risposta del rimando restano: %v", pr["clarifications"])
	}
	if !notified(man, "return_answered") {
		t.Fatal("chi ha rimandato la richiesta non è avvisato della risposta")
	}
	// Senza un rimando non c'è niente a cui rispondere.
	man.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	req.do("POST", ra, map[string]any{"answer": "Di nuovo."}, http.StatusUnprocessableEntity)
}
