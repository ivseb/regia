//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

// Il lavoro si gestisce dalla scheda: scadenza, etichette (e la loro gestione in Configurazione), eliminazione,
// spostamento in un altro team, cambio di tipo, chi segue; e i bug dei passi di test, anche a esecuzione conclusa.
// Permessi e riservati compresi: un riferimento inesistente nel corpo risponde 422, un elemento nell'URL 404.
func TestLavoroGestibileDallaScheda(t *testing.T) {
	e := newTMEnv(t, "lg")
	d := needDB(t)
	ctx := context.Background()
	admin, viewer := e.admin, e.viewer
	// Un editor (element.write, non amministratore) e una persona senza ruoli (non legge niente).
	for name, roles := range map[string][]string{"editor": {"editor"}, "nessuno": nil} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: e.slug, Email: name + "@" + e.slug + ".test", Name: name, Password: testPassword, Roles: roles}); err != nil {
			t.Fatal(err)
		}
	}
	editor := login(t, e.url, "editor@"+e.slug+".test", testPassword)
	nessuno := login(t, e.url, "nessuno@"+e.slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	const w = "/api/v1/work/elements/"

	// Un secondo team, con il suo spazio.
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Dati"}, http.StatusCreated)
	other := ""
	for _, it := range list(admin.do("GET", "/api/v1/work/spaces", nil, http.StatusOK)["items"]) {
		if cObj(it)["team"] == "Dati" {
			other = cObj(it)["key"].(string)
		}
	}
	if other == "" {
		t.Fatal("spazio del team Dati non trovato")
	}
	mk := func(kind, title, parent string) map[string]any {
		return admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": kind, "title": title, "parent": parent}, http.StatusCreated)
	}
	epic := mk("epic", "Epica", "")
	story := mk("story", "Storia", epic["key"].(string))
	task := mk("task", "Task", story["key"].(string))
	sk := story["key"].(string)

	// --- Scadenza ---------------------------------------------------------------------
	got := editor.do("PUT", w+sk+"/due", map[string]any{"due": "2026-12-24"}, http.StatusOK)
	if !strings.HasPrefix(got["due_at"].(string), "2026-12-24") {
		t.Fatalf("scadenza impostata: %v", got["due_at"])
	}
	editor.do("PUT", w+sk+"/due", map[string]any{"due": "domani"}, http.StatusUnprocessableEntity)
	viewer.do("PUT", w+sk+"/due", map[string]any{"due": "2026-12-25"}, http.StatusForbidden)
	nessuno.do("PUT", w+sk+"/due", map[string]any{"due": "2026-12-25"}, http.StatusNotFound)
	editor.do("PUT", w+"WEB-9999/due", map[string]any{"due": "2026-12-25"}, http.StatusNotFound)
	// L'epica e lo sprint non passano da qui: la scadenza dello sprint è la sua fine.
	editor.do("PUT", w+epic["key"].(string)+"/due", map[string]any{"due": "2026-12-25"}, http.StatusUnprocessableEntity)
	spr := admin.do("POST", "/api/v1/work/spaces/WEB/sprints", map[string]any{"title": "S1", "start": "2026-12-01", "end": "2026-12-14"}, http.StatusCreated)
	editor.do("PUT", w+spr["key"].(string)+"/due", map[string]any{"due": "2026-12-25"}, http.StatusUnprocessableEntity)
	if cleared := editor.do("PUT", w+sk+"/due", map[string]any{"due": ""}, http.StatusOK); cleared["due_at"] != nil {
		t.Fatalf("scadenza tolta: %v", cleared["due_at"])
	}

	// --- Etichette ------------------------------------------------------------------------
	lab := editor.do("PUT", w+sk+"/labels", map[string]any{"add": []string{"urgente", "#fatturazione"}}, http.StatusOK)
	if len(list(lab["labels"])) != 2 || len(list(lab["suggestions"])) < 2 {
		t.Fatalf("etichette aggiunte: %s", jsonString(lab))
	}
	viewer.do("PUT", w+sk+"/labels", map[string]any{"add": []string{"x"}}, http.StatusForbidden)
	if r := viewer.do("GET", w+sk+"/labels", nil, http.StatusOK); len(list(r["labels"])) != 2 {
		t.Fatalf("il lettore vede le etichette: %s", jsonString(r))
	}
	// La stessa etichetta con un'altra maiuscola è la stessa.
	if r := editor.do("PUT", w+sk+"/labels", map[string]any{"add": []string{"URGENTE"}}, http.StatusOK); len(list(r["labels"])) != 2 {
		t.Fatalf("etichetta doppia: %s", jsonString(r))
	}
	if r := editor.do("PUT", w+sk+"/labels", map[string]any{"remove": []string{"fatturazione"}}, http.StatusOK); len(list(r["labels"])) != 1 {
		t.Fatalf("etichetta tolta: %s", jsonString(r))
	}
	// Gestione in Configurazione: solo chi amministra.
	editor.do("GET", "/api/v1/work/labels", nil, http.StatusForbidden)
	var urgId string
	for _, it := range list(admin.do("GET", "/api/v1/work/labels", nil, http.StatusOK)["items"]) {
		if cObj(it)["name"] == "urgente" {
			urgId = cObj(it)["id"].(string)
			if cObj(it)["uses"].(float64) != 1 {
				t.Fatalf("usi dell'etichetta: %v", it)
			}
		}
	}
	if urgId == "" {
		t.Fatal("etichetta «urgente» non in elenco")
	}
	editor.do("PUT", "/api/v1/work/labels/"+urgId, map[string]any{"name": "priorità"}, http.StatusForbidden)
	admin.do("PUT", "/api/v1/work/labels/"+urgId, map[string]any{"name": "fatturazione"}, http.StatusUnprocessableEntity) // esiste già (resta in elenco dopo la rimozione)
	admin.do("PUT", "/api/v1/work/labels/"+urgId, map[string]any{"name": " "}, http.StatusUnprocessableEntity)
	admin.do("PUT", "/api/v1/work/labels/"+urgId, map[string]any{"name": "priorità"}, http.StatusOK)
	if r := viewer.do("GET", w+sk+"/labels", nil, http.StatusOK); cObj(list(r["labels"])[0])["name"] != "priorità" {
		t.Fatalf("etichetta rinominata: %s", jsonString(r))
	}
	editor.do("DELETE", "/api/v1/work/labels/"+urgId, nil, http.StatusForbidden)
	admin.do("DELETE", "/api/v1/work/labels/"+urgId, nil, http.StatusNoContent)
	admin.do("DELETE", "/api/v1/work/labels/"+urgId, nil, http.StatusUnprocessableEntity)
	if r := viewer.do("GET", w+sk+"/labels", nil, http.StatusOK); len(list(r["labels"])) != 0 {
		t.Fatalf("etichetta eliminata ancora sull'elemento: %s", jsonString(r))
	}

	// --- Eliminare: cosa lo impedisce ---------------------------------------------------
	info := editor.do("GET", w+sk+"/deletion", nil, http.StatusOK)
	if info["can_delete"] != false || info["blocker"] != "children" || info["children"].(float64) != 1 {
		t.Fatalf("la storia con un figlio non si elimina: %s", jsonString(info))
	}
	if i := viewer.do("GET", w+task["key"].(string)+"/deletion", nil, http.StatusOK); i["allowed"] != false || i["can_delete"] != false {
		t.Fatalf("il lettore non elimina: %s", jsonString(i))
	}
	if i := editor.do("GET", w+task["key"].(string)+"/deletion", nil, http.StatusOK); i["can_delete"] != true {
		t.Fatalf("il task senza storia si elimina: %s", jsonString(i))
	}
	admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "task", "title": "Altro task", "parent": sk}, http.StatusCreated)

	// --- Cambiare tipo ----------------------------------------------------------------------
	ch := editor.do("GET", w+sk+"/change-type", nil, http.StatusOK)
	byKey := map[string]map[string]any{}
	for _, it := range list(ch["items"]) {
		byKey[cObj(it)["key"].(string)] = cObj(it)
	}
	if byKey["bug"] == nil || byKey["bug"]["blocker"] != nil {
		t.Fatalf("storia → bug dovrebbe essere possibile: %s", jsonString(ch))
	}
	if byKey["task"] == nil || byKey["task"]["blocker"] != "validation.work.change_type_parent" {
		t.Fatalf("storia sotto un'epica non diventa task: %s", jsonString(byKey["task"]))
	}
	editor.do("POST", w+sk+"/change-type", map[string]any{"type": "task"}, http.StatusUnprocessableEntity)
	editor.do("POST", w+sk+"/change-type", map[string]any{"type": "story"}, http.StatusUnprocessableEntity) // lo stesso tipo
	editor.do("POST", w+sk+"/change-type", map[string]any{"type": "epic"}, http.StatusUnprocessableEntity)
	viewer.do("POST", w+sk+"/change-type", map[string]any{"type": "bug"}, http.StatusForbidden)
	changed := editor.do("POST", w+sk+"/change-type", map[string]any{"type": "bug"}, http.StatusOK)
	if changed["type"] != "bug" || changed["key"] != sk {
		t.Fatalf("cambio di tipo: tipo %v chiave %v", changed["type"], changed["key"])
	}
	// Un task diventa story: il genitore (un bug) non può avere una story come figlia? (bug è genitore ammesso solo del task)
	if ch := editor.do("GET", w+task["key"].(string)+"/change-type", nil, http.StatusOK); len(list(ch["items"])) == 0 {
		t.Fatal("il task ha almeno un altro tipo possibile")
	}
	editor.do("POST", w+task["key"].(string)+"/change-type", map[string]any{"type": "story"}, http.StatusUnprocessableEntity) // un bug non è genitore di una story

	// --- Spostare in un altro team ---------------------------------------------------------
	mv := editor.do("GET", w+sk+"/move", nil, http.StatusOK)
	if len(list(mv["targets"])) != 1 || cObj(list(mv["targets"])[0])["key"] != other || mv["children"].(float64) != 2 || mv["parent"] != epic["key"] {
		t.Fatalf("dove si sposta: %s", jsonString(mv))
	}
	viewer.do("GET", w+sk+"/move", nil, http.StatusForbidden)
	editor.do("POST", w+sk+"/move", map[string]any{"space": "WEB"}, http.StatusUnprocessableEntity)
	editor.do("POST", w+sk+"/move", map[string]any{"space": "NOPE"}, http.StatusUnprocessableEntity)
	viewer.do("POST", w+sk+"/move", map[string]any{"space": other}, http.StatusForbidden)
	// Nello sprint: lo sprint si toglie.
	admin.do("PUT", w+sk+"/sprint", map[string]any{"sprint": spr["key"]}, http.StatusOK)
	moved := editor.do("POST", w+sk+"/move", map[string]any{"space": other}, http.StatusOK)
	newKey := moved["key"].(string)
	if !strings.HasPrefix(newKey, other+"-") || newKey == sk || moved["parent_id"] != nil {
		t.Fatalf("spostamento: chiave %v parent %v", moved["key"], moved["parent_id"])
	}
	// La vecchia chiave continua ad aprire l'elemento; i figli si sono spostati con lui.
	if old := viewer.do("GET", "/api/v1/elements/"+sk, nil, http.StatusOK); cObj(old["element"])["key"] != newKey {
		t.Fatalf("la vecchia chiave non apre l'elemento: %s", jsonString(old["element"]))
	}
	if k := cObj(viewer.do("GET", "/api/v1/elements/"+task["key"].(string), nil, http.StatusOK)["element"])["key"].(string); !strings.HasPrefix(k, other+"-") {
		t.Fatalf("il figlio non si è spostato: %s", k)
	}
	if del := viewer.do("GET", "/api/v1/work/elements/"+newKey+"/delivery", nil, http.StatusOK); del["sprint"] != nil {
		t.Fatalf("lo sprint doveva toglierlo: %v", del["sprint"])
	}
	// La numerazione prosegue senza buchi: l'elemento nuovo ha il numero dopo i tre spostati (storia, task, task).
	nuovo := admin.do("POST", "/api/v1/work/spaces/"+other+"/items", map[string]any{"type": "task", "title": "Dopo"}, http.StatusCreated)
	if nuovo["key"] != other+"-4" {
		t.Fatalf("numerazione dello spazio di arrivo: %v", nuovo["key"])
	}
	// Spostarlo indietro lo rimette nel primo spazio, con una chiave nuova ancora.
	back := editor.do("POST", w+newKey+"/move", map[string]any{"space": "WEB"}, http.StatusOK)
	if !strings.HasPrefix(back["key"].(string), "WEB-") {
		t.Fatalf("ritorno nel primo spazio: %v", back["key"])
	}
	if mid := viewer.do("GET", "/api/v1/elements/"+newKey, nil, http.StatusOK); cObj(mid["element"])["key"] != back["key"] {
		t.Fatalf("la chiave intermedia non apre più l'elemento: %s", jsonString(mid["element"]))
	}

	// --- Chi segue ----------------------------------------------------------------------------
	wk := "/api/v1/elements/" + back["key"].(string) + "/watchers"
	before := list(viewer.do("GET", wk, nil, http.StatusOK)["items"])
	if v := viewer.do("GET", wk, nil, http.StatusOK); v["can_manage"] != false {
		t.Fatalf("il lettore non gestisce chi segue: %v", v["can_manage"])
	}
	viewer.do("POST", wk, map[string]any{"member_id": viewer.member}, http.StatusForbidden)
	editor.do("POST", wk, map[string]any{"member_id": viewer.member}, http.StatusOK)
	editor.do("POST", wk, map[string]any{"member_id": ""}, http.StatusUnprocessableEntity)
	editor.do("POST", wk, map[string]any{"member_id": "00000000-0000-0000-0000-000000000000"}, http.StatusUnprocessableEntity) // persona inesistente
	editor.do("POST", wk, map[string]any{"member_id": nessuno.member}, http.StatusUnprocessableEntity)                         // non può leggerlo
	after := viewer.do("GET", wk, nil, http.StatusOK)
	if len(list(after["items"])) != len(before)+1 {
		t.Fatalf("chi segue dopo l'aggiunta: %s", jsonString(after))
	}
	viewer.do("DELETE", wk+"/"+editor.member, nil, http.StatusForbidden)
	viewer.do("DELETE", wk+"/"+viewer.member, nil, http.StatusOK) // ognuno toglie sé stesso
	if v := editor.do("GET", wk, nil, http.StatusOK); len(list(v["items"])) != len(before) {
		t.Fatalf("chi segue dopo la rimozione: %s", jsonString(v))
	}
	nessuno.do("GET", wk, nil, http.StatusNotFound)
	editor.do("DELETE", wk+"/not-a-member", nil, http.StatusUnprocessableEntity)
}

// Un bug di un passo fallito: si collega uno che c'è, si stacca quello sbagliato, e si può farlo anche a
// esecuzione conclusa (l'esito non cambia).
func TestBugDelPassoCollegaStaccaEConclusa(t *testing.T) {
	e := newTMEnv(t, "lgb")
	const base = "/api/v1/testing"
	admin, qa, tester, viewer := e.admin, e.qa, e.tester, e.viewer
	list := func(v any) []any { l, _ := v.([]any); return l }
	step := func(a, x string) map[string]any { return map[string]any{"action": a, "expected": x} }
	c := qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": "Ordine", "steps": []any{step("Apri", "Aperto"), step("Conferma", "Fatto")}}, http.StatusCreated)
	cy := qa.do("POST", base+"/cycles", map[string]any{"name": "Ciclo"}, http.StatusCreated)
	qa.do("POST", base+"/cycles/"+cy["id"].(string)+"/items", map[string]any{"cases": []string{c["key"].(string)}, "assignee": tester.member}, http.StatusOK)
	var item string
	for _, it := range list(viewer.do("GET", base+"/cycles/"+cy["id"].(string), nil, http.StatusOK)["items"]) {
		item = cObj(it)["id"].(string)
	}
	run := tester.do("POST", base+"/items/"+item+"/runs", nil, http.StatusOK)
	rid := run["id"].(string)
	tester.do("PUT", base+"/runs/"+rid+"/steps/1", map[string]any{"status": "passed"}, http.StatusOK)
	tester.do("PUT", base+"/runs/"+rid+"/steps/2", map[string]any{"status": "failed", "actual": "Errore"}, http.StatusOK)
	other := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "bug", "title": "Già segnalato"}, http.StatusCreated)
	notBug := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "task", "title": "Un task"}, http.StatusCreated)
	// Collegare: solo un bug che c'è; permessi; passo inesistente.
	viewer.do("PUT", base+"/runs/"+rid+"/steps/2/bug", map[string]any{"bug": other["key"]}, http.StatusForbidden)
	tester.do("PUT", base+"/runs/"+rid+"/steps/2/bug", map[string]any{"bug": notBug["key"]}, http.StatusUnprocessableEntity)
	tester.do("PUT", base+"/runs/"+rid+"/steps/2/bug", map[string]any{"bug": "WEB-9999"}, http.StatusUnprocessableEntity)
	tester.do("PUT", base+"/runs/"+rid+"/steps/9/bug", map[string]any{"bug": other["key"]}, http.StatusUnprocessableEntity)
	linked := tester.do("PUT", base+"/runs/"+rid+"/steps/2/bug", map[string]any{"bug": other["key"]}, http.StatusOK)
	if b := cObj(cObj(list(linked["steps"])[1])["bug"]); b["key"] != other["key"] {
		t.Fatalf("bug collegato: %s", jsonString(linked))
	}
	tester.do("PUT", base+"/runs/"+rid+"/steps/2/bug", map[string]any{"bug": other["key"]}, http.StatusUnprocessableEntity) // il passo ha già un bug
	// Staccare quello sbagliato e collegare quello giusto.
	viewer.do("DELETE", base+"/runs/"+rid+"/steps/2/bug", nil, http.StatusForbidden)
	tester.do("DELETE", base+"/runs/"+rid+"/steps/1/bug", nil, http.StatusUnprocessableEntity) // niente da staccare
	freed := tester.do("DELETE", base+"/runs/"+rid+"/steps/2/bug", nil, http.StatusOK)
	if cObj(list(freed["steps"])[1])["bug"] != nil {
		t.Fatalf("bug staccato: %s", jsonString(freed))
	}
	tester.do("PUT", base+"/runs/"+rid+"/steps/2/bug", map[string]any{"bug": other["key"]}, http.StatusOK)
	// Conclusa: l'esito non cambia, ma il bug si può staccare, collegare e creare.
	done := tester.do("POST", base+"/runs/"+rid+"/finish", nil, http.StatusOK)
	if done["status"] != "failed" || cObj(done["can"])["bug"] != true || cObj(done["can"])["execute"] != false {
		t.Fatalf("esecuzione conclusa: %s", jsonString(done))
	}
	tester.do("PUT", base+"/runs/"+rid+"/steps/2", map[string]any{"status": "passed"}, http.StatusUnprocessableEntity) // l'esito non si tocca
	tester.do("DELETE", base+"/runs/"+rid+"/steps/2/bug", nil, http.StatusOK)
	created := tester.do("POST", base+"/runs/"+rid+"/steps/2/bug", map[string]any{"space": "WEB"}, http.StatusCreated)
	if created["status"] != "failed" || cObj(cObj(list(created["steps"])[1])["bug"])["key"] == nil || cObj(list(created["steps"])[1])["status"] != "failed" {
		t.Fatalf("bug creato a esecuzione conclusa: %s", jsonString(created))
	}
	if v := viewer.do("GET", base+"/runs/"+rid, nil, http.StatusOK); cObj(v["can"])["bug"] != false {
		t.Fatalf("il lettore non gestisce i bug: %v", v["can"])
	}
}
