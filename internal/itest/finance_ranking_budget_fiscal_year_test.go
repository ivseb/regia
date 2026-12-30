//go:build devtools

package itest

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/modules/portfolio"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Il budget della graduatoria viene dal plafond dell'esercizio in corso: il collegamento nasce da solo se
// nessuno ha già scelto, e la graduatoria dice da dove viene il budget (o propone l'esercizio).
func TestBudgetRankingFromCeiling(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	mk := func(prefix string) (*user, *user) {
		slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000000"), ".", "")
		if _, err := tenant.Create(ctx, d, tenant.CreateInput{
			Slug: slug, Name: "Budget " + prefix, AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
			Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, portfolio.Provision, finance.Provision},
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "fin@" + slug + ".test", Name: "Finanza",
			Password: testPassword, Roles: []string{"editor", "finance"}}); err != nil {
			t.Fatal(err)
		}
		eng := engine.New()
		ap := approval.Register(eng)
		dm := demand.Register(eng, ap)
		arc := architecture.Register(eng)
		apiSrv := api.New(api.Options{
			DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
			Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
			Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
		})
		srv := httptest.NewServer(apiSrv.Handler())
		t.Cleanup(func() { srv.Close(); apiSrv.Close() })
		return login(t, srv.URL, "admin@"+slug+".test", testPassword), login(t, srv.URL, "fin@"+slug+".test", testPassword)
	}
	year := time.Now().Year()
	fy := map[string]any{"name": fmt.Sprintf("Esercizio %d", year), "start_date": fmt.Sprintf("%d-01-01", year), "end_date": fmt.Sprintf("%d-12-31", year),
		"envelope_cents": 120_000_000}

	// Nessuna scelta precedente: il primo esercizio in corso con un plafond alimenta la graduatoria.
	admin, fin := mk("bud1")
	src := admin.do("GET", "/api/v1/portfolio/ranking", nil, http.StatusOK)["budget_source"].(map[string]any)
	if src["kind"] != "none" || src["suggested"] != nil {
		t.Fatalf("prima di un esercizio: %v", src)
	}
	fin.do("POST", "/api/v1/finance/fiscal-years", fy, http.StatusCreated)
	rk := admin.do("GET", "/api/v1/portfolio/ranking", nil, http.StatusOK)
	src = rk["budget_source"].(map[string]any)
	if src["kind"] != "fiscal_year" || src["fiscal_year"] != fy["name"] || num(rk["budget_cents"]) != 120_000_000 {
		t.Fatalf("collegamento automatico: %v budget=%v", src, rk["budget_cents"])
	}

	// Con un budget impostato a mano il collegamento non scavalca la scelta: si propone soltanto.
	admin, fin = mk("bud2")
	admin.do("PUT", "/api/v1/portfolio/settings", map[string]any{"budget_cents": 60_000_000}, http.StatusOK)
	fin.do("POST", "/api/v1/finance/fiscal-years", fy, http.StatusCreated)
	rk = admin.do("GET", "/api/v1/portfolio/ranking", nil, http.StatusOK)
	src = rk["budget_source"].(map[string]any)
	sug, _ := src["suggested"].(map[string]any)
	if src["kind"] != "manual" || sug == nil || num(sug["envelope_cents"]) != 120_000_000 || num(rk["budget_cents"]) != 60_000_000 {
		t.Fatalf("budget a mano: %v budget=%v", src, rk["budget_cents"])
	}
	// Un clic sul suggerimento (le impostazioni della Finanza) collega l'esercizio.
	fin.do("PUT", "/api/v1/finance/settings", map[string]any{"portfolio_fiscal_year_id": sug["id"]}, http.StatusOK)
	rk = admin.do("GET", "/api/v1/portfolio/ranking", nil, http.StatusOK)
	if k := rk["budget_source"].(map[string]any)["kind"]; k != "fiscal_year" || num(rk["budget_cents"]) != 120_000_000 {
		t.Fatalf("dopo il collegamento: %v budget=%v", rk["budget_source"], rk["budget_cents"])
	}
}

// Chi programma l'anno nuovo confronta le richieste prima che cominci: senza un budget per l'anno in corso, il portafoglio
// usa quello del prossimo esercizio già stanziato, e fra due futuri il più vicino. Quello in corso, se c'è, vince.
func TestPortfolioUsesNextFundedYear(t *testing.T) {
	e := newBudgetEnv(t, "nexty")
	for _, q := range []string{`update fiscal_years set envelope_cents = null where tenant_id = $1`, `update finance_settings set portfolio_fiscal_year_id = null where tenant_id = $1`} {
		if _, err := testDB.Owner.Exec(context.Background(), q, e.tenantID); err != nil {
			t.Fatal(err)
		}
	}
	year := time.Now().Year()
	mk := func(y int, cents int64) {
		e.fiscalYear(fmt.Sprintf("Anno %d", y), fmt.Sprintf("%d-01-01", y), fmt.Sprintf("%d-12-31", y), cents)
	}
	check := func(name string, cents int64) {
		t.Helper()
		cab := e.admin.do("GET", "/api/v1/portfolio/control-room", nil, http.StatusOK)
		pl, _ := cab["ceiling"].(map[string]any)
		if pl == nil || pl["name"] != name || cab["budget_origin"] != "ceiling" || i64(asObj(cab["ranking"])["budget_cents"]) != cents {
			t.Fatalf("budget del portafoglio: %v origine %v, atteso %s", pl, cab["budget_origin"], name)
		}
	}
	mk(year+2, 300)
	check(fmt.Sprintf("Anno %d", year+2), 300)
	mk(year+1, 200)
	check(fmt.Sprintf("Anno %d", year+1), 200)
}

// Il residuo di una divisione è già al netto dei budget approvati nei suoi reparti: nella linea di taglio della
// divisione quelle richieste non si contano una seconda volta.
func TestDivisionRankingSkipsBudgetsApprovedInDepartments(t *testing.T) {
	e := newBudgetEnv(t, "divrk")
	e.baseTree()
	cat := e.categories()["CONS"]
	var keys []string
	for _, title := range []string{"Rinnovo delle casse", "Nuovo listino"} {
		r := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "sponsor_id": e.sponsor.member,
			"requesting_unit_id": e.dsv}, http.StatusCreated)
		keys = append(keys, r["key"].(string))
		e.forwardUntilPrioritization(r["id"].(string)) // stima massima: 12.000.000 ciascuna
	}
	b := e.newBudget(keys[0], cat, 1_000_000, nil)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")

	period := e.admin.do("GET", "/api/v1/budget/periods", nil, http.StatusOK)["items"].([]any)[0].(map[string]any)["id"].(string)
	for name, unit := range map[string]string{"reparto": e.dsv, "divisione": e.it} {
		rk := e.admin.do("GET", "/api/v1/portfolio/ranking?unit="+unit+"&period="+period, nil, http.StatusOK)
		if got := i64(rk["total_cents"]); got != 12_000_000 {
			t.Errorf("%s: totale ancora da finanziare %d, atteso solo quello della richiesta aperta (12000000)", name, got)
		}
	}
}

// Chi non vede il budget di un'area non riceve al suo posto quello di tutta l'azienda: con l'area scelta la linea di
// taglio non c'è, e la cabina dice perché. Chi lo vede ha il residuo dell'area.
func TestAreaRankingNeverUsesCompanyBudget(t *testing.T) {
	e := newBudgetEnv(t, "arenb")
	period, _ := e.baseTree()
	e.fin.do("PUT", "/api/v1/finance/settings", map[string]any{"portfolio_fiscal_year_id": e.fy}, http.StatusOK)
	q := "?unit=" + e.dsv + "&period=" + period
	if rk := e.pm.do("GET", "/api/v1/portfolio/ranking", nil, http.StatusOK); rk["budget_cents"] == nil {
		t.Fatalf("il portafoglio intero ha il budget dell'esercizio: %v", rk["budget_source"])
	}
	if rk := e.pm.do("GET", "/api/v1/portfolio/ranking"+q, nil, http.StatusOK); rk["budget_cents"] != nil || rk["cut"] != nil {
		t.Fatalf("budget dell'area per chi non lo vede: %v, linea %v", rk["budget_cents"], rk["cut"])
	}
	if rk := e.fin.do("GET", "/api/v1/portfolio/ranking"+q, nil, http.StatusOK); i64(rk["budget_cents"]) != 15_000_000 {
		t.Fatalf("budget dell'area per la finanza: %v", rk["budget_cents"])
	}
	if rk := e.pm.do("GET", "/api/v1/portfolio/ranking"+q+"&budget_cents=500", nil, http.StatusOK); i64(rk["budget_cents"]) != 500 {
		t.Fatalf("il valore di prova resta: %v", rk["budget_cents"])
	}
}

// Chi governa il portafoglio legge il budget di ogni area senza leggere la finanza: solo gli importi, solo dopo che la finanza
// lo ha assegnato, e lo stesso numero sta dietro la linea di taglio dell'area.
func TestPortfolioManagerReadsAreaBudgets(t *testing.T) {
	e := newBudgetEnv(t, "pmoar")
	if _, err := tenant.AddMember(context.Background(), e.d, tenant.MemberInput{TenantSlug: e.slug, Email: "pmo@" + e.slug + ".test", Name: "pmo",
		Password: testPassword, Roles: []string{"portfolio_manager"}}); err != nil {
		t.Fatal(err)
	}
	pmo := login(t, e.url, "pmo@"+e.slug+".test", testPassword)
	period, ids := e.baseTree()
	r := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Rinnovo delle casse", "sponsor_id": e.sponsor.member,
		"requesting_unit_id": e.dsv}, http.StatusCreated)
	e.forwardUntilPrioritization(r["id"].(string))
	b := e.newBudget(r["key"].(string), e.categories()["CONS"], 1_000_000, nil)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)

	areas := func(u *user) (map[string]map[string]any, map[string]any) {
		t.Helper()
		got := u.do("GET", "/api/v1/portfolio/areas?period="+period, nil, http.StatusOK)
		out := map[string]map[string]any{}
		for _, it := range asList(got["items"]) {
			out[asObj(it)["label"].(string)] = asObj(it)
		}
		return out, got
	}
	got, full := areas(pmo)
	if d := pmo.do("GET", "/api/v1/portfolio/areas", nil, http.StatusOK); d["period_id"] != period || len(asList(d["periods"])) != 1 || len(asList(d["items"])) != 4 {
		t.Fatalf("senza un periodo scelto: %v", d)
	}
	dev, it := got["Sviluppo"], got["Direzione IT"]
	if len(got) != 4 || i64(dev["allocated_cents"]) != 15_000_000 || i64(dev["pending_cents"]) != 1_000_000 || i64(dev["free_cents"]) != 14_000_000 {
		t.Fatalf("aree per chi governa il portafoglio: %v", full)
	}
	if dev["parent_id"] != ids["it"] || it["parent_id"] != nil || i64(it["free_cents"]) != 39_000_000 {
		t.Fatalf("la divisione contiene il reparto: %v", full)
	}
	if un := asObj(full["unassigned"]); i64(un["allocated_cents"]) != 40_000_000 || i64(un["free_cents"]) != 40_000_000 {
		t.Fatalf("budget che nessuna area ha ricevuto: %v", un)
	}
	if raw := fmt.Sprint(full); strings.Contains(raw, "Rinnovo") || strings.Contains(raw, r["key"].(string)) {
		t.Fatalf("l'elenco delle aree non dice quali lavori usano i soldi: %v", raw)
	}
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")
	if got, _ = areas(pmo); i64(got["Sviluppo"]["approved_cents"]) != 1_000_000 || i64(got["Sviluppo"]["pending_cents"]) != 0 {
		t.Fatalf("dopo l'approvazione: %v", got["Sviluppo"])
	}

	// Scelta l'area, la linea di taglio usa ciò che le resta, e la richiesta già finanziata non si conta due volte.
	q := "?unit=" + e.dsv + "&period=" + period
	cab := pmo.do("GET", "/api/v1/portfolio/control-room"+q, nil, http.StatusOK)
	if rk := asObj(cab["ranking"]); cab["budget_origin"] != "allocation" || i64(rk["budget_cents"]) != 14_000_000 || i64(rk["total_cents"]) != 0 {
		t.Fatalf("cabina sull'area: %v %v", cab["budget_origin"], rk)
	}
	sum := pmo.do("GET", "/api/v1/elements/"+r["key"].(string)+"/summary", nil, http.StatusOK)
	if a := asObj(asObj(sum["rank"])["area"]); a["has_allocation"] != true || i64(a["residual_cents"]) != 14_000_000 || a["budget_approved"] != true {
		t.Fatalf("la sintesi della richiesta dice gli stessi soldi: %v", sum["rank"])
	}

	// Il resto della finanza resta chiuso, e chi non governa il portafoglio non riceve l'elenco.
	pmo.do("GET", "/api/v1/finance/overview", nil, http.StatusForbidden)
	if tree := e.tree(pmo, period); len(tree) != 0 {
		t.Fatalf("la pagina delle aree resta della finanza e di chi le guida: %v", tree)
	}
	pmo.do("PUT", "/api/v1/budget/allocations/"+ids["mkt"]+"/amount", map[string]any{"amount_cents": 1}, http.StatusNotFound)
	for _, u := range []*user{e.pm, e.area} {
		u.do("GET", "/api/v1/portfolio/areas?period="+period, nil, http.StatusForbidden)
	}
	if fin, _ := areas(e.fin); len(fin) != 4 {
		t.Fatalf("la finanza legge le stesse aree: %v", fin)
	}
	pmo.do("GET", "/api/v1/portfolio/areas?period=x", nil, http.StatusBadRequest)

	// Finché la finanza non lo assegna, un budget è una bozza sua.
	nextYear := e.fiscalYear("2099", "2099-01-01", "2099-12-31", 0)
	next := e.periods(nextYear)[0]["id"].(string)
	e.fin.do("PUT", "/api/v1/budget/periods/"+next+"/areas", map[string]any{"envelope_cents": 10_000_000, "areas": []any{
		map[string]any{"org_unit_id": e.it, "amount_cents": 5_000_000}}}, http.StatusOK)
	if d := pmo.do("GET", "/api/v1/portfolio/areas?period="+next, nil, http.StatusOK); len(asList(d["items"])) != 0 || d["unassigned"] != nil || len(asList(d["periods"])) != 1 {
		t.Fatalf("la bozza della finanza: %v", d)
	}
	// Assegnato, si può scegliere; si propone per primo se è l'esercizio che alimenta il portafoglio.
	e.fin.do("PUT", "/api/v1/budget/periods/"+next+"/areas", map[string]any{"assign": true}, http.StatusOK)
	for fy, want := range map[string]string{e.fy: period, nextYear: next} {
		e.fin.do("PUT", "/api/v1/finance/settings", map[string]any{"portfolio_fiscal_year_id": fy}, http.StatusOK)
		if d := pmo.do("GET", "/api/v1/portfolio/areas", nil, http.StatusOK); d["period_id"] != want || len(asList(d["periods"])) != 2 {
			t.Fatalf("periodo proposto con l'esercizio %s: %v", fy, d)
		}
	}
}
