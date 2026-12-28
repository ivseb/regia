//go:build devtools

package itest

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// notebookEnv è una Discovery con un proprietario, chi modifica, chi legge e un estraneo.
type notebookEnv struct {
	*sgEnv
	owner, editor, reader, stranger *user
	url                             string
}

func newNotebookEnv(t *testing.T, prefix string) *notebookEnv {
	e := &notebookEnv{sgEnv: newSGEnv(t, prefix)}
	a := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	e.owner = e.member("anna", tenant.MemberInput{Roles: []string{"editor"}})
	e.editor = e.member("bruno", tenant.MemberInput{Roles: []string{"editor"}})
	e.reader = e.member("luca", tenant.MemberInput{Roles: []string{"viewer"}})
	e.stranger = e.member("ignoto", tenant.MemberInput{Roles: []string{"editor"}})
	const path = "/api/v1/discovery"
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": true}}, 200)
	id := e.owner.do("POST", path, map[string]any{"tenant": e.tenantID, "action": "create", "title": "Come evolve Regia", "text": "Decidere entro aprile"}, 200)["id"].(string)
	e.url = path + "/" + id
	e.send(e.owner, 1, "invite", map[string]any{"member": e.editor.member, "access": "edit", "reason": "Raccoglie i requisiti"}, 200)
	e.send(e.owner, 2, "invite", map[string]any{"member": e.reader.member, "access": "read", "reason": "Segue i lavori"}, 200)
	return e
}

func (e *notebookEnv) send(u *user, rev int, action string, body map[string]any, status int) map[string]any {
	e.t.Helper()
	body["action"], body["rev"], body["tenant"] = action, rev, e.tenantID
	return u.do("POST", e.url, body, status)
}

func (e *notebookEnv) entry(u *user, action, key string, v map[string]any, status int) map[string]any {
	e.t.Helper()
	// La revisione dell'intera Discovery è volutamente vecchia: per le voci non deve contare.
	return e.send(u, 1, action, map[string]any{"notebook": map[string]any{key: v}}, status)
}

func (e *notebookEnv) list(u *user, key string) []any {
	e.t.Helper()
	return u.do("GET", e.url, nil, 200)[key].([]any)
}

func (e *notebookEnv) file(u *user, name, text string, fields map[string]string, status int) string {
	e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fields["tenant"] = e.tenantID
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = io.WriteString(fw, text)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", u.base+e.url+"/files", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := u.c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != status {
		e.t.Fatalf("file %s: stato %d, atteso %d: %s", name, resp.StatusCode, status, raw)
	}
	if status != 201 {
		return ""
	}
	return strings.Split(strings.Split(string(raw), `"id":"`)[1], `"`)[0]
}

func TestDiscoveryNotebookTopicsAndLeads(t *testing.T) {
	e := newNotebookEnv(t, "notebook")
	topic := e.entry(e.owner, "topic", "topic", map[string]any{"title": "Che cosa è urgente"}, 200)["id"].(string)
	other := e.entry(e.editor, "topic", "topic", map[string]any{"title": "Chi scrive la richiesta"}, 200)["id"].(string)
	e.entry(e.editor, "topic", "topic", map[string]any{"title": "  "}, 422)
	e.entry(e.reader, "topic", "topic", map[string]any{"title": "Non posso"}, 403)
	e.entry(e.stranger, "topic", "topic", map[string]any{"title": "Non la vedo"}, 404)

	// Due persone partono dalla stessa versione: passa la prima, la seconda viene avvisata.
	change := func(known string) map[string]any {
		return map[string]any{"id": topic, "rev": 1, "title": "Che cosa è urgente", "known": known, "state": "open"}
	}
	e.entry(e.owner, "topic", "topic", change("Manca un criterio scritto"), 200)
	e.entry(e.editor, "topic", "topic", change("Lo decide chi insiste"), 409)
	// Il nome accanto a una voce è di chi l'ha cambiata per ultimo, non di chi l'ha creata.
	e.entry(e.editor, "topic", "topic", map[string]any{"id": topic, "rev": 2, "title": "Che cosa è urgente", "known": "Lo decide chi insiste"}, 200)
	if v := e.list(e.owner, "topics")[0].(map[string]any); v["name"] != "bruno" || v["rev"] != 3.0 {
		t.Fatalf("autore della modifica sbagliato: %v", v)
	}

	lead := func(v map[string]any, status int) string {
		t.Helper()
		if v["topic_id"] == nil {
			v["topic_id"] = topic
		}
		id, _ := e.entry(e.editor, "lead", "lead", v, status)["id"].(string)
		return id
	}
	luca := lead(map[string]any{"kind": "person", "title": "Luca Ferri"}, 200)
	supplier := lead(map[string]any{"kind": "supplier", "title": "Fornitore del gestionale", "parent_id": luca, "suggested_by": "Luca Ferri", "state": "waiting"}, 200)
	lead(map[string]any{"kind": "idea", "title": "Due urgenze al mese per divisione"}, 200)
	lead(map[string]any{"kind": "person", "title": "Una persona non si conferma", "state": "unconfirmed"}, 422)
	lead(map[string]any{"kind": "office", "title": "Madre di un altro argomento", "topic_id": other, "parent_id": luca}, 404)

	states := map[string]any{}
	for _, l := range e.list(e.reader, "leads") {
		m := l.(map[string]any)
		states[m["title"].(string)] = m["state"]
		if m["id"] == supplier && (m["waiting_since"] == nil || m["parent_id"] != luca || m["suggested_by"] != "Luca Ferri") {
			t.Fatalf("attesa o origine perse: %v", m)
		}
	}
	if states["Due urgenze al mese per divisione"] != "unconfirmed" || states["Luca Ferri"] != "todo" {
		t.Fatal(states)
	}
	// Una pista senza madre resta: chi ha indicato la strada può sparire, la strada no.
	e.entry(e.editor, "lead_delete", "lead", map[string]any{"id": luca, "rev": 1}, 200)
	if got := len(e.list(e.owner, "leads")); got != 2 {
		t.Fatalf("piste rimaste: %d", got)
	}
	e.send(e.owner, 1, "topic_order", map[string]any{"notebook": map[string]any{"order": []string{other, topic}}}, 200)
	if e.list(e.owner, "topics")[0].(map[string]any)["id"] != other {
		t.Fatal("ordine non salvato")
	}
	e.entry(e.owner, "topic_delete", "topic", map[string]any{"id": topic, "rev": 2}, 409)
	e.entry(e.owner, "topic_delete", "topic", map[string]any{"id": topic, "rev": 3}, 200)
	if len(e.list(e.owner, "leads")) != 0 {
		t.Fatal("le piste di un argomento eliminato restano")
	}
}

func TestDiscoveryNotebookMaterial(t *testing.T) {
	e := newNotebookEnv(t, "material")
	topic := e.entry(e.owner, "topic", "topic", map[string]any{"title": "Fornitori"}, 200)["id"].(string)
	source := func(u *user, v map[string]any, status int) string {
		t.Helper()
		id, _ := e.send(u, 1, "source", v, status)["id"].(string)
		return id
	}
	// Un incontro nasce prima delle note, e le note comuni le scrive chiunque del gruppo.
	meeting := source(e.owner, map[string]any{"kind": "interview", "title": "Acquisti", "text": "", "consent": true}, 200)
	e.entry(e.editor, "material", "material", map[string]any{"source_id": meeting, "topic_id": topic, "held_at": "2027-01-12T15:00:00Z",
		"people": "Sara Villa, Acquisti", "questions": []map[string]any{{"text": "Chi sceglie il fornitore?"}}}, 200)
	source(e.editor, map[string]any{"id": meeting, "version": 1, "kind": "interview", "title": "Acquisti", "text": "Sceglie la divisione, senza elenco.", "consent": true}, 200)
	source(e.owner, map[string]any{"id": meeting, "version": 1, "kind": "interview", "title": "Acquisti", "text": "Versione vecchia", "consent": true}, 409)
	e.entry(e.reader, "material", "material", map[string]any{"source_id": meeting, "rev": 1}, 403)
	// Una nota comune la corregge solo chi l'ha scritta.
	note := source(e.owner, map[string]any{"kind": "note", "title": "Dubbio", "text": "Serve un elenco unico?", "consent": true}, 200)
	source(e.editor, map[string]any{"id": note, "version": 1, "kind": "note", "title": "Dubbio", "text": "Cambiata da altri", "consent": true}, 409)
	e.entry(e.editor, "material", "material", map[string]any{"source_id": note, "topic_id": topic}, 403)
	linked := source(e.editor, map[string]any{"kind": "note", "title": "Legata", "text": "Nota legata all'argomento", "consent": true,
		"notebook": map[string]any{"material": map[string]any{"topic_id": topic}}}, 200)
	source(e.editor, map[string]any{"kind": "note", "title": "Persa", "text": "Argomento inesistente", "consent": true,
		"notebook": map[string]any{"material": map[string]any{"topic_id": meeting}}}, 404)
	if v := e.reader.raw(e.url, 200); !strings.Contains(v, `"source_id":"`+linked+`","topic_id":"`+topic) || strings.Contains(v, "Persa") {
		t.Fatal("nota e argomento non salvati insieme")
	}
	secret := source(e.owner, map[string]any{"kind": "note", "title": "Solo mia", "text": "Parola segretissima", "private": true}, 200)
	e.entry(e.owner, "material", "material", map[string]any{"source_id": secret, "people": "Nome riservato"}, 200)

	e.file(e.reader, "x.txt", "testo", map[string]string{"kind": "document", "consent": "true"}, 403)
	e.file(e.editor, "vuoto.txt", "   ", map[string]string{"kind": "document", "consent": "true"}, 422)
	vtt := "WEBVTT\n\n00:12:40.000 --> 00:12:44.000\n<v Sara Villa>Lo stesso fornitore ha due prezzi.</v>\n"
	call := e.file(e.editor, "call.vtt", vtt, map[string]string{"kind": "minutes", "consent": "true", "meeting": meeting}, 201)
	// La trascrizione è dell'incontro: per l'assistente ha la sua data, non quella in cui è stata caricata.
	if err := needDB(t).InTenant(context.Background(), e.tenantID, db.TenantOpts{Member: e.owner.member}, func(tx pgx.Tx) error {
		sources, err := discovery.SourcesForAssistant(context.Background(), tx, strings.TrimPrefix(e.url, "/api/v1/discovery/"), false)
		at := slices.IndexFunc(sources, func(s discovery.AssistantSource) bool { return s.ID == call })
		if at < 0 || sources[at].HeldAt == nil || sources[at].HeldAt.UTC().Format(time.DateOnly) != "2027-01-12" {
			t.Errorf("la trascrizione non ha la data dell'incontro: %+v", sources)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Fuori da un incontro la data la propone il nome del file, e chi l'ha caricato la corregge.
	dated := e.file(e.editor, "Verbale 5 maggio 2025.txt", "Si decide a giugno", map[string]string{"kind": "document", "consent": "true"}, 201)
	held := func() any {
		for _, m := range e.list(e.reader, "materials") {
			if m := m.(map[string]any); m["source_id"] == dated {
				return m["held_at"]
			}
		}
		return nil
	}
	if got, _ := held().(string); !strings.HasPrefix(got, "2025-05-05") {
		t.Fatalf("data dal nome del file: %v", got)
	}
	e.entry(e.editor, "material", "material", map[string]any{"source_id": dated, "rev": 1, "held_at": "2025-05-12T12:00:00Z"}, 200)
	if got, _ := held().(string); !strings.HasPrefix(got, "2025-05-12") {
		t.Fatalf("data corretta a mano: %v", got)
	}
	private := e.file(e.owner, "riservato.txt", "Contratto segretissima clausola", map[string]string{"kind": "document", "private": "true"}, 201)
	if got := e.reader.raw(e.url+"/files/"+call, 200); got != vtt {
		t.Fatalf("originale diverso: %q", got)
	}
	e.reader.raw(e.url+"/files/"+private, 404)
	e.stranger.raw(e.url+"/files/"+call, 404)
	e.owner.raw(e.url+"/files/"+private, 200)

	view := e.reader.raw(e.url, 200)
	if strings.Contains(view, "Nome riservato") || strings.Contains(view, "riservato.txt") || !strings.Contains(view, "Sara Villa, Acquisti") || !strings.Contains(view, `"meeting_id":"`+meeting) {
		t.Fatal("dati delle fonti sbagliati per chi legge")
	}
	if hits := e.reader.raw(e.url+"/search?q=due+prezzi", 200); !strings.Contains(hits, call) || !strings.Contains(hits, "Sara Villa") {
		t.Fatal(hits)
	}
	if hits := e.reader.raw(e.url+"/search?q=segretissima", 200); strings.Contains(hits, "passage") {
		t.Fatal("la ricerca trova fonti private: " + hits)
	}
	e.stranger.raw(e.url+"/search?q=prezzi", 404)
	// Chi vede una fonte lo decide solo chi l'ha scritta, e solo lui la elimina.
	change := func(u *user, action, id string, v map[string]any, status int) {
		t.Helper()
		v["id"], v["version"] = id, 1
		e.send(u, 1, action, v, status)
	}
	change(e.editor, "source_visibility", secret, map[string]any{"consent": true}, 409)
	change(e.owner, "source_visibility", secret, map[string]any{}, 403)
	change(e.owner, "source_visibility", secret, map[string]any{"consent": true}, 200)
	if v := e.reader.raw(e.url, 200); !strings.Contains(v, "Nome riservato") || !strings.Contains(v, `"excerpt":"Parola segretissima"`) {
		t.Fatal("nota condivisa non visibile al gruppo")
	}
	change(e.owner, "source_visibility", secret, map[string]any{"private": true}, 200)
	change(e.editor, "source_delete", note, map[string]any{}, 409)
	change(e.reader, "source_delete", note, map[string]any{}, 403)
	change(e.editor, "source_delete", call, map[string]any{}, 200)
	e.editor.raw(e.url+"/files/"+call, 404)
	if v := e.reader.raw(e.url, 200); strings.Contains(v, "Nome riservato") || strings.Contains(v, call) || !strings.Contains(v, meeting) {
		t.Fatal("fonte eliminata o tornata personale ancora visibile")
	}
	rev := int(e.owner.do("GET", e.url, nil, 200)["space"].(map[string]any)["rev"].(float64))
	e.send(e.owner, rev, "archive", map[string]any{}, 200)
	e.entry(e.owner, "topic", "topic", map[string]any{"title": "Archiviata"}, 403)
	e.file(e.owner, "tardi.txt", "testo", map[string]string{"kind": "document", "consent": "true"}, 403)
}
