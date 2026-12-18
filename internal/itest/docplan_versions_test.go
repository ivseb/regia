//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Versioni del piano documentale e anteprima di «cosa cambia se salvi» (migrazione 0363): la prima modifica conserva
// anche il piano di partenza, ogni salvataggio che cambia qualcosa è una versione, uno uguale non ne fa; l'anteprima dice
// cosa cambia senza scrivere; tornare a una versione precedente la rimette in vigore; solo l'amministratore scrive.
func TestPianoDocumentaleVersioni(t *testing.T) {
	e := newDafareEnv(t)
	admin, pm := e.users["admin"], e.users["pm"]
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)

	riga := func(key, name string, mut func(m map[string]any)) map[string]any {
		m := map[string]any{"key": key, "name": name, "author_role": "business_owner"}
		if mut != nil {
			mut(m)
		}
		return m
	}
	settings := map[string]any{"space_key": "DOC", "gate_mode": "block"}
	piano1 := map[string]any{"settings": settings, "rows": []map[string]any{riga("analisi", "Analisi", nil), riga("collaudo", "Collaudo", nil)}}

	// Senza salvataggi non c'è storia; chi non amministra non vede l'anteprima.
	h := admin.do("GET", "/api/v1/projects/document-plan/history", nil, http.StatusOK)
	if n := len(h["items"].([]any)); n != 0 {
		t.Fatalf("storia iniziale: %v", h)
	}
	pm.do("POST", "/api/v1/projects/document-plan/preview", piano1, http.StatusForbidden)

	// L'anteprima di un piano nuovo dice che i documenti sono aggiunti, e non scrive niente.
	pv := admin.do("POST", "/api/v1/projects/document-plan/preview", piano1, http.StatusOK)
	if n := len(pv["changes"].([]any)); n != 3 { // due righe nuove + lo spazio
		t.Fatalf("anteprima: %v", pv)
	}
	if got := admin.do("GET", "/api/v1/projects/document-plan", nil, http.StatusOK); len(got["rows"].([]any)) != 0 {
		t.Fatalf("l'anteprima ha scritto: %v", got)
	}

	// Primo salvataggio: nascono la versione 1 (piano di partenza, senza autore) e la 2.
	got := admin.do("PUT", "/api/v1/projects/document-plan", piano1, http.StatusOK)
	if v := got["version"].(float64); v != 2 {
		t.Fatalf("versione dopo il primo salvataggio: %v", got["version"])
	}
	// Lo stesso piano un'altra volta non fa una versione nuova.
	got = admin.do("PUT", "/api/v1/projects/document-plan", piano1, http.StatusOK)
	if v := got["version"].(float64); v != 2 {
		t.Fatalf("un salvataggio uguale ha fatto una versione: %v", v)
	}

	// Cambia chi approva e si toglie una riga: l'anteprima nomina le cose cambiate.
	piano2 := map[string]any{"settings": settings, "rows": []map[string]any{riga("analisi", "Analisi", func(m map[string]any) { m["approver_role"] = "sponsor" })}}
	pv = admin.do("POST", "/api/v1/projects/document-plan/preview", piano2, http.StatusOK)
	codes := map[string]int{}
	for _, c := range pv["changes"].([]any) {
		codes[c.(map[string]any)["code"].(string)]++
	}
	if codes["row_changed"] != 1 || codes["row_removed"] != 1 || len(codes) != 2 {
		t.Fatalf("anteprima del cambio: %v", pv)
	}
	got = admin.do("PUT", "/api/v1/projects/document-plan", piano2, http.StatusOK)
	if v := got["version"].(float64); v != 3 {
		t.Fatalf("versione dopo la seconda modifica: %v", v)
	}

	// La storia: tre versioni, la più recente in vigore, la prima senza autore e con il piano di partenza (vuoto).
	h = admin.do("GET", "/api/v1/projects/document-plan/history", nil, http.StatusOK)
	items := h["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("storia: %v", h)
	}
	first, last := items[0].(map[string]any), items[2].(map[string]any)
	if first["current"] != true || first["version"].(float64) != 3 || first["by"] == nil {
		t.Fatalf("versione in vigore: %v", first)
	}
	if last["version"].(float64) != 1 || last["by"] != nil || last["at"] != nil || len(last["rows"].([]any)) != 0 {
		t.Fatalf("piano di partenza: %v", last)
	}
	if n := len(items[1].(map[string]any)["rows"].([]any)); n != 2 {
		t.Fatalf("la versione 2 doveva avere due righe: %v", items[1])
	}

	// Tornare alla versione 2: si salva il suo contenuto, dichiarando da dove si parte; diventa la versione 4.
	v2 := items[1].(map[string]any)
	back := map[string]any{"settings": v2["settings"], "rows": v2["rows"], "restored_from": 2}
	got = admin.do("PUT", "/api/v1/projects/document-plan", back, http.StatusOK)
	if got["version"].(float64) != 4 {
		t.Fatalf("versione dopo il ripristino: %v", got["version"])
	}
	rows := got["rows"].([]any)
	live := 0
	for _, r := range rows {
		if r.(map[string]any)["archived"] != true {
			live++
		}
	}
	if live != 2 {
		t.Fatalf("dopo il ripristino servivano due righe attive: %v", rows)
	}
	h = admin.do("GET", "/api/v1/projects/document-plan/history", nil, http.StatusOK)
	if rf := h["items"].([]any)[0].(map[string]any)["restored_from"]; rf == nil || rf.(float64) != 2 {
		t.Fatalf("manca la versione di partenza del ripristino: %v", h["items"].([]any)[0])
	}
}
