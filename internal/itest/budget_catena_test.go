package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/migrations"
)

// Una catena sola per budget e richiesta (G13): con «Insieme» chi approva il budget approva anche la richiesta.

// avantiFinoAPrioritizzazione porta la richiesta in Prioritizzazione, da dove si chiede l'approvazione.
func (e *budgetEnv) avantiFinoAPrioritizzazione(id string) {
	e.t.Helper()
	for _, to := range []string{"Inviata", "Triage", "Valutazione"} {
		e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	e.admin.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"estimate_low_cents": 8_000_000, "estimate_high_cents": 12_000_000, "estimate_effort_days": 140}, http.StatusNoContent)
	e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Prioritizzazione"}, http.StatusOK)
}

// budgetApprovatoDallaCatena crea, invia e fa approvare dallo sponsor un budget di 10.000 € (un solo passo).
func (e *budgetEnv) budgetApprovatoDallaCatena(key string, cat string) {
	e.t.Helper()
	b := e.nuovoBudget(key, cat, 1_000_000, nil)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")
}

func (e *budgetEnv) modoApprovazione(mode string) {
	e.t.Helper()
	got := e.fin.do("PUT", "/api/v1/budget/settings", map[string]any{"approval_mode": mode}, http.StatusOK)
	if got["approval_mode"] != mode {
		e.t.Fatalf("modalità non salvata: %v", got)
	}
}

// richiestaApprovazione restituisce la richiesta di approvazione di processo della richiesta (non quella del budget).
func (e *budgetEnv) richiestaApprovazione(key string) map[string]any {
	e.t.Helper()
	for _, a := range e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"].([]any) {
		if m := a.(map[string]any); m["subject"] == "stage_gate" {
			return m
		}
	}
	return nil
}

func (e *budgetEnv) statoDi(key string) string {
	e.t.Helper()
	return e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"].(map[string]any)["state"].(string)
}

func (e *budgetEnv) passiSenzaDecisioni(req map[string]any, versione string) {
	e.t.Helper()
	steps := req["steps"].([]any)
	if len(steps) == 0 {
		e.t.Fatalf("la richiesta ha dei passi: %v", req)
	}
	for _, s := range steps {
		m := s.(map[string]any)
		if m["decision"] != "skipped" || !strings.Contains(m["comment"].(string), "Approvata insieme al budget 2026 · "+versione+" il ") {
			e.t.Fatalf("il passo dice perché non serve: %v", m)
		}
	}
}

// catenaSeparata porta l'organizzazione a «Separatamente» (due approvazioni distinte): per le prove che
// guardano l'approvazione della richiesta dopo un budget approvato dalla sua catena. Le organizzazioni nuove
// partono da «Insieme».
func catenaSeparata(t *testing.T, e *ondataEnv) {
	t.Helper()
	if _, err := e.d.Owner.Exec(context.Background(), `update finance_settings set approval_mode = 'separate' where tenant_id = $1`, e.tenantID); err != nil {
		t.Fatal(err)
	}
}

// (a) Insieme: budget approvato, poi la richiesta entra in approvazione e passa da sola, con la nota.
func TestCatenaInsiemeBudgetPoiRichiesta(t *testing.T) {
	e := newBudgetEnv(t, "bcat")
	e.baseTree()
	cat := e.categories()["CONS"]
	key, id := e.richiestaConUnita("Una catena sola", e.dsv)
	e.budgetApprovatoDallaCatena(key, cat)
	e.avantiFinoAPrioritizzazione(id)

	e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	if s := e.statoDi(key); s != "Pianificazione" {
		t.Fatalf("la richiesta prosegue come dopo un'approvazione: %q", s)
	}
	req := e.richiestaApprovazione(key)
	if req == nil || req["status"] != "approved" {
		t.Fatalf("approvazione chiusa: %v", req)
	}
	e.passiSenzaDecisioni(req, "v1")
	if n := len(e.sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any)); n != 0 {
		t.Fatalf("nessuna decisione in più allo sponsor: %d", n)
	}
	// La cronologia lo dice.
	trovata := false
	for _, a := range e.admin.do("GET", "/api/v1/elements/"+key+"/activity", nil, http.StatusOK)["items"].([]any) {
		m := a.(map[string]any)
		if added, _ := m["added"].(map[string]any); added != nil && added["together"] == true && strings.Contains(added["comment"].(string), "Approvata insieme al budget") {
			trovata = true
		}
	}
	if !trovata {
		t.Fatal("la cronologia dell'elemento non dice che è stata approvata insieme al budget")
	}
}

// (b) Insieme: la richiesta è già in attesa quando il budget viene approvato → si chiude allo stesso modo.
// Il gate chiede un budget approvato prima dell'approvazione: qui è un budget senza passi (approvato subito,
// senza decisioni di persone), che non copre la richiesta; la chiude la revisione approvata dalla catena.
func TestCatenaInsiemeRichiestaPoiBudget(t *testing.T) {
	e := newBudgetEnv(t, "bcab")
	e.baseTree()
	cat := e.categories()["CONS"]
	key, id := e.request("Prima la richiesta")
	budgetApprovato(t, id)
	e.avantiFinoAPrioritizzazione(id)
	e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	if s := e.statoDi(key); s != "Approvazione" {
		t.Fatalf("un budget senza decisioni di persone non copre la richiesta: %q", s)
	}
	b := e.nuovoBudget(key, cat, 1_500_000, map[string]any{"kind": "revised"})
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v2", "approved")
	if s := e.statoDi(key); s != "Pianificazione" {
		t.Fatalf("approvato il budget, la richiesta in attesa si chiude: %q", s)
	}
	req := e.richiestaApprovazione(key)
	if req == nil || req["status"] != "approved" {
		t.Fatalf("approvazione chiusa: %v", req)
	}
	e.passiSenzaDecisioni(req, "v2")
	if n := len(e.sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any)); n != 0 {
		t.Fatalf("niente più da decidere per lo sponsor: %d", n)
	}
}

// Un budget respinto non fa nulla alla richiesta in attesa.
func TestCatenaBudgetRespintoNonTocca(t *testing.T) {
	e := newBudgetEnv(t, "bcar")
	e.baseTree()
	cat := e.categories()["CONS"]
	key, id := e.request("Budget respinto")
	budgetApprovato(t, id)
	e.avantiFinoAPrioritizzazione(id)
	e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	b := e.nuovoBudget(key, cat, 1_500_000, map[string]any{"kind": "revised"})
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v2", "rejected")
	if req := e.richiestaApprovazione(key); req == nil || req["status"] != "pending" || e.statoDi(key) != "Approvazione" {
		t.Fatalf("la richiesta resta in attesa: %v", req)
	}
}

// (c) Separatamente: due approvazioni distinte, come prima.
func TestCatenaSeparatamente(t *testing.T) {
	e := newBudgetEnv(t, "bcas")
	e.baseTree()
	e.modoApprovazione("separate")
	cat := e.categories()["CONS"]
	key, id := e.richiestaConUnita("Due approvazioni", e.dsv)
	e.budgetApprovatoDallaCatena(key, cat)
	e.avantiFinoAPrioritizzazione(id)
	e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	if s := e.statoDi(key); s != "Approvazione" {
		t.Fatalf("la richiesta aspetta la sua approvazione: %q", s)
	}
	if req := e.richiestaApprovazione(key); req == nil || req["status"] != "pending" {
		t.Fatalf("approvazione in attesa: %v", req)
	}
	if n := len(e.sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any)); n != 1 {
		t.Fatalf("lo sponsor deve decidere la richiesta: %d", n)
	}
}

// (d) Le organizzazioni nuove partono da «Insieme»; quelle che c'erano prima della migrazione, anche senza riga
// delle impostazioni, diventano «Separatamente».
func TestCatenaPredefinitoEMigrazione(t *testing.T) {
	e := newBudgetEnv(t, "bcam")
	if got := e.fin.do("GET", "/api/v1/budget/settings", nil, http.StatusOK); got["approval_mode"] != "together" {
		t.Fatalf("un'organizzazione nuova approva insieme: %v", got)
	}
	ctx := context.Background()
	b, err := migrations.FS.ReadFile("0271_budget_catena.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(b)
	i := strings.Index(sql, "update finance_settings")
	if i < 0 {
		t.Fatal("blocco di migrazione dei dati non trovato")
	}
	ristretta := strings.NewReplacer(
		"update finance_settings set approval_mode = 'separate';", "update finance_settings set approval_mode = 'separate' where tenant_id = '"+e.tenantID+"';",
		"where not exists (select 1 from finance_settings f where f.tenant_id = t.id);", "where t.id = '"+e.tenantID+"' and not exists (select 1 from finance_settings f where f.tenant_id = t.id);",
	).Replace(sql[i:])
	if ristretta == sql[i:] {
		t.Fatal("le istruzioni della migrazione non sono più quelle attese")
	}
	modo := func() string {
		var m string
		if err := e.d.Owner.QueryRow(ctx, `select approval_mode from finance_settings where tenant_id = $1`, e.tenantID).Scan(&m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	run := func() {
		for _, st := range strings.Split(ristretta, ";\n") {
			if strings.TrimSpace(st) == "" {
				continue
			}
			if _, err := e.d.Owner.Exec(ctx, st); err != nil {
				t.Fatalf("%v\n%s", err, st)
			}
		}
	}
	// Con la riga delle impostazioni.
	if modo() != "together" {
		t.Fatalf("la riga nuova parte da together: %s", modo())
	}
	run()
	if modo() != "separate" {
		t.Fatalf("un'organizzazione esistente resta come prima: %s", modo())
	}
	// Senza la riga (non è mai stata creata): la migrazione la crea.
	if _, err := e.d.Owner.Exec(ctx, `delete from finance_settings where tenant_id = $1`, e.tenantID); err != nil {
		t.Fatal(err)
	}
	run()
	if modo() != "separate" {
		t.Fatalf("senza riga la migrazione la crea come separate: %s", modo())
	}
}
