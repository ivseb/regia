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

// L'apertura dalla chat e quella dalla scheda sono la stessa lettura amministrativa.
func TestDiscoveryAdminOpensFromChat(t *testing.T) {
	e := newPictureEnv(t, "dchat")
	e.waitPicture("done", 1)
	a := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	list := a.do("POST", "/api/v1/ai/ask", map[string]any{"question": "Che cosa sappiamo di «Come evolve Regia»?"}, 200)["messages"].([]any)
	if text := list[len(list)-1].(map[string]any)["text"].(string); !strings.Contains(text, "accordo su quando partire") {
		t.Fatal(text)
	}
	var channel string
	err := testDB.Owner.QueryRow(t.Context(), `select payload->>'channel' from audit_log where tenant_id=$1 and action='discovery.admin_read' and actor_member_id=$2`, e.tenantID, a.member).Scan(&channel)
	if err != nil || channel != "chat" {
		t.Fatalf("canale %q, errore %v", channel, err)
	}
	a.do("GET", e.url, nil, 200)
	if n := e.audited("discovery.admin_read"); n != 1 {
		t.Fatalf("aperture nel registro: %d", n)
	}
}

func TestDiscoveryAdminReaderNeedsReasonToArchive(t *testing.T) {
	e := newNotebookEnv(t, "dread")
	a := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	e.send(e.owner, 3, "invite", map[string]any{"member": a.member, "access": "read", "reason": "Lettura"}, 200)
	a.do("GET", e.url, nil, 200)
	if n := e.audited("discovery.admin_read"); n != 0 {
		t.Fatalf("letture d'ufficio: %d", n)
	}
	if r := e.send(a, 4, "archive", map[string]any{}, 422); r["code"] != "validation.by_admin_reason" {
		t.Fatal(r)
	}
	a.withReason("POST", e.url, map[string]any{"tenant": e.tenantID, "rev": 4, "action": "archive"}, "Chiusura chiesta dal titolare", 200)
	e.send(a, 5, "restore", map[string]any{}, 200)
	if n := e.audited("discovery.override"); n != 1 {
		t.Fatalf("motivi nel registro: %d", n)
	}
}

func TestDiscoveryAdminUsesInvitationForOrdinaryEdits(t *testing.T) {
	e := newNotebookEnv(t, "dedit")
	a := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	e.send(e.owner, 3, "invite", map[string]any{"member": a.member, "access": "edit", "reason": "Raccoglie i requisiti"}, 200)
	e.entry(a, "topic", "topic", map[string]any{"title": "Esigenze urgenti"}, 200)
	if n := e.audited("discovery.override"); n != 0 {
		t.Fatalf("motivi nel registro: %d", n)
	}
	if r := e.send(a, 5, "archive", map[string]any{}, 422); r["code"] != "validation.by_admin_reason" {
		t.Fatal(r)
	}
	id := e.send(e.owner, 5, "source", map[string]any{"kind": "note", "title": "Dettagli", "text": "Una nota comune", "consent": true}, 200)["id"]
	if r := e.send(a, 6, "source_visibility", map[string]any{"id": id, "version": 1, "private": true}, 422); r["code"] != "validation.by_admin_reason" {
		t.Fatal(r)
	}
}
