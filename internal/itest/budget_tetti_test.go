package itest

import (
	"net/http"
	"testing"
)

func (e *budgetEnv) eventi(u *user, event string) []map[string]any {
	e.t.Helper()
	var out []map[string]any
	for _, it := range u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any) {
		m := it.(map[string]any)
		if p, _ := m["payload"].(map[string]any); m["kind"] == "budget" && p["event"] == event {
			out = append(out, p)
		}
	}
	return out
}

// Simulazione Voltaria, G7 e F42: i budget inviati e non ancora decisi si vedono dagli altri sul nodo; un budget
// respinto non sembra una bozza nuova.
func TestBudgetInApprovazioneSulNodo(t *testing.T) {
	e := newBudgetEnv(t, "btet")
	_, ids := e.baseTree() // Sviluppo: 150.000 €
	cat := e.categories()["CONS"]
	k1, _ := e.richiestaConUnita("Primo progetto", e.dsv)
	k2, _ := e.richiestaConUnita("Secondo progetto", e.dsv)
	a := e.nuovoBudget(k1, cat, 10_000_000, nil)
	b := e.nuovoBudget(k2, cat, 8_000_000, nil)
	node := func(opts map[string]any) map[string]any {
		for _, x := range opts["items"].([]any) {
			if m := x.(map[string]any); m["id"] == ids["dev"] {
				return m
			}
		}
		t.Fatalf("nodo di Sviluppo assente: %v", opts)
		return nil
	}
	if n := node(e.opzioni(b["id"].(string))); i64(n["pending_cents"]) != 0 {
		t.Fatalf("nessun altro budget in approvazione: %v", n)
	}
	e.fin.do("POST", "/api/v1/finance/budgets/"+a["id"].(string)+"/submit", nil, http.StatusOK)
	n := node(e.opzioni(b["id"].(string)))
	if i64(n["pending_cents"]) != 10_000_000 || i64(n["others_cents"]) != 0 || i64(n["available_cents"]) != 15_000_000 {
		t.Fatalf("il budget inviato da altri si vede ma non impegna: %v", n)
	}
	// Il proprio budget non conta come «di altri».
	if n := node(e.opzioni(a["id"].(string))); i64(n["pending_cents"]) != 0 {
		t.Fatalf("il proprio budget non è in approvazione da altri: %v", n)
	}
	// Respinto: torna bozza e lo dice.
	if a["last_outcome"] != nil {
		t.Fatalf("una bozza nuova non ha esito: %v", a)
	}
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "rejected")
	got := e.fin.do("GET", "/api/v1/finance/budgets/"+a["id"].(string), nil, http.StatusOK)
	if got["status"] != "draft" || got["last_outcome"] != "rejected" {
		t.Fatalf("respinto: %v", got)
	}
	if n := node(e.opzioni(b["id"].(string))); i64(n["pending_cents"]) != 0 {
		t.Fatalf("respinto non è più in approvazione: %v", n)
	}
	if nb := e.fin.do("GET", "/api/v1/finance/budgets/"+b["id"].(string), nil, http.StatusOK); nb["last_outcome"] != nil {
		t.Fatalf("la bozza nuova non ha esito: %v", nb)
	}
}

// Simulazione Voltaria, G12: con la base «residuo» il cumulato non ricontano i budget già approvati; una richiesta
// il cui budget è approvato non sta mai sotto la linea di taglio.
func TestLineaDiTaglioSenzaDoppioConteggio(t *testing.T) {
	e := newBudgetEnv(t, "btag")
	_, ids := e.baseTree() // Sviluppo: 150.000 €
	cat := e.categories()["CONS"]
	e.admin.do("PUT", "/api/v1/portfolio/settings", map[string]any{"excluded_phases": []string{}}, http.StatusOK) // anche le bozze in graduatoria
	k1, id1 := e.richiestaConUnita("Prima richiesta", e.dsv)
	k2, id2 := e.richiestaConUnita("Seconda richiesta", e.dsv)
	for i, id := range []string{id1, id2} {
		cents := []int64{2_000_000, 12_000_000}[i] // 20.000 € e 120.000 €
		if _, err := e.d.Owner.Exec(t.Context(), `update ext_demand set estimate_high_cents = $2, score = $3 where element_id = $1`, id, cents, 90-i*10); err != nil {
			t.Fatal(err)
		}
	}
	area := func(key string) map[string]any {
		s := e.admin.do("GET", "/api/v1/elements/"+key+"/summary", nil, http.StatusOK)
		rk, _ := s["rank"].(map[string]any)
		a, _ := rk["area"].(map[string]any)
		if a == nil {
			t.Fatalf("la richiesta %s non ha la graduatoria dell'area: %v", key, s["rank"])
		}
		return a
	}
	// Prima delle approvazioni: 20.000 + 120.000 su 150.000, dentro entrambe.
	if a := area(k2); a["funded"] != true || i64(a["residual_cents"]) != 15_000_000 {
		t.Fatalf("prima dell'approvazione: %v", a)
	}
	// Approvato il primo (20.000 €): il residuo scende a 130.000; la seconda (120.000) ci sta, anche se 20+120 supera il residuo.
	b := e.nuovoBudget(k1, cat, 2_000_000, nil)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")
	if n := e.tree(e.fin, e.periods(e.fy)[0]["id"].(string))["Sviluppo"]; i64(n["residual_cents"]) != 13_000_000 {
		t.Fatalf("residuo di Sviluppo: %v", n)
	}
	a2, a1 := area(k2), area(k1)
	if i64(a2["residual_cents"]) != 13_000_000 || a2["funded"] != true || i64(num2(a2["cut"])) != 2 {
		t.Fatalf("la seconda sta nel residuo ed è dentro: %v", a2)
	}
	if a1["funded"] != true {
		t.Fatalf("una richiesta con il budget approvato non è mai sotto la linea di taglio: %v", a1)
	}
	_ = ids
}

func num2(v any) any { return v }

// Ore dei fogli ore che fanno sforare il budget approvato: lo sponsor è avvisato.
func TestOreCheFannoSforare(t *testing.T) {
	e := newBudgetEnv(t, "bore")
	e.baseTree()
	cat := e.categories()["CONS"]
	key, _ := e.richiestaConUnita("Lavoro a ore", e.dsv)
	b := e.nuovoBudget(key, cat, 100_000, nil) // 1.000 €
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")
	e.fin.do("POST", "/api/v1/finance/rates", map[string]any{"role_key": "backend", "hourly_cents": 5000, "valid_from": "2026-01-01"}, http.StatusCreated)
	e.fin.do("POST", "/api/v1/finance/work-logs", map[string]any{"element": key, "member_id": e.dev.member, "work_date": "2026-03-10", "hours": 8, "role_key": "backend"}, http.StatusCreated)
	if n := len(e.eventi(e.sponsor, "budget_overrun")); n != 0 {
		t.Fatalf("8 ore = 400 € su 1.000 €: nessun avviso, ne ha %d", n)
	}
	e.fin.do("POST", "/api/v1/finance/work-logs", map[string]any{"element": key, "member_id": e.dev.member, "work_date": "2026-03-11", "hours": 24, "role_key": "backend"}, http.StatusCreated)
	if n := len(e.eventi(e.sponsor, "budget_overrun")); n != 1 {
		t.Fatalf("le ore oltre il budget avvisano lo sponsor: %d", n)
	}
}

// Simulazione Voltaria, G11: un trasferimento fra aree senza responsabile sopra e senza soglia vale subito, ma il
// responsabile dell'unità che cede lo viene a sapere.
func TestTrasferimentoSenzaApprovazioneAvvisaChiCede(t *testing.T) {
	e := newBudgetEnv(t, "btrs")
	_, ids := e.baseTree()
	e.request("Aggancio per le approvazioni")
	r := e.fin.do("POST", "/api/v1/budget/transfers", map[string]any{"from_allocation_id": ids["dev"], "to_allocation_id": ids["mkt"], "amount_cents": 1_000_000, "reason": "Spostamento"}, http.StatusCreated)
	if r["status"] != "approved" || r["approval_kind"] != "none" {
		t.Fatalf("senza soglia e senza responsabile vale subito: %v", r)
	}
	ev := e.eventi(e.dev, "transfer_done")
	if len(ev) != 1 || i64(ev[0]["amount_cents"]) != 1_000_000 || ev[0]["from"] != "Sviluppo" || ev[0]["to"] != "Marketing" {
		t.Fatalf("avviso al responsabile di Sviluppo: %v", ev)
	}
	if len(e.eventi(e.mk, "transfer_done")) != 0 {
		t.Fatal("riceve l'avviso solo il responsabile dell'unità che cede")
	}
	// Con un responsabile sopra, chi non è lui passa dall'approvazione e non c'è avviso di trasferimento già fatto.
	r = e.fin.do("POST", "/api/v1/budget/transfers", map[string]any{"from_allocation_id": ids["dev"], "to_allocation_id": ids["inf"], "amount_cents": 100_000, "reason": "Spostamento"}, http.StatusCreated)
	if r["status"] != "pending" || r["approval_kind"] != "manager" || len(e.eventi(e.dev, "transfer_done")) != 1 {
		t.Fatalf("con un responsabile sopra: %v", r)
	}
}
