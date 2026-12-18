//go:build devtools

package itest

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Wiki personale: condivisione con persone o gruppi scelti (migrazione 0160) ed esportazione in
// Markdown. La separazione è nel database: chi non è stato scelto non legge la pagina né via API
// né con una query diretta, i richiedenti del portale restano esclusi anche se una riga li
// nomina, chi amministra l'organizzazione non ha eccezioni. Chi riceve la pagina la legge e la
// esporta, ma non la modifica né ne cambia la condivisione; solo il proprietario esporta la wiki.
func TestAIWikiCondivisione(t *testing.T) {
	e := newOndata2(t, "wikish")
	for _, n := range []string{"lia", "bo", "gio"} {
		if _, err := tenant.AddMember(e.ctx, e.d, tenant.MemberInput{TenantSlug: e.slug, Email: n + "@" + e.slug + ".test", Name: n,
			Password: testPassword, Roles: []string{"editor"}}); err != nil {
			t.Fatal(err)
		}
	}
	lia := login(t, e.srv.URL, "lia@"+e.slug+".test", testPassword)
	bo := login(t, e.srv.URL, "bo@"+e.slug+".test", testPassword)
	gio := login(t, e.srv.URL, "gio@"+e.slug+".test", testPassword)

	// Quante pagine della wiki vede il membro con una query diretta (RLS, ruolo dell'applicazione).
	seen := func(member string) int {
		t.Helper()
		n := -1
		if err := e.d.InTenant(e.ctx, e.tid, db.TenantOpts{Member: member, ReadOnly: true}, func(tx pgx.Tx) error {
			return tx.QueryRow(e.ctx, `select count(*) from wiki_pages`).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	get := func(u *user, path string) (int, http.Header, []byte) {
		t.Helper()
		resp, err := u.c.Get(e.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header, raw
	}

	q := e.obj(e.ed.do("POST", "/api/v1/wiki/pages", map[string]any{"title": "Decisioni del comitato", "body": "- avanti con DEM-7"}, http.StatusCreated)["page"])
	qid := q["id"].(string)
	pg := e.obj(e.ed.do("POST", "/api/v1/wiki/pages", map[string]any{"title": "Piano condiviso",
		"body": "Segue DEM-7 e PRJ-2.\nVedi [le decisioni](/profile/wiki/" + qid + "#avanti)."}, http.StatusCreated)["page"])
	pid := pg["id"].(string)
	page := "/api/v1/wiki/pages/" + pid

	// --- Privata: nessuno la legge, nemmeno l'amministratore.
	for _, u := range []*user{lia, bo, gio, e.admin, e.cur} {
		u.do("GET", page, nil, http.StatusNotFound)
		if st, _, _ := get(u, page+"/export"); st != http.StatusNotFound {
			t.Fatalf("esportazione di una pagina privata: %d", st)
		}
	}

	// --- Condivisa con lia: lei la legge (e la vede in «Condivise con te»), gli altri no.
	view := e.ed.do("POST", page+"/shares", map[string]any{"members": []string{lia.member}}, http.StatusOK)
	shares := e.list(view["shares"])
	if len(shares) != 1 || e.obj(shares[0])["name"] != "lia" || e.obj(shares[0])["kind"] != "member" || e.obj(view["page"])["shared"] != false {
		t.Fatalf("condivisione con lia: %v", view)
	}
	e.ed.do("POST", page+"/shares", map[string]any{"members": []string{lia.member}}, http.StatusOK) // di nuovo: nessun doppione
	if own := e.list(e.ed.do("GET", "/api/v1/wiki", nil, http.StatusOK)["pages"]); len(own) != 2 {
		t.Fatalf("pagine di ed: %v", own)
	} else {
		for _, x := range own {
			if e.obj(x)["id"] == pid && e.obj(x)["audience"] != float64(1) {
				t.Fatalf("persone e gruppi scelti nell'elenco: %v", x)
			}
		}
	}
	lv := e.obj(lia.do("GET", page, nil, http.StatusOK)["page"])
	if lv["mine"] != false || lv["owner"] != "ed" || lia.do("GET", page, nil, http.StatusOK)["shares"] != nil {
		t.Fatalf("pagina letta da lia: %v", lv)
	}
	sh := e.list(lia.do("GET", "/api/v1/wiki", nil, http.StatusOK)["shared"])
	if len(sh) != 1 || e.obj(sh[0])["id"] != pid || e.obj(sh[0])["scope"] != "scelta" {
		t.Fatalf("condivise con lia: %v", sh)
	}
	lia.do("PUT", page, map[string]any{"title": "Piano condiviso", "body": "intrusa"}, http.StatusForbidden)
	lia.do("POST", page+"/shares", map[string]any{"members": []string{bo.member}}, http.StatusForbidden)
	lia.do("POST", page+"/share", map[string]any{"shared": true}, http.StatusForbidden)
	lia.do("DELETE", page+"/shares/"+e.obj(shares[0])["id"].(string), nil, http.StatusForbidden)
	lia.do("GET", page+"/history", nil, http.StatusNotFound)
	for _, u := range []*user{bo, gio, e.admin, e.cur} {
		u.do("GET", page, nil, http.StatusNotFound)
		if sh := e.list(u.do("GET", "/api/v1/wiki", nil, http.StatusOK)["shared"]); len(sh) != 0 {
			t.Fatalf("condivise con chi non è stato scelto: %v", sh)
		}
	}
	if seen(lia.member) != 1 || seen(bo.member) != 0 || seen(e.admin.member) != 0 || seen(gio.member) != 0 {
		t.Fatalf("RLS: lia %d, bo %d, admin %d, gio %d", seen(lia.member), seen(bo.member), seen(e.admin.member), seen(gio.member))
	}
	// Né lia né l'amministratore cambiano la condivisione con una query diretta.
	if err := e.d.InTenant(e.ctx, e.tid, db.TenantOpts{Member: e.admin.member}, func(tx pgx.Tx) error {
		_, err := tx.Exec(e.ctx, `insert into wiki_shares (tenant_id, page_id, owner_id, member_id) values (app_tenant(), $1, $2, $3)`, pid, e.ed.member, bo.member)
		return err
	}); err == nil {
		t.Fatal("l'amministratore condivide una pagina non sua")
	}

	// --- Le scelte non valide: sé stessi, un richiedente, un gruppo inesistente.
	e.ed.do("POST", page+"/shares", map[string]any{"members": []string{e.ed.member}}, http.StatusUnprocessableEntity)
	if pr := e.ed.do("POST", page+"/shares", map[string]any{"members": []string{e.cur.member}}, http.StatusUnprocessableEntity); pr["code"] != "wiki.share_requester" {
		t.Fatalf("condivisione con un richiedente: %v", pr)
	}
	e.ed.do("POST", page+"/shares", map[string]any{"groups": []string{"00000000-0000-4000-8000-000000000000"}}, http.StatusUnprocessableEntity)
	e.ed.do("POST", page+"/shares", map[string]any{}, http.StatusUnprocessableEntity)
	// Anche se una riga nomina il richiedente (scritta senza passare dall'API), lui non legge.
	if _, err := e.d.Owner.Exec(e.ctx, `insert into wiki_shares (tenant_id, page_id, owner_id, member_id) values ($1, $2, $3, $4)`,
		e.tid, pid, e.ed.member, e.cur.member); err != nil {
		t.Fatal(err)
	}
	e.cur.do("GET", page, nil, http.StatusNotFound)
	if n := seen(e.cur.member); n != 0 {
		t.Fatalf("il richiedente legge %d pagine nel database", n)
	}
	// Lo stesso con la condivisione a tutta l'organizzazione.
	e.ed.do("POST", page+"/share", map[string]any{"shared": true}, http.StatusOK)
	e.cur.do("GET", page, nil, http.StatusNotFound)
	if n := seen(e.cur.member); n != 0 {
		t.Fatalf("il richiedente legge %d pagine condivise con tutti", n)
	}
	if sh := e.list(bo.do("GET", "/api/v1/wiki", nil, http.StatusOK)["shared"]); len(sh) != 1 || e.obj(sh[0])["scope"] != "organizzazione" {
		t.Fatalf("condivisa con tutta l'organizzazione: %v", sh)
	}
	e.ed.do("POST", page+"/share", map[string]any{"shared": false}, http.StatusOK)
	bo.do("GET", page, nil, http.StatusNotFound)
	if _, err := e.d.Owner.Exec(e.ctx, `delete from wiki_shares where tenant_id = $1 and member_id = $2`, e.tid, e.cur.member); err != nil {
		t.Fatal(err)
	}

	// --- Condivisa con un gruppo: legge chi ne fa parte, finché ne fa parte.
	g := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Architetti"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/groups/"+g+"/members", map[string]any{"member_id": gio.member}, http.StatusNoContent)
	view = e.ed.do("POST", page+"/shares", map[string]any{"groups": []string{g}}, http.StatusOK)
	var groupShare map[string]any
	for _, x := range e.list(view["shares"]) {
		if e.obj(x)["kind"] == "group" {
			groupShare = e.obj(x)
		}
	}
	if groupShare == nil || groupShare["name"] != "Architetti" || len(e.list(view["shares"])) != 2 {
		t.Fatalf("condivisione con il gruppo: %v", view["shares"])
	}
	gio.do("GET", page, nil, http.StatusOK)
	bo.do("GET", page, nil, http.StatusNotFound)
	e.admin.do("GET", page, nil, http.StatusNotFound)
	if seen(gio.member) != 1 || seen(bo.member) != 0 {
		t.Fatal("RLS della condivisione con il gruppo")
	}
	e.admin.do("DELETE", "/api/v1/admin/groups/"+g+"/members/"+gio.member, nil, http.StatusNoContent)
	gio.do("GET", page, nil, http.StatusNotFound)
	e.admin.do("POST", "/api/v1/admin/groups/"+g+"/members", map[string]any{"member_id": gio.member}, http.StatusNoContent)
	gio.do("GET", page, nil, http.StatusOK)

	// --- Esportazione di una pagina: da chi la possiede e da chi la legge, non dagli altri.
	st, h, raw := get(lia, page+"/export")
	md := string(raw)
	if st != http.StatusOK || !strings.HasPrefix(md, "---\ntitolo: \"Piano condiviso\"\ndata: ") || !strings.Contains(md, "chiavi: [DEM-7, PRJ-2]\n---\n\nSegue DEM-7") ||
		!strings.Contains(h.Get("Content-Disposition"), `filename="piano-condiviso.md"`) || !strings.HasPrefix(h.Get("Content-Type"), "text/markdown") {
		t.Fatalf("esportazione della pagina da lia: %d %v %.300s", st, h, md)
	}
	if st, _, _ := get(bo, page+"/export"); st != http.StatusNotFound {
		t.Fatalf("esportazione da chi non è stato scelto: %d", st)
	}

	// --- Esportazione della wiki: uno zip con una cartella e un file per pagina, solo le proprie.
	files := func(u *user) map[string]string {
		t.Helper()
		st, h, raw := get(u, "/api/v1/wiki/export")
		if st != http.StatusOK || h.Get("Content-Type") != "application/zip" || !strings.Contains(h.Get("Content-Disposition"), ".zip") {
			t.Fatalf("esportazione della wiki: %d %v", st, h)
		}
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, f := range zr.File {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			out[f.Name] = string(b)
		}
		return out
	}
	dir := "wiki-" + time.Now().Format("2006-01-02") + "/"
	zf := files(e.ed)
	if len(zf) != 2 || !strings.Contains(zf[dir+"piano-condiviso.md"], "Vedi [le decisioni](decisioni-del-comitato.md#avanti).") ||
		!strings.Contains(zf[dir+"decisioni-del-comitato.md"], "titolo: \"Decisioni del comitato\"") {
		t.Fatalf("archivio della wiki di ed: %v", zf)
	}
	if zf := files(lia); len(zf) != 0 { // la pagina condivisa con lei non è sua
		t.Fatalf("archivio della wiki di lia: %v", zf)
	}

	// --- Togli l'accesso: lia non legge più; la pagina tolta non la legge nessuno.
	var liaShare string
	for _, x := range e.list(e.ed.do("GET", page, nil, http.StatusOK)["shares"]) {
		if e.obj(x)["target_id"] == lia.member {
			liaShare = e.obj(x)["id"].(string)
		}
	}
	if left := e.list(e.ed.do("DELETE", page+"/shares/"+liaShare, nil, http.StatusOK)["shares"]); len(left) != 1 {
		t.Fatalf("condivisioni dopo aver tolto lia: %v", left)
	}
	e.ed.do("DELETE", page+"/shares/"+liaShare, nil, http.StatusNotFound)
	lia.do("GET", page, nil, http.StatusNotFound)
	e.ed.do("DELETE", page, nil, http.StatusNoContent)
	gio.do("GET", page, nil, http.StatusNotFound)
	if n := seen(gio.member); n != 0 {
		t.Fatalf("pagina tolta letta nel database: %d", n)
	}
}
