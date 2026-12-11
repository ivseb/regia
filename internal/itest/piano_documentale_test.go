package itest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Piano documentale (migrazioni 0311 e 0312): un progetto medio riceve da solo i suoi documenti, ognuno con la sua
// pagina, il suo autore e il suo approvatore (facoltativo); se il dato cambia il piano si aggiorna; il cancello della
// fase si blocca finché i documenti non sono approvati; documento e fascicolo si stampano con impronta.
func TestPianoDocumentale(t *testing.T) {
	e := newDafareEnv(t)
	admin, pm, req, spo, altro := e.users["admin"], e.users["pm"], e.users["req"], e.users["spo"], e.users["altro"]
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)

	// I dati che decidono il piano: dimensione e metodologia del progetto.
	opt := func(names ...string) []map[string]any {
		var out []map[string]any
		for _, n := range names {
			out = append(out, map[string]any{"name": n})
		}
		return out
	}
	admin.do("POST", "/api/v1/fields", map[string]any{"key": "dimensione_progetto", "name": "Dimensione", "data_type": "enum", "options": opt("Piccola", "Media", "Grande")}, http.StatusCreated)
	admin.do("POST", "/api/v1/fields", map[string]any{"key": "metodologia", "name": "Metodologia", "data_type": "enum", "options": opt("Standard", "Correttiva")}, http.StatusCreated)
	for _, k := range []string{"dimensione_progetto", "metodologia"} {
		admin.do("PUT", "/api/v1/fields/"+k+"/types/project", map[string]any{}, http.StatusOK)
	}

	// --- Configurazione: solo l'amministratore scrive; le righe si validano -----------------------
	plan := map[string]any{
		"settings": map[string]any{"space_key": "DOC", "gate_mode": "block"},
		"rows": []map[string]any{
			{"key": "analisi", "name": "Analisi dei requisiti", "condition": "dimensione_progetto: Media oppure dimensione_progetto: Grande",
				"phase": "Analisi", "author_role": "business_owner", "reviewer_role": "project_manager", "approver_role": "sponsor", "template": "policy", "source": "Procedura interna di progetto"},
			{"key": "chiusura", "name": "Chiusura formale", "condition": "dimensione_progetto: Grande", "phase": "Rilascio",
				"author_role": "business_owner", "template": "verbale"},
		},
	}
	pm.do("PUT", "/api/v1/projects/document-plan", plan, http.StatusForbidden)
	bad := func(mut func(r map[string]any)) {
		t.Helper()
		rows := []map[string]any{{"key": "x", "name": "X"}}
		mut(rows[0])
		admin.do("PUT", "/api/v1/projects/document-plan", map[string]any{"rows": rows}, http.StatusUnprocessableEntity)
	}
	bad(func(r map[string]any) { r["condition"] = "dimensione_progetto senza due punti" })
	bad(func(r map[string]any) { r["author_role"] = "ruolo_che_non_esiste" })
	bad(func(r map[string]any) { r["template"] = "modello_che_non_esiste" })
	bad(func(r map[string]any) { r["approver_group"] = "Gruppo inesistente" })
	bad(func(r map[string]any) { r["key"] = "Chiave Storta" })
	got := admin.do("PUT", "/api/v1/projects/document-plan", plan, http.StatusOK)
	if n := len(got["rows"].([]any)); n != 2 || got["format"] != "regia.document-plan/v1" {
		t.Fatalf("piano salvato: %v", got)
	}
	// Esporta e reimporta: stesso contenuto.
	exp := admin.do("GET", "/api/v1/projects/document-plan/export", nil, http.StatusOK)
	admin.do("POST", "/api/v1/projects/document-plan/import", exp, http.StatusOK)
	e.users["altro"].do("GET", "/api/v1/projects/document-plan", nil, http.StatusOK)

	// --- Un progetto senza i dati non ha documenti; con la dimensione media nasce il primo -------------
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Portale clienti", "template": "mixed"}, http.StatusCreated)
	pk := pj["key"].(string)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": pm.member}, http.StatusOK)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/business_owner", map[string]any{"reason": "prova", "member_id": req.member}, http.StatusOK)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/sponsor", map[string]any{"reason": "prova", "member_id": spo.member}, http.StatusOK)
	view := func() map[string]any {
		return admin.do("GET", "/api/v1/projects/"+pk+"/document-plan", nil, http.StatusOK)
	}
	items := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, it := range view()["items"].([]any) {
			m := it.(map[string]any)
			out[m["row_key"].(string)] = m
		}
		return out
	}
	if n := len(items()); n != 0 {
		t.Fatalf("senza dati non servono documenti: %d", n)
	}
	setField := func(who *user, key, field, value string) {
		t.Helper()
		el := who.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"].(map[string]any)
		who.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "fields": map[string]any{field: value}}, http.StatusOK)
	}
	cond := func(src string) bool {
		t.Helper()
		r := admin.do("POST", "/api/v1/conditions/check", map[string]any{"condition": src, "element": pk}, http.StatusOK)
		return r["result"] == true
	}
	setField(admin, pk, "dimensione_progetto", "Media")
	it := items()
	if len(it) != 1 || it["analisi"] == nil {
		t.Fatalf("un progetto medio riceve il documento di analisi: %v", it)
	}
	a := it["analisi"]
	if a["status"] != "pending" || a["phase"] != "Analisi" || a["has_approver"] != true || a["author"] != "Req" || a["page_key"] == "" ||
		len(a["approvers"].([]any)) != 1 || a["approvers"].([]any)[0] != "Spo" || a["source"] != "Procedura interna di progetto" {
		t.Fatalf("documento di analisi: %v", a)
	}
	pageKey := a["page_key"].(string)
	page := admin.do("GET", "/api/v1/kb/pages/"+pageKey, nil, http.StatusOK)
	pg := page["page"].(map[string]any)
	if pg["controlled"] != true || !strings.Contains(pg["title"].(string), "Analisi dei requisiti") || strings.Contains(pg["body"].(string), "{{") {
		t.Fatalf("pagina del documento: %v", pg)
	}
	if links := page["links"].([]any); len(links) != 1 || links[0].(map[string]any)["key"] != pk {
		t.Fatalf("la pagina documenta il progetto: %v", page["links"])
	}
	if !cond("documenti_richiesti_non_approvati: 1") || !cond("documenti_richiesti: 1") {
		t.Fatal("il fatto «documenti non approvati» vale 1")
	}

	// --- Il cancello della fase Analisi si blocca finché il documento non è approvato -----------------
	var analisiPhase string
	for _, p := range admin.do("GET", "/api/v1/projects/"+pk+"/plan", nil, http.StatusOK)["phases"].([]any) {
		if p.(map[string]any)["name"] == "Analisi" {
			analisiPhase = p.(map[string]any)["id"].(string)
		}
	}
	admin.do("PATCH", "/api/v1/plan-phases/"+analisiPhase, map[string]any{"gate_enabled": true}, http.StatusOK)
	r := admin.do("POST", "/api/v1/plan-phases/"+analisiPhase+"/gate", nil, http.StatusUnprocessableEntity)
	if r["code"] != "validation.projects.gate_docs_missing" || !strings.Contains(r["detail"].(string), "Analisi dei requisiti") {
		t.Fatalf("il cancello dice quali documenti mancano: %v", r)
	}
	// L4: con i nomi arrivano le pagine dei documenti, per i collegamenti accanto al pulsante.
	if pr, _ := r["params"].(map[string]any); !strings.Contains(fmt.Sprint(pr["doc_names"]), "Analisi dei requisiti") || pr["doc_pages"] == nil {
		t.Fatalf("pagine dei documenti mancanti: %v", pr)
	}
	// In modalità ad avviso il cancello si chiede lo stesso.
	plan["settings"] = map[string]any{"space_key": "DOC", "gate_mode": "warn"}
	admin.do("PUT", "/api/v1/projects/document-plan", plan, http.StatusOK)
	admin.do("POST", "/api/v1/plan-phases/"+analisiPhase+"/gate", nil, http.StatusOK)
	// Chi decide il cancello legge la fase, i documenti che mancano e chi lo chiede, senza aprire il progetto (L33).
	visto := false
	for _, u := range []*user{spo, pm, admin} {
		for _, x := range u.do("GET", "/api/v1/todo", nil, http.StatusOK)["decisions"].([]any) {
			if c, _ := x.(map[string]any)["context"].(map[string]any); c != nil && c["phase"] == "Analisi" {
				doc := c["documents"].([]any)[0].(map[string]any)
				visto = c["next_phase"] != nil && c["requested_by"] != nil && doc["title"] == "Analisi dei requisiti" && doc["approved"] == false
			}
		}
	}
	if !visto {
		t.Fatal("la decisione sul cancello non dice la fase e i documenti")
	}
	plan["settings"] = map[string]any{"space_key": "DOC", "gate_mode": "block"}
	admin.do("PUT", "/api/v1/projects/document-plan", plan, http.StatusOK)

	// --- Il deliverable segue la pagina: in revisione → consegnato; approvata → accettato ------------
	var pageID string = pg["id"].(string)
	req.do("PUT", "/api/v1/kb/pages/"+pageKey, map[string]any{"body": pg["body"].(string) + "\n\n## Requisiti\nElenco dei requisiti.", "note": "Prima stesura", "base_version": pg["version"]}, http.StatusOK)
	req.do("POST", "/api/v1/elements/"+pageID+"/transitions", map[string]any{"to": "In revisione"}, http.StatusOK)
	if s := items()["analisi"]["status"]; s != "delivered" {
		t.Fatalf("in revisione il deliverable è consegnato: %v", s)
	}
	stepFor := func(u *user) string {
		for _, x := range u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if x.(map[string]any)["element_key"] == pageKey {
				return x.(map[string]any)["step_id"].(string)
			}
		}
		return ""
	}
	// Prima rivede il PM (revisore della riga), poi approva lo sponsor.
	if stepFor(spo) != "" {
		t.Fatal("lo sponsor decide dopo il revisore")
	}
	pm.do("POST", "/api/v1/approvals/steps/"+stepFor(pm)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	spo.do("POST", "/api/v1/approvals/steps/"+stepFor(spo)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	decided := 2
	if s := items()["analisi"]["status"]; s != "accepted" {
		t.Fatalf("approvata la pagina il deliverable è accettato: %v (decisi %d, pagina %v)", s, decided, admin.do("GET", "/api/v1/kb/pages/"+pageKey, nil, http.StatusOK)["page"])
	}
	if !cond("documenti_richiesti_non_approvati: 0") {
		t.Fatal("approvato il documento il fatto scende a 0")
	}
	admin.do("POST", "/api/v1/plan-phases/"+analisiPhase+"/gate", nil, http.StatusUnprocessableEntity) // già in approvazione dal giro «avviso»

	// --- Documento senza approvatore: lo completa l'autore -----------------------------------------------
	setField(admin, pk, "dimensione_progetto", "Grande")
	it = items()
	c := it["chiusura"]
	if c == nil || c["has_approver"] != false || c["status"] != "pending" || len(it) != 2 {
		t.Fatalf("un progetto grande riceve anche la chiusura formale, senza approvatore: %v", it)
	}
	if !cond("documenti_richiesti_non_approvati: 1") {
		t.Fatal("il documento senza approvatore conta come mancante finché non è completato")
	}
	delID := c["id"].(string)
	// L5: chi pianifica sollecita l'autore; un secondo sollecito nello stesso giorno non avvisa di nuovo; gli altri non possono.
	if c["can_remind"] != true || c["reminded"] != false {
		t.Fatalf("chi pianifica può sollecitare l'autore: %v", c)
	}
	if r := admin.do("POST", "/api/v1/deliverables/"+delID+"/remind", nil, http.StatusOK); r["already"] != false {
		t.Fatalf("primo sollecito: %v", r["already"])
	}
	if r := admin.do("POST", "/api/v1/deliverables/"+delID+"/remind", nil, http.StatusOK); r["already"] != true {
		t.Fatalf("secondo sollecito nello stesso giorno: %v", r["already"])
	}
	if items()["chiusura"]["reminded"] != true {
		t.Fatal("la scheda dice che l'autore è già stato sollecitato")
	}
	altro.do("POST", "/api/v1/deliverables/"+delID+"/remind", nil, http.StatusForbidden)
	req.do("POST", "/api/v1/deliverables/"+delID+"/complete", nil, http.StatusUnprocessableEntity) // nessuna versione scritta
	altro.do("POST", "/api/v1/deliverables/"+delID+"/complete", nil, http.StatusForbidden)
	cpage := req.do("GET", "/api/v1/kb/pages/"+c["page_key"].(string), nil, http.StatusOK)["page"].(map[string]any)
	if cpage["controlled"] != false {
		t.Fatalf("senza approvatore la pagina è semplice: %v", cpage["controlled"])
	}
	req.do("PUT", "/api/v1/kb/pages/"+c["page_key"].(string), map[string]any{"body": "Chiusura: tutto consegnato e accettato.", "note": "Testo", "base_version": cpage["version"]}, http.StatusOK)
	req.do("POST", "/api/v1/deliverables/"+delID+"/complete", nil, http.StatusOK)
	if items()["chiusura"]["status"] != "accepted" || !cond("documenti_richiesti_non_approvati: 0") {
		t.Fatal("completato dall'autore il documento è a posto")
	}

	// --- Fascicolo e stampa del documento ----------------------------------------------------------------
	dos := admin.do("GET", "/api/v1/projects/"+pk+"/document-plan/dossier", nil, http.StatusOK)
	docs := dos["documents"].([]any)
	if len(docs) != 2 || dos["required"].(float64) != 2 || dos["missing"].(float64) != 0 {
		t.Fatalf("fascicolo: %v", dos)
	}
	d0 := docs[0].(map[string]any)
	if d0["version"].(float64) < 2 || len(d0["sha256"].(string)) != 64 || !strings.Contains(d0["text"].(string), "Elenco dei requisiti") {
		t.Fatalf("documento del fascicolo: %v", d0)
	}
	if by := d0["approved_by"].([]any); len(by) != 2 || by[0] != "Pm" || by[1] != "Spo" || d0["approved_at"] == nil {
		t.Fatalf("chi ha approvato e quando: %v", d0)
	}
	pr := admin.do("GET", "/api/v1/projects/document-plan/pages/"+pageKey+"/print", nil, http.StatusOK)
	if pr["sha256"] != d0["sha256"] || pr["project"].(map[string]any)["key"] != pk {
		t.Fatalf("stampa del documento: %v", pr)
	}
	// Anche un documento senza approvatore, completato dall'autore, si stampa (era un errore interno).
	if p := admin.do("GET", "/api/v1/projects/document-plan/pages/"+c["page_key"].(string)+"/print", nil, http.StatusOK); p["text"] == "" || p["version"].(float64) < 2 {
		t.Fatalf("stampa del documento completato: %v", p)
	}

	// --- Il dato torna a «Piccola»: quel che non era approvato non serve più, niente si cancella ------
	// Il documento della chiusura era già completato (resta richiesto), l'analisi è approvata: restano.
	setField(admin, pk, "dimensione_progetto", "Piccola")
	if n := len(items()); n != 2 || items()["analisi"]["status"] != "accepted" {
		t.Fatalf("i documenti già a posto restano: %v", items())
	}
	// Un secondo progetto, con documenti non ancora approvati.
	p2 := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Sito vetrina", "template": "agile"}, http.StatusCreated)
	k2 := p2["key"].(string)
	admin.do("PUT", "/api/v1/elements/"+k2+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": pm.member}, http.StatusOK)
	admin.do("PUT", "/api/v1/elements/"+k2+"/stakeholders/business_owner", map[string]any{"reason": "prova", "member_id": req.member}, http.StatusOK)
	setField(admin, k2, "dimensione_progetto", "Grande")
	items2 := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, x := range admin.do("GET", "/api/v1/projects/"+k2+"/document-plan", nil, http.StatusOK)["items"].([]any) {
			out[x.(map[string]any)["row_key"].(string)] = x.(map[string]any)
		}
		return out
	}
	if len(items2()) != 2 {
		t.Fatalf("progetto grande: %v", items2())
	}
	// Senza approvatore (nessuno ha il ruolo sponsor) il documento resta richiesto ma senza firme da attendere.
	if items2()["analisi"]["has_approver"] != false {
		t.Fatalf("senza titolari del ruolo non ci sono approvatori: %v", items2()["analisi"])
	}
	setField(admin, k2, "dimensione_progetto", "Piccola")
	for k, x := range items2() {
		if x["status"] != "cancelled" || x["no_longer_required"] != true || x["required"] != false {
			t.Fatalf("%s doveva diventare «non più richiesto»: %v", k, x)
		}
	}
	// Nell'albero dello spazio la pagina dice di quale progetto è.
	inAlbero := false
	for _, x := range admin.do("GET", "/api/v1/kb/spaces/DOC", nil, http.StatusOK)["pages"].([]any) {
		if m := x.(map[string]any); m["key"] == items2()["analisi"]["page_key"] {
			inAlbero = m["project_key"] == k2 && m["project_title"] == "Sito vetrina"
		}
	}
	if !inAlbero {
		t.Fatal("l'albero non dice di quale progetto è il documento")
	}
	// La pagina non si è cancellata.
	admin.do("GET", "/api/v1/kb/pages/"+items2()["analisi"]["page_key"].(string), nil, http.StatusOK)
	setField(admin, k2, "dimensione_progetto", "Media")
	if x := items2()["analisi"]; x["status"] != "pending" || x["required"] != true {
		t.Fatalf("la condizione torna vera: il documento torna richiesto: %v", x)
	}
	// «Ricalcola» a mano: chi pianifica il progetto sì, gli altri no.
	altro.do("POST", "/api/v1/projects/"+k2+"/document-plan/recalc", nil, http.StatusForbidden)
	pm.do("POST", "/api/v1/projects/"+k2+"/document-plan/recalc", nil, http.StatusOK)

	// --- Modelli di piano dell'organizzazione ---------------------------------------------------------------
	sdlc := map[string]any{"name": "SDLC a cascata", "phases": []map[string]any{
		{"name": "Idea", "gate": true}, {"name": "Analisi", "gate": true}, {"name": "Progettazione", "gate": true}, {"name": "Sviluppo", "build": true},
		{"name": "Test", "gate": true}, {"name": "Rilascio", "gate": true}, {"name": "Esercizio"}}}
	pm.do("PUT", "/api/v1/plan-templates/sdlc_cascata", sdlc, http.StatusForbidden)
	admin.do("PUT", "/api/v1/plan-templates/agile", sdlc, http.StatusUnprocessableEntity)
	admin.do("PUT", "/api/v1/plan-templates/sdlc_cascata", sdlc, http.StatusOK)
	tl := admin.do("GET", "/api/v1/plan-templates", nil, http.StatusOK)["items"].([]any)
	if len(tl) != 5 || tl[0].(map[string]any)["system"] != true || tl[4].(map[string]any)["key"] != "sdlc_cascata" {
		t.Fatalf("modelli di piano: %v", tl)
	}
	p3 := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Nuovo ciclo", "template": "sdlc_cascata"}, http.StatusCreated)
	var names []string
	for _, p := range admin.do("GET", "/api/v1/projects/"+p3["key"].(string)+"/plan", nil, http.StatusOK)["phases"].([]any) {
		names = append(names, p.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "Idea,Analisi,Progettazione,Sviluppo,Test,Rilascio,Esercizio" {
		t.Fatalf("fasi del modello: %v", names)
	}
	// --- Fasi che servono solo ad alcuni progetti (K29) -----------------------------------------------------
	fasi := func(key string) string {
		var n []string
		for _, p := range admin.do("GET", "/api/v1/projects/"+key+"/plan", nil, http.StatusOK)["phases"].([]any) {
			n = append(n, p.(map[string]any)["name"].(string))
		}
		return strings.Join(n, ",")
	}
	corto := map[string]any{"name": "Secondo la dimensione", "phases": []map[string]any{
		{"name": "Idea"}, {"name": "Progettazione", "gate": true, "when": "dimensione_progetto: Grande"}, {"name": "Sviluppo", "build": true}, {"name": "Rilascio", "gate": true}}}
	admin.do("PUT", "/api/v1/plan-templates/corto", map[string]any{"name": "Sbagliato", "phases": []map[string]any{{"name": "A", "when": "dimensione_progetto senza due punti"}}}, http.StatusUnprocessableEntity)
	admin.do("PUT", "/api/v1/plan-templates/corto", corto, http.StatusOK)
	const tutte, senza = "Idea,Progettazione,Sviluppo,Rilascio", "Idea,Sviluppo,Rilascio"
	kc := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Fasi secondo la dimensione", "template": "corto"}, http.StatusCreated)["key"].(string)
	if f := fasi(kc); f != tutte {
		t.Fatalf("senza dimensione il progetto nasce con tutte le fasi: %s", f)
	}
	// Con ask lo dice e non toglie niente; confermato, la fase esce; con «Grande» rientra al suo posto.
	prima := admin.do("GET", "/api/v1/elements/"+kc, nil, http.StatusOK)["element"].(map[string]any)
	if x := admin.do("PATCH", "/api/v1/elements/"+kc, map[string]any{"version": prima["version"], "ask": true, "fields": map[string]any{"dimensione_progetto": "Piccola"}}, http.StatusConflict); x["effects"].(map[string]any)["phases"].([]any)[0] != "Progettazione" || fasi(kc) != tutte {
		t.Fatalf("conferma della fase che esce: %v, %s", x, fasi(kc))
	}
	setField(admin, kc, "dimensione_progetto", "Piccola")
	if f := fasi(kc); f != senza {
		t.Fatalf("un progetto piccolo non ha la progettazione: %s", f)
	}
	setField(admin, kc, "dimensione_progetto", "Grande")
	if f := fasi(kc); f != tutte {
		t.Fatalf("diventato grande, la progettazione rientra: %s", f)
	}
	// Un progetto già partito non perde fasi: qui un cancello è già stato chiesto.
	if _, err := needDB(t).Owner.Exec(context.Background(), `update plan_phases set gate_status = 'approved' where tenant_id = $1 and name = 'Progettazione'
		and project_id = (select id from elements where tenant_id = $1 and ref = $2)`, e.ten.TenantID, kc); err != nil {
		t.Fatal(err)
	}
	setField(admin, kc, "dimensione_progetto", "Piccola")
	if f := fasi(kc); f != tutte {
		t.Fatalf("un progetto già partito non perde fasi: %s", f)
	}
	admin.do("POST", "/api/v1/projects", map[string]any{"title": "Modello sconosciuto", "template": "boh"}, http.StatusUnprocessableEntity)
	// Un modello dell'organizzazione può essere il predefinito (i progetti nati dalle richieste lo usano).
	admin.do("PUT", "/api/v1/projects/settings", map[string]any{"default_template": "sdlc_cascata"}, http.StatusOK)
	if st := admin.do("GET", "/api/v1/projects/settings", nil, http.StatusOK); st["default_template"] != "sdlc_cascata" {
		t.Fatalf("modello predefinito: %v", st["default_template"])
	}
	admin.do("PUT", "/api/v1/projects/settings", map[string]any{"default_template": "boh"}, http.StatusUnprocessableEntity)
	admin.do("PUT", "/api/v1/projects/settings", map[string]any{"default_template": "mixed"}, http.StatusOK)
	sdlc["archived"] = true
	admin.do("PUT", "/api/v1/plan-templates/sdlc_cascata", sdlc, http.StatusOK)
	admin.do("POST", "/api/v1/projects", map[string]any{"title": "Modello archiviato", "template": "sdlc_cascata"}, http.StatusUnprocessableEntity)

	// --- Variante di processo scelta da un campo, anche dopo la creazione -----------------------------------
	std := admin.do("GET", "/api/v1/processes/project_standard/export", nil, http.StatusOK)
	raw, _ := json.Marshal(std)
	var bundle map[string]any
	_ = json.Unmarshal(raw, &bundle)
	bundle["key"], bundle["name"], bundle["applies_when"], bundle["priority"] = "project_correttivo", "Progetto correttivo", "metodologia: Correttiva", 50
	def := bundle["definition"].(map[string]any)
	for _, p := range def["phases"].([]any) {
		if m := p.(map[string]any); m["name"] == "In pianificazione" {
			m["name"] = "Analisi correttiva"
		}
	}
	def["initial"] = "Analisi correttiva"
	for _, tr := range def["transitions"].([]any) {
		m := tr.(map[string]any)
		if from, ok := m["from"].([]any); ok {
			for i, f := range from {
				if f == "In pianificazione" {
					from[i] = "Analisi correttiva"
				}
			}
		}
	}
	admin.do("POST", "/api/v1/processes/import?publish=true", bundle, http.StatusOK)
	vp := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Correzione urgente", "template": "agile"}, http.StatusCreated)
	vk := vp["key"].(string)
	proc := func() (string, string) {
		d := admin.do("GET", "/api/v1/elements/"+vk, nil, http.StatusOK)
		return d["process"].(map[string]any)["key"].(string), d["element"].(map[string]any)["state"].(string)
	}
	if k, st := proc(); k != "project_standard" || st != "In pianificazione" {
		t.Fatalf("alla nascita vale il processo standard: %s %s", k, st)
	}
	setField(admin, vk, "metodologia", "Standard")
	if k, _ := proc(); k != "project_standard" {
		t.Fatalf("un'altra metodologia non sposta: %s", k)
	}
	setField(admin, vk, "metodologia", "Correttiva")
	if k, st := proc(); k != "project_correttivo" || st != "Analisi correttiva" {
		t.Fatalf("la metodologia Correttiva sposta il progetto sul processo correttivo: %s %s", k, st)
	}
	hist := admin.do("GET", "/api/v1/elements/"+vp["id"].(string)+"/activity", nil, http.StatusOK)["items"].([]any)
	found := false
	for _, h := range hist {
		if m := h.(map[string]any); m["kind"] == "process" && m["field_key"] == "variant" {
			found = true
		}
	}
	if !found {
		t.Fatalf("lo spostamento resta nella storia: %v", hist)
	}
	// Tornando a «Standard» il progetto è ancora in una fase iniziale: torna sul processo standard.
	setField(admin, vk, "metodologia", "Standard")
	if k, st := proc(); k != "project_standard" || st != "In pianificazione" {
		t.Fatalf("la variante si ricalcola: %s %s", k, st)
	}
	// Un progetto già avviato passa per nome di fase: «In esecuzione» c'è in entrambi i processi.
	admin.do("POST", "/api/v1/elements/"+vp["id"].(string)+"/transitions", map[string]any{"to": "In esecuzione"}, http.StatusOK)
	setField(admin, vk, "metodologia", "Correttiva")
	if k, st := proc(); k != "project_correttivo" || st != "In esecuzione" {
		t.Fatalf("la fase si porta per nome: %s %s", k, st)
	}
	// Un progetto chiuso non cambia strada: non si sposta e la scheda lo dice.
	admin.do("POST", "/api/v1/elements/"+vp["id"].(string)+"/transitions", map[string]any{"to": "Annullato", "comment": "prova"}, http.StatusOK)
	setField(admin, vk, "metodologia", "Standard")
	if k, st := proc(); k != "project_correttivo" || st != "Annullato" {
		t.Fatalf("un progetto finito non si sposta: %s %s", k, st)
	}
	if n := admin.do("GET", "/api/v1/projects/"+vk+"/document-plan", nil, http.StatusOK)["variant_notice"]; n == nil || n.(map[string]any)["reason"] != "finished" {
		t.Fatalf("l'avviso della scheda: %v", n)
	}
}

// Un documento con un gruppo come autore: la vista del piano controlla l'appartenenza al gruppo dopo aver letto i
// documenti (prima la query stava dentro il ciclo e dava «conn busy», cioè 500, a chiunque non fosse l'autore).
func TestPianoDocumentaleGruppoAutore(t *testing.T) {
	e := newDafareEnv(t)
	admin, altro := e.users["admin"], e.users["altro"]
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)
	admin.do("POST", "/api/v1/fields", map[string]any{"key": "dimensione_progetto", "name": "Dimensione", "data_type": "enum",
		"options": []map[string]any{{"name": "Media"}, {"name": "Grande"}}}, http.StatusCreated)
	admin.do("PUT", "/api/v1/fields/dimensione_progetto/types/project", map[string]any{}, http.StatusOK)
	g := admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Redattori"}, http.StatusCreated)["id"].(string)
	admin.do("POST", "/api/v1/admin/groups/"+g+"/members", map[string]any{"member_id": altro.member}, http.StatusNoContent)
	admin.do("PUT", "/api/v1/projects/document-plan", map[string]any{
		"settings": map[string]any{"space_key": "DOC", "gate_mode": "block"},
		"rows": []map[string]any{
			{"key": "verbale", "name": "Verbale di avvio", "condition": "dimensione_progetto: Grande", "author_group": "Redattori", "template": "verbale"},
			{"key": "nota", "name": "Nota di chiusura", "condition": "dimensione_progetto: Grande", "author_group": "Redattori", "template": "verbale"},
		},
	}, http.StatusOK)
	pk := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Archivio sinistri", "template": "mixed"}, http.StatusCreated)["key"].(string)
	el := admin.do("GET", "/api/v1/elements/"+pk, nil, http.StatusOK)["element"].(map[string]any)
	admin.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "fields": map[string]any{"dimensione_progetto": "Grande"}}, http.StatusOK)
	for _, u := range []*user{admin, altro} {
		v := u.do("GET", "/api/v1/projects/"+pk+"/document-plan", nil, http.StatusOK)
		items := v["items"].([]any)
		if len(items) != 2 {
			t.Fatalf("due documenti del gruppo: %v", items)
		}
		for _, it := range items {
			if it.(map[string]any)["can_complete"] != true {
				t.Fatalf("l'amministratore (pianifica) e chi sta nel gruppo autore possono completarlo: %v", it)
			}
		}
	}
}
