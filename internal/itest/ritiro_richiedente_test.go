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

// «Non mi serve più» (verifica di usabilità, C16): il richiedente ritira da solo in Bozza e Inviata; dalla
// presa in carico in poi chiede di chiudere la richiesta con il motivo, la decide il demand manager (o
// l'amministratore, d'ufficio) e la richiesta compare nel suo «Da fare».
func TestRitiroDelRichiedente(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("rit-"+time.Now().Format("150405.000"), ".", "")
	_, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Ritiro", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"req":   {MemberType: "requester", Roles: []string{"requester"}, Name: "Rita Richiedente"},
		"altro": {MemberType: "requester", Roles: []string{"requester"}, Name: "Aldo Altro"},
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
	man := login(t, srv.URL, "dm@"+slug+".test", testPassword)

	submit := func(title string) (string, string) {
		t.Helper()
		dr := req.do("POST", "/api/v1/portal/drafts", map[string]any{"entry": "business_request", "title": title, "data": map[string]any{"description": "Serve."}}, http.StatusCreated)
		el := req.do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusCreated)
		return el["id"].(string), el["key"].(string)
	}
	portalReq := func(key string) map[string]any {
		t.Helper()
		return req.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusOK)
	}
	todoItem := func(u *user, kind string) map[string]any {
		for _, it := range list(u.do("GET", "/api/v1/todo", nil, http.StatusOK)["requests"]) {
			if obj(it)["kind"] == kind {
				return obj(it)
			}
		}
		return nil
	}

	// --- Inviata: «Non mi serve più» ritira subito, e non c'è un secondo pulsante «Ritira» ---------
	id1, key1 := submit("Badge visitatori")
	w := obj(portalReq(key1)["withdraw"])
	if w["mode"] != "now" || w["to"] != "Ritirata" {
		t.Fatalf("in Inviata si ritira subito: %v", w)
	}
	for _, a := range list(portalReq(key1)["actions"]) {
		if obj(a)["to"] == "Ritirata" {
			t.Fatalf("il ritiro è un pulsante a parte: %v", a)
		}
	}
	req.do("POST", "/api/v1/elements/"+id1+"/transitions", map[string]any{"to": "Ritirata", "comment": "Non serve più."}, http.StatusOK)
	if pr := portalReq(key1); pr["withdraw"] != nil || pr["category"] != "cancelled" {
		t.Fatalf("ritirata: niente più «Non mi serve più»: %v %v", pr["withdraw"], pr["category"])
	}

	// --- Dalla presa in carico: si chiede, decide il demand manager ---------------------------------
	id2, key2 := submit("Cruscotto vendite")
	man.do("POST", "/api/v1/elements/"+id2+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	req.do("POST", "/api/v1/elements/"+id2+"/transitions", map[string]any{"to": "Ritirata"}, http.StatusForbidden)
	w = obj(portalReq(key2)["withdraw"])
	if w["mode"] != "ask" || w["decider"] == "" || w["pending"] != nil {
		t.Fatalf("da Triage si chiede: %v", w)
	}
	ask := "/api/v1/portal/requests/" + key2 + "/close-ask"
	req.do("POST", ask, map[string]any{"reason": "  "}, http.StatusUnprocessableEntity)
	if r := altro.doRaw("POST", ask, map[string]any{"reason": "Provo."}); r.status == http.StatusCreated {
		t.Fatalf("un altro richiedente chiude la richiesta altrui: %s", r.body)
	}
	man.doRaw("POST", ask, map[string]any{"reason": "Provo."}).expect(t, http.StatusForbidden) // il demand manager non è il richiedente
	req.do("POST", ask, map[string]any{"reason": "Il progetto è passato al reparto acquisti."}, http.StatusCreated)
	req.do("POST", ask, map[string]any{"reason": "Di nuovo."}, http.StatusUnprocessableEntity)
	w = obj(portalReq(key2)["withdraw"])
	if p := obj(w["pending"]); p["reason"] != "Il progetto è passato al reparto acquisti." || p["by"] != "Rita Richiedente" {
		t.Fatalf("richiesta aperta sulla pagina del portale: %v", w)
	}
	// Il demand manager la trova nel «Da fare», con il motivo e il passaggio che la chiude; il richiedente no.
	it := todoItem(man, "close_asked")
	if it == nil || it["key"] != key2 || !strings.Contains(it["note"].(string), "acquisti") || obj(it["step"])["to"] != "Ritirata" {
		t.Fatalf("voce del demand manager: %v", it)
	}
	if todoItem(req, "close_asked") != nil {
		t.Fatal("la voce non è del richiedente")
	}
	// L'avviso arriva al demand manager.
	found := false
	for _, n := range list(man.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
		if obj(obj(n)["payload"])["event"] == "close_requested" {
			found = true
		}
	}
	if !found {
		t.Fatal("il demand manager non è avvisato")
	}
	// Risponde senza chiudere: serve il testo; il richiedente lo legge e può chiedere di nuovo.
	answer := "/api/v1/portal/closures/" + it["id"].(string) + "/answer"
	req.do("POST", answer, map[string]any{"answer": "close"}, http.StatusForbidden)
	man.do("POST", answer, map[string]any{"answer": "decline", "note": ""}, http.StatusUnprocessableEntity)
	man.do("POST", answer, map[string]any{"answer": "decline", "note": "Prima si chiude il lavoro già pagato."}, http.StatusOK)
	man.do("POST", answer, map[string]any{"answer": "decline", "note": "Due volte."}, http.StatusUnprocessableEntity)
	w = obj(portalReq(key2)["withdraw"])
	if w["pending"] != nil || obj(w["last"])["answer"] != "declined" || obj(w["last"])["answer_note"] != "Prima si chiude il lavoro già pagato." {
		t.Fatalf("risposta letta dal richiedente: %v", w)
	}
	if todoItem(man, "close_asked") != nil {
		t.Fatal("la voce resta dopo la risposta")
	}
	// Chiede ancora e il demand manager la chiude: la richiesta finisce in «Ritirata» con il motivo.
	req.do("POST", ask, map[string]any{"reason": "Confermo: chiudetela."}, http.StatusCreated)
	it = todoItem(man, "close_asked")
	man.do("POST", "/api/v1/portal/closures/"+it["id"].(string)+"/answer", map[string]any{"answer": "close"}, http.StatusOK)
	pr := portalReq(key2)
	if pr["category"] != "cancelled" || pr["phase"] != "Ritirata" || pr["withdraw"] != nil {
		t.Fatalf("richiesta chiusa: %v %v", pr["phase"], pr["category"])
	}
	if ret := obj(pr["returned"]); !strings.Contains(ret["comment"].(string), "Confermo: chiudetela.") {
		t.Fatalf("il motivo del richiedente resta nella storia: %v", pr["returned"])
	}
	req.do("POST", ask, map[string]any{"reason": "Ancora."}, http.StatusUnprocessableEntity) // già chiusa

	// --- L'amministratore chiude d'ufficio, con la motivazione --------------------------------------
	id3, key3 := submit("Portale fornitori")
	man.do("POST", "/api/v1/elements/"+id3+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	req.do("POST", "/api/v1/portal/requests/"+key3+"/close-ask", map[string]any{"reason": "Non serve più."}, http.StatusCreated)
	var cid string
	if err := testDB.Owner.QueryRow(ctx, `select id::text from request_closures where element_id = $1 and answered_at is null`, id3).Scan(&cid); err != nil {
		t.Fatal(err)
	}
	admin.do("POST", "/api/v1/portal/closures/"+cid+"/answer", map[string]any{"answer": "close", "note": "Chiusa dall'amministrazione."}, http.StatusOK)
	if pr := portalReq(key3); pr["category"] != "cancelled" {
		t.Fatalf("chiusa d'ufficio: %v", pr["category"])
	}
}
