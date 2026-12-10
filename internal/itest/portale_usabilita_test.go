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
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Portale del richiedente, verifica di usabilità del 10/12: allegati già nel modulo (anche in bozza), come è finita una
// richiesta respinta (fase, data, motivo, la fase in cui si è fermata, la richiesta che la riprende), commenti delle
// automazioni con un autore leggibile.
func TestPortaleAllegatiInBozzaEdEsito(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("portus-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Portale usabilità", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision}}); err != nil {
		t.Fatal(err)
	}
	add := func(local, name string, in tenant.MemberInput) {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, local+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	add("req", "Luca Neri", tenant.MemberInput{MemberType: "requester", Roles: []string{"requester"}})
	add("dm", "Sara Villa", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"Demand management"}})
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
		FilesDir: t.TempDir(), MaxUploadBytes: 1 << 20,
	}).Handler())
	defer srv.Close()
	req := login(t, srv.URL, "req@"+slug+".test", testPassword)
	dm := login(t, srv.URL, "dm@"+slug+".test", testPassword)

	submit := func(title string, files int) (key, id string) {
		t.Helper()
		dr := req.do("POST", "/api/v1/portal/drafts", map[string]any{"entry": "business_request", "type": "business_request", "title": title,
			"data": map[string]any{"description": "Serve per " + title}, "step": 0}, http.StatusCreated)
		for i := 0; i < files; i++ {
			f := req.upload("/api/v1/portal/drafts/"+dr["id"].(string)+"/files", "schema.txt", []byte("contenuto del file"), "", http.StatusCreated)
			if f["name"] != "schema.txt" || i64(f["size_bytes"]) == 0 {
				t.Fatalf("file della bozza: %v", f)
			}
		}
		el := req.do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusCreated)
		return el["key"].(string), el["id"].(string)
	}

	// La bozza porta i suoi file; un file si toglie; il file di un altro non si tocca.
	dr := req.do("POST", "/api/v1/portal/drafts", map[string]any{"entry": "business_request", "type": "business_request", "title": "Con allegati",
		"data": map[string]any{}, "step": 0}, http.StatusCreated)
	did := dr["id"].(string)
	f1 := req.upload("/api/v1/portal/drafts/"+did+"/files", "a.txt", []byte("uno"), "", http.StatusCreated)
	req.upload("/api/v1/portal/drafts/"+did+"/files", "b.txt", []byte("due"), "", http.StatusCreated)
	dm.upload("/api/v1/portal/drafts/"+did+"/files", "x.txt", []byte("estraneo"), "", http.StatusNotFound)
	portal := req.do("GET", "/api/v1/portal", nil, http.StatusOK)
	var withFiles map[string]any
	for _, x := range portal["drafts"].([]any) {
		if m := x.(map[string]any); m["id"] == did {
			withFiles = m
		}
	}
	if withFiles == nil || len(withFiles["files"].([]any)) != 2 {
		t.Fatalf("la bozza non riporta i suoi due file: %v", withFiles)
	}
	req.do("DELETE", "/api/v1/portal/drafts/"+did+"/files/"+f1["id"].(string), nil, http.StatusNoContent)
	dm.do("DELETE", "/api/v1/portal/drafts/"+did+"/files/"+f1["id"].(string), nil, http.StatusNotFound)
	req.do("DELETE", "/api/v1/portal/drafts/"+did, nil, http.StatusNoContent)

	// All'invio i file diventano allegati della richiesta.
	_, id := submit("Registro dei fornitori", 1)
	atts := dm.do("GET", "/api/v1/elements/"+id+"/attachments", nil, http.StatusOK)["items"].([]any)
	if len(atts) != 1 || atts[0].(map[string]any)["name"] != "schema.txt" {
		t.Fatalf("allegati della richiesta inviata: %v", atts)
	}

	// Una richiesta respinta dice dove si è fermata, quando e perché, e chi la riprende.
	key2, _ := submit("Registro dei fornitori, versione nuova", 0)
	key, id := submit("Registro vecchio", 0)
	for _, to := range []string{"Triage"} {
		dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Respinta", "comment": "Non serve più: riproposta come " + key2}, http.StatusOK)
	pr := req.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusOK)
	o, _ := pr["outcome"].(map[string]any)
	if o == nil || o["from"] != "Triage" || !strings.Contains(o["comment"].(string), "riproposta come") {
		t.Fatalf("esito della richiesta respinta: %v", pr["outcome"])
	}
	if c, _ := pr["continues_in"].(map[string]any); c == nil || c["key"] != key2 {
		t.Fatalf("la richiesta che la riprende: %v", pr["continues_in"])
	}
	stopped, done := "", 0
	for _, x := range pr["path"].([]any) {
		s := x.(map[string]any)
		switch s["state"] {
		case "stopped":
			stopped = s["name"].(string)
		case "done":
			done++
		}
	}
	if stopped != "Triage" || done < 2 {
		t.Fatalf("la lista dei passi segna dove si è fermata: stopped=%q done=%d path=%v", stopped, done, pr["path"])
	}
	if strings.Contains(pr["text"].(string), "pagina della richiesta") {
		t.Fatalf("il testo della fase rimanda alla pagina in cui già si legge: %v", pr["text"])
	}
}
