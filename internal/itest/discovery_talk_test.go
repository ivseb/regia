//go:build devtools

package itest

import (
	"slices"
	"strings"
	"testing"
	"time"

	"regia/internal/devtools/fakeai"
)

func (e *notebookEnv) ask(u *user, body map[string]any, status int) map[string]any {
	e.t.Helper()
	body["tenant"], body["action"], body["consent"] = e.tenantID, "ask", true
	return answered(e.t, u, e.url, u.do("POST", e.url+"/assist", body, status))
}

// answered aspetta che l'assistente finisca: alla domanda si lavora dopo aver risposto a chi l'ha fatta.
func answered(t *testing.T, u *user, url string, out map[string]any) map[string]any {
	t.Helper()
	first, ok := out["exchange"].(map[string]any)
	if !ok {
		return out
	}
	for range 200 {
		for _, v := range u.do("GET", url+"/chats/"+out["chat"].(map[string]any)["id"].(string), nil, 200)["exchanges"].([]any) {
			x := v.(map[string]any)
			if x["seq"] == first["seq"] && x["answer"].(map[string]any)["state"] != "running" {
				return map[string]any{"chat": out["chat"], "exchange": x}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("nessuna risposta", out)
	return nil
}

func (e *notebookEnv) replies(u *user) []any {
	e.t.Helper()
	return e.list(u, "replies")
}

// Alla risposta si lavora anche quando chi l'ha scritta è altrove: la ritrova sulla voce, la può interrompere e la vede
// solo chi l'ha scritta.
func TestDiscoveryAnswersAreWorkedOnApart(t *testing.T) {
	e := newPictureEnv(t, "dapart")
	p := e.waitPicture("done", 1)
	gap, conflict := ofKind(p, "gap")[0], ofKind(p, "conflict")[0]
	ask := func(item map[string]any, text, chat string, status int) map[string]any {
		t.Helper()
		return e.editor.do("POST", e.url+"/assist", map[string]any{"tenant": e.tenantID, "action": "ask", "consent": true, "reply": true, "items": ids(item), "text": text, "chat": chat}, status)
	}
	state := func(item map[string]any) any {
		t.Helper()
		for _, v := range e.replies(e.editor) {
			if r := v.(map[string]any); r["item"] == item["id"] {
				return r["exchange"].(map[string]any)["answer"].(map[string]any)["state"]
			}
		}
		return "none"
	}
	slow := ask(gap, "con calma: risponde il centralino", "", 200)
	quick := ask(conflict, "si parte a ottobre", "", 200)
	if state(gap) != "running" {
		t.Fatal("la risposta non risulta in lavorazione", e.replies(e.editor))
	}
	ask(gap, "anzi, la portineria", slow["chat"].(map[string]any)["id"].(string), 409)
	if len(e.replies(e.owner)) != 0 {
		t.Fatal("una risposta non ancora confermata è solo di chi l'ha scritta")
	}
	answered(t, e.editor, e.url, quick)
	if state(conflict) != nil || state(gap) != "running" {
		t.Fatal("due risposte insieme si disturbano", e.replies(e.editor))
	}
	stop := func(out map[string]any) any {
		t.Helper()
		return e.editor.do("POST", e.url+"/assist", map[string]any{"tenant": e.tenantID, "action": "stop", "chat": out["chat"].(map[string]any)["id"], "seq": out["exchange"].(map[string]any)["seq"]}, 200)["stopped"]
	}
	if stop(quick) != false || stop(slow) != true || state(gap) != "none" {
		t.Fatal(e.replies(e.editor))
	}
	if n := len(e.editor.do("GET", e.url+"/chats", nil, 200)["items"].([]any)); n != 1 {
		t.Fatal("resta una conversazione vuota", n)
	}

	// Se l'AI sbaglia, o Regia si riavvia a metà, il testo non si perde.
	broken := answered(t, e.editor, e.url, ask(gap, "rispondi male", "", 200))
	if a := broken["exchange"].(map[string]any)["answer"].(map[string]any); a["state"] != "failed" || a["error"] == nil {
		t.Fatal(a)
	}
	left := ask(gap, "con calma: risponde il centralino", broken["chat"].(map[string]any)["id"].(string), 200)
	if left["exchange"].(map[string]any)["seq"] != 1.0 {
		t.Fatal("la domanda senza risposta doveva lasciare il posto", left)
	}
	stop(left)
	left = ask(gap, "con calma: risponde il centralino", "", 200)
	if tag, err := testDB.Owner.Exec(t.Context(), `update discovery_messages set at=now()-interval '1 minute' where chat_id=$1`, left["chat"].(map[string]any)["id"]); err != nil || tag.RowsAffected() != 1 {
		t.Fatal(tag, err)
	}
	if state(gap) != "failed" {
		t.Fatal("una risposta che non arriverà più risulta ancora in lavorazione", e.replies(e.editor))
	}
}

func (e *notebookEnv) confirm(u *user, talk map[string]any, status int) {
	e.t.Helper()
	e.send(u, 1, "talk", map[string]any{"talk": talk}, status)
}

func lastPrompt() string {
	sent := fakeai.Requests("fake-deep")
	return sent[len(sent)-1].Messages[0].Text
}

func (e *notebookEnv) sourceText(title string) (string, int) {
	e.t.Helper()
	for _, v := range e.list(e.owner, "sources") {
		if x := v.(map[string]any); strings.HasPrefix(x["title"].(string), title) {
			return e.owner.do("GET", e.url+"/history/"+x["id"].(string), nil, 200)["sources"].([]any)[0].(map[string]any)["body"].(string), int(x["version"].(float64))
		}
	}
	return "", 0
}

// Si parla di un punto con parole vaghe, ne esce una bozza, e solo la conferma cambia la Discovery.
func TestDiscoveryTalkBecomesChanges(t *testing.T) {
	e := newPictureEnv(t, "dtalk")
	p := e.waitPicture("done", 1)
	conflict := ofKind(p, "conflict")[0]
	first := e.ask(e.editor, map[string]any{"text": "Parliamone un attimo", "open": ids(conflict)}, 200)
	chat := first["chat"].(map[string]any)["id"].(string)
	said := first["exchange"].(map[string]any)["answer"].(map[string]any)
	if said["about"].([]any)[0].(map[string]any)["id"] != conflict["id"] || said["draft"] != nil {
		t.Fatal(said)
	}
	if text := lastPrompt(); !strings.Contains(text, "D1 [da decidere, aperta]") || !strings.Contains(text, "aperta sullo schermo: D1") {
		t.Fatal(text)
	}
	second := e.ask(e.editor, map[string]any{"text": "è deciso, si parte a ottobre. Quanto costa lo chiediamo a Fabio", "chat": chat}, 200)["exchange"].(map[string]any)
	draft := second["answer"].(map[string]any)["draft"].([]any)
	if len(draft) != 2 || draft[0].(map[string]any)["on"] != conflict["id"] || draft[0].(map[string]any)["title"] != conflict["text"] {
		t.Fatal(draft)
	}
	if len(e.list(e.owner, "decisions")) != 0 {
		t.Fatal("la bozza non si salva da sola")
	}
	// La bozza in sospeso torna al modello; la conversazione e la sua bozza sono di chi le ha scritte.
	third := e.ask(e.editor, map[string]any{"text": "È deciso: si parte a ottobre", "chat": chat}, 200)["exchange"].(map[string]any)
	if !strings.Contains(lastPrompt(), "La bozza di prima, non ancora confermata:\n- decide D1:") {
		t.Fatal(lastPrompt())
	}
	e.confirm(e.owner, map[string]any{"chat": chat, "seq": third["seq"], "changes": draft}, 404)
	e.confirm(e.editor, map[string]any{"chat": chat, "seq": second["seq"], "changes": draft}, 409)
	e.confirm(e.reader, map[string]any{"changes": draft}, 403)
	e.confirm(e.editor, map[string]any{"chat": chat, "seq": third["seq"], "changes": draft}, 200)
	e.confirm(e.editor, map[string]any{"chat": chat, "seq": third["seq"], "changes": draft}, 409)

	d := e.list(e.owner, "decisions")[0].(map[string]any)
	options := d["options"].([]any)
	chosen := options[int(d["chosen"].(float64))].(map[string]any)
	if len(options) != 3 || !strings.Contains(chosen["text"].(string), "ottobre") || len(chosen["cites"].([]any)) != 1 {
		t.Fatal(d)
	}
	asked := slices.IndexFunc(ofKind(e.picture(e.owner), "gap"), func(x map[string]any) bool { return x["who"] == "Fabio" && x["by"] != nil && x["mark"] == nil })
	if asked < 0 {
		t.Fatal("la domanda per Fabio non è fra quelle da chiedere", e.picture(e.owner))
	}
	body, version := e.sourceText("Risposte di")
	if version != 1 || !strings.Contains(body, "Deciso. Quando si parte?") || strings.Contains(body, "Parole sue") || strings.Contains(body, "Quanto costa?") {
		t.Fatal(version, body)
	}
	// Ciò che è confermato non torna in bozza, e il modello lo sa.
	e.ask(e.editor, map[string]any{"text": "Parliamo di altro", "chat": chat}, 200)
	if text := lastPrompt(); !strings.Contains(text, "Confermato e già salvato") || strings.Contains(text, "La bozza di prima") || !strings.Contains(text, "S1 [già deciso]") {
		t.Fatal(text)
	}
}

// Una risposta scritta con parole proprie resta nel materiale; la domanda fatta a mano sopravvive alla riscrittura.
func TestDiscoveryAnswersInOwnWords(t *testing.T) {
	e := newPictureEnv(t, "dword")
	p := e.waitPicture("done", 1)
	gap, insight, known, conflict := ofKind(p, "gap")[0], ofKind(p, "insight")[0], ofKind(p, "known"), ofKind(p, "conflict")[0]
	e.onPicture(e.editor, "picture_ask", map[string]any{"items": ids(gap), "who": "Il centralino", "text": "Chi risponde il sabato sera?"}, 200)
	reply := e.ask(e.editor, map[string]any{"text": "risponde il centralino fino alle otto", "items": ids(gap), "reply": true}, 200)
	exchange := reply["exchange"].(map[string]any)
	answer := exchange["answer"].(map[string]any)
	if answer["reply"] != true || answer["text"] != "" {
		t.Fatal(answer)
	}
	e.confirm(e.editor, map[string]any{"chat": reply["chat"].(map[string]any)["id"], "seq": exchange["seq"], "changes": answer["draft"]}, 200)
	done := ofKind(e.picture(e.owner), "gap")[0]
	if done["mark"] != "done" || done["answer"] != "Risponde il centralino fino alle otto" {
		t.Fatal(done)
	}
	if l := e.list(e.owner, "leads")[0].(map[string]any); l["state"] != "done" {
		t.Fatal("si aspetta ancora una risposta arrivata", l)
	}
	if body, _ := e.sourceText("Risposte di"); !strings.Contains(body, "Parole sue: «risponde il centralino fino alle otto»") {
		t.Fatal(body)
	}

	// Con l'AI spenta le stesse modifiche arrivano scritte dalla persona, tutte insieme o nessuna.
	missing := map[string]any{"do": "answer", "on": "0192a000-0000-7000-8000-000000000000", "text": "x"}
	fix := map[string]any{"do": "correct", "on": known[0]["id"], "title": known[0]["text"], "text": "Ogni pratica passa da tre uffici"}
	e.confirm(e.editor, map[string]any{"changes": []any{fix, missing}}, 409)
	e.confirm(e.editor, map[string]any{"changes": []any{}}, 422)
	e.confirm(e.editor, map[string]any{"changes": []any{fix, fix}}, 422)
	e.confirm(e.editor, map[string]any{"changes": []any{map[string]any{"do": "answer", "on": conflict["id"], "text": "x"}}}, 409)
	e.confirm(e.editor, map[string]any{"changes": []any{fix,
		map[string]any{"do": "correct", "on": insight["id"], "text": "Il passaggio in più lo fa già il centralino"},
		map[string]any{"do": "decide", "title": "Con che strumento si fa?", "text": "Una base comune e due schermate"},
		map[string]any{"do": "ask", "text": "Quante persone servono?", "who": "Marta"},
		map[string]any{"do": "note", "text": "Il fornitore cambia a marzo"}}}, 200)
	if body, version := e.sourceText("Risposte di"); version != 2 || !strings.Contains(body, "fino alle otto") || !strings.Contains(body, "Il fornitore cambia a marzo") {
		t.Fatal(version, body)
	}
	free := e.list(e.owner, "decisions")[0].(map[string]any)
	e.confirm(e.editor, map[string]any{"changes": []any{map[string]any{"do": "decide", "on": free["id"], "text": "Due applicazioni separate"}}}, 200)
	free = e.list(e.owner, "decisions")[0].(map[string]any)
	if len(free["options"].([]any)) != 2 || free["chosen"] != 1.0 {
		t.Fatal(free)
	}

	e.send(e.editor, 1, "picture", map[string]any{"consent": true}, 200)
	p = e.waitPicture("done", 2)
	texts := []string{}
	for _, x := range p["items"].([]any) {
		texts = append(texts, x.(map[string]any)["text"].(string))
	}
	for _, want := range []string{"Quante persone servono?", "Il passaggio in più lo fa già il centralino", "Ogni pratica passa da tre uffici", gap["text"].(string)} {
		if !slices.Contains(texts, want) {
			t.Fatalf("%q si è perso riscrivendo il quadro: %v", want, texts)
		}
	}
}

// Chi legge soltanto fa domande e basta; lasciar perdere una bozza non cambia niente.
func TestDiscoveryTalkLimits(t *testing.T) {
	e := newPictureEnv(t, "dtlim")
	e.waitPicture("done", 1)
	e.ask(e.reader, map[string]any{"text": "È deciso: si parte a ottobre"}, 200)
	if strings.Contains(lastPrompt(), "Le voci:") {
		t.Fatal("chi legge soltanto non può preparare modifiche")
	}
	r := e.ask(e.editor, map[string]any{"text": "È deciso: si parte a ottobre"}, 200)
	drop := map[string]any{"talk": map[string]any{"chat": r["chat"].(map[string]any)["id"], "seq": 1}}
	e.send(e.owner, 1, "talk_drop", drop, 409)
	e.send(e.editor, 1, "talk_drop", drop, 200)
	e.send(e.editor, 1, "talk_drop", drop, 409)
	if body, _ := e.sourceText("Risposte di"); body != "" || len(e.list(e.owner, "decisions")) != 0 {
		t.Fatal(body)
	}
}
