package ai

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"regia/internal/api/shared"
	"regia/internal/platform/auth"
)

func TestOCRScope(t *testing.T) {
	if o, err := NewOCR("", "", ""); err != nil || o != nil {
		t.Fatal("unexpected defaults")
	}
	if _, err := NewOCR("http://reader", "tenant", "/tmp"); err == nil {
		t.Fatal("expected HTTPS")
	}
	o := &OCR{tenant: "A"}
	p := &auth.Principal{TenantID: "A", MemberID: "M"}
	if o.Allowed(p) {
		t.Fatal("no permissions")
	}
	for _, perms := range [][]string{{"*"}, {"portal.submit"}, {"element.write"}, {"element.read", "projects.plan"}} {
		p.Permissions = perms
		if !o.Allowed(p) {
			t.Fatal(perms)
		}
	}
	p.TenantID = "B"
	if o.Allowed(p) {
		t.Fatal("other organization")
	}
	p.TenantID = "A"
	p.TokenID = "personal"
	if o.Allowed(p) {
		t.Fatal("interactive use only")
	}
}

func TestOCRTransport(t *testing.T) {
	const id = "aabbccdd00112233aabbccdd00112233"
	var owner string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected credentials")
		}
		if r.Method == "POST" {
			data, _ := io.ReadAll(r.Body)
			if string(data) != "%PDF-1.6" || r.URL.Path != "/jobs" {
				t.Errorf("unexpected upload %s", r.URL.Path)
			}
			owner = r.Header.Get("X-Owner")
			if len(owner) != 64 {
				t.Error("expected opaque owner")
			}
			w.WriteHeader(202)
			fmt.Fprintf(w, `{"id":%q}`, id)
			return
		}
		if r.URL.Path != "/jobs/"+id {
			t.Errorf("unexpected id %s", r.URL.Path)
		}
		if r.Header.Get("X-Owner") != owner {
			w.WriteHeader(404)
			return
		}
		if r.Method == "DELETE" {
			w.WriteHeader(204)
			return
		}
		fmt.Fprint(w, `{"state":"ready"}`)
	}))
	defer ts.Close()
	o := &OCR{"tenant", ts.URL, ts.Client(), make(chan struct{}, 1)}
	p := &auth.Principal{TenantID: "tenant", MemberID: "A", Permissions: []string{"*"}}
	s := &Server{State: &shared.State{OCR: o}}
	s.Modules.Put("tenant", map[string]bool{})
	run := func(method, tenant, job, data string, code int) {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1/ai/ocr", strings.NewReader(data))
		r.SetPathValue("id", job)
		r.SetPathValue("tenant", tenant)
		r.Header.Set("Cookie", "ignore=true")
		w := httptest.NewRecorder()
		s.aiOCR(w, r, p)
		if w.Code != code || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d want %d", method, w.Code, code)
		}
		if code >= 400 && w.Header().Get("Content-Type") != "application/problem+json" {
			t.Fatalf("%s: unexpected error content type", method)
		}
		if (code == 415 || code == 404) && !strings.Contains(w.Body.String(), `"code":"ocr.failed"`) {
			t.Fatalf("%s: missing OCR error code", method)
		}
	}
	run("POST", "wrong", "", "%PDF-1.6", 403)
	run("POST", "tenant", "", "bad", 415)
	run("GET", "tenant", "invalid", "", 404)
	run("POST", "tenant", "", "%PDF-1.6", 202)
	run("GET", "tenant", id, "", 200)
	p.MemberID = "B"
	run("GET", "tenant", id, "", 404)
	run("DELETE", "tenant", id, "", 404)
	p.MemberID = "A"
	run("DELETE", "tenant", id, "", 204)
	s.Modules.Put("tenant", map[string]bool{"demand": true, "projects": true})
	run("POST", "tenant", "", "%PDF-1.6", 403)
}

// I campi del lettore dipendono dallo stato e dal tipo di pagina. Nessun campo interno del lavoro viene inoltrato.
func TestOCRResponseJSON(t *testing.T) {
	for _, raw := range []string{
		`{"id":"0123456789abcdef0123456789abcdef"}`,
		`{"state":"reading","total":0,"done":0}`,
		`{"state":"ready","total":2,"done":2,"pages":[{"text":"a","ocr":false,"tables":0,"check":false},{"text":"b","ocr":true,"tables":1,"check":true,"score":0}]}`,
		`{"state":"failed","total":1,"done":0,"reason":"invalid"}`,
	} {
		var want, got map[string]any
		if err := json.Unmarshal([]byte(raw), &want); err != nil {
			t.Fatal(err)
		}
		var response any = &ocrStatus{}
		if _, ok := want["id"]; ok {
			response = &ocrAccepted{}
		}
		if err := json.Unmarshal([]byte(raw), response); err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(response)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("OCR response: got %s, want %s", b, raw)
		}
	}
}
