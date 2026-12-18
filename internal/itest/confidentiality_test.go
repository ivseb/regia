//go:build devtools

package itest

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Riservatezza della singola richiesta (migrazione 0167): chi ha element.read ma non è nell'elenco
// non trova la richiesta riservata né i suoi figli in nessuna strada (lettura, ricerca, query,
// elenchi, graduatoria, export, collegamenti, notifiche, MCP). La vedono il creatore, lo
// stakeholder, chi è nell'elenco (anche tramite gruppo), l'amministratore e l'auditor.
func TestConfidentiality(t *testing.T) {
	e := newOndata2(t, "riserv")
	slug := e.slug
	add := func(name string, in tenant.MemberInput) *user {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(e.ctx, e.d, in); err != nil {
			t.Fatal(err)
		}
		return login(t, e.srv.URL, name+"@"+slug+".test", testPassword)
	}
	lettore := add("lettore", tenant.MemberInput{Roles: []string{"viewer"}})
	altro := add("altro", tenant.MemberInput{Roles: []string{"editor"}})
	elenco := add("elenco", tenant.MemberInput{Roles: []string{"viewer"}})
	gruppo := add("gruppo", tenant.MemberInput{Roles: []string{"viewer"}})
	// Gruppo G nell'elenco; la persona è nel sottogruppo H: lo vede per ereditarietà dei gruppi.
	var grp string
	if err := e.d.InTenant(e.ctx, e.tid, db.TenantOpts{}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(e.ctx, `insert into groups (tenant_id, name) values (app_tenant(), 'Comitato riservato') returning id::text`).Scan(&grp); err != nil {
			return err
		}
		_, err := tx.Exec(e.ctx, `with h as (insert into groups (tenant_id, name, parent_id) values (app_tenant(), 'Sottogruppo riservato', $1) returning id)
			insert into group_members (tenant_id, group_id, member_id) select app_tenant(), h.id, $2 from h`, grp, gruppo.member)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	stake := add("stake", tenant.MemberInput{Roles: []string{"viewer"}})
	auditor := add("auditor", tenant.MemberInput{Roles: []string{"auditor"}})

	// Dati: madre aperta P > R (riservata) > C (figlia). R l'ha creata l'editor, con stake come sponsor.
	mk := func(u *user, title string, extra map[string]any) (string, string) {
		body := map[string]any{"title": title, "description": "testo"}
		for k, v := range extra {
			body[k] = v
		}
		c := u.do("POST", "/api/v1/demand/requests", body, http.StatusCreated)
		return c["key"].(string), c["id"].(string)
	}
	pKey, pID := mk(e.admin, "Madre aperta visibile", nil)
	rKey, rID := mk(e.ed, "Segreta alfa omega", map[string]any{"sponsor_id": stake.member})
	cKey, cID := mk(e.admin, "Figlia della segreta", nil)
	setParent := func(child, parent string) {
		if err := e.d.InTenant(e.ctx, e.tid, db.TenantOpts{}, func(tx pgx.Tx) error {
			_, err := tx.Exec(e.ctx, `update elements set parent_id = $2 where id = $1`, child, parent)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	setParent(rID, pID)
	setParent(cID, rID)
	for _, id := range []string{pID, rID, cID} {
		e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	}

	file := e.ed.upload("/api/v1/elements/"+rKey+"/attachments", "sintesi.txt", []byte("prova accesso allegato"), "", http.StatusCreated)
	download := "/api/v1/attachments/" + file["id"].(string) + "/content?download=1"
	// La spiegazione disponibile all'amministratore segue l'API anche dopo le revoche.
	path := "/api/v1/admin/object-access/" + rKey
	lettore.do("GET", path, nil, http.StatusForbidden)
	e.admin.do("GET", path+"?member_id=00000000-0000-0000-0000-0000000000aa", nil, http.StatusNotFound)
	rows := e.list(e.admin.do("GET", path+"?q=lettore", nil, http.StatusOK)["items"])
	if len(rows) != 1 || e.obj(rows[0])["member_id"] != lettore.member {
		t.Fatalf("filtro inverso: %v", rows)
	}
	diagnose := func(u *user, read, write bool, contains string) {
		t.Helper()
		res := e.admin.do("GET", path+"?member_id="+u.member, nil, http.StatusOK)
		items := e.list(res["items"])
		if len(items) != 1 {
			t.Fatalf("diagnosi: %v", res)
		}
		person := e.obj(items[0])
		if e.obj(person["read"])["allowed"] != read || e.obj(person["write"])["allowed"] != write || e.obj(person["sign"])["allowed"] != false || e.obj(person["export"])["allowed"] != read {
			t.Fatalf("diagnosi %s: %v", u.member, person)
		}
		raw, _ := json.Marshal(person["sources"])
		if !strings.Contains(string(raw), contains) {
			t.Fatalf("manca %s in %s", contains, raw)
		}
		channels := e.obj(person["channels"])
		if e.obj(channels["download"])["allowed"] != read || e.obj(channels["upload"])["allowed"] != write {
			t.Fatalf("diagnosi allegati: %v", channels)
		}
		fileStatus, _, fileBody := u.get(download)
		if (fileStatus == http.StatusOK) != read || (strings.Contains(string(fileBody), "prova accesso allegato")) != read {
			t.Fatalf("accesso file %s atteso %v, ottenuto %d", u.member, read, fileStatus)
		}
		status, _, _ := u.get("/api/v1/elements/" + rKey + "/requirements.csv")
		if (status == http.StatusOK) != read {
			t.Fatalf("CSV %s atteso accesso %v, ottenuto %d", u.member, read, status)
		}
	}
	diagnose(lettore, true, false, "")
	lettore.upload("/api/v1/elements/"+rKey+"/attachments", "vietato.txt", []byte("prova"), "", http.StatusForbidden)
	diagnose(altro, true, true, "")
	// Prima: tutti vedono tutto. Il lettore segue la richiesta (per le notifiche).
	lettore.do("GET", "/api/v1/elements/"+rKey, nil, http.StatusOK)
	lettore.do("PUT", "/api/v1/elements/"+rKey+"/watch", nil, http.StatusOK)
	// Chi non può modificare non può marcare.
	lettore.do("PUT", "/api/v1/elements/"+rID+"/confidential", map[string]any{"on": true}, http.StatusForbidden)
	// Persona o gruppo inesistenti.
	e.ed.do("PUT", "/api/v1/elements/"+rID+"/confidential", map[string]any{"on": true, "members": []string{"00000000-0000-0000-0000-0000000000aa"}}, http.StatusUnprocessableEntity)

	// Il creatore la marca, con una persona e un gruppo nell'elenco.
	det := e.ed.do("PUT", "/api/v1/elements/"+rID+"/confidential",
		map[string]any{"on": true, "members": []string{elenco.member}, "groups": []string{grp}}, http.StatusOK)
	if det["on"] != true || det["inherited"] != false || len(e.list(det["members"])) != 2 && len(e.list(det["members"])) != 1 {
		t.Fatalf("stato dopo la marcatura: %v", det)
	}
	diagnose(lettore, false, false, "")
	diagnose(altro, false, false, "")
	altro.upload("/api/v1/elements/"+rKey+"/attachments", "vietato.txt", []byte("prova"), "", http.StatusNotFound)
	diagnose(gruppo, true, false, "Comitato riservato")
	var child string
	if err := e.d.InTenant(e.ctx, e.tid, db.TenantOpts{}, func(tx pgx.Tx) error {
		return tx.QueryRow(e.ctx, `select id from groups where parent_id=$1`, grp).Scan(&child)
	}); err != nil {
		t.Fatal(err)
	}
	e.admin.do("DELETE", "/api/v1/admin/groups/"+child+"/members/"+gruppo.member, nil, http.StatusNoContent)
	diagnose(gruppo, false, false, "")
	gruppo.do("GET", "/api/v1/elements/"+rKey, nil, http.StatusNotFound)
	e.admin.do("POST", "/api/v1/admin/groups/"+child+"/members", map[string]any{"member_id": gruppo.member}, http.StatusNoContent)
	diagnose(gruppo, true, false, "Comitato riservato")
	diagnose(e.admin, true, true, "")
	// La figlia eredita; l'elenco si cambia solo sulla radice.
	cd := e.admin.do("GET", "/api/v1/elements/"+cKey, nil, http.StatusOK)
	if c := e.obj(cd["confidential"]); c["on"] != true || c["inherited"] != true || c["root_key"] != rKey {
		t.Fatalf("la figlia non è riservata: %v", c)
	}
	e.admin.do("PUT", "/api/v1/elements/"+cID+"/confidential", map[string]any{"on": true}, http.StatusUnprocessableEntity)

	// Un figlio creato dopo la marcatura e uno spostato sotto la radice la ereditano (trigger).
	dKey, dID := mk(e.admin, "Figlia nuova della segreta", nil)
	setParent(dID, rID)
	lKey, lID := mk(e.admin, "Libera spostata", nil)
	setParent(lID, rID)
	setParent(lID, pID) // fuori dalla riservata: torna visibile
	_ = dKey

	// Chi non è nell'elenco non la trova da nessuna parte.
	hidden := map[string]*user{"lettore": lettore, "altro": altro}
	for name, u := range hidden {
		for _, k := range []string{rKey, cKey, dKey, rID} {
			u.do("GET", "/api/v1/elements/"+k, nil, http.StatusNotFound)
		}
		for _, q := range []string{"q=omega", "q=segreta", "q=tipo:business_request", "q=" + rKey, "q=tipo:business_request+fase:Bozza", "q=-assegnatario:me"} {
			raw, _ := json.Marshal(u.do("GET", "/api/v1/elements?"+q, nil, http.StatusOK))
			if strings.Contains(string(raw), rKey+`"`) || strings.Contains(string(raw), cKey+`"`) || strings.Contains(string(raw), "omega") {
				t.Fatalf("%s: la ricerca %q mostra la riservata: %s", name, q, raw)
			}
		}
		// Collegamenti: la madre aperta non mostra la figlia riservata.
		links := u.do("GET", "/api/v1/elements/"+pKey+"/links", nil, http.StatusOK)
		if raw, _ := json.Marshal(links); strings.Contains(string(raw), "omega") || strings.Contains(string(raw), cKey+`"`) {
			t.Fatalf("%s: la scheda della madre mostra la riservata: %s", name, raw)
		}
		u.do("GET", "/api/v1/elements/"+rKey+"/comments", nil, http.StatusNotFound)
		u.do("GET", "/api/v1/elements/"+rKey+"/activity", nil, http.StatusNotFound)
		u.do("POST", "/api/v1/conditions/count", map[string]any{"condition": "", "type": "business_request"}, http.StatusOK)
	}
	// La libera spostata fuori dalla radice è di nuovo visibile.
	lettore.do("GET", "/api/v1/elements/"+lKey, nil, http.StatusOK)
	if c := e.obj(e.admin.do("GET", "/api/v1/elements/"+lKey, nil, http.StatusOK)["confidential"]); c["on"] != false {
		t.Fatalf("la spostata resta riservata: %v", c)
	}

	// Conteggio della condizione: il lettore non conta la riservata, l'amministratore sì.
	cnt := func(u *user) int {
		return int(u.do("POST", "/api/v1/conditions/count", map[string]any{"condition": "", "type": "business_request"}, http.StatusOK)["matched"].(float64))
	}
	if a, l := cnt(e.admin), cnt(lettore); a-l != 3 {
		t.Fatalf("conteggio: amministratore %d, lettore %d (attese 3 richieste in meno)", a, l)
	}

	// Cruscotto di portafoglio (con la cache per classe di visibilità) e roadmap.
	total := func(u *user) int {
		return int(e.obj(u.do("GET", "/api/v1/dashboard/portfolio", nil, http.StatusOK)["total"])["count"].(float64))
	}
	if a, l := total(e.admin), total(altro); a-l != 3 {
		t.Fatalf("cruscotto: amministratore %d, altro %d (attese 3 richieste in meno)", a, l)
	}
	if a, l := total(e.admin), total(altro); a-l != 3 { // dalla cache
		t.Fatalf("cruscotto dalla cache: amministratore %d, altro %d", a, l)
	}
	for _, u := range []*user{altro, lettore} {
		raw, _ := json.Marshal(u.do("GET", "/api/v1/demand/roadmap", nil, http.StatusOK))
		if strings.Contains(string(raw), "omega") || strings.Contains(string(raw), rKey+`"`) {
			t.Fatalf("la roadmap mostra la riservata: %s", raw)
		}
	}

	// Graduatoria ed export CSV.
	for name, u := range hidden {
		raw, _ := json.Marshal(u.do("GET", "/api/v1/portfolio/ranking", nil, http.StatusOK))
		if strings.Contains(string(raw), "omega") || strings.Contains(string(raw), rKey+`"`) {
			t.Fatalf("%s: la graduatoria mostra la riservata: %s", name, raw)
		}
		st, _, body := u.get("/api/v1/portfolio/ranking.csv")
		if st != http.StatusOK || strings.Contains(string(body), "omega") {
			t.Fatalf("%s: export della graduatoria %d: %s", name, st, body)
		}
	}
	if st, _, body := e.admin.get("/api/v1/portfolio/ranking.csv"); st != http.StatusOK || !strings.Contains(string(body), "omega") {
		t.Fatalf("l'amministratore non vede la riservata in graduatoria: %d %s", st, body)
	}

	// Notifiche: chi non la vede non riceve avvisi (nemmeno i vecchi) e non la trova nella lista.
	e.ed.do("POST", "/api/v1/elements/"+rKey+"/comments", map[string]any{"body": "novità sulla segreta"}, http.StatusCreated)
	for name, u := range hidden {
		for _, n := range u.notes() {
			if n["element_key"] == rKey || n["element_key"] == cKey {
				t.Fatalf("%s: riceve avvisi sulla riservata: %v", name, n)
			}
		}
	}
	// Chi è nell'elenco la segue e la vede: lo stakeholder (sponsor) ha avuto l'avviso.
	if kinds(stake.notes(), rKey)["role"] == 0 && len(stake.notes()) == 0 {
		t.Fatalf("lo stakeholder non ha avvisi: %v", stake.notes())
	}

	// MCP: search e read con il token del lettore.
	e.admin.do("PUT", "/api/v1/ai/settings", map[string]any{"mcp_enabled": true}, http.StatusOK)
	tok := lettore.do("POST", "/api/v1/me/tokens", map[string]any{"name": "mcp"}, http.StatusCreated)["token"].(string)
	s := e.mcpSession(t, tok)
	call := func(name string, args map[string]any) string {
		r, err := s.CallTool(e.ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return toolText(r)
	}
	for _, in := range []map[string]any{{"text": "omega"}, {"text": "segreta"}} {
		if out := call("search", in); strings.Contains(out, rKey+" ") || strings.Contains(out, "omega") {
			t.Fatalf("MCP search mostra la riservata: %s", out)
		}
	}
	if out := call("query", map[string]any{"query": "tipo: business_request"}); strings.Contains(out, "omega") || strings.Contains(out, rKey+" ") {
		t.Fatalf("MCP query mostra la riservata: %s", out)
	}
	if out := call("read", map[string]any{"element": rKey}); strings.Contains(out, "omega") {
		t.Fatalf("MCP read mostra la riservata: %s", out)
	}
	if out := call("search", map[string]any{"text": "madre"}); !strings.Contains(out, pKey) {
		t.Fatalf("MCP search non trova la madre aperta: %s", out)
	}

	// La vedono: creatore, elenco, gruppo, stakeholder, amministratore, auditor (anche il figlio).
	for name, u := range map[string]*user{"ed": e.ed, "elenco": elenco, "gruppo": gruppo, "stake": stake, "admin": e.admin, "auditor": auditor} {
		for _, k := range []string{rKey, cKey} {
			u.do("GET", "/api/v1/elements/"+k, nil, http.StatusOK)
		}
		raw, _ := json.Marshal(u.do("GET", "/api/v1/elements?q=omega", nil, http.StatusOK))
		if !strings.Contains(string(raw), rKey) {
			t.Fatalf("%s non trova la riservata in ricerca: %s", name, raw)
		}
		raw, _ = json.Marshal(u.do("GET", "/api/v1/elements/"+pKey+"/links", nil, http.StatusOK))
		if !strings.Contains(string(raw), "omega") {
			t.Fatalf("%s non vede la riservata tra i figli della madre: %s", name, raw)
		}
	}
	// Chi la vede ma non può modificare non cambia l'elenco; l'auditor non scrive.
	elenco.do("PUT", "/api/v1/elements/"+rID+"/confidential", map[string]any{"on": true}, http.StatusForbidden)
	// Chi può modificare e la vede cambia l'elenco: ora «altro» (editor) non la vede ancora.
	altro.do("PUT", "/api/v1/elements/"+rID+"/confidential", map[string]any{"on": true}, http.StatusNotFound)
	e.admin.do("PUT", "/api/v1/elements/"+rID+"/confidential", map[string]any{"on": true, "members": []string{altro.member}}, http.StatusOK)
	altro.do("GET", "/api/v1/elements/"+rKey, nil, http.StatusOK)
	altro.do("GET", "/api/v1/elements/"+cKey, nil, http.StatusOK)
	// Il gruppo è uscito dall'elenco.
	diagnose(gruppo, false, false, "")
	gruppo.do("GET", "/api/v1/elements/"+rKey, nil, http.StatusNotFound)

	// Audit e storia.
	var audited int
	if err := e.d.Owner.QueryRow(e.ctx, `select count(*) from audit_log where tenant_id = $1 and action = 'element.confidential' and entity_id = $2`, e.tid, rID).Scan(&audited); err != nil || audited != 2 {
		t.Fatalf("audit della riservatezza: %d %v", audited, err)
	}
	var acts int
	if err := e.d.Owner.QueryRow(e.ctx, `select count(*) from activities where element_id = $1 and kind = 'confidential'`, rID).Scan(&acts); err != nil || acts != 2 {
		t.Fatalf("storia della riservatezza: %d %v", acts, err)
	}

	// Si smarca: torna visibile a tutti, figli compresi.
	e.admin.do("PUT", "/api/v1/elements/"+rID+"/confidential", map[string]any{"on": false}, http.StatusOK)
	for _, k := range []string{rKey, cKey, dKey} {
		lettore.do("GET", "/api/v1/elements/"+k, nil, http.StatusOK)
	}
	if n := e.count(t, `select count(*) from elements where confidential_root_id is not null`); n != 0 {
		t.Fatalf("restano %d elementi riservati dopo lo smarcamento", n)
	}

	// Radice annidata: la figlia marcata a sé resta riservata quando la madre si marca e si smarca,
	// e anche quando viene spostata sotto un'altra madre.
	e.admin.do("PUT", "/api/v1/elements/"+cID+"/confidential", map[string]any{"on": true, "members": []string{elenco.member}}, http.StatusOK)
	e.admin.do("PUT", "/api/v1/elements/"+rID+"/confidential", map[string]any{"on": true, "members": []string{altro.member}}, http.StatusOK)
	altro.do("GET", "/api/v1/elements/"+rKey, nil, http.StatusOK)
	altro.do("GET", "/api/v1/elements/"+cKey, nil, http.StatusNotFound) // vale l'elenco della figlia
	elenco.do("GET", "/api/v1/elements/"+cKey, nil, http.StatusOK)
	e.admin.do("PUT", "/api/v1/elements/"+rID+"/confidential", map[string]any{"on": false}, http.StatusOK)
	lettore.do("GET", "/api/v1/elements/"+rKey, nil, http.StatusOK)
	lettore.do("GET", "/api/v1/elements/"+cKey, nil, http.StatusNotFound)
	setParent(cID, pID)
	lettore.do("GET", "/api/v1/elements/"+cKey, nil, http.StatusNotFound)
	elenco.do("GET", "/api/v1/elements/"+cKey, nil, http.StatusOK)
	_, _ = pID, lID
}
