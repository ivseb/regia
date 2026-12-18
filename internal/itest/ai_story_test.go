//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/devtools/fakeai"
	"regia/internal/platform/db"
)

// Story dall'epic: con l'AI spenta niente proposte; con l'AI accesa il modello riceve
// come dato l'epic, l'origine (impatto e richiesta), l'applicazione coinvolta e le story già
// sotto l'epic; Regia scarta i doppioni (anche con altre parole) e le story senza criteri; la
// persona crea le story scelte (anche cambiate) come figlie dell'epic con i criteri in Markdown e i
// punti, una story senza criteri non si crea; gli esiti contano nella resa e nel registro.
func TestAIStory(t *testing.T) {
	e := newTMEnv(t, "aist")
	d := needDB(t)
	ctx := context.Background()
	var tid string
	if err := d.Owner.QueryRow(ctx, `select id::text from tenants where slug = $1`, e.slug).Scan(&tid); err != nil {
		t.Fatal(err)
	}
	inTenant := func(fn func(tx pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, tid, db.TenantOpts{}, fn); err != nil {
			t.Fatal(err)
		}
	}
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		inTenant(func(tx pgx.Tx) error { return tx.QueryRow(ctx, sql, args...).Scan(&n) })
		return n
	}
	admin, viewer := e.admin, e.viewer

	// --- Origine: una richiesta con un impatto sul modulo pagamenti; l'epic nasce dall'impatto.
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"PAY;Modulo pagamenti;alta;sì;finanziari;Web;Pagamenti\n"}, http.StatusOK)
	var payID string
	for _, a := range cList(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		if cObj(a)["code"] == "PAY" {
			payID = cObj(a)["id"].(string)
		}
	}
	rq := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Pagamenti in tempo reale per la clientela retail",
		"description": "La clientela chiede bonifici che arrivano subito."}, http.StatusCreated)
	admin.do("POST", "/api/v1/demand/requests/"+rq["key"].(string)+"/impacts", map[string]any{"application_id": payID}, http.StatusCreated)
	var impID string
	inTenant(func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select element_id::text from ext_impact where request_id = $1`, rq["id"]).Scan(&impID)
	})
	epic := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "epic", "title": "Bonifici istantanei",
		"body_text": "Pagamenti più rapidi per i clienti.\n- Bonifico istantaneo dall'app\n- Ricevuta in PDF del bonifico\n- Limite giornaliero configurabile"}, http.StatusCreated)
	eKey, eID := epic["key"].(string), epic["id"].(string)
	inTenant(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update elements set parent_id = $2 where id = $1`, eID, impID)
		return err
	})
	old := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Bonifico istantaneo dall'app", "parent": eKey,
		"fields": map[string]any{"criteri_accettazione": "- Sotto soglia parte subito"}}, http.StatusCreated)
	other := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Storia sciolta"}, http.StatusCreated)

	base := "/api/v1/work/elements/" + eKey + "/ai-stories"
	// --- AI spenta: niente funzione, la richiesta non parte.
	if st := admin.do("GET", "/api/v1/ai/status", nil, http.StatusOK); cObj(st["features"])["stories"] == true {
		t.Fatalf("story con l'AI spenta: %v", st)
	}
	admin.do("POST", base, nil, http.StatusConflict)
	fake := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Finto"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": fake["id"], "model": fakeai.ModelDeep}}, http.StatusOK)
	if st := admin.do("GET", "/api/v1/ai/status", nil, http.StatusOK); cObj(st["features"])["stories"] != true {
		t.Fatalf("story non pronta: %v", st["features"])
	}

	// --- Permessi e tipo: chi non crea lavoro no; solo sugli epic.
	viewer.do("POST", base, nil, http.StatusForbidden)
	viewer.do("GET", base, nil, http.StatusForbidden)
	if r := admin.do("POST", "/api/v1/work/elements/"+other["key"].(string)+"/ai-stories", nil, http.StatusUnprocessableEntity); r["code"] != "ai.stories_epic_only" {
		t.Fatalf("su una story: %v", r)
	}

	// --- Proposta: ricevuta e limite dall'elenco dell'epic, l'adeguamento dell'applicazione;
	// scartate il bonifico (simile alla story esistente), il doppione in maiuscolo e quella senza criteri.
	r := admin.do("POST", base, nil, http.StatusOK)
	props := cList(r["proposals"])
	if len(props) != 3 || r["skipped"] != float64(3) || r["epic"] != eKey || r["points"] != true || r["criteria"] != true || r["space_key"] != "WEB" {
		t.Fatalf("proposte: %v", fmtJSON(r))
	}
	if rd := cObj(r["read"]); rd["applications"] != float64(1) || rd["existing"] != float64(1) || len(cList(rd["origin"])) != 2 {
		t.Fatalf("fonti lette: %v", rd)
	}
	byTitle := map[string]map[string]any{}
	for _, p := range props {
		byTitle[cObj(p)["title"].(string)] = cObj(p)
	}
	rec, lim, ade := byTitle["Come cliente voglio ricevuta in PDF del bonifico"], byTitle["Come cliente voglio limite giornaliero configurabile"], byTitle["Adeguare Modulo pagamenti"]
	if rec == nil || lim == nil || ade == nil {
		t.Fatalf("titoli: %v", fmtJSON(props))
	}
	if rec["criteria"] != "- Ricevuta in PDF del bonifico funziona come descritto\n- In caso di errore compare un messaggio chiaro" || rec["points"] != float64(3) || rec["confidence"] != "high" {
		t.Fatalf("proposta della ricevuta: %v", rec)
	}
	if !strings.HasPrefix(ade["criteria"].(string), "- Le funzioni esistenti di Modulo pagamenti") || ade["points"] != float64(5) || ade["confidence"] != "medium" {
		t.Fatalf("proposta dell'applicazione: %v", ade)
	}
	// Il contenuto arriva al modello come dato, mai nelle istruzioni.
	reqs := fakeai.Requests(fakeai.ModelDeep)
	last := reqs[len(reqs)-1]
	msg := last.Messages[0].Text
	if strings.Contains(last.System, "Limite giornaliero") || len(last.Tools) != 0 || !strings.Contains(last.System, `"points"`) ||
		!strings.Contains(msg, `<dati origine="epic">`) || !strings.Contains(msg, `<dati origine="origine">`) || !strings.Contains(msg, "Pagamenti in tempo reale per la clientela retail") ||
		!strings.Contains(msg, `<dati origine="applicazioni">`) || !strings.Contains(msg, "Modulo pagamenti") ||
		!strings.Contains(msg, `<dati origine="story_esistenti">`) || !strings.Contains(msg, old["key"].(string)) || !strings.Contains(msg, "Sotto soglia parte subito") {
		t.Fatalf("messaggio al modello: %.300s | %.1500s", last.System, msg)
	}
	if n := count(`select count(*) from ai_calls where feature = 'stories' and outcome = 'ok' and tier = 'deep' and $1 = any(element_ids)`, eID); n != 1 {
		t.Fatalf("registro della proposta: %d", n)
	}
	// Riaprendo la scheda le proposte ci sono ancora; le vede solo chi le ha chieste.
	if open := admin.do("GET", base, nil, http.StatusOK); len(cList(open["proposals"])) != 3 {
		t.Fatalf("proposte aperte: %v", open)
	}
	// Le proposte non si modificano.
	inTenant(func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `savepoint s`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update story_ai_proposals set title = 'altro' where id = $1`, rec["id"]); err == nil || !strings.Contains(err.Error(), "non si modificano") {
			t.Errorf("proposta modificata: %v", err)
		}
		_, err := tx.Exec(ctx, `rollback to savepoint s`)
		return err
	})

	// --- Decisione: la ricevuta com'è, il limite con titolo e criteri cambiati, l'adeguamento con i
	// criteri vuoti (non si crea).
	viewer.do("POST", base+"/decide", map[string]any{"discard": []string{ade["id"].(string)}}, http.StatusForbidden)
	admin.do("POST", base+"/decide", map[string]any{}, http.StatusUnprocessableEntity)
	dec := admin.do("POST", base+"/decide", map[string]any{"accept": []any{
		map[string]any{"id": rec["id"]},
		map[string]any{"id": lim["id"], "title": "Come cliente voglio un limite giornaliero configurabile", "criteria": "- Il limite si imposta nel profilo\n- Oltre il limite il bonifico è rifiutato", "points": 2},
		map[string]any{"id": ade["id"], "criteria": "  "},
	}}, http.StatusOK)
	if len(cList(dec["created"])) != 2 || len(cList(dec["failed"])) != 1 || len(cList(dec["proposals"])) != 0 ||
		!strings.Contains(fmtJSON(dec["failed"]), "criteri di accettazione sono vuoti") {
		t.Fatalf("decisione: %v", fmtJSON(dec))
	}
	for _, c := range cList(dec["created"]) {
		st := admin.do("GET", "/api/v1/elements/"+cObj(c)["story_key"].(string), nil, http.StatusOK)
		el := cObj(st["element"])
		fields := cObj(el["fields"])
		if el["parent_id"] != eID || el["type"] != "story" {
			t.Fatalf("story creata: %v", fmtJSON(el))
		}
		switch cObj(c)["edited"] {
		case false:
			if fields["criteri_accettazione"] != rec["criteria"] || fields["punti"] != float64(3) {
				t.Fatalf("story com'era: %v", fields)
			}
		case true:
			if el["title"] != "Come cliente voglio un limite giornaliero configurabile" || fields["criteri_accettazione"] != "- Il limite si imposta nel profilo\n- Oltre il limite il bonifico è rifiutato" || fields["punti"] != float64(2) {
				t.Fatalf("story cambiata: %v %v", el["title"], fields)
			}
		}
	}
	if n := count(`select count(*) from elements where parent_id = $1 and deleted_at is null`, eID); n != 3 {
		t.Fatalf("figli dell'epic: %d", n)
	}
	if n := count(`select count(*) from story_ai_proposals where status = 'edited' and story_id is not null`); n != 1 {
		t.Fatalf("modificate: %d", n)
	}
	if n := count(`select count(*) from story_ai_proposals where status = 'failed' and story_id is null and error <> ''`); n != 1 {
		t.Fatalf("non riuscite: %d", n)
	}
	// Una proposta già decisa non si decide di nuovo.
	if again := admin.do("POST", base+"/decide", map[string]any{"accept": []any{map[string]any{"id": rec["id"]}}}, http.StatusOK); len(cList(again["created"])) != 0 {
		t.Fatalf("proposta decisa due volte: %v", again)
	}

	// --- Una nuova proposta: le story create non si ripropongono, nemmeno con altre parole.
	r = admin.do("POST", base, nil, http.StatusOK)
	if p := cList(r["proposals"]); len(p) != 1 || cObj(p[0])["title"] != "Adeguare Modulo pagamenti" || r["skipped"] != float64(5) {
		t.Fatalf("seconda proposta: %v", fmtJSON(r))
	}
	if d := admin.do("POST", base+"/decide", map[string]any{"discard": []string{cObj(cList(r["proposals"])[0])["id"].(string)}}, http.StatusOK); d["discarded"] != float64(1) {
		t.Fatalf("scarto: %v", d)
	}
	if n := count(`select count(*) from ai_calls where feature = 'stories' and provider = 'regia' and model = 'proposal:story'`); n != 4 {
		t.Fatalf("decisioni nel registro: %d", n)
	}

	// --- Resa delle proposte.
	y := admin.do("GET", "/api/v1/ai/yield", nil, http.StatusOK)
	var row map[string]any
	for _, it := range cList(y["features"]) {
		if m := cObj(it); m["feature"] == "stories" {
			row = m
		}
	}
	if row == nil || row["created"] != float64(4) || row["accepted"] != float64(2) || row["edited"] != float64(1) || row["discarded"] != float64(1) ||
		row["failed"] != float64(1) || row["pending"] != float64(0) {
		t.Fatalf("resa delle story: %v", row)
	}

	// --- Lavoro spento: la funzione non si usa.
	admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]any{"work": false}}, http.StatusOK)
	admin.do("POST", base, nil, http.StatusNotFound)
}
