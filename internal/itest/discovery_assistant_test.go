//go:build devtools

package itest

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/devtools/fakeai"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/db"
)

const discoveryNote = "Gli Acquisti approvano ogni ordine a mano\nSecondo me il fornitore è lento\nVorrei vedere lo stato senza telefonare\nSenti Carla del controllo di gestione\nChi firma quando il responsabile manca?"

// discoveryModel accende l'AI dell'organizzazione con il modello finto e restituisce chi amministra.
func discoveryModel(e *sgEnv) *user {
	a := login(e.t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	turnOnDiscoveryModel(a)
	return a
}

func turnOnDiscoveryModel(a *user) {
	p := a.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Prova"}, 201)
	level := map[string]any{"provider_id": p["id"], "model": "fake-deep"}
	a.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": level, "fast": level}, 200)
}

// askedWithCompany fa una domanda usando ciò che Regia sa e restituisce il testo arrivato al modello.
func askedWithCompany(t *testing.T, u *user, url, tenantID, question string) string {
	t.Helper()
	answered(t, u, url, u.do("POST", url+"/assist", map[string]any{"tenant": tenantID, "action": "ask", "consent": true, "company": true, "text": question}, 200))
	list := fakeai.Requests("fake-deep")
	return list[len(list)-1].Messages[0].Text
}

func (e *notebookEnv) suggestions(u *user, source string) map[string]map[string]any {
	e.t.Helper()
	out := map[string]map[string]any{}
	for _, v := range u.do("GET", e.url+"/suggestions?source="+source, nil, 200)["items"].([]any) {
		g := v.(map[string]any)
		out[g["kind"].(string)] = g
	}
	return out
}

func (e *notebookEnv) waitReading(u *user, source, state string) map[string]any {
	e.t.Helper()
	var last any
	for range 100 {
		for _, v := range e.list(u, "readings") {
			if r := v.(map[string]any); r["source_id"] == source {
				if last = r; r["state"] == state {
					return r
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	e.t.Fatalf("lettura non %s: %v", state, last)
	return nil
}

func (e *notebookEnv) verdict(u *user, g map[string]any, state string, extra map[string]any, status int) {
	e.t.Helper()
	v := map[string]any{"id": g["id"], "rev": g["rev"], "state": state}
	for k, x := range extra {
		v[k] = x
	}
	e.send(u, 1, "verdict", map[string]any{"verdict": v}, status)
}

func TestDiscoveryReadingAndVerdicts(t *testing.T) {
	e := newNotebookEnv(t, "dreads")
	source := e.send(e.owner, 3, "source", map[string]any{"kind": "note", "title": "Acquisti", "text": discoveryNote, "consent": true}, 200)["id"].(string)
	hidden := e.send(e.owner, 3, "source", map[string]any{"kind": "note", "title": "Mia", "text": discoveryNote + " mia", "private": true}, 200)["id"].(string)
	read := func(u *user, id string, consent bool, status int) {
		t.Helper()
		e.send(u, 1, "read", map[string]any{"id": id, "consent": consent}, status)
	}
	discoveryModel(e.sgEnv)
	read(e.owner, source, false, 403)
	read(e.reader, source, true, 403)
	read(e.stranger, source, true, 404)
	read(e.owner, hidden, true, 422)
	read(e.editor, hidden, true, 404)
	read(e.editor, source, true, 200)
	done := e.waitReading(e.reader, source, "done")
	if done["pending"] != 5.0 {
		t.Fatal(done)
	}
	found := e.suggestions(e.reader, source)
	for _, kind := range []string{"fact", "opinion", "idea", "lead", "question"} {
		if found[kind] == nil || !strings.Contains(discoveryNote, found[kind]["quote"].(string)) {
			t.Fatal(kind, found)
		}
	}
	if len(e.list(e.owner, "topics"))+len(e.list(e.owner, "leads")) != 0 {
		t.Fatal("una proposta è entrata nel quaderno senza conferma")
	}
	fresh := map[string]any{"new_topic": "Come si approva"}
	e.verdict(e.reader, found["fact"], "accepted", fresh, 403)
	e.verdict(e.editor, found["fact"], "accepted", map[string]any{}, 422)
	e.verdict(e.editor, found["fact"], "accepted", fresh, 200)
	e.verdict(e.owner, found["fact"], "discarded", nil, 409)
	// Un titolo che c'è già non crea un doppione.
	e.verdict(e.owner, found["idea"], "accepted", map[string]any{"new_topic": "come si APPROVA", "text": "Stato visibile a chi ordina"}, 200)
	topics := e.list(e.reader, "topics")
	topic := topics[0].(map[string]any)
	if len(topics) != 1 || topic["known"] != "Gli Acquisti approvano ogni ordine a mano\nStato visibile a chi ordina" || !slices.Equal(texts(topic["cites"]), []string{source + ":1"}) {
		t.Fatal(topics)
	}
	at := map[string]any{"topic_id": topic["id"]}
	e.verdict(e.owner, found["lead"], "accepted", at, 200)
	e.verdict(e.owner, found["question"], "accepted", nil, 200)
	e.verdict(e.owner, found["opinion"], "discarded", nil, 200)
	if len(e.list(e.owner, "leads")) != 1 || len(e.list(e.owner, "topics")) != 2 {
		t.Fatal("pista o cosa da capire non create")
	}
	// Tornare indietro toglie solo ciò che la proposta aveva aggiunto.
	now := e.suggestions(e.owner, source)
	for _, kind := range []string{"lead", "question", "idea", "fact"} {
		e.verdict(e.owner, now[kind], "new", nil, 200)
	}
	topics = e.list(e.owner, "topics")
	topic = topics[0].(map[string]any)
	if len(e.list(e.owner, "leads")) != 0 || len(topics) != 1 || topic["known"] != "" || len(texts(topic["cites"])) != 0 {
		t.Fatal(topics)
	}
	// Una nuova lettura non ripropone ciò che è stato scartato.
	read(e.owner, source, true, 200)
	for range 100 {
		if e.waitReading(e.owner, source, "done")["pending"] == 4.0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if g := e.suggestions(e.owner, source)["opinion"]; g["state"] != "discarded" {
		t.Fatal(g)
	}
}

// Un riavvio del servizio interrompe la lettura: un altro giro la riprende appena la prenotazione scade, senza aspettare
// il tempo massimo di una lettura, e dopo troppe interruzioni la chiude.
func TestDiscoveryInterruptedReading(t *testing.T) {
	e := newNotebookEnv(t, "dbreak")
	discoveryModel(e.sgEnv)
	ctx := context.Background()
	add := func(title string) dsc.DueReading {
		id := e.send(e.owner, 3, "source", map[string]any{"kind": "document", "title": title, "text": discoveryNote + "\n" + title, "consent": true}, 200)["id"].(string)
		return dsc.DueReading{TenantID: e.tenantID, DiscoveryID: path.Base(e.url), SourceID: id, MemberID: e.owner.member, Version: 1}
	}
	resumed, broken, next := add("Ripresa"), add("Interrotta"), add("Nuova")
	leaseLeft := func(d dsc.DueReading) (left float64) {
		t.Helper()
		if err := testDB.Owner.QueryRow(ctx, `select extract(epoch from lease-now())::float8 from discovery_readings where source_id=$1`, d.SourceID).Scan(&left); err != nil {
			t.Fatal(err)
		}
		return left
	}
	for _, d := range []dsc.DueReading{resumed, broken} {
		if err := testDB.InTenant(ctx, e.tenantID, db.TenantOpts{Member: e.owner.member}, func(tx pgx.Tx) error {
			ok, err := dsc.ClaimReading(ctx, tx, d)
			if err == nil && !ok {
				t.Error("lettura non presa")
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if left := leaseLeft(d); left <= 30 || left > 120 {
			t.Fatalf("la prenotazione dura %v secondi", left)
		}
	}
	expire := func(d dsc.DueReading, tries int) {
		t.Helper()
		if _, err := testDB.Owner.Exec(ctx, `update discovery_readings set lease=now()-interval '1 sec',tries=$2 where source_id=$1`, d.SourceID, tries); err != nil {
			t.Fatal(err)
		}
	}
	expire(resumed, 1)
	if err := dsc.KeepReading(ctx, testDB.Owner, resumed); err != nil || leaseLeft(resumed) <= 30 {
		t.Fatal("prenotazione non rinnovata", err)
	}
	expire(resumed, 1)
	expire(broken, 3)
	e.send(e.owner, 1, "read", map[string]any{"id": next.SourceID, "consent": true}, 200)
	e.waitReading(e.owner, resumed.SourceID, "done")
	e.waitReading(e.owner, next.SourceID, "done")
	if got := e.waitReading(e.owner, broken.SourceID, "failed"); got["error"] != "timeout" {
		t.Fatal(got)
	}
}

// Se il servizio AI non risponde la lettura aspetta e riparte da sola, senza consumare tentativi; dopo tre giorni si chiude.
func TestDiscoveryReadingWaitsForTheService(t *testing.T) {
	e := newNotebookEnv(t, "ddown")
	admin := discoveryModel(e.sgEnv)
	settings := func(model string) {
		p := admin.do("GET", "/api/v1/ai/settings", nil, 200)["providers"].([]any)[0].(map[string]any)["id"]
		level := map[string]any{"provider_id": p, "model": model}
		admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": level, "fast": level}, 200)
	}
	down := fakeai.Step{Err: &ai.ProviderError{Code: "network", Msg: "spento"}}
	fakeai.Program("spento", down, down, down)
	settings("scenario:spento")
	source := e.send(e.owner, 3, "source", map[string]any{"kind": "document", "title": "Acquisti", "text": discoveryNote, "consent": true}, 200)["id"].(string)
	row := func() (state, reason string, tries int, left float64) {
		t.Helper()
		if err := testDB.Owner.QueryRow(context.Background(), `select state,error,tries,coalesce(extract(epoch from lease-now()),0)::float8 from discovery_readings where source_id=$1`, source).Scan(&state, &reason, &tries, &left); err != nil {
			t.Fatal(err)
		}
		return state, reason, tries, left
	}
	change := func(set string) {
		t.Helper()
		if _, err := testDB.Owner.Exec(context.Background(), `update discovery_readings set `+set+` where source_id=$1`, source); err != nil {
			t.Fatal(err)
		}
	}
	paused := func(calls int) {
		t.Helper()
		for range 100 {
			if state, reason, tries, left := row(); len(fakeai.Requests("spento")) == calls && state == "asked" && reason == "ai.provider_down" && tries == 0 && left > 60 {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		state, reason, tries, left := row()
		t.Fatalf("lettura non in attesa: %s %s, tentativi %d, fra %v secondi, chiamate %d", state, reason, tries, left, len(fakeai.Requests("spento")))
	}
	e.send(e.owner, 1, "read", map[string]any{"id": source, "consent": true}, 200)
	paused(1)
	if got := e.waitReading(e.reader, source, "asked"); got["error"] != "ai.provider_down" {
		t.Fatal("la pagina non sa che cosa si aspetta", got)
	}
	wake := func() {
		id := e.send(e.owner, 3, "source", map[string]any{"kind": "document", "title": "Altro", "text": "x " + db.NewID(), "consent": true}, 200)["id"]
		e.send(e.owner, 1, "read", map[string]any{"id": id, "consent": true}, 200)
	}
	change("lease=now()-interval '1 sec',asked=now()-interval '4 days'")
	wake()
	if got := e.waitReading(e.owner, source, "failed"); got["error"] != "ai.provider_down" {
		t.Fatal(got)
	}
	settings("fake-deep")
	change("state='asked',lease=now()-interval '1 sec',asked=now()")
	wake()
	if got := e.waitReading(e.owner, source, "done"); got["pending"] != 5.0 || got["error"] != nil {
		t.Fatal(got)
	}
}

func texts(v any) []string {
	out := []string{}
	list, _ := v.([]any)
	for _, x := range list {
		out = append(out, x.(string))
	}
	return out
}

func TestDiscoverySpendLimit(t *testing.T) {
	e := newNotebookEnv(t, "dspend")
	discoveryModel(e.sgEnv)
	source := e.send(e.owner, 3, "source", map[string]any{"kind": "note", "title": "Acquisti", "text": discoveryNote, "consent": true}, 200)["id"].(string)
	limit := func(u *user, reading bool, value float64, status int) {
		t.Helper()
		e.send(u, 1, "assistant", map[string]any{"consent": true, "assistant": map[string]any{"reading": reading, "limit": value}}, status)
	}
	limit(e.editor, false, 100, 403)
	limit(e.owner, false, -1, 422)
	limit(e.owner, false, 0, 200)
	e.send(e.owner, 1, "read", map[string]any{"id": source, "consent": true}, 200)
	if r := e.waitReading(e.owner, source, "failed"); r["error"] != "ai.discovery_budget" {
		t.Fatal(r)
	}
	ask := map[string]any{"tenant": e.tenantID, "action": "ask", "text": "Chi approva gli ordini?", "consent": true}
	if a := answered(t, e.owner, e.url, e.owner.do("POST", e.url+"/assist", ask, 200))["exchange"].(map[string]any)["answer"].(map[string]any); a["state"] != "failed" || a["error"] != "ai.discovery_budget" {
		t.Fatal(a)
	}
	limit(e.owner, true, 50, 200)
	state := e.owner.do("GET", e.url, nil, 200)["assistant"].(map[string]any)
	if state["reading"] != true || state["limit"] != 50.0 {
		t.Fatal(state)
	}
	if a := answered(t, e.owner, e.url, e.owner.do("POST", e.url+"/assist", ask, 200))["exchange"].(map[string]any)["answer"].(map[string]any); a["state"] != nil {
		t.Fatal(a)
	}
}

func TestDiscoveryConversations(t *testing.T) {
	e := newNotebookEnv(t, "dchats")
	discoveryModel(e.sgEnv)
	e.send(e.owner, 3, "source", map[string]any{"kind": "note", "title": "Acquisti", "text": discoveryNote, "consent": true}, 200)
	e.send(e.owner, 3, "source", map[string]any{"kind": "note", "title": "Mia", "text": "Il budget riservato vale trentamila euro", "private": true}, 200)
	ask := func(u *user, body map[string]any, status int) map[string]any {
		t.Helper()
		body["tenant"], body["action"] = e.tenantID, "ask"
		return answered(t, u, e.url, u.do("POST", e.url+"/assist", body, status))
	}
	ask(e.owner, map[string]any{"text": "Chi approva gli ordini?"}, 403)
	ask(e.stranger, map[string]any{"text": "Chi approva gli ordini?", "consent": true}, 404)
	first := ask(e.owner, map[string]any{"text": "Chi approva gli ordini, gli Acquisti?", "consent": true}, 200)
	chat := first["chat"].(map[string]any)["id"].(string)
	answer := first["exchange"].(map[string]any)["answer"].(map[string]any)
	cite := answer["cites"].([]any)[0].(map[string]any)
	if answer["found"] != true || cite["source_id"] == nil || !strings.Contains(discoveryNote, cite["quote"].(string)) || len(answer["read"].([]any)) != 1 {
		t.Fatal(answer)
	}
	// Il consenso vale per la conversazione; le note personali restano fuori finché non si scelgono.
	second := ask(e.owner, map[string]any{"chat": chat, "text": "Quanto vale il budget riservato?", "own_notes": true}, 200)
	if second["exchange"].(map[string]any)["answer"].(map[string]any)["found"] != false {
		t.Fatal("una nota personale non scelta è arrivata al modello")
	}
	own := ask(e.owner, map[string]any{"text": "Quanto vale il budget riservato?", "consent": true, "own_notes": true}, 200)
	if own["exchange"].(map[string]any)["answer"].(map[string]any)["found"] != true {
		t.Fatal("la nota personale scelta non è stata letta")
	}
	if n := len(e.owner.do("GET", e.url+"/chats", nil, 200)["items"].([]any)); n != 2 {
		t.Fatal(n)
	}
	if got := e.owner.do("GET", e.url+"/chats/"+chat, nil, 200)["exchanges"].([]any); len(got) != 2 {
		t.Fatal(got)
	}
	// Una conversazione è di chi l'ha aperta, anche per chi gestisce o collabora.
	if n := len(e.editor.do("GET", e.url+"/chats", nil, 200)["items"].([]any)); n != 0 {
		t.Fatal(n)
	}
	e.editor.do("GET", e.url+"/chats/"+chat, nil, 404)
	e.editor.do("DELETE", e.url+"/chats/"+chat, nil, 404)
	ask(e.editor, map[string]any{"chat": chat, "text": "Chi approva?"}, 404)
	// Chi legge soltanto può fare domande sul materiale comune.
	ask(e.reader, map[string]any{"text": "Chi approva gli ordini?", "consent": true}, 200)
	e.owner.do("DELETE", e.url+"/chats/"+chat, nil, 204)
	e.owner.do("GET", e.url+"/chats/"+chat, nil, 404)
}

func TestDiscoveryTidyAndPrepare(t *testing.T) {
	e := newNotebookEnv(t, "dtidy")
	discoveryModel(e.sgEnv)
	topic := e.entry(e.owner, "topic", "topic", map[string]any{"title": "Come si approva", "known": "Oggi si approva a mano."}, 200)["id"].(string)
	meeting := e.send(e.owner, 3, "source", map[string]any{"kind": "interview", "title": "Incontro con gli Acquisti", "text": "", "consent": true}, 200)["id"].(string)
	work := func(u *user, action, item string, status int) map[string]any {
		t.Helper()
		return u.do("POST", e.url+"/assist", map[string]any{"tenant": e.tenantID, "action": action, "item": item, "consent": true}, status)
	}
	tidy := work(e.editor, "tidy", topic, 200)
	if tidy["known"] != "Oggi si approva a mano." || tidy["rev"] != 1.0 {
		t.Fatal(tidy)
	}
	work(e.reader, "tidy", topic, 403)
	work(e.editor, "tidy", meeting, 404)
	if q := work(e.editor, "prepare", meeting, 200)["questions"].([]any); len(q) != 2 {
		t.Fatal(q)
	}
	work(e.editor, "prepare", topic, 404)
	if after := e.list(e.owner, "topics")[0].(map[string]any); after["rev"] != 1.0 {
		t.Fatal(fmt.Sprint("la proposta è stata salvata da sola ", after))
	}
}

func TestDiscoveryReadsAndKeepsAllAtOnce(t *testing.T) {
	e := newNotebookEnv(t, "dall")
	add := func(title, text string, private bool) string {
		return e.send(e.owner, 3, "source", map[string]any{"kind": "note", "title": title, "text": text, "private": private, "consent": !private}, 200)["id"].(string)
	}
	first := add("Acquisti", discoveryNote, false)
	second := add("Magazzino", "Il magazzino riceve la merce senza un avviso\n"+discoveryNote, false)
	add("Mia", discoveryNote+" mia", true)
	discoveryModel(e.sgEnv)
	all := map[string]any{"id": "", "consent": true}
	e.send(e.reader, 1, "read", map[string]any{"id": "", "consent": true}, 403)
	e.send(e.editor, 1, "read", map[string]any{"id": ""}, 403)
	e.send(e.editor, 1, "read", all, 200)
	e.waitReading(e.owner, first, "done")
	e.waitReading(e.owner, second, "done")
	if n := len(e.list(e.owner, "readings")); n != 2 {
		t.Fatalf("letture %d: la nota personale non va letta", n)
	}
	e.send(e.editor, 1, "read", all, 422)
	keep := map[string]any{"id": first}
	e.send(e.reader, 1, "verdict_all", keep, 403)
	e.send(e.stranger, 1, "verdict_all", keep, 404)
	e.send(e.editor, 1, "verdict_all", keep, 200)
	for kind, g := range e.suggestions(e.owner, first) {
		if want := map[bool]string{true: "new", false: "accepted"}[kind == "question"]; g["state"] != want {
			t.Errorf("%s: %v, atteso %s", kind, g["state"], want)
		}
	}
	if len(e.list(e.owner, "topics")) != 1 || len(e.list(e.owner, "leads")) != 1 {
		t.Fatal("argomento o pista non creati", e.list(e.owner, "topics"))
	}
	if e.suggestions(e.owner, second)["fact"]["state"] != "new" {
		t.Fatal("confermata anche l'altra fonte")
	}
	e.send(e.editor, 1, "verdict_all", keep, 409)
}
