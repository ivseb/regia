//go:build devtools

package itest

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"regia/internal/devtools/fakeai"
)

type reachEnv struct {
	*ghEnv
	apps map[string]string
	url  string
	post func(status int, action string, body map[string]any) map[string]any
}

// newReach prepara tre applicazioni, il codice di Ordini e Pagamenti e una Discovery vuota.
func newReach(t *testing.T) *reachEnv {
	e := &reachEnv{ghEnv: newGHEnv(t), apps: map[string]string{}}
	i, _ := e.setup()
	a := e.admin
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"architecture": true, "discovery": true, "devsecops": true}}, 200)
	turnOnDiscoveryModel(a)
	for _, v := range a.do("GET", "/api/v1/architecture/graph", nil, 200)["nodes"].([]any) {
		n := v.(map[string]any)
		e.apps[n["name"].(string)] = n["id"].(string)
	}
	repos := e.repos(i)
	for _, repo := range []string{"esempio/ordini-api", "esempio/pagamenti-api"} {
		r := repos[repo]
		e.fg.SetFile(repo, "main", "status.go", []byte("package status\n\n// ORDERS.STATUS.CHANGED\nvar known = \"videoperizia\" // parla con Catalogo web"))
		a.do("PUT", "/api/v1/devsecops/elements/"+r["application"].(map[string]any)["id"].(string)+"/sources",
			map[string]any{"repository": r["id"], "branch": "main", "enabled": true, "reason": "Verifica del codice della simulazione"}, 200)
	}
	c := map[string]any{"tenant": e.ten.TenantID, "action": "create", "title": "Stati", "text": "Uno stato nuovo della pratica"}
	e.url = "/api/v1/discovery/" + a.do("POST", "/api/v1/discovery", c, 200)["id"].(string)
	e.post = func(status int, action string, body map[string]any) map[string]any {
		body["tenant"], body["action"], body["rev"] = e.ten.TenantID, action, a.do("GET", e.url, nil, 200)["space"].(map[string]any)["rev"]
		return a.do("POST", e.url, body, status)
	}
	return e
}

func (e *reachEnv) ask(status int, starts ...string) map[string]any {
	return e.post(status, "lookup", map[string]any{"consent": true, "lookup": map[string]any{"kind": "reach", "start": starts, "question": "Aggiungere lo stato videoperizia"}})
}

// Un lavoro che parte da Ordini: Architettura dice chi ne dipende, il codice dice chi va cambiato.
func TestDiscoveryReach(t *testing.T) {
	e := newReach(t)
	a, apps, url, post := e.admin, e.apps, e.url, e.post
	link := func(source, kind, target string) {
		a.do("POST", "/api/v1/architecture/relations", map[string]any{"type": kind, "source": apps[source], "target": apps[target]}, http.StatusCreated)
	}
	link("Pagamenti", "calls_api", "Ordini")
	link("Catalogo web", "reads_data_from", "Pagamenti")
	// Prima di cominciare si vede già dove si passerà, senza AI.
	preview := post(200, "context", map[string]any{"kind": "reach", "text": "strada", "selected": []string{apps["Ordini"]}})["apps"].([]any)
	if got := reachRow(preview, "Catalogo web"); len(preview) != 3 || got["level"] != 2.0 || got["code"] != nil || got["from"] != apps["Pagamenti"] {
		t.Fatal(preview)
	}
	e.ask(422)
	alone := a.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Senza codice"}, http.StatusCreated)["id"].(string)
	e.ask(422, alone)
	found := waitLookup(t, a, url, e.ask(200, apps["Ordini"])["id"].(string))
	if found["state"] != "done" || found["outcome"] != "reach" {
		t.Fatal(found)
	}
	result := found["result"].(map[string]any)
	reach := result["reach"].(map[string]any)
	list := reach["apps"].([]any)
	if o := reachRow(list, "Ordini"); o["verdict"] != "change" || len(o["evidence"].([]any)) != 1 || reachRow(list, "Catalogo web")["verdict"] != "unread" {
		t.Fatal(list)
	}
	// Ordini e Catalogo web non risultano collegati; Pagamenti e Catalogo web sì, quindi non si propone.
	links := reach["links"].([]any)
	if len(links) != 1 || links[0].(map[string]any)["target"] != apps["Catalogo web"] || links[0].(map[string]any)["app"] != apps["Ordini"] {
		t.Fatal(links)
	}
	seen := false
	for _, req := range fakeai.Requests("fake-deep") {
		text := req.Messages[0].Text
		seen = seen || strings.Contains(text, "«ORDERS.STATUS.CHANGED»") && strings.Contains(text, "A2 Pagamenti chiama le API di A1 Ordini")
	}
	if !seen {
		t.Fatal("il modello non ha ricevuto i collegamenti e i nomi in comune")
	}
	body := a.do("GET", url+"/history/"+found["source_id"].(string), nil, 200)["sources"].([]any)[0].(map[string]any)["body"].(string)
	if !strings.Contains(body, "- Ordini: da cambiare.") || !strings.Contains(body, "Ordini ↔ Catalogo web") {
		t.Fatal(body)
	}
	add := map[string]any{"id": found["id"], "link": map[string]any{"app": apps["Ordini"], "target": apps["Catalogo web"], "type": "sends_events_to"}}
	post(200, "reach_link", add)
	post(409, "reach_link", add)
	relations := a.do("GET", "/api/v1/architecture/relations", nil, 200)["items"].([]any)
	if !slices.ContainsFunc(relations, func(v any) bool {
		r := v.(map[string]any)
		return r["type"] == "sends_events_to"
	}) {
		t.Fatal(relations)
	}
	// Nella richiesta le applicazioni da cambiare arrivano come proposte, una volta sola anche se si rimanda.
	draft := post(200, "note", map[string]any{"kind": "candidate", "content": map[string]any{"title": "Videoperizia", "body": "Uno stato nuovo", "confirmed": true}})
	send := map[string]any{"selected": []any{draft["id"]}, "version": 1, "consent": true, "reach": []any{found["id"]}}
	request := post(200, "publish", send)["requests"].([]any)[0].(string)
	post(200, "publish", send)
	proposals := a.do("GET", "/api/v1/demand/requests/"+request+"/ai-impacts", nil, 200)["proposals"].([]any)
	if len(proposals) != 2 || proposals[0].(map[string]any)["sources"].([]any)[0].(map[string]any)["kind"] != "discovery" {
		t.Fatal(proposals)
	}
}

// Senza collegamenti in Architettura la strada si ferma alla partenza: il confronto dei nomi se ne accorge.
func TestDiscoveryReachMissingLink(t *testing.T) {
	e := newReach(t)
	found := waitLookup(t, e.admin, e.url, e.ask(200, e.apps["Ordini"])["id"].(string))
	reach := found["result"].(map[string]any)["reach"].(map[string]any)
	if len(reach["apps"].([]any)) != 1 || !slices.ContainsFunc(reach["links"].([]any), func(v any) bool {
		l := v.(map[string]any)
		return l["target"] == e.apps["Pagamenti"] && strings.Contains(l["how"].(string), "ORDERS.STATUS.CHANGED")
	}) {
		t.Fatal(reach)
	}
	list := fakeai.Requests("fake-deep")
	if text := list[len(list)-1].Messages[0].Text; !strings.Contains(text, "- Ordini e Pagamenti: Nel codice di entrambe compare") {
		t.Fatal("la sintesi non sa che manca un collegamento", text)
	}
}

func reachRow(list []any, name string) map[string]any {
	for _, v := range list {
		if a := v.(map[string]any); a["name"] == name {
			return a
		}
	}
	return nil
}
