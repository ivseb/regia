//go:build devtools

package itest

import (
	"strings"
	"testing"

	"regia/internal/ai"
	"regia/internal/devtools/fakeai"
	"regia/internal/platform/tenant"
)

type talkEnv struct {
	*sgEnv
	admin, business, colleague *user
}

const guidesURL = "/api/v1/demand/guides"

func newTalkEnv(t *testing.T, prefix string) *talkEnv {
	e := &talkEnv{sgEnv: newSGEnv(t, prefix)}
	e.admin = login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	e.business = e.member("paola", tenant.MemberInput{MemberType: "requester", Roles: []string{"requester"}})
	e.colleague = e.member("carlo", tenant.MemberInput{MemberType: "requester", Roles: []string{"requester"}})
	e.admin.do("PUT", "/api/v1/tenant/guided-drafts", map[string]any{"tenant": e.tenantID, "enabled": true}, 200)
	e.model("fake-deep")
	return e
}

func (e *talkEnv) model(name string) {
	e.t.Helper()
	p := e.admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Prova " + name}, 201)
	level := map[string]any{"provider_id": p["id"], "model": name}
	e.admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": level, "fast": level}, 200)
}

func (e *talkEnv) start(u *user, text string) string {
	e.t.Helper()
	return guidesURL + "/" + u.do("POST", guidesURL, map[string]any{"tenant": e.tenantID, "text": text}, 200)["id"].(string)
}

func (e *talkEnv) talk(u *user, url string, turn int, body map[string]any, status int) map[string]any {
	e.t.Helper()
	body["tenant"], body["turn"] = e.tenantID, turn
	return u.do("POST", url+"/talk", body, status)
}

func (e *talkEnv) edit(u *user, url string, d map[string]any, field, text string, status int) map[string]any {
	e.t.Helper()
	return u.do("PATCH", url, map[string]any{"tenant": e.tenantID, "revision": d["revision"], "field": field, "text": text}, status)
}

func answersOf(d map[string]any) map[string]any { m, _ := d["answers"].(map[string]any); return m }

func lastTurn(d map[string]any) map[string]any {
	turns, _ := d["turns"].([]any)
	m, _ := turns[len(turns)-1].(map[string]any)
	return m
}

// Una persona racconta il bisogno dal portale: la richiesta si riempie, le sue correzioni restano, «non lo so» non la
// ferma, le voci obbligatorie del modulo entrano nella conversazione e il modulo arriva già compilato.
func TestGuidedTalkFromPortal(t *testing.T) {
	e := newTalkEnv(t, "talkp")
	e.admin.do("POST", "/api/v1/fields", map[string]any{"key": "area", "name": "Area", "data_type": "enum", "options": []map[string]any{{"name": "Sinistri"}, {"name": "Polizze"}}}, 201)
	e.admin.do("PUT", "/api/v1/fields/area/types/business_request", map[string]any{}, 200)
	const entry = "business_request"
	e.admin.do("PUT", "/api/v1/portal/catalog/"+entry, map[string]any{"form": map[string]any{"steps": []map[string]any{{"title": "Dove", "fields": []map[string]any{{"key": "area", "required": true}, {"key": "desired_date", "std": true}}}}}}, 200)
	e.admin.do("POST", "/api/v1/portal/catalog/"+entry+"/publish", nil, 200)

	url := e.start(e.business, "I clienti ci chiamano di continuo per sapere se abbiamo ricevuto i documenti.")
	e.talk(e.business, url, 0, map[string]any{"entry": entry}, 403)                   // manca il consenso
	e.talk(e.colleague, url, 0, map[string]any{"consent": true, "text": "ciao"}, 404) // la bozza non è sua
	d := e.talk(e.business, url, 0, map[string]any{"consent": true, "entry": entry}, 200)
	if a, turn := answersOf(d), lastTurn(d); a["title"] == "" || a["summary"] == "" || turn["about"] != "weight" || len(turn["choices"].([]any)) != 3 || !strings.HasPrefix(turn["said"].(string), "I clienti") {
		t.Fatalf("primo scambio: %v", d)
	}
	e.talk(e.business, url, 0, map[string]any{"text": "di nuovo"}, 409) // due invii dello stesso scambio
	e.edit(e.business, url, d, "goal", "Un messaggio al cliente.", 200)
	d = e.talk(e.business, url, 1, map[string]any{"unknown": true, "entry": entry}, 200)
	if turn := lastTurn(d); answersOf(d)["weight"] != "Da chiarire." || turn["ask_who"] == "" || turn["ask_text"] == "" || turn["about"] != "form.area" {
		t.Fatalf("non lo so: %v", d)
	}
	d = e.talk(e.business, url, 2, map[string]any{"text": "Sinistri", "entry": entry}, 200)
	if answersOf(d)["form.area"] != "Sinistri" || answersOf(d)["goal"] != "Un messaggio al cliente." {
		t.Fatalf("modulo e correzione: %v", answersOf(d))
	}
	d = e.edit(e.business, url, d, "weight", "", 200) // una frase che non serve si toglie
	if _, still := answersOf(d)["weight"]; still {
		t.Fatal("campo non svuotato")
	}
	e.edit(e.business, url, d, "title", "", 422)
	e.edit(e.business, url, d, "form.altro", "x", 404)
	sent := e.business.do("PATCH", url, map[string]any{"tenant": e.tenantID, "revision": d["revision"], "field": "publish", "entry": entry, "title": "Avvisi ai clienti", "text": "Il racconto"}, 200)
	portal := e.business.do("GET", "/api/v1/portal", nil, 200)
	draft, _ := portal["drafts"].([]any)[0].(map[string]any)
	data, _ := draft["data"].(map[string]any)
	fields, _ := data["fields"].(map[string]any)
	if sent["portal"] != draft["id"] || data["description"] != "Il racconto" || fields["area"] == nil || fields["area"] == "Sinistri" || draft["step"] != 20.0 {
		t.Fatalf("modulo precompilato: %v", draft)
	}
	e.talk(e.business, url, 3, map[string]any{"text": "ancora"}, 409) // consegnata al modulo
}

// Dentro una bozza condivisa ognuno dà il proprio consenso; chi legge soltanto non può raccontare; se l'AI non risponde
// il racconto resta e si riprova; la data detta arriva sulla richiesta.
func TestGuidedTalkSharedAndDown(t *testing.T) {
	e := newTalkEnv(t, "talks")
	owner := e.member("anna", tenant.MemberInput{Roles: []string{"editor"}})
	reader := e.member("luca", tenant.MemberInput{Roles: []string{"viewer"}})
	reader.do("GET", guidesURL, nil, 403)
	fakeai.Program("racconto-giu", fakeai.Step{Err: &ai.ProviderError{Code: "network", Msg: "spento"}})
	e.model("scenario:racconto-giu")
	url := e.start(owner, "Serve un avviso ai clienti")
	e.talk(owner, url, 0, map[string]any{"consent": true}, 503)
	if d := owner.do("GET", url, nil, 200); len(d["turns"].([]any)) != 0 || answersOf(d)["idea"] != "Serve un avviso ai clienti" {
		t.Fatalf("bozza dopo l'errore: %v", d)
	}
	e.model("fake-deep")
	read := owner.upload(guidesURL+"/file", "mail.txt", []byte("Da: Rossi\nI clienti telefonano."), "", 200)
	owner.upload(guidesURL+"/file", "foto.png", []byte{1, 2, 3}, "", 422)
	d := e.talk(owner, url, 0, map[string]any{"consent": true, "file": read}, 200)
	if answersOf(d)["example"] != "Dal file mail.txt" || lastTurn(d)["file"] != "mail.txt" {
		t.Fatalf("file: %v", d)
	}
	e.edit(owner, url, d, "invite", e.colleague.member, 200)
	e.talk(e.colleague, url, 1, map[string]any{"text": "Decine al giorno"}, 403)
	d = e.talk(e.colleague, url, 1, map[string]any{"text": "Decine al giorno", "consent": true}, 200)
	if lastTurn(d)["author"] != "carlo" || answersOf(d)["weight"] != "Decine al giorno" {
		t.Fatalf("collega: %v", d)
	}
	d = e.talk(owner, url, 2, map[string]any{"text": "A fine settembre"}, 200)
	if lastTurn(d)["question"] != "" || answersOf(d)["by"] != "2027-09-30" {
		t.Fatalf("fine: %v", d)
	}
	out := owner.do("PATCH", url, map[string]any{"tenant": e.tenantID, "revision": d["revision"], "field": "publish", "title": "Avvisi ai clienti", "text": "Il racconto"}, 200)
	el, _ := owner.do("GET", "/api/v1/elements/"+out["published"].(string), nil, 200)["element"].(map[string]any)
	if el["title"] != "Avvisi ai clienti" {
		t.Fatalf("richiesta: %v", el)
	}
	var due string
	if err := testDB.Owner.QueryRow(t.Context(), `select desired_date::text from ext_demand where element_id = $1`, el["id"]).Scan(&due); err != nil || due != "2027-09-30" {
		t.Fatalf("data desiderata: %s %v", due, err)
	}
	other := newTalkEnv(t, "talkx")
	other.admin.do("GET", url, nil, 404)
}
