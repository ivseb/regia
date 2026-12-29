//go:build devtools

package itest

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	dai "regia/internal/ai/discovery"
	"regia/internal/devtools/fakeai"
)

const pictureCall = "Ogni pratica passa da quattro uffici\nIl sistema interno non si raggiunge da fuori\nSecondo la direzione: si parte a giugno\nSecondo i tecnici: prima di settembre non si parte\nChi risponde il sabato sera?"

func (e *notebookEnv) picture(u *user) map[string]any {
	e.t.Helper()
	return u.do("GET", e.url, nil, 200)["picture"].(map[string]any)
}

// waitPicture aspetta che il quadro sia in uno stato e abbia almeno quella revisione.
func (e *notebookEnv) waitPicture(state string, rev float64) map[string]any {
	e.t.Helper()
	var p map[string]any
	for range 100 {
		if p = e.picture(e.owner); p["state"] == state && p["rev"].(float64) >= rev {
			return p
		}
		time.Sleep(50 * time.Millisecond)
	}
	e.t.Fatalf("quadro non %s: %v", state, p)
	return nil
}

func ofKind(p map[string]any, kind string) []map[string]any {
	var out []map[string]any
	for _, v := range p["items"].([]any) {
		if x := v.(map[string]any); x["kind"] == kind {
			out = append(out, x)
		}
	}
	return out
}

func (e *notebookEnv) onPicture(u *user, action string, body map[string]any, status int) {
	e.t.Helper()
	e.send(u, 1, action, map[string]any{"picture": body}, status)
}

func ids(items ...map[string]any) []string {
	var out []string
	for _, x := range items {
		out = append(out, x["id"].(string))
	}
	return out
}

func newPictureEnv(t *testing.T, prefix string) *notebookEnv {
	e := newNotebookEnv(t, prefix)
	discoveryModel(e.sgEnv)
	e.send(e.owner, 3, "source", map[string]any{"kind": "note", "title": "Primo incontro", "text": pictureCall, "consent": true}, 200)
	e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 200)
	return e
}

// lastPictureRequest è l'ultimo testo da cui il modello ha scritto un quadro.
func lastPictureRequest(t *testing.T) string {
	t.Helper()
	for _, req := range slices.Backward(fakeai.Requests("fake-deep")) {
		if strings.HasPrefix(req.System, dai.PictureMarker) {
			return req.Messages[0].Text
		}
	}
	t.Fatal("nessun quadro chiesto al modello")
	return ""
}

func TestDiscoveryPictureChoicesSurviveAnUpdate(t *testing.T) {
	e := newPictureEnv(t, "dpic")
	p := e.waitPicture("done", 1)
	known, conflict, insight, gap := ofKind(p, "known"), ofKind(p, "conflict"), ofKind(p, "insight"), ofKind(p, "gap")
	if len(known) != 2 || len(conflict) != 1 || len(insight) != 1 || len(gap) != 1 || p["read"] != 1.0 || p["news"] != 0.0 {
		t.Fatal(p)
	}
	if p["problem"] == nil || p["asked"] == nil || p["blocks"] == nil || known[0]["new"] != nil {
		t.Fatal("mancano le tre righe in cima, o è nuova una voce del primo quadro", p)
	}
	cite := known[0]["cites"].([]any)[0].(map[string]any)
	if cite["quote"] != "Ogni pratica passa da quattro uffici" {
		t.Fatal(cite)
	}
	// Chi legge soltanto non chiede il quadro e non decide; senza consenso non parte.
	e.send(e.reader, 1, "picture", map[string]any{"consent": true}, 403)
	e.send(e.editor, 1, "picture", map[string]any{}, 403)
	e.onPicture(e.reader, "picture_mark", map[string]any{"items": ids(insight[0]), "mark": "kept"}, 403)
	e.onPicture(e.stranger, "picture_mark", map[string]any{"items": ids(insight[0]), "mark": "kept"}, 404)

	e.onPicture(e.editor, "picture_mark", map[string]any{"items": ids(known[0]), "mark": "fixed", "text": "Ogni pratica passa da tre uffici"}, 200)
	e.onPicture(e.editor, "picture_mark", map[string]any{"items": ids(insight[0]), "mark": "dropped"}, 200)
	e.onPicture(e.editor, "picture_ask", map[string]any{"items": ids(gap[0]), "who": "", "text": "Chi risponde?"}, 422)
	e.onPicture(e.editor, "picture_ask", map[string]any{"items": ids(gap[0]), "who": "Il centralino", "text": "Chi risponde il sabato sera?"}, 200)
	e.onPicture(e.editor, "picture_decide", map[string]any{"items": ids(conflict[0]), "side": 7}, 422)
	e.onPicture(e.editor, "picture_decide", map[string]any{"items": ids(conflict[0]), "side": 1}, 200)
	e.onPicture(e.editor, "picture_decide", map[string]any{"items": ids(conflict[0]), "side": 0}, 409)
	e.onPicture(e.editor, "picture_use", map[string]any{"items": ids(known...)}, 200)

	d := e.list(e.owner, "decisions")[0].(map[string]any)
	if d["chosen"] != 1.0 || d["decided_by"] == "" || len(d["options"].([]any)[0].(map[string]any)["cites"].([]any)) != 1 {
		t.Fatal(d)
	}
	if l := e.list(e.owner, "leads")[0].(map[string]any); l["state"] != "waiting" || l["title"] != "Il centralino" {
		t.Fatal(l)
	}
	found := false
	for _, v := range e.list(e.owner, "topics") {
		x := v.(map[string]any)
		found = found || x["title"] == "Come funziona oggi" && x["known"] == "Ogni pratica passa da tre uffici\nIl sistema interno non si raggiunge da fuori" && len(x["cites"].([]any)) == 1
	}
	if !found {
		t.Fatal("fatti non portati nel documento", e.list(e.owner, "topics"))
	}

	// Arriva materiale nuovo: le scelte restano, ciò che è stato scartato o deciso non torna.
	e.send(e.owner, 1, "source", map[string]any{"kind": "note", "title": "Secondo incontro", "text": "Le foto pesano più di quanto si pensava", "consent": true, "rev": 1}, 200)
	if p = e.picture(e.owner); p["news"] != 1.0 {
		t.Fatal(p["news"])
	}
	e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 200)
	p = e.waitPicture("done", 2)
	last := lastPictureRequest(t)
	if !strings.Contains(last, "Già chiuse") || !strings.Contains(last, "Scelte già prese dal gruppo:\n- Quando si parte? → È deciso: prima di settembre non si parte") {
		t.Fatal(last)
	}
	known = ofKind(p, "known")
	if len(known) != 3 || known[0]["text"] != "Ogni pratica passa da tre uffici" || known[0]["mark"] != "done" || known[2]["mark"] != nil || known[2]["new"] != true || known[1]["new"] != nil {
		t.Fatal(known)
	}
	if x := ofKind(p, "gap"); len(x) != 1 || x[0]["mark"] != "asked" || x[0]["who"] != "Il centralino" || x[0]["id"] != gap[0]["id"] {
		t.Fatal("la domanda in attesa si è persa", x)
	}
	dropped := 0
	for _, x := range ofKind(p, "insight") {
		if x["mark"] == "dropped" {
			dropped++
		}
	}
	if dropped != 1 || len(p["changes"].([]any)) != 1 {
		t.Fatal(ofKind(p, "insight"), p["changes"])
	}
	e.onPicture(e.editor, "picture_mark", map[string]any{"items": ids(insight[0]), "mark": ""}, 200)
	e.onPicture(e.editor, "picture_mark", map[string]any{"items": ids(insight[0]), "mark": ""}, 409)
}

// Riscrivere dagli stessi testi riparte da capo: al modello arriva solo ciò su cui una persona ha già scelto.
func TestDiscoveryPictureRewriteStartsAfresh(t *testing.T) {
	e := newPictureEnv(t, "dpre")
	p := e.waitPicture("done", 1)
	known, insight := ofKind(p, "known"), ofKind(p, "insight")
	e.onPicture(e.editor, "picture_mark", map[string]any{"items": ids(known[0]), "mark": "fixed", "text": "Ogni pratica passa da tre uffici"}, 200)
	e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 200)
	p = e.waitPicture("done", 2)
	last := lastPictureRequest(t)
	if !strings.Contains(last, "[fatto] Ogni pratica passa da tre uffici") || strings.Contains(last, insight[0]["text"].(string)) {
		t.Fatal("al modello devono arrivare le scelte delle persone, non le frasi da riscrivere", last)
	}
	if x := ofKind(p, "known"); len(x) != 2 || x[0]["text"] != "Ogni pratica passa da tre uffici" || x[0]["mark"] != "fixed" {
		t.Fatal("la correzione si è persa", x)
	}
	for _, v := range p["items"].([]any) {
		if x := v.(map[string]any); x["new"] != nil {
			t.Fatal("senza testi nuovi non c'è niente di nuovo", x)
		}
	}
	if len(p["changes"].([]any)) != 0 {
		t.Fatal(p["changes"])
	}
}

// Una domanda che qualcuno ha già tolto non torna, nemmeno con altre parole o da un testo arrivato dopo.
func TestDiscoveryPictureDoesNotAskTwice(t *testing.T) {
	e := newPictureEnv(t, "dpicr")
	gap := ofKind(e.waitPicture("done", 1), "gap")[0]
	open := func(p map[string]any) (out []map[string]any) {
		for _, x := range ofKind(p, "gap") {
			if x["mark"] == nil {
				out = append(out, x)
			}
		}
		return out
	}
	e.onPicture(e.editor, "picture_mark", map[string]any{"items": ids(gap), "mark": "dropped"}, 200)
	e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 200)
	if x := open(e.waitPicture("done", 2)); len(x) != 0 {
		t.Fatal("è tornata una domanda già tolta", x)
	}
	e.send(e.owner, 1, "source", map[string]any{"kind": "note", "title": "Secondo incontro", "text": "Il sabato sera chi risponde?", "consent": true, "rev": 1}, 200)
	e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 200)
	if x := open(e.waitPicture("done", 3)); len(x) != 0 {
		t.Fatal("è tornata con altre parole una domanda già tolta", x)
	}
}

// Una deduzione confermata tiene le sue parole; se il materiale nuovo la cambia, una persona sceglie quale vale.
func TestDiscoveryPictureOffersANewerInsight(t *testing.T) {
	e := newPictureEnv(t, "dpicn")
	insight := ofKind(e.waitPicture("done", 1), "insight")[0]
	mark := func(text string, status int) {
		t.Helper()
		e.onPicture(e.editor, "picture_mark", map[string]any{"items": ids(insight), "mark": "kept", "text": text}, status)
	}
	mark("Una frase qualsiasi", 409)
	mark("", 200)
	update := func(rev float64, text string) map[string]any {
		t.Helper()
		e.send(e.owner, 1, "source", map[string]any{"kind": "note", "title": "Un altro incontro", "text": text, "consent": true, "rev": 1}, 200)
		e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 200)
		return ofKind(e.waitPicture("done", rev), "insight")[0]
	}
	got := update(2, "Le foto pesano più di quanto si pensava")
	newer, _ := got["newer"].(map[string]any)
	if got["text"] != insight["text"] || got["mark"] != "kept" || newer == nil || newer["text"] == insight["text"] {
		t.Fatal(got)
	}
	// Tenere la propria frase chiude la proposta finché non arriva altro.
	mark("", 200)
	if got = ofKind(e.picture(e.owner), "insight")[0]; got["newer"] != nil || got["text"] != insight["text"] {
		t.Fatal(got)
	}
	got = update(3, "Il lunedì mattina ci sono più pratiche")
	newer, _ = got["newer"].(map[string]any)
	if newer == nil {
		t.Fatal(got)
	}
	mark("Una frase qualsiasi", 409)
	mark(newer["text"].(string), 200)
	if got = ofKind(e.picture(e.owner), "insight")[0]; got["newer"] != nil || got["text"] != newer["text"] || got["mark"] != "kept" {
		t.Fatal(got)
	}
}

// Più domande alla stessa persona partono in un messaggio solo: una pista in attesa, e ogni domanda resta segnata.
func TestDiscoveryPictureAsksOnePersonOnce(t *testing.T) {
	e := newPictureEnv(t, "dpica1")
	p := e.waitPicture("done", 1)
	gap, insight, known := ofKind(p, "gap"), ofKind(p, "insight"), ofKind(p, "known")
	text := "Ciao Marta,\n- Chi risponde il sabato sera?\n- Esiste già un passaggio che fa questo?"
	e.onPicture(e.editor, "picture_ask", map[string]any{"items": ids(gap[0], known[0]), "who": "Marta", "text": text}, 409)
	e.onPicture(e.editor, "picture_ask", map[string]any{"items": ids(gap[0], insight[0]), "who": "Marta", "text": text}, 200)
	leads := e.list(e.owner, "leads")
	if l := leads[0].(map[string]any); len(leads) != 1 || l["title"] != "Marta" || l["note"] != text || l["state"] != "waiting" {
		t.Fatal(leads)
	}
	p = e.picture(e.owner)
	for _, x := range append(ofKind(p, "gap"), ofKind(p, "insight")...) {
		if x["mark"] != "asked" || x["who"] != "Marta" || x["ask"] == text {
			t.Fatal(x)
		}
	}
	e.onPicture(e.editor, "picture_ask", map[string]any{"items": ids(gap[0]), "who": "Marta", "text": text}, 409)
}

// Il quadro poggia solo su fonti comuni: se una torna personale, le sue parole spariscono per tutti.
func TestDiscoveryPictureForgetsAPrivateSource(t *testing.T) {
	e := newPictureEnv(t, "dpicp")
	e.waitPicture("done", 1)
	source := e.list(e.owner, "sources")[0].(map[string]any)
	e.send(e.owner, 1, "source_visibility", map[string]any{"id": source["id"], "version": source["version"], "private": true}, 200)
	for _, u := range []*user{e.owner, e.editor, e.reader} {
		p := e.picture(u)
		if p["gone"] != true || p["problem"] != nil || p["blocks"] != nil || len(p["items"].([]any)) != 0 {
			t.Fatal(p)
		}
	}
	e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 422)
}

// Con la lettura automatica il quadro si scrive da solo quando il materiale nuovo è stato letto e non ne arriva altro.
func TestDiscoveryPictureWritesItself(t *testing.T) {
	e := newNotebookEnv(t, "dpica")
	discoveryModel(e.sgEnv)
	source := e.send(e.owner, 3, "source", map[string]any{"kind": "note", "title": "Primo incontro", "text": pictureCall, "consent": true}, 200)["id"].(string)
	e.send(e.owner, 1, "assistant", map[string]any{"assistant": map[string]any{"reading": true, "limit": 5}, "consent": true}, 200)
	if e.picture(e.owner)["state"] != "" {
		t.Fatal("scritto prima del tempo")
	}
	ctx := context.Background()
	if _, err := testDB.Owner.Exec(ctx, "update discovery_sources set added=now()-interval '10 min' where id=$1", source); err != nil {
		t.Fatal(err)
	}
	e.send(e.owner, 1, "read", map[string]any{"id": source, "consent": true}, 200)
	e.waitReading(e.owner, source, "done")
	e.waitPicture("done", 1)
}

// La chat di Regia legge le Discovery di chi chiede, e solo quelle; un token non le vede mai.
func TestAssistantReadsOwnDiscoveries(t *testing.T) {
	e := newPictureEnv(t, "dpicc")
	e.waitPicture("done", 1)
	ask := func(u *user) map[string]any {
		t.Helper()
		list := u.do("POST", "/api/v1/ai/ask", map[string]any{"question": "Che cosa sappiamo di «Come evolve Regia»?"}, 200)["messages"].([]any)
		return list[len(list)-1].(map[string]any)
	}
	got := ask(e.reader)
	if !strings.Contains(got["text"].(string), "on c’è accordo su quando partire") {
		t.Fatal(got)
	}
	if refs := got["refs"].([]any); len(refs) != 1 || refs[0].(map[string]any)["type"] != "discovery" || !strings.HasSuffix(e.url, refs[0].(map[string]any)["id"].(string)) {
		t.Fatal(got["refs"])
	}
	if got := ask(e.stranger); strings.Contains(got["text"].(string), "accordo") || len(got["refs"].([]any)) != 0 {
		t.Fatal("letta una Discovery a cui non si partecipa", got)
	}
}
