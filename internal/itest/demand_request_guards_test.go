//go:build devtools

package itest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// L'evento è deterministico: la modifica avviene dopo il controllo delle
// intestazioni e prima che il gestore apra la transazione di scrittura.
type onFirstRead struct {
	io.Reader
	action func()
}

func (b *onFirstRead) Read(p []byte) (int, error) {
	if b.action != nil {
		action := b.action
		b.action = nil
		action()
	}
	return b.Reader.Read(p)
}

func TestTokenRequestGuards(t *testing.T) {
	e := newTodoEnv(t)
	admin := e.users["admin"]
	d := needDB(t)
	create := func(scopes ...string) (string, string) {
		out := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Guards", "scopes": scopes}, http.StatusCreated)
		return "Bearer " + out["token"].(string), out["item"].(map[string]any)["id"].(string)
	}
	request := func(headers []string, body io.Reader, status int, code string) {
		t.Helper()
		req := httptest.NewRequest("POST", e.srv.URL+"/api/v1/teams", body)
		req.Header.Set("Content-Type", "application/json")
		for _, header := range headers {
			req.Header.Add("Authorization", header)
		}
		cookies := admin.c.Jar.Cookies(req.URL)
		if len(cookies) == 0 {
			t.Fatal("missing cookie")
		}
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		e.srv.Config.Handler.ServeHTTP(w, req)
		var problem struct{ Code string }
		if w.Code != status || w.Header().Get("Content-Type") != "application/problem+json" || json.Unmarshal(w.Body.Bytes(), &problem) != nil || problem.Code != code {
			t.Fatalf("got %d %q, want %d %q", w.Code, problem.Code, status, code)
		}
	}
	unread := func() io.Reader {
		return &onFirstRead{Reader: strings.NewReader("{"), action: func() { t.Fatal("unexpected body read") }}
	}
	allowed, id := create()
	for _, headers := range [][]string{{""}, {"Bearer invalid"}, {allowed, allowed}} {
		request(headers, unread(), 401, "auth.invalid_token")
	}
	readOnly, _ := create("element.read")
	request([]string{readOnly}, unread(), 403, "auth.token_read_only")
	limited, _ := create("element.write")
	request([]string{limited}, unread(), 403, "auth.forbidden")
	adminToken, _ := create("tenant.admin")
	bearerDo(t, e.srv.URL, strings.TrimPrefix(adminToken, "Bearer "), "POST", "/api/v1/teams", map[string]any{"name": "Scoped admin"}, http.StatusCreated)
	body := func(update func()) io.Reader {
		return &onFirstRead{Reader: strings.NewReader(`{"name":"Should not exist"}`), action: update}
	}
	request([]string{allowed}, body(func() {
		admin.do("DELETE", "/api/v1/me/tokens/"+id, nil, http.StatusNoContent)
	}), 401, "auth.invalid_token")
	full, _ := create()
	request([]string{full}, body(func() {
		cmd, err := d.Owner.Exec(t.Context(), "delete from role_assignments where tenant_id=$1 and member_id=$2", e.ten.TenantID, admin.member)
		if err != nil || cmd.RowsAffected() == 0 {
			t.Fatalf("roles: %v", err)
		}
	}), 401, "auth.invalid_token")
	var exists bool
	err := d.Owner.QueryRow(t.Context(), "select exists(select 1 from org_units where tenant_id=$1 and name=$2)", e.ten.TenantID, "Should not exist").Scan(&exists)
	if err != nil || exists {
		t.Fatalf("unexpected write: %v", err)
	}
}

func TestElementPatchStates(t *testing.T) {
	admin := newTodoEnv(t).users["admin"]
	project := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Project", "template": "mixed"}, http.StatusCreated)
	el := admin.do("GET", "/api/v1/elements/"+project["key"].(string), nil, http.StatusOK)["element"].(map[string]any)
	path := "/api/v1/elements/" + el["id"].(string)
	patch := func(field string, value any, status int) map[string]any {
		t.Helper()
		return admin.do("PATCH", path, map[string]any{"version": el["version"], field: value}, status)
	}
	if got := patch("unknown", false, 400); got["code"] != "request.invalid_json" {
		t.Fatal(got["code"])
	}
	if got := patch("title", nil, 422); got["field"] != "title" || got["code"] != "validation" {
		t.Fatal(got["code"])
	}
	if got := patch("title", "", 422); got["field"] != "title" || got["code"] != "validation.too_long" || got["params"] == nil {
		t.Fatal(got["code"])
	}
	el = patch("body_text", "Text", 200)
	if el["title"] != "Project" {
		t.Fatal("missing title changed")
	}
	el = patch("title", "Updated", 200)
	if el["body_text"] != "Text" {
		t.Fatal("missing body changed")
	}
	el = patch("body_text", nil, 200)
	if el["body_text"] != "" || el["title"] != "Updated" {
		t.Fatal("clear body")
	}
}
