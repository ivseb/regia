//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/devtools/fakeai"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Impatti proposti dalla richiesta (funzione «impatti»): con l'AI spenta niente proposte; con
// l'AI accesa il modello riceve come dato richiesta, asset citati, catalogo con le dipendenze e
// richieste simili dello stesso richiedente con i loro impatti; Regia scarta le applicazioni
// inesistenti, già impattate o con le sole dipendenze come fonte e limita la confidenza; la
// persona crea gli impatti scelti (anche con un altro tipo di intervento) e scarta gli altri; gli
// esiti contano nella resa. La prova all'indietro nasconde gli impatti delle richieste passate e
// misura richiamo, precisione e costo senza salvare proposte.
func TestAIImpatti(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("aii-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Impatti AI", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, architecture.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"req":     {MemberType: "requester", Roles: []string{"requester"}},
		"dm":      {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"arch":    {Roles: []string{"architect"}},
		"curioso": {Roles: []string{"viewer"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, req, man, arch, curioso := u("admin"), u("req"), u("dm"), u("arch"), u("curioso")
	count := func(q string, args ...any) (n int) {
		t.Helper()
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error { return tx.QueryRow(ctx, q, args...).Scan(&n) }); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// --- Catalogo: cinque applicazioni, NOT dipende da PAY.
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"FE;Frontend area clienti;alta;no;personali;Web;Area clienti\n" +
		"PAY;Modulo pagamenti;alta;sì;finanziari;Payments;Pagamenti\n" +
		"CRM;Anagrafica clienti CRM;media;no;personali;Dati;\n" +
		"REP;Reportistica direzionale;bassa;no;aggregati;Dati;\n" +
		"NOT;Notifiche push;bassa;no;personali;Web;\n"
	arch.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	apps, keys := map[string]string{}, map[string]string{}
	for _, a := range cList(arch.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		apps[cObj(a)["code"].(string)] = cObj(a)["id"].(string)
		keys[cObj(a)["code"].(string)] = cObj(a)["key"].(string)
	}
	arch.do("POST", "/api/v1/architecture/relations", map[string]any{"type": "depends_on", "source": apps["NOT"], "target": apps["PAY"]}, http.StatusCreated)
	var areaID string
	for _, a := range cList(arch.do("GET", "/api/v1/architecture/assets", nil, http.StatusOK)["items"]) {
		if cObj(a)["name"] == "Area clienti" {
			areaID = cObj(a)["id"].(string)
		}
	}

	// --- Una richiesta passata dello stesso richiedente con due impatti; una nuova che cita l'area
	// clienti e ha già un impatto sulla reportistica.
	impact := func(key, code string) {
		man.do("POST", "/api/v1/demand/requests/"+key+"/impacts", map[string]any{"application_id": apps[code]}, http.StatusCreated)
	}
	r1 := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Bonifici istantanei dall'app",
		"description": "Il cliente fa un bonifico istantaneo dall'app."}, http.StatusCreated)
	r1Key := r1["key"].(string)
	impact(r1Key, "PAY")
	impact(r1Key, "FE")
	r2 := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuova area clienti con pagamenti rapidi",
		"description": "Vogliamo rifare l'area clienti per pagare in un clic."}, http.StatusCreated)
	key, rid := r2["key"].(string), r2["id"].(string)
	req.do("POST", "/api/v1/demand/requests/"+key+"/assets", map[string]any{"asset_id": areaID}, http.StatusNoContent)
	impact(key, "REP")

	base := "/api/v1/demand/requests/" + key + "/ai-impacts"
	// --- AI spenta: niente funzione, la richiesta non parte.
	if st := man.do("GET", "/api/v1/ai/status", nil, http.StatusOK); cObj(st["features"])["impatti"] == true {
		t.Fatalf("impatti con l'AI spenta: %v", st)
	}
	man.do("POST", base, nil, http.StatusConflict)

	fake := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Finto"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": fake["id"], "model": fakeai.ModelDeep}}, http.StatusOK)
	if st := man.do("GET", "/api/v1/ai/status", nil, http.StatusOK); cObj(st["features"])["impatti"] != true {
		t.Fatalf("impatti non pronta: %v", st["features"])
	}

	// --- Permessi: chi non crea impatti non chiede proposte (né il richiedente né chi legge soltanto).
	curioso.do("POST", base, nil, http.StatusForbidden)
	req.do("POST", base, nil, http.StatusForbidden)
	man.do("POST", "/api/v1/demand/requests/"+keys["FE"]+"/ai-impacts", nil, http.StatusNotFound)

	// --- Proposta: FE dall'asset (e dalla richiesta simile), PAY dalla richiesta simile, CRM dal
	// testo (alta riportata a media); REP già impattata, APP-999 inesistente e NOT con le sole
	// dipendenze scartate da Regia.
	r := man.do("POST", base, nil, http.StatusOK)
	props := cList(r["proposals"])
	if len(props) != 3 || r["skipped"] != float64(3) || r["request"] != key {
		t.Fatalf("proposte: %v", fmtJSON(r))
	}
	byCode := map[string]map[string]any{}
	for _, p := range props {
		m := cObj(p)
		for c, k := range keys {
			if m["application_key"] == k {
				byCode[c] = m
			}
		}
	}
	srcKinds := func(m map[string]any) string {
		var out []string
		for _, s := range cList(m["sources"]) {
			out = append(out, cObj(s)["kind"].(string))
		}
		return strings.Join(out, ",")
	}
	if fe := byCode["FE"]; fe == nil || fe["confidence"] != "high" || srcKinds(fe) != "asset,simili" || !strings.Contains(fmtJSON(fe["sources"]), "Area clienti") ||
		!strings.Contains(fmtJSON(fe["sources"]), r1Key) || fe["team"] != "Web" {
		t.Fatalf("proposta FE: %v", fe)
	}
	if pay := byCode["PAY"]; pay == nil || pay["confidence"] != "high" || srcKinds(pay) != "simili" {
		t.Fatalf("proposta PAY: %v", pay)
	}
	if crm := byCode["CRM"]; crm == nil || crm["confidence"] != "medium" || srcKinds(crm) != "testo,catalogo" {
		t.Fatalf("proposta CRM: %v", crm)
	}
	if rd := cObj(r["read"]); rd["assets"] != float64(1) || rd["similar"] != float64(1) || rd["catalog"] != float64(5) || rd["impacted"] != float64(1) {
		t.Fatalf("fonti lette: %v", rd)
	}
	// Il contenuto arriva al modello come dato, mai nelle istruzioni.
	reqs := fakeai.Requests(fakeai.ModelDeep)
	last := reqs[len(reqs)-1]
	msg := last.Messages[0].Text
	if strings.Contains(last.System, "pagamenti rapidi") || len(last.Tools) != 0 ||
		!strings.Contains(msg, `<dati origine="catalogo">`) || !strings.Contains(msg, "dipende da: "+keys["PAY"]) ||
		!strings.Contains(msg, `<dati origine="richieste_simili">`) || !strings.Contains(msg, r1Key) || !strings.Contains(msg, "stesso richiedente") ||
		!strings.Contains(msg, `<dati origine="gia_impattate">`) || !strings.Contains(msg, `<dati origine="asset_citati">`) {
		t.Fatalf("messaggio al modello: %.300s | %.1500s", last.System, msg)
	}
	if n := count(`select count(*) from ai_calls where feature = 'impatti' and outcome = 'ok' and tier = 'approfondito' and $1 = any(element_ids)`, rid); n != 1 {
		t.Fatalf("registro della proposta: %d", n)
	}
	// Riaprendo la scheda le proposte ci sono ancora; le vede solo chi le ha chieste.
	if open := man.do("GET", base, nil, http.StatusOK); len(cList(open["proposals"])) != 3 {
		t.Fatalf("proposte aperte: %v", open)
	}
	if open := admin.do("GET", base, nil, http.StatusOK); len(cList(open["proposals"])) != 0 {
		t.Fatalf("proposte di un altro: %v", open)
	}

	// --- Decisione: FE com'è, PAY come nuova applicazione (modificata), CRM scartata.
	id := func(c string) string { return byCode[c]["id"].(string) }
	curioso.do("POST", base+"/decide", map[string]any{"discard": []string{id("CRM")}}, http.StatusForbidden)
	man.do("POST", base+"/decide", map[string]any{}, http.StatusUnprocessableEntity)
	dec := man.do("POST", base+"/decide", map[string]any{
		"accept":  []any{map[string]any{"id": id("FE")}, map[string]any{"id": id("PAY"), "change_kind": "new"}},
		"discard": []string{id("CRM")}}, http.StatusOK)
	if len(cList(dec["created"])) != 2 || dec["discarded"] != float64(1) || len(cList(dec["failed"])) != 0 || len(cList(dec["proposals"])) != 0 {
		t.Fatalf("decisione: %v", dec)
	}
	an := man.do("GET", "/api/v1/demand/requests/"+key+"/analysis", nil, http.StatusOK)
	kinds := map[string]string{}
	for _, it := range cList(an["impacts"]) {
		kinds[cObj(it)["application_id"].(string)] = cObj(it)["change_kind"].(string)
	}
	if len(kinds) != 3 || kinds[apps["FE"]] != "change" || kinds[apps["PAY"]] != "new" {
		t.Fatalf("impatti dopo la decisione: %v", kinds)
	}
	// Una proposta già decisa non si decide di nuovo.
	if again := man.do("POST", base+"/decide", map[string]any{"accept": []any{map[string]any{"id": id("FE")}}}, http.StatusOK); len(cList(again["created"])) != 0 {
		t.Fatalf("proposta decisa due volte: %v", again)
	}
	if n := count(`select count(*) from impact_ai_proposals where status = 'edited' and impact_id is not null`); n != 1 {
		t.Fatalf("modificate: %d", n)
	}
	if n := count(`select count(*) from ai_calls where feature = 'impatti' and provider = 'regia' and model = 'proposta:impatto' and outcome in ('accepted_by_user','rejected_by_user')`); n != 3 {
		t.Fatalf("decisioni nel registro: %d", n)
	}

	// --- Una nuova richiesta di proposte: le applicazioni impattate non si ripropongono.
	r = man.do("POST", base, nil, http.StatusOK)
	for _, p := range cList(r["proposals"]) {
		if k := cObj(p)["application_key"]; k == keys["FE"] || k == keys["PAY"] || k == keys["REP"] {
			t.Fatalf("riproposta un'applicazione già impattata: %v", r["proposals"])
		}
	}
	if len(cList(r["proposals"])) != 1 {
		t.Fatalf("seconda proposta: %v", fmtJSON(r))
	}

	// --- Resa delle proposte: gli esiti contano.
	y := admin.do("GET", "/api/v1/ai/yield", nil, http.StatusOK)
	var row map[string]any
	for _, it := range cList(y["features"]) {
		if m := cObj(it); m["feature"] == "impatti" {
			row = m
		}
	}
	if row == nil || row["accepted"] != float64(2) || row["edited"] != float64(1) || row["discarded"] != float64(1) || row["created"] != float64(4) || row["pending"] != float64(1) {
		t.Fatalf("resa degli impatti: %v", row)
	}

	// --- Prova all'indietro: su R2 (veri REP, FE, PAY) propone FE, PAY, CRM; su R1 (veri PAY, FE)
	// propone REP, FE, PAY dalla richiesta simile R2. Veri 5, proposti 6, trovati 4.
	man.do("POST", "/api/v1/ai/backtest/impacts", map[string]any{"limit": 5}, http.StatusForbidden)
	admin.do("POST", "/api/v1/ai/backtest/impacts", map[string]any{"limit": 500}, http.StatusUnprocessableEntity)
	before := count(`select count(*) from impact_ai_proposals`)
	bt := admin.do("POST", "/api/v1/ai/backtest/impacts", map[string]any{"limit": 5}, http.StatusOK)
	if bt["requests"] != float64(2) || bt["truth"] != float64(5) || bt["proposed"] != float64(6) || bt["found"] != float64(4) ||
		bt["recall"] != 0.8 || bt["with_errors"] != float64(0) {
		t.Fatalf("prova all'indietro: %v", fmtJSON(bt))
	}
	text := bt["text"].(string)
	if !strings.Contains(text, "Richiamo (recall): 80%") || !strings.Contains(text, "precisione (precision): 67%") ||
		!strings.Contains(text, key+" «Nuova area clienti con pagamenti rapidi»: veri 3, proposti 3, trovati 2 · mancati: "+keys["REP"]+" · in più: "+keys["CRM"]) {
		t.Fatalf("riepilogo: %s", text)
	}
	if n := count(`select count(*) from impact_ai_proposals`); n != before {
		t.Fatalf("la prova ha salvato proposte: %d → %d", before, n)
	}
	if n := count(`select count(*) from ai_calls where feature = 'impatti_prova' and outcome = 'ok'`); n != 2 {
		t.Fatalf("chiamate della prova: %d", n)
	}

	// --- Architettura spenta: la funzione non si usa.
	admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]any{"architecture": false}}, http.StatusOK)
	man.do("POST", base, nil, http.StatusNotFound)
}
