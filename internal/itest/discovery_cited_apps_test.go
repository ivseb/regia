//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"

	"regia/internal/devtools/fakeai"
)

// Le applicazioni del documento arrivano tutte sulla richiesta: quella da cambiare come impatto proposto con la sintesi
// delle modifiche, le altre in un elenco da cui si collegano o si tolgono.
func TestDiscoveryDocumentAppsReachTheRequest(t *testing.T) {
	e := newDocumentEnv(t, "dapps")
	e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 200)
	e.waitPicture("done", 1)
	e.write(1)
	d, _ := e.document(e.owner)
	id := e.send(e.owner, 1, "document_request", map[string]any{}, 200)["id"].(string)
	e.publish(id)
	key := e.list(e.owner, "links")[0].(map[string]any)["demand"].(string)
	admin := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	base := "/api/v1/demand/requests/" + key
	analysis := func() map[string]any { return admin.do("GET", base+"/analysis", nil, 200) }
	proposals := func() []any { return admin.do("GET", base+"/ai-impacts", nil, 200)["proposals"].([]any) }

	cited := analysis()["cited"].([]any)
	if len(cited) != len(d["apps"].([]any)) || len(cited) != 2 {
		t.Fatal(cited)
	}
	known, fresh := rowWith(cited, "name", "Gestore pratiche"), rowWith(cited, "name", "App per i clienti")
	if known["registered"] != true || known["application_id"] != e.app || fresh["registered"] != false || fresh["effect"] != "new" ||
		fresh["note"] != "È la prima app dell’azienda." {
		t.Fatal(known, fresh)
	}

	// La sintesi viene dai requisiti, che stanno nei campi della richiesta e non nella descrizione.
	p := proposals()[0].(map[string]any)
	if p["application_id"] != e.app || p["changes"] != "" {
		t.Fatal(p)
	}
	at := base + "/ai-impacts/" + p["id"].(string) + "/changes"
	written := admin.do("POST", at, nil, 200)["proposals"].([]any)[0].(map[string]any)["changes"].(string)
	if !strings.HasPrefix(written, "- Fare in modo che valga: ") {
		t.Fatal(written)
	}
	calls := fakeai.Requests(fakeai.ModelDeep)
	if text := calls[len(calls)-1].Messages[0].Text; !strings.Contains(text, "applicazione: Gestore pratiche") {
		t.Fatal(text)
	}
	admin.do("PUT", at, map[string]any{"changes": strings.Repeat("a", 4001)}, http.StatusUnprocessableEntity)
	const byHand = "- Far leggere le pratiche anche all'app"
	admin.do("PUT", at, map[string]any{"changes": byHand}, 200)

	// Riconosciuta nel catalogo, l'applicazione da creare diventa un impatto proposto.
	app := admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "App clienti"}, http.StatusCreated)["id"]
	link := "/api/v1/demand/cited-applications/" + fresh["id"].(string)
	admin.do("PATCH", link, map[string]any{"application_id": e.app[:8]}, http.StatusUnprocessableEntity)
	admin.do("PATCH", link, map[string]any{"application_id": app}, http.StatusNoContent)
	if added := rowWith(proposals(), "application_id", app.(string)); added == nil || added["change_kind"] != "new" {
		t.Fatal(proposals())
	}

	// Creato l'impatto, la sintesi resta scritta lì e l'applicazione esce dall'elenco.
	admin.do("POST", base+"/ai-impacts/decide", map[string]any{"accept": []any{map[string]any{"id": p["id"]}}}, 200)
	now := analysis()
	if impact := rowWith(now["impacts"], "application_id", e.app); impact == nil || impact["technical_note"] != byHand {
		t.Fatal(now["impacts"])
	}
	if rowWith(now["cited"], "name", "Gestore pratiche") != nil {
		t.Fatal(now["cited"])
	}

	// Tolta a mano, non torna quando la richiesta si aggiorna dal documento.
	admin.do("DELETE", link, nil, http.StatusNoContent)
	e.onDocument(e.owner, "document_part", map[string]any{"key": "summary", "before": rowWith(d["parts"], "key", "summary")["text"], "text": "In breve, a mano"}, 200)
	e.send(e.owner, 1, "document_request", map[string]any{}, 200)
	e.publish(id)
	if left := analysis()["cited"].([]any); len(left) != 0 {
		t.Fatal(left)
	}
}
