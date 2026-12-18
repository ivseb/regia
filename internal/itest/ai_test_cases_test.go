//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/devtools/fakeai"
	"regia/internal/modules/work"
	"regia/internal/platform/db"
)

// Casi di test dalla story: campo di sistema «Criteri di accettazione» anche per i
// tenant già preparati, proposta dei casi dal modello con story, criteri, bug collegati e casi
// esistenti come dato, doppioni e casi senza passi scartati da Regia, creazione dei casi scelti
// (anche cambiati) con i passi e «verifica» verso la story, esiti contati nella resa.
func TestAICasiDiTest(t *testing.T) {
	e := newTMEnv(t, "aict")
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

	// --- Il campo: di sistema, sulla story; un tenant preparato prima lo riceve con la preparazione.
	if n := count(`select count(*) from field_defs where key = 'criteri_accettazione' and is_system and data_type = 'text' and settings->>'markdown' = 'true'`); n != 1 {
		t.Fatalf("campo dei criteri: %d", n)
	}
	inTenant(func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from field_defs where key = 'criteri_accettazione'`); err != nil {
			return err
		}
		var admin string
		if err := tx.QueryRow(ctx, `select id::text from members order by created_at limit 1`).Scan(&admin); err != nil {
			return err
		}
		if err := work.Provision(ctx, tx, admin); err != nil {
			return err
		}
		return work.Provision(ctx, tx, admin) // idempotente
	})
	if n := count(`select count(*) from field_defs f join type_fields tf on tf.tenant_id = f.tenant_id and tf.field_id = f.id
		join element_types et on et.tenant_id = tf.tenant_id and et.id = tf.type_id and et.key = 'story' where f.key = 'criteri_accettazione' and f.is_system`); n != 1 {
		t.Fatalf("campo dei criteri dopo la preparazione: %d", n)
	}

	const criteri = "- Il bonifico sotto soglia parte subito\n- Sopra soglia chiede la conferma\n- Con IBAN errato mostra l'errore"
	story := e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Bonifico istantaneo",
		"body_text": "Come cliente voglio un bonifico istantaneo.", "fields": map[string]any{"criteri_accettazione": criteri}}, http.StatusCreated)
	sKey, sID := story["key"].(string), story["id"].(string)
	if got := e.admin.do("GET", "/api/v1/elements/"+sKey, nil, http.StatusOK); !strings.Contains(fmtJSON(got), "Sopra soglia chiede la conferma") {
		t.Fatalf("criteri nella scheda: %.300s", fmtJSON(got))
	}
	bug := e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "bug", "title": "Doppio addebito", "body_text": "Il bonifico parte due volte."}, http.StatusCreated)
	inTenant(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into relations (tenant_id, id, type_id, source_id, target_id)
			values (app_tenant(), $1, (select id from relation_types where key = 'depends_on'), $2, $3)`, db.NewID(), sID, bug["id"])
		return err
	})
	e.qa.do("POST", "/api/v1/testing/cases", map[string]any{"space": "WEB", "title": "Bonifico con importo valido",
		"steps": []any{map[string]any{"action": "Inserisci 100 €", "expected": "Bonifico accettato"}}, "verifies": []string{sKey}}, http.StatusCreated)

	const base = "/api/v1/testing/ai/proposals"
	// AI spenta: niente funzione, la richiesta non parte.
	if st := e.qa.do("GET", "/api/v1/ai/status", nil, http.StatusOK); cObj(st["features"])["casi_test"] == true {
		t.Fatalf("casi_test con l'AI spenta: %v", st)
	}
	e.qa.do("POST", base, map[string]any{"element": sKey}, http.StatusConflict)

	fake := e.admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Finto"}, http.StatusCreated)
	e.admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": fake["id"], "model": fakeai.ModelDeep}}, http.StatusOK)
	if st := e.qa.do("GET", "/api/v1/ai/status", nil, http.StatusOK); cObj(st["features"])["casi_test"] != true {
		t.Fatalf("casi_test non pronta: %v", st["features"])
	}

	// Permessi: chi non scrive casi non chiede proposte; solo le story.
	e.viewer.do("POST", base, map[string]any{"element": sKey}, http.StatusForbidden)
	e.qa.do("POST", base, map[string]any{"element": bug["key"]}, http.StatusUnprocessableEntity)

	// --- Proposta: un caso per criterio e uno per il bug; doppione e caso senza passi scartati.
	r := e.qa.do("POST", base, map[string]any{"element": sKey}, http.StatusOK)
	props := cList(r["proposals"])
	if len(props) != 4 || r["skipped"] != float64(2) || r["existing"] != float64(1) || r["space_key"] != "WEB" {
		t.Fatalf("proposte: %v", r)
	}
	first := cObj(props[0])
	if first["title"] != "Verifica: Il bonifico sotto soglia parte subito" || first["confidence"] != "high" || len(cList(first["steps"])) != 2 || first["status"] != "proposed" {
		t.Fatalf("prima proposta: %v", first)
	}
	if reg := cObj(props[3]); !strings.HasPrefix(reg["title"].(string), "Regressione "+bug["key"].(string)) || reg["confidence"] != "medium" {
		t.Fatalf("regressione del bug: %v", reg)
	}
	// Il contenuto arriva al modello come dato, mai nelle istruzioni.
	reqs := fakeai.Requests(fakeai.ModelDeep)
	last := reqs[len(reqs)-1]
	if strings.Contains(last.System, "Bonifico istantaneo") || len(last.Tools) != 0 ||
		!strings.Contains(last.Messages[0].Text, `<dati origine="story">`) || !strings.Contains(last.Messages[0].Text, "Sopra soglia chiede la conferma") ||
		!strings.Contains(last.Messages[0].Text, `<dati origine="casi_esistenti">`) || !strings.Contains(last.Messages[0].Text, "Bonifico con importo valido") {
		t.Fatalf("messaggio al modello: %.300s | %.600s", last.System, last.Messages[0].Text)
	}
	if n := count(`select count(*) from ai_calls where feature = 'casi_test' and outcome = 'ok' and tier = 'approfondito' and $1 = any(element_ids)`, sID); n != 1 {
		t.Fatalf("registro della proposta: %d", n)
	}
	// Riaprendo la scheda le proposte ci sono ancora; le vede solo chi le ha chieste.
	if open := e.qa.do("GET", base+"?element="+sKey, nil, http.StatusOK); len(cList(open["proposals"])) != 4 {
		t.Fatalf("proposte aperte: %v", open)
	}
	if open := e.admin.do("GET", base+"?element="+sKey, nil, http.StatusOK); len(cList(open["proposals"])) != 0 {
		t.Fatalf("proposte di un altro: %v", open)
	}

	// --- Decisione: la prima com'è, la seconda con il titolo cambiato, la terza scartata.
	id := func(i int) string { return cObj(props[i])["id"].(string) }
	e.viewer.do("POST", base+"/decide", map[string]any{"element": sKey, "discard": []string{id(2)}}, http.StatusForbidden)
	e.qa.do("POST", base+"/decide", map[string]any{"element": sKey}, http.StatusUnprocessableEntity)
	dec := e.qa.do("POST", base+"/decide", map[string]any{"element": sKey,
		"accept":  []any{map[string]any{"id": id(0)}, map[string]any{"id": id(1), "title": "Sopra soglia serve la conferma con OTP"}},
		"discard": []string{id(2)}}, http.StatusOK)
	created := cList(dec["created"])
	if len(created) != 2 || dec["discarded"] != float64(1) || len(cList(dec["failed"])) != 0 || len(cList(dec["proposals"])) != 1 {
		t.Fatalf("decisione: %v", dec)
	}
	if c := cObj(created[1]); c["title"] != "Sopra soglia serve la conferma con OTP" || c["edited"] != true {
		t.Fatalf("caso modificato: %v", c)
	}
	cv := e.qa.do("GET", "/api/v1/testing/cases/"+cObj(created[0])["case_key"].(string), nil, http.StatusOK)
	if cv["space_key"] != "WEB" || len(cList(cv["step_list"])) != 2 || !strings.Contains(fmtJSON(cv["verifies"]), sKey) {
		t.Fatalf("caso creato: %v", cv)
	}
	if cov := e.qa.do("GET", "/api/v1/testing/coverage/"+sKey, nil, http.StatusOK); len(cList(cov["cases"])) != 3 {
		t.Fatalf("copertura della story: %v", cov["cases"])
	}
	// Una proposta già decisa non si decide di nuovo.
	again := e.qa.do("POST", base+"/decide", map[string]any{"element": sKey, "accept": []any{map[string]any{"id": id(0)}}}, http.StatusOK)
	if len(cList(again["created"])) != 0 {
		t.Fatalf("proposta decisa due volte: %v", again)
	}
	if n := count(`select count(*) from test_case_ai_proposals where status = 'accepted'`); n != 1 {
		t.Fatalf("accettate: %d", n)
	}
	if n := count(`select count(*) from test_case_ai_proposals where status = 'edited' and case_id is not null`); n != 1 {
		t.Fatalf("modificate: %d", n)
	}
	if n := count(`select count(*) from ai_calls where feature = 'casi_test' and provider = 'regia' and outcome in ('accepted_by_user','rejected_by_user')`); n != 3 {
		t.Fatalf("decisioni nel registro: %d", n)
	}

	// --- Una nuova richiesta supera la proposta rimasta aperta; i casi creati non si ripropongono.
	r = e.qa.do("POST", base, map[string]any{"element": sKey}, http.StatusOK)
	if n := count(`select count(*) from test_case_ai_proposals where status = 'superseded'`); n != 1 {
		t.Fatalf("superate: %d", n)
	}
	for _, p := range cList(r["proposals"]) {
		if cObj(p)["title"] == "Verifica: Il bonifico sotto soglia parte subito" {
			t.Fatalf("riproposto un caso già creato: %v", r["proposals"])
		}
	}

	// --- Resa delle proposte: gli esiti contano.
	y := e.admin.do("GET", "/api/v1/ai/yield", nil, http.StatusOK)
	var ct map[string]any
	for _, row := range cList(y["features"]) {
		if m := cObj(row); m["feature"] == "casi_test" {
			ct = m
		}
	}
	if ct == nil || ct["accepted"] != float64(2) || ct["edited"] != float64(1) || ct["discarded"] != float64(1) || ct["created"] != float64(3+len(cList(r["proposals"]))) {
		t.Fatalf("resa dei casi di test: %v", ct)
	}

	// --- Modulo spento: le rotte rispondono come le altre del modulo.
	e.admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]any{"testing": false}}, http.StatusOK)
	e.qa.do("POST", base, map[string]any{"element": sKey}, http.StatusNotFound)
}
