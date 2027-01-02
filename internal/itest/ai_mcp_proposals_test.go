//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"regia/internal/api"
	"regia/internal/platform/db"
)

// mcpConnect apre una sessione MCP verso il server di prova con il token indicato.
func mcpConnect(t *testing.T, base, token string) *mcp.ClientSession {
	t.Helper()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: base + api.MCPPath,
		HTTPClient: &http.Client{Transport: bearerRT{token}}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatalf("connessione MCP: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// Proposte dal client MCP: l'assistente esterno legge le proposte aperte di una story,
// di un epic o di una richiesta e registra casi di test, story e impatti scritti da lui. Le
// proposte passano dai controlli di Regia (doppioni, passi o criteri vuoti, applicazioni
// inesistenti o già impattate, limiti), finiscono nelle tabelle delle funzioni A, C e D con
// l'origine «mcp», si decidono nell'interfaccia come le altre e contano nella resa a parte. Permessi
// e moduli come le API; nessuna chiamata al modello di Regia; ogni chiamata nel registro.
func TestAIMCPProposals(t *testing.T) {
	e := newTMEnv(t, "mcpprop")
	d := needDB(t)
	ctx := context.Background()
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
	admin, qa, viewer := e.admin, e.qa, e.viewer

	// --- Dati: una story con un caso che la verifica, un epic con una story, una richiesta con un
	// impatto su CRM. L'AI di Regia resta spenta: il modello è quello del client.
	story := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Bonifico istantaneo",
		"fields": map[string]any{"criteri_accettazione": "- Sotto soglia parte subito\n- Con IBAN errato mostra l'errore"}}, http.StatusCreated)
	sKey, sID := story["key"].(string), story["id"].(string)
	qa.do("POST", "/api/v1/testing/cases", map[string]any{"space": "WEB", "title": "Bonifico con importo valido",
		"steps": []any{map[string]any{"action": "Inserisci 100 €", "expected": "Bonifico accettato"}}, "verifies": []string{sKey}}, http.StatusCreated)
	epic := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "epic", "title": "Bonifici istantanei",
		"body_text": "- Bonifico istantaneo dall'app\n- Ricevuta in PDF"}, http.StatusCreated)
	eKey, eID := epic["key"].(string), epic["id"].(string)
	admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Bonifico istantaneo dall'app", "parent": eKey,
		"fields": map[string]any{"criteri_accettazione": "- Parte subito"}}, http.StatusCreated)
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"PAY;Modulo pagamenti;alta;sì;finanziari;Web;Pagamenti\nCRM;Anagrafe clienti;media;no;personali;Web;Clienti\n"}, http.StatusOK)
	apps := map[string]string{}
	for _, a := range cList(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		if c, ok := cObj(a)["code"].(string); ok {
			apps[c] = cObj(a)["id"].(string)
		}
	}
	rq := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Pagamenti in tempo reale", "description": "I clienti vogliono bonifici immediati."}, http.StatusCreated)
	rKey, rID := rq["key"].(string), rq["id"].(string)
	admin.do("POST", "/api/v1/demand/requests/"+rKey+"/impacts", map[string]any{"application_id": apps["CRM"]}, http.StatusCreated)

	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"mcp_enabled": true}, http.StatusOK)
	if st := qa.do("GET", "/api/v1/ai/status", nil, http.StatusOK); st["mcp"] != true || st["enabled"] != false {
		t.Fatalf("stato con l'MCP acceso: %v", st)
	}
	tok := func(u *user, scopes ...string) string {
		body := map[string]any{"name": "Claude Code"}
		if len(scopes) > 0 {
			body["scopes"] = scopes
		}
		return u.do("POST", "/api/v1/me/tokens", body, http.StatusCreated)["token"].(string)
	}
	qs, as, vs := mcpConnect(t, e.url, tok(qa)), mcpConnect(t, e.url, tok(admin)), mcpConnect(t, e.url, tok(viewer))
	ts := mcpConnect(t, e.url, tok(e.tester))
	ro := mcpConnect(t, e.url, tok(admin, "element.read"))
	call := func(s *mcp.ClientSession, name string, args map[string]any) (*mcp.CallToolResult, map[string]any) {
		t.Helper()
		r, err := s.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		sc, _ := r.StructuredContent.(map[string]any)
		return r, sc
	}

	// --- Strumenti: la lettura per tutti, le proposte solo con un token che scrive.
	names := func(s *mcp.ClientSession) []string {
		tl, err := s.ListTools(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, x := range tl.Tools {
			out = append(out, x.Name)
			if x.Name == "propose_stories" && (x.Annotations.ReadOnlyHint || x.Annotations.DestructiveHint == nil || *x.Annotations.DestructiveHint) {
				t.Fatalf("annotazioni di proponi_story: %+v", x.Annotations)
			}
		}
		return out
	}
	for _, want := range []string{"read_proposals", "propose_test_cases", "propose_stories", "propose_impacts"} {
		if !slices.Contains(names(as), want) {
			t.Fatalf("manca %s", want)
		}
	}
	// Un token di sola lettura (anche quello di chi ha solo permessi di lettura) non propone.
	for _, s := range []*mcp.ClientSession{ro, vs} {
		if n := names(s); !slices.Contains(n, "read_proposals") || slices.Contains(n, "propose_test_cases") || slices.Contains(n, "propose_impacts") {
			t.Fatalf("strumenti del token di sola lettura: %v", n)
		}
	}

	// --- Casi di test: due registrati; il doppione del caso esistente e quello senza passi scartati.
	passo := []any{map[string]any{"action": "Inserisci un IBAN errato", "expected": "Compare l'errore", "data": "IT00X"}}
	r, sc := call(qs, "propose_test_cases", map[string]any{"story": sKey, "cases": []any{
		map[string]any{"title": "IBAN errato", "preconditions": "Cliente collegato", "steps": passo, "reason": "secondo criterio", "confidence": "high"},
		map[string]any{"title": "BONIFICO con importo valido!", "steps": passo},
		map[string]any{"title": "Senza passi", "steps": []any{}},
		map[string]any{"title": "Sopra soglia", "steps": passo, "confidence": "medium"},
	}})
	if r.IsError || len(cList(sc["saved"])) != 2 || len(cList(sc["skipped"])) != 2 || sc["open"] != json.Number("2") || sc["limit"] != json.Number("6") {
		t.Fatalf("casi proposti: %s %v", toolText(r), sc)
	}
	if txt := toolText(r); !strings.Contains(txt, "NON ancora create") || !strings.Contains(txt, "voce 2") || !strings.Contains(txt, "doppione") || !strings.Contains(txt, "senza passi") || !strings.Contains(txt, "/e/"+sKey) {
		t.Fatalf("testo della risposta: %s", txt)
	}
	if n := count(`select count(*) from test_case_ai_proposals where story_id = $1 and origin = 'mcp' and status = 'proposed'`, sID); n != 2 {
		t.Fatalf("proposte nella tabella: %d", n)
	}
	// Una seconda chiamata si aggiunge (il doppione della proposta aperta si scarta); con
	// «sostituisci» le proposte aperte dell'assistente si superano.
	_, sc = call(qs, "propose_test_cases", map[string]any{"story": sKey, "cases": []any{
		map[string]any{"title": "iban errato", "steps": passo}, map[string]any{"title": "Limite giornaliero", "steps": passo}}})
	if len(cList(sc["saved"])) != 1 || sc["open"] != json.Number("3") {
		t.Fatalf("seconda proposta: %v", sc)
	}
	_, sc = call(qs, "propose_test_cases", map[string]any{"story": sKey, "replace": true, "cases": []any{
		map[string]any{"title": "IBAN errato", "steps": passo}, map[string]any{"title": "Due", "steps": passo}, map[string]any{"title": "Tre", "steps": passo},
		map[string]any{"title": "Quattro", "steps": passo}, map[string]any{"title": "Cinque", "steps": passo}, map[string]any{"title": "Sei", "steps": passo},
		map[string]any{"title": "Sette", "steps": passo}}})
	if sc["replaced"] != json.Number("3") || len(cList(sc["saved"])) != 6 || sc["open"] != json.Number("6") || cObj(cList(sc["skipped"])[0])["reason"] != "oltre il limite delle proposte aperte" {
		t.Fatalf("sostituzione e limite: %v", sc)
	}
	// Permessi, tipo e input.
	if r, _ := call(ts, "propose_test_cases", map[string]any{"story": sKey, "cases": []any{map[string]any{"title": "X", "steps": passo}}}); !r.IsError || !strings.Contains(toolText(r), "permesso") {
		t.Fatalf("tester senza il permesso di scrivere i casi: %s", toolText(r))
	}
	if r, _ := call(qs, "propose_test_cases", map[string]any{"story": eKey, "cases": []any{map[string]any{"title": "X", "steps": passo}}}); !r.IsError || !strings.Contains(toolText(r), "una story") {
		t.Fatalf("su un epic: %s", toolText(r))
	}
	if r, _ := call(qs, "propose_test_cases", map[string]any{"story": sKey, "cases": []any{}}); !r.IsError || !strings.Contains(toolText(r), "almeno una voce") {
		t.Fatalf("senza casi: %s", toolText(r))
	}
	if r, _ := call(qs, "propose_test_cases", map[string]any{"story": "WEB-9999", "cases": []any{map[string]any{"title": "X", "steps": passo}}}); !r.IsError || !strings.Contains(toolText(r), "inesistente") {
		t.Fatalf("story inesistente: %s", toolText(r))
	}

	// --- Lettura: le proposte aperte come dato, con l'origine; anche con un token di sola lettura.
	r, sc = call(qs, "read_proposals", map[string]any{"element": sKey})
	if txt := toolText(r); r.IsError || sc["proposals"] != json.Number("6") || !strings.Contains(txt, "<data source=") || !strings.Contains(txt, "origine: assistente") || !strings.Contains(txt, "Inserisci un IBAN errato") {
		t.Fatalf("leggi_proposte: %s", txt)
	}
	if r, _ := call(ro, "read_proposals", map[string]any{"element": sKey}); r.IsError {
		t.Fatalf("leggi_proposte in sola lettura: %s", toolText(r))
	}

	// --- Nell'interfaccia: le stesse proposte, con l'origine; si decidono come le altre.
	open := cList(qa.do("GET", "/api/v1/testing/ai/proposals?element="+sKey, nil, http.StatusOK)["proposals"])
	if len(open) != 6 || cObj(open[0])["origin"] != "mcp" {
		t.Fatalf("proposte nell'interfaccia: %v", open)
	}
	dec := qa.do("POST", "/api/v1/testing/ai/proposals/decide", map[string]any{"element": sKey,
		"accept": []any{map[string]any{"id": cObj(open[0])["id"]}}, "discard": []string{cObj(open[1])["id"].(string)}}, http.StatusOK)
	if len(cList(dec["created"])) != 1 || dec["discarded"] != float64(1) {
		t.Fatalf("decisione: %v", dec)
	}

	// --- Story: una registrata con i punti; il doppione della story esistente e quella senza criteri scartati.
	r, sc = call(as, "propose_stories", map[string]any{"epic": eKey, "stories": []any{
		map[string]any{"title": "Come cliente voglio la ricevuta in PDF", "description": "Ricevuta scaricabile.", "criteria": []any{"La ricevuta si scarica", "Contiene l'importo"}, "points": 3, "confidence": "high"},
		map[string]any{"title": "Come cliente voglio il bonifico istantaneo dall'app", "criteria": []any{"x"}},
		map[string]any{"title": "Senza criteri", "criteria": []any{}},
	}})
	if r.IsError || len(cList(sc["saved"])) != 1 || len(cList(sc["skipped"])) != 2 || sc["limit"] != json.Number("10") {
		t.Fatalf("story proposte: %s %v", toolText(r), sc)
	}
	if n := count(`select count(*) from story_ai_proposals where epic_id = $1 and origin = 'mcp' and points = 3 and criteria = '- La ricevuta si scarica'||chr(10)||'- Contiene l''importo'`, eID); n != 1 {
		t.Fatalf("story nella tabella: %d", n)
	}
	if r, _ := call(vs, "read_proposals", map[string]any{"element": eKey}); !r.IsError {
		t.Fatalf("il lettore vede le proposte di story: %s", toolText(r))
	}
	if st := cList(admin.do("GET", "/api/v1/work/elements/"+eKey+"/ai-stories", nil, http.StatusOK)["proposals"]); len(st) != 1 || cObj(st[0])["origin"] != "mcp" {
		t.Fatalf("story nell'interfaccia: %v", st)
	}

	// --- Impatti: PAY registrato (confidenza «alta» senza asset né richieste simili → «media»);
	// CRM già impattata e un'applicazione inesistente scartate.
	r, sc = call(as, "propose_impacts", map[string]any{"request": rKey, "impacts": []any{
		map[string]any{"application": "PAY", "reason": "i bonifici passano dal modulo pagamenti", "sources": []any{"text"}, "change_kind": "change", "confidence": "high"},
		map[string]any{"application": "CRM", "reason": "anagrafe"},
		map[string]any{"application": "APP-999", "reason": "?"},
	}})
	if r.IsError || len(cList(sc["saved"])) != 1 || len(cList(sc["skipped"])) != 2 || !strings.Contains(toolText(r), "già impattata") || !strings.Contains(toolText(r), "inesistente") {
		t.Fatalf("impatti proposti: %s %v", toolText(r), sc)
	}
	if n := count(`select count(*) from impact_ai_proposals where request_id = $1 and application_id = $2 and origin = 'mcp' and confidence = 'medium' and change_kind = 'change'`, rID, apps["PAY"]); n != 1 {
		t.Fatalf("impatto nella tabella: %d", n)
	}
	r, _ = call(as, "read_proposals", map[string]any{"element": rKey})
	if txt := toolText(r); r.IsError || !strings.Contains(txt, "Modulo pagamenti") || !strings.Contains(txt, "fonti: text") {
		t.Fatalf("leggi_proposte della richiesta: %s", txt)
	}
	// Chi non può creare gli impatti della richiesta non ne vede le proposte (come l'API).
	viewer.do("GET", "/api/v1/demand/requests/"+rKey+"/ai-impacts", nil, http.StatusForbidden)
	if r, _ := call(vs, "read_proposals", map[string]any{"element": rKey}); !r.IsError || !strings.Contains(toolText(r), "non puoi creare impatti") {
		t.Fatalf("il lettore legge le proposte di impatti: %s", toolText(r))
	}

	// --- Resa: righe a parte con l'origine «mcp», senza costo.
	y := admin.do("GET", "/api/v1/ai/yield", nil, http.StatusOK)
	rows := map[string]map[string]any{}
	for _, f := range cList(y["features"]) {
		o, _ := cObj(f)["origin"].(string)
		rows[cObj(f)["feature"].(string)+"/"+o] = cObj(f)
	}
	if c := rows["test_cases/mcp"]; c == nil || c["created"] != float64(6) || c["accepted"] != float64(1) || c["discarded"] != float64(1) || c["pending"] != float64(4) || c["cost_usd"] != float64(0) {
		t.Fatalf("resa dei casi dall'assistente: %v", c)
	}
	if c := rows["stories/mcp"]; c == nil || c["created"] != float64(1) || c["pending"] != float64(1) {
		t.Fatalf("resa delle story dall'assistente: %v", c)
	}
	if c := rows["impacts/mcp"]; c == nil || c["created"] != float64(1) {
		t.Fatalf("resa degli impatti dall'assistente: %v", c)
	}
	if c := rows["test_cases/"]; c == nil || c["created"] != float64(0) {
		t.Fatalf("resa dei casi di Regia: %v", c)
	}

	// --- Registro: ogni chiamata come «mcp»/«client»; nessuna chiamata al modello di Regia.
	if n := count(`select count(*) from ai_calls where feature = 'mcp' and provider = 'client' and model = 'tool:propose_test_cases' and $1 = any(element_ids)`, sID); n < 3 {
		t.Fatalf("registro delle proposte: %d", n)
	}
	if n := count(`select count(*) from ai_calls where feature = 'mcp' and model = 'tool:propose_test_cases' and outcome = 'error' and error_code = 'input'`); n < 3 {
		t.Fatalf("registro degli errori: %d", n)
	}
	if n := count(`select count(*) from ai_calls where feature in ('test_cases', 'stories', 'impacts') and provider <> 'regia'`); n != 0 {
		t.Fatalf("chiamate al modello di Regia: %d", n)
	}

	// --- Modulo spento: niente proposte di casi di test, come le API.
	admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]any{"testing": false}}, http.StatusOK)
	if r, _ := call(qs, "propose_test_cases", map[string]any{"story": sKey, "cases": []any{map[string]any{"title": "X", "steps": passo}}}); !r.IsError || !strings.Contains(toolText(r), "spento") {
		t.Fatalf("modulo spento: %s", toolText(r))
	}
}
