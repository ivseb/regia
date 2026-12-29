//go:build devtools

package itest

import (
	"strings"
	"testing"
)

// Chi amministra vede sempre ogni Discovery, fonti personali comprese, senza invito e senza dire perché; se la modifica lo
// scrive una volta sola. Per gli altri non cambia niente.
func TestDiscoveryAdminSeesEverything(t *testing.T) {
	e := newPictureEnv(t, "dadm")
	e.waitPicture("done", 1)
	a := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	own := e.send(e.owner, 4, "source", map[string]any{"kind": "note", "title": "Solo mia", "text": "Appunto personale", "private": true}, 200)["id"].(string)

	head := func(u *user) map[string]any {
		t.Helper()
		items := u.do("GET", "/api/v1/discovery", nil, 200)["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("elenco: %v", items)
		}
		return items[0].(map[string]any)
	}
	if h := head(a); h["access"] != "admin" || h["outside"] != true || h["owner"] == "" || h["unread"] != false {
		t.Fatal(h)
	}
	if h := head(e.reader); h["access"] != "read" || h["outside"] != false {
		t.Fatal(h)
	}
	view := a.do("GET", e.url, nil, 200)
	if space := view["space"].(map[string]any); space["outside"] != true || view["picture"].(map[string]any)["state"] != "done" {
		t.Fatal(view)
	}
	a.do("GET", e.url+"/history/"+own, nil, 200)
	a.do("GET", e.url, nil, 200)
	e.reader.do("GET", e.url+"/history/"+own, nil, 404)
	e.stranger.do("GET", e.url, nil, 404)
	if n := e.audited("discovery.admin_read"); n != 1 {
		t.Fatalf("aperture nel registro: %d", n)
	}
	// La chat di Regia risponde anche da questa Discovery, ma non dalle note personali degli altri.
	list := a.do("POST", "/api/v1/ai/ask", map[string]any{"question": "Che cosa sappiamo di «Come evolve Regia»?"}, 200)["messages"].([]any)
	if text := list[len(list)-1].(map[string]any)["text"].(string); !strings.Contains(text, "accordo su quando partire") || strings.Contains(text, "Appunto personale") {
		t.Fatal(text)
	}

	// Per modificare serve il motivo, la prima volta.
	picture := map[string]any{"consent": true, "action": "picture", "rev": 1, "tenant": e.tenantID}
	if r := a.do("POST", e.url, picture, 422); r["code"] != "validation.by_admin_reason" {
		t.Fatal(r)
	}
	a.withReason("POST", e.url, picture, "Lo ha chiesto il titolare", 200)
	e.waitPicture("done", 2)
	e.file(a, "nota.txt", "Portata da chi amministra", map[string]string{"kind": "note", "consent": "true"}, 201)
	if n := e.audited("discovery.override"); n != 1 {
		t.Fatalf("motivi nel registro: %d", n)
	}
}

func (e *notebookEnv) audited(action string) (n int) {
	e.t.Helper()
	if err := testDB.Owner.QueryRow(e.t.Context(), `select count(*) from audit_log where tenant_id = $1 and action = $2`, e.tenantID, action).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}
