//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/devtools/fakeai"
	"regia/internal/platform/db"
)

// Regressione per rischio: per un ciclo di test Regia propone i casi da aggiungere
// senza AI, con i motivi (elementi cambiati nella versione, file in comune con il lavoro passato,
// fallimenti recenti, bug aperti, applicazioni dipendenti dal grafo); la persona sceglie quali
// aggiungere; con l'AI accesa il modello ordina e spiega, e gli esiti contano nella resa.
func TestTestManagementRegression(t *testing.T) {
	e := newTMEnv(t, "tmrg")
	d := needDB(t)
	ctx := context.Background()
	const base = "/api/v1/testing"
	admin, qa := e.admin, e.qa
	var tid string
	if err := d.Owner.QueryRow(ctx, `select id::text from tenants where slug = $1`, e.slug).Scan(&tid); err != nil {
		t.Fatal(err)
	}
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := d.InTenant(ctx, tid, db.TenantOpts{}, func(tx pgx.Tx) error { return tx.QueryRow(ctx, sql, args...).Scan(&n) }); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// --- Architettura: il portale chiama le API degli ordini (ne dipende).
	admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Ordini online", "code": "ORD"}, http.StatusCreated)
	admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Portale clienti", "code": "POR"}, http.StatusCreated)
	admin.do("POST", "/api/v1/architecture/relations", map[string]any{"type": "calls_api", "source": "POR", "target": "ORD"}, http.StatusCreated)

	story := func(title string) string {
		return admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": title}, http.StatusCreated)["key"].(string)
	}
	sCarta, sDiscount, sHistory := story("Pagamento con carta"), story("Sconto sul totale"), story("Storico degli ordini")
	bug := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "bug", "title": "Totale arrotondato male"}, http.StatusCreated)["key"].(string)

	// --- DevSecOps: 2.0.0 in produzione 20 giorni fa; la carta è di prima, lo sconto di dopo e
	// tocca anche il file della carta.
	now := time.Now().UTC()
	ago := func(days int) string { return now.Add(-time.Duration(days) * 24 * time.Hour).Format(time.RFC3339) }
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	svc := map[string]any{"name": "ordini-api", "repository": "acme/ordini-api", "provider": "github", "application": "ORD"}
	bearerDo(t, e.url, tok, "POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1", "service": svc,
		"version": "2.0.0", "commit": strings.Repeat("0", 40), "environment": "prod", "at": ago(20)}, http.StatusAccepted)
	file := func(p string, add int) map[string]any {
		return map[string]any{"path": p, "status": "modified", "additions": add, "deletions": 1}
	}
	bearerDo(t, e.url, tok, "POST", "/api/v1/devsecops/commits", map[string]any{"format": "regia.devsecops/v1", "service": svc, "commits": []any{
		map[string]any{"sha": strings.Repeat("a", 40), "message": sCarta + " pagamento con carta", "at": ago(30), "files": []any{file("src/pay/carta.go", 80)}},
		map[string]any{"sha": strings.Repeat("b", 40), "message": sDiscount + " sconto sul totale", "at": ago(5),
			"files": []any{file("src/ordini/totale.go", 20), file("src/pay/carta.go", 3)}},
	}}, http.StatusAccepted)

	// --- Casi.
	mk := func(title string, extra map[string]any) string {
		in := map[string]any{"space": "WEB", "title": title}
		for k, v := range extra {
			in[k] = v
		}
		return qa.do("POST", base+"/cases", in, http.StatusCreated)["key"].(string)
	}
	cDiscount := mk("Totale con lo sconto", map[string]any{"verifies": []string{sDiscount}})                 // cambiato
	cCarta := mk("Pagamento con carta valida", map[string]any{"verifies": []string{sCarta}})                 // stessi file
	cHistory := mk("Storico paginato", map[string]any{"verifies": []string{sHistory}, "application": "ORD"}) // fallito
	cPortal := mk("Ordine dal portale", map[string]any{"application": "POR"})                                // dipendente
	cSolo := mk("Elenco ordini vuoto", map[string]any{"application": "ORD"})                                 // solo l'applicazione: no
	cBug := mk("Arrotondamento del totale", map[string]any{"verifies": []string{bug}, "application": "ORD"}) // bug aperto
	cAlready := mk("Sconto già pianificato", map[string]any{"verifies": []string{sDiscount}})                // già nel ciclo

	// Il caso dello storico è fallito in un altro ciclo, 2 giorni fa.
	other := qa.do("POST", base+"/cycles", map[string]any{"name": "Collaudo 2.0", "application": "ORD", "version": "2.0.0"}, http.StatusCreated)["id"].(string)
	qa.do("POST", base+"/cycles/"+other+"/items", map[string]any{"cases": []string{cHistory}}, http.StatusOK)
	it := cList(qa.do("GET", base+"/cycles/"+other, nil, http.StatusOK)["items"])
	run := e.tester.do("POST", base+"/items/"+cObj(it[0])["id"].(string)+"/runs", nil, http.StatusOK)
	e.tester.do("POST", base+"/runs/"+run["id"].(string)+"/finish", map[string]any{"status": "failed"}, http.StatusOK)

	cy := qa.do("POST", base+"/cycles", map[string]any{"name": "Regressione 2.1", "application": "ORD", "version": "2.1.0", "environment": "collaudo"}, http.StatusCreated)["id"].(string)
	qa.do("POST", base+"/cycles/"+cy+"/items", map[string]any{"cases": []string{cAlready}}, http.StatusOK)
	reg := base + "/cycles/" + cy + "/regression"

	// Permessi e ciclo senza applicazione.
	e.viewer.do("POST", reg, nil, http.StatusForbidden)
	noApp := qa.do("POST", base+"/cycles", map[string]any{"name": "Senza applicazione"}, http.StatusCreated)["id"].(string)
	if p := qa.do("POST", base+"/cycles/"+noApp+"/regression", nil, http.StatusUnprocessableEntity); p["code"] != "validation.testing.regression_application" {
		t.Fatalf("ciclo senza applicazione: %v", p)
	}

	// --- Senza AI: candidati e motivi calcolati da Regia.
	r := qa.do("POST", reg, nil, http.StatusOK)
	props := cList(r["proposals"])
	keys := []string{}
	kinds := map[string]string{}
	for _, p := range props {
		m := cObj(p)
		keys = append(keys, m["case_key"].(string))
		var ks []string
		for _, rr := range cList(m["reasons"]) {
			ks = append(ks, cObj(rr)["kind"].(string))
		}
		kinds[m["case_key"].(string)] = strings.Join(ks, ",")
		if m["ai"] != false || m["ai_reason"] != "" {
			t.Fatalf("senza AI: %v", m)
		}
	}
	want := map[string]string{cDiscount: "changed", cCarta: "files", cHistory: "failed,application", cBug: "bugs,application", cPortal: "dependent"}
	if len(props) != len(want) || r["ai"] != false || r["ai_ready"] != false || num(r["changed"]) != 1 || num(r["files"]) != 2 || num(r["dependents"]) != 1 {
		t.Fatalf("proposta senza AI: %v / %v", keys, r)
	}
	for k, w := range want {
		if kinds[k] != w {
			t.Fatalf("motivi di %s: %q, attesi %q (tutti: %v)", k, kinds[k], w, kinds)
		}
	}
	if keys[0] != cDiscount || keys[len(keys)-1] != cPortal {
		t.Fatalf("ordine per punteggio: %v", keys)
	}
	_ = cSolo
	if sv := cList(r["services"]); len(sv) != 1 || cObj(sv[0])["basis"] != "unreleased" || num(cObj(sv[0])["commits"]) != 1 {
		t.Fatalf("finestra dei servizi: %v", r["services"])
	}
	files := ""
	for _, p := range props {
		if m := cObj(p); m["case_key"] == cCarta {
			files = cObj(cList(m["reasons"])[0])["path"].(string)
		}
	}
	if files != "src/pay/carta.go" {
		t.Fatalf("file in comune: %q", files)
	}
	// Riaprendo la pagina le proposte ci sono ancora; le vede solo chi le ha chieste.
	if o := qa.do("GET", reg, nil, http.StatusOK); len(cList(o["proposals"])) != len(props) {
		t.Fatalf("proposte aperte: %v", o)
	}
	if o := admin.do("GET", reg, nil, http.StatusOK); len(cList(o["proposals"])) != 0 {
		t.Fatalf("proposte di un altro: %v", o)
	}

	// --- Decisione: i primi due nel ciclo, il dipendente scartato.
	pid := func(key string) string {
		for _, p := range props {
			if m := cObj(p); m["case_key"] == key {
				return m["id"].(string)
			}
		}
		t.Fatalf("proposta di %s assente", key)
		return ""
	}
	e.viewer.do("POST", reg+"/decide", map[string]any{"discard": []string{pid(cPortal)}}, http.StatusForbidden)
	qa.do("POST", reg+"/decide", map[string]any{}, http.StatusUnprocessableEntity)
	dec := qa.do("POST", reg+"/decide", map[string]any{"accept": []string{pid(cDiscount), pid(cCarta)}, "discard": []string{pid(cPortal)}}, http.StatusOK)
	if len(cList(dec["added"])) != 2 || dec["discarded"] != float64(1) || len(cList(dec["failed"])) != 0 || len(cList(dec["proposals"])) != 2 {
		t.Fatalf("decisione: %v", dec)
	}
	if n := len(cList(qa.do("GET", base+"/cycles/"+cy, nil, http.StatusOK)["items"])); n != 3 {
		t.Fatalf("casi nel ciclo: %d", n)
	}

	// --- Con l'AI: il modello ordina (prima il fallito) e spiega; la chiave inventata si scarta;
	// i casi già nel ciclo non si ripropongono; le proposte aperte si superano.
	fake := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Finto"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "fast": map[string]any{"provider_id": fake["id"], "model": fakeai.ModelFast}}, http.StatusOK)
	if st := qa.do("GET", "/api/v1/ai/status", nil, http.StatusOK); cObj(st["features"])["regression"] != true {
		t.Fatalf("regressione non pronta: %v", st["features"])
	}
	r = qa.do("POST", reg, nil, http.StatusOK)
	props = cList(r["proposals"])
	if r["ai"] != true || len(props) != 3 {
		t.Fatalf("proposta con l'AI: %v", r)
	}
	top := cObj(props[0])
	if top["case_key"] != cHistory || top["ai"] != true || !strings.HasPrefix(top["ai_reason"].(string), "Da rieseguire: fallito") {
		t.Fatalf("primo con l'AI: %v", top)
	}
	if strings.Contains(fmtJSON(r), "NONCE-999") {
		t.Fatalf("chiave inventata accettata: %v", r)
	}
	if n := count(`select count(*) from test_regression_proposals where status = 'superseded'`); n != 2 {
		t.Fatalf("superate: %d", n)
	}
	reqs := fakeai.Requests(fakeai.ModelFast)
	last := reqs[len(reqs)-1]
	if strings.Contains(last.System, "Storico paginato") || !strings.Contains(last.Messages[0].Text, `<dati origine="candidati">`) || !strings.Contains(last.Messages[0].Text, cHistory) {
		t.Fatalf("messaggio al modello: %.300s | %.600s", last.System, last.Messages[0].Text)
	}
	if n := count(`select count(*) from ai_calls where feature = 'regression' and outcome = 'ok' and tier = 'fast'`); n != 1 {
		t.Fatalf("registro della chiamata: %d", n)
	}
	dec = qa.do("POST", reg+"/decide", map[string]any{"accept": []string{top["id"].(string)}, "discard": []string{cObj(props[1])["id"].(string)}}, http.StatusOK)
	if len(cList(dec["added"])) != 1 || dec["discarded"] != float64(1) {
		t.Fatalf("decisione con l'AI: %v", dec)
	}

	// --- Resa: contano solo le proposte ordinate dall'AI.
	y := admin.do("GET", "/api/v1/ai/yield", nil, http.StatusOK)
	var rg map[string]any
	for _, row := range cList(y["features"]) {
		if m := cObj(row); m["feature"] == "regression" {
			rg = m
		}
	}
	if rg == nil || rg["created"] != float64(3) || rg["accepted"] != float64(1) || rg["discarded"] != float64(1) || rg["pending"] != float64(1) || rg["edited"] != nil {
		t.Fatalf("resa della regressione: %v", rg)
	}
	if n := count(`select count(*) from ai_calls where feature = 'regression' and provider = 'regia'`); n != 2 {
		t.Fatalf("decisioni nel registro: %d", n)
	}

	// --- Modulo spento.
	admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]any{"testing": false}}, http.StatusOK)
	qa.do("POST", reg, nil, http.StatusNotFound)
}
