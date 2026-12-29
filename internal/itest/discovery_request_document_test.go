//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"regia/internal/devtools/fakeai"
)

type documentEnv struct {
	*notebookEnv
	app string
}

func newDocumentEnv(t *testing.T, prefix string) *documentEnv {
	e := &documentEnv{notebookEnv: newNotebookEnv(t, prefix)}
	discoveryModel(e.sgEnv)
	a := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": true, "architecture": true, "demand": true, "projects": true}}, 200)
	e.app = a.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Gestore pratiche"}, http.StatusCreated)["id"].(string)
	e.send(e.owner, 3, "source", map[string]any{"kind": "note", "title": "Primo incontro", "text": pictureCall + "\nIl gestore pratiche si usa dagli uffici", "consent": true}, 200)
	return e
}

func (e *documentEnv) document(u *user) (doc, census map[string]any) {
	e.t.Helper()
	out := u.do("GET", e.url+"/document", nil, 200)
	return out["document"].(map[string]any), out["census"].(map[string]any)
}

func (e *documentEnv) write(rev float64) map[string]any {
	e.t.Helper()
	e.send(e.editor, 1, "document", map[string]any{"consent": true}, 200)
	for range 100 {
		if d, _ := e.document(e.owner); d["state"] == "done" && d["rev"].(float64) >= rev {
			return d
		}
		time.Sleep(50 * time.Millisecond)
	}
	e.t.Fatal("documento non scritto")
	return nil
}

func (e *documentEnv) onDocument(u *user, action string, body map[string]any, status int) map[string]any {
	e.t.Helper()
	return e.send(u, 1, action, map[string]any{"document": body}, status)
}

// publish manda in Demand la bozza così com'è adesso.
func (e *documentEnv) publish(id string) {
	e.t.Helper()
	view := e.owner.do("GET", e.url, nil, 200)
	rev := int(view["space"].(map[string]any)["rev"].(float64))
	e.send(e.owner, rev, "publish", map[string]any{"selected": []string{id}, "version": rowWith(view["records"], "id", id)["version"], "consent": true}, 200)
}

func (e *documentEnv) request(key string) map[string]any {
	e.t.Helper()
	return e.owner.do("GET", "/api/v1/elements/"+key, nil, 200)["element"].(map[string]any)
}

func rowWith(list any, key, value string) map[string]any {
	for _, v := range list.([]any) {
		if x := v.(map[string]any); x[key] == value {
			return x
		}
	}
	return nil
}

func TestDiscoveryDocumentKeepsWhatPeopleWrote(t *testing.T) {
	e := newDocumentEnv(t, "ddoc")
	// Il documento nasce dal quadro: senza, non si può chiedere.
	e.send(e.editor, 1, "document", map[string]any{"consent": true}, 422)
	e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 200)
	e.waitPicture("done", 1)
	e.send(e.reader, 1, "document", map[string]any{"consent": true}, 403)
	e.send(e.editor, 1, "document", map[string]any{}, 403)
	d := e.write(1)
	scope, apps := rowWith(d["parts"], "key", "scope"), d["apps"].([]any)
	if scope == nil || !strings.Contains(scope["text"].(string), "- Ogni pratica passa da quattro uffici") || len(scope["cites"].([]any)) != 1 {
		t.Fatal(d["parts"])
	}
	times := rowWith(d["parts"], "key", "times")["text"].(string)
	if !strings.HasPrefix(times, "| Che cosa | Che cosa sappiamo | Che cosa manca |\n| --- | --- | --- |\n| Quando |") {
		t.Fatal(times)
	}
	known := rowWith(apps, "id", e.app)
	if len(apps) != 2 || known["name"] != "Gestore pratiche" || known["effect"] != "change" || rowWith(apps, "name", "App per i clienti")["effect"] != "new" {
		t.Fatal(apps)
	}
	if _, census := e.document(e.reader); census[e.app].(map[string]any)["code"] != false {
		t.Fatal(census)
	}

	// Chi scrive cambia, aggiunge e toglie; chi legge no.
	part := func(key, before, text string) map[string]any {
		return map[string]any{"key": key, "before": before, "text": text}
	}
	e.onDocument(e.reader, "document_part", part("scope", scope["text"].(string), "Mio"), 403)
	e.onDocument(e.stranger, "document_part", part("scope", "", "Mio"), 404)
	e.onDocument(e.editor, "document_part", part("scope", "un testo vecchio", "Mio"), 409)
	e.onDocument(e.editor, "document_part", part("scope", scope["text"].(string), "Solo seguire la pratica"), 200)
	e.onDocument(e.editor, "document_part", part("inventata", "", "Testo"), 404)
	e.onDocument(e.editor, "document_part", map[string]any{"text": "Senza titolo"}, 422)
	e.onDocument(e.editor, "document_part", map[string]any{"title": "Fornitori", "text": "Da scegliere con una gara"}, 200)
	e.onDocument(e.editor, "document_drop", map[string]any{"piece": "part:goals"}, 200)
	e.onDocument(e.editor, "document_drop", map[string]any{"piece": "app:~app per i clienti"}, 200)
	e.onDocument(e.editor, "document_app", map[string]any{"piece": known["piece"], "app": map[string]any{"id": e.app, "name": "Un altro nome", "effect": "same", "note": "Si legge soltanto"}}, 200)
	e.onDocument(e.editor, "document_app", map[string]any{"app": map[string]any{"name": "Archivio foto", "effect": "forse"}}, 422)
	e.onDocument(e.editor, "document_app", map[string]any{"app": map[string]any{"name": "Archivio foto", "effect": "unsure"}}, 200)

	// Una frase dell'AI si corregge come il resto, e resta quando il documento si riscrive.
	archive := map[string]any{"id": e.app, "name": "x", "effect": "same", "note": "Si legge soltanto", "said": "Lo usano anche le filiali", "own": true}
	e.onDocument(e.editor, "document_app", map[string]any{"piece": known["piece"], "app": archive}, 200)

	d = e.write(2)
	last := fakeai.Requests("fake-deep")
	text := last[len(last)-1].Messages[0].Text
	for _, want := range []string{"A1 Gestore pratiche:", "non contraddire:\n- Solo seguire la pratica", "non riproporle:\n- App per i clienti", "- Gestore pratiche: Si legge soltanto Lo usano anche le filiali"} {
		if !strings.Contains(text, want) {
			t.Errorf("manca %q in\n%s", want, text)
		}
	}
	scope, apps = rowWith(d["parts"], "key", "scope"), d["apps"].([]any)
	if scope["text"] != "Solo seguire la pratica" || scope["by"] == nil || scope["newer"] != nil || rowWith(d["parts"], "key", "goals") != nil || rowWith(d["parts"], "title", "Fornitori") == nil {
		t.Fatal(d["parts"])
	}
	if x := rowWith(apps, "id", e.app); len(apps) != 2 || x["effect"] != "same" || x["name"] != "Gestore pratiche" || x["said"] != "Lo usano anche le filiali" || rowWith(apps, "name", "App per i clienti") != nil {
		t.Fatal(apps)
	}
	if len(d["removed"].([]any)) != 2 {
		t.Fatal(d["removed"])
	}
	e.onDocument(e.editor, "document_restore", map[string]any{"piece": "part:goals"}, 200)

	// Cambia il materiale: chi aveva scritto tiene il suo testo e vede quello nuovo dell'AI.
	e.send(e.owner, 1, "source", map[string]any{"kind": "note", "title": "Secondo incontro", "text": "Le foto pesano più di quanto si pensava", "consent": true}, 200)
	e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 200)
	e.waitPicture("done", 2)
	if d, _ := e.document(e.owner); d["stale"] != true {
		t.Fatal("il quadro è cambiato: il documento va detto vecchio")
	}
	d = e.write(3)
	scope = rowWith(d["parts"], "key", "scope")
	if scope["text"] != "Solo seguire la pratica" || !strings.Contains(scope["newer"].(string), "Le foto pesano") || rowWith(d["parts"], "key", "goals") == nil {
		t.Fatal(scope)
	}
	// Una fonte tolta: ciò che ha scritto l'AI sparisce, ciò che ha scritto una persona resta.
	for _, v := range e.list(e.owner, "sources") {
		if s := v.(map[string]any); s["title"] == "Secondo incontro" {
			e.send(e.owner, 1, "source_delete", map[string]any{"id": s["id"], "version": s["version"]}, 200)
		}
	}
	d, _ = e.document(e.owner)
	if parts := d["parts"].([]any); d["gone"] != true || len(parts) != 2 || rowWith(parts, "key", "scope")["newer"] != nil {
		t.Fatal(d)
	}
}

// Una domanda che ha già una risposta arriva a chi scrive il documento come chiusa, non fra le cose da chiarire.
func TestDiscoveryDocumentKnowsTheAnswers(t *testing.T) {
	e := newDocumentEnv(t, "dask")
	e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 200)
	gap := ofKind(e.waitPicture("done", 1), "gap")[0]
	question := gap["text"].(string)
	later := func(rev float64) string {
		text, _ := rowWith(e.write(rev)["parts"], "key", "later")["text"].(string)
		return text
	}
	if !strings.Contains(later(1), question) {
		t.Fatal("la domanda aperta deve comparire")
	}
	e.confirm(e.editor, map[string]any{"changes": []any{map[string]any{"do": "answer", "on": gap["id"], "text": "Nessuno, si guarda il lunedì"}}}, 200)
	if got := later(2); strings.Contains(got, question) {
		t.Fatal(got)
	}
	if text := lastPrompt(); !strings.Contains(text, "[ha già risposta · "+question+"] Nessuno, si guarda il lunedì") {
		t.Fatal(text)
	}
}

func TestDiscoveryDocumentOpensOrEnrichesARequest(t *testing.T) {
	e := newDocumentEnv(t, "dreq")
	e.send(e.editor, 1, "document_request", map[string]any{}, 409)
	e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 200)
	e.waitPicture("done", 1)
	e.write(1)
	record := func(id string) map[string]any {
		return rowWith(e.owner.do("GET", e.url, nil, 200)["records"], "id", id)
	}
	id := e.send(e.owner, 1, "document_request", map[string]any{}, 200)["id"].(string)
	draft := record(id)["content"].(map[string]any)
	body := draft["body"].(string)
	// Il perché è la descrizione; il resto va nei campi della richiesta, ciascuno con i suoi pezzi, e nelle domande.
	if body != "Si lavora ancora a mano." || len(draft["questions"].([]any)) == 0 {
		t.Fatal(draft)
	}
	scope := rowWith(draft["fields"], "key", "perimetro_vincoli")["text"].(string)
	if !strings.Contains(scope, "- **Gestore pratiche** (da cambiare)") || strings.Index(scope, "**Applicazioni toccate**") > strings.Index(scope, "**Aree coinvolte**") {
		t.Fatal(scope)
	}
	e.publish(id)
	link := e.list(e.owner, "links")[0].(map[string]any)
	key := link["demand"].(string)
	req := e.request(key)
	if req["body_text"] != body || req["fields"].(map[string]any)["perimetro_vincoli"] != scope {
		t.Fatal(req)
	}
	asked := e.owner.do("GET", "/api/v1/demand/requests/"+key+"/questions", nil, 200)["items"].([]any)
	if len(asked) != len(draft["questions"].([]any)) || asked[0].(map[string]any)["question"] != draft["questions"].([]any)[0].(map[string]any)["question"] {
		t.Fatal(asked)
	}
	impacts := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword).do("GET", "/api/v1/demand/requests/"+key+"/ai-impacts", nil, 200)["proposals"].([]any)
	if len(impacts) != 1 {
		t.Fatal(impacts)
	}
	// Il documento cambia: la stessa richiesta si aggiorna, senza crearne un'altra.
	d, _ := e.document(e.owner)
	e.onDocument(e.owner, "document_part", map[string]any{"key": "summary", "before": rowWith(d["parts"], "key", "summary")["text"], "text": "In breve, a mano"}, 200)
	if again := e.send(e.owner, 1, "document_request", map[string]any{}, 200)["id"]; again != id {
		t.Fatal(again)
	}
	e.publish(id)
	if req = e.request(key); !strings.HasPrefix(req["body_text"].(string), "In breve, a mano") {
		t.Fatal(req["body_text"])
	}
}

func TestDiscoveryDocumentKeepsTheTextOfAnExistingRequest(t *testing.T) {
	e := newDocumentEnv(t, "dold")
	old := e.owner.do("POST", "/api/v1/demand/requests", map[string]any{"title": "App sinistri", "description": "La vuole la direzione."}, http.StatusCreated)
	key := old["key"].(string)
	e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 200)
	e.waitPicture("done", 1)
	e.write(1)
	e.onDocument(e.owner, "document_request", map[string]any{"request": "INESISTENTE-1"}, 404)
	// In uno spazio ad accesso ristretto il testo resta lì, anche se chi lo porta lo può leggere.
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := testDB.Owner.Exec(context.Background(), sql, append([]any{e.tenantID, old["id"]}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	space := func(access string) {
		t.Helper()
		exec(`update spaces set settings = settings || jsonb_build_object('access', $3::text)
			where tenant_id = $1 and id = (select space_id from elements where id = $2)`, access)
	}
	exec(`insert into role_assignments (tenant_id, role_id, member_id, space_id)
		select $1, r.id, $3, el.space_id from roles r, elements el where r.tenant_id = $1 and r.key = 'editor' and el.id = $2`, e.owner.member)
	space("restricted")
	e.onDocument(e.owner, "document_request", map[string]any{"request": key}, http.StatusUnprocessableEntity)
	space("open")
	id := e.onDocument(e.owner, "document_request", map[string]any{"request": key}, 200)["id"].(string)
	view := e.owner.do("GET", e.url, nil, 200)
	draft := rowWith(view["records"], "id", id)
	link := rowWith(view["links"], "id", id)
	body := draft["content"].(map[string]any)["body"].(string)
	if link["demand"] != key || link["locked"] != false || draft["version"].(float64) <= link["version"].(float64) || !strings.HasPrefix(body, "La vuole la direzione.\n\nSi lavora ancora a mano.") {
		t.Fatal(link, draft)
	}
	// Finché non si manda, la richiesta resta com'era.
	if req := e.request(key); req["body_text"] != "La vuole la direzione." {
		t.Fatal(req["body_text"])
	}
	e.publish(id)
	if req := e.request(key); req["body_text"] != body || req["title"] != "App sinistri" {
		t.Fatal(req)
	}
	if n := len(e.list(e.owner, "links")); n != 1 {
		t.Fatal(n)
	}
}
