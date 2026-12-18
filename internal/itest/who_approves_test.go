//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// «Chi approva»: elenco con il «dove», validazione, anteprima con le approvazioni già aperte,
// salvataggio con versione, storico e audit, permessi d'area. Una richiesta aperta prima della
// modifica si chiude con gli esiti di prima; una aperta dopo con quelli nuovi.
func TestWhoApproves(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("chi-"+time.Now().Format("150405.000"), ".", "")
	created, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Chi approva", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, finance.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for name, roles := range map[string][]string{"fin": {"finance"}, "pa": {"process_admin"}, "viewer": {"viewer"}, "sponsor": {"viewer"}} {
		id, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: roles})
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	u := map[string]*user{}
	for _, n := range []string{"admin", "fin", "pa", "viewer"} {
		u[n] = login(t, srv.URL, n+"@"+slug+".test", testPassword)
	}
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	const base = "/api/v1/approval-policies"

	// Elenco con il «dove».
	byArea := func(who string) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, it := range list(u[who].do("GET", base, nil, http.StatusOK)["items"]) {
			out[obj(it)["area"].(string)] = obj(it)
		}
		return out
	}
	all := byArea("admin")
	gate, budget := all["process"], all["budget"]
	if gate == nil || budget == nil || all["budget_transfer"] == nil {
		t.Fatalf("aree attese process, budget, budget_transfer: %v", all)
	}
	if p := list(gate["processes"]); len(p) != 1 || obj(p[0])["key"] != "demand_standard" || obj(p[0])["phase"] != demand.ApprovalStage {
		t.Fatalf("dove dello stage-gate: %v", gate["processes"])
	}
	if gate["thresholds"] != "amount" || budget["thresholds"] != "amount" || budget["needs_steps"] != false || gate["needs_steps"] != true || gate["has_outcomes"] != true {
		t.Fatalf("soglie e passi: %v / %v", gate, budget)
	}
	if m := string(mustJSON(budget["managed_by"])); !strings.Contains(m, `"Finanza"`) || strings.Contains(m, "PMO") {
		t.Fatalf("lo gestisce (budget): %v", budget["managed_by"])
	}
	if f := list(u["admin"].do("GET", base+"?process=demand_standard", nil, http.StatusOK)["items"]); len(f) != 1 || obj(f[0])["id"] != gate["id"] {
		t.Fatalf("filtro per processo: %v", f)
	}
	if f := list(u["admin"].do("GET", base+"?stage=@budget", nil, http.StatusOK)["items"]); len(f) != 1 || obj(f[0])["id"] != budget["id"] {
		t.Fatalf("filtro per stage: %v", f)
	}
	// Permessi: finance.write il budget e non lo stage-gate, process.admin il contrario, tenant.admin tutto.
	for who, want := range map[string][2]bool{"admin": {true, true}, "fin": {false, true}, "pa": {true, false}, "viewer": {false, false}} {
		a := byArea(who)
		if a["process"]["can_edit"] != want[0] || a["budget"]["can_edit"] != want[1] {
			t.Fatalf("%s: can_edit stage-gate %v, budget %v", who, a["process"]["can_edit"], a["budget"]["can_edit"])
		}
	}
	gateURL, budgetURL := base+"/"+gate["id"].(string), base+"/"+budget["id"].(string)
	det := u["viewer"].do("GET", gateURL, nil, http.StatusOK)
	if det["can_edit"] != false || obj(det["names"])["role:sponsor"] != "Sponsor" || obj(det["names"])["body:investment_committee"] != "Comitato investimenti" {
		t.Fatalf("dettaglio in sola lettura con i nomi: %v", det)
	}
	rules := obj(det["rules"])
	ver := int(det["version"].(float64))
	if ver != 1 {
		t.Fatalf("versione iniziale %d", ver)
	}
	steps := func(roles ...string) []any {
		out := []any{}
		for _, r := range roles {
			out = append(out, map[string]any{"approvers": []any{map[string]any{"role": r}}})
		}
		return out
	}
	policy := func(outcomes map[string]any, rs ...map[string]any) map[string]any {
		return map[string]any{"outcomes": outcomes, "rules": rs}
	}
	outcomes := obj(rules["outcomes"])
	code := func(r rawResp) string {
		var p struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal([]byte(r.body), &p)
		return p.Code
	}

	// Validazione.
	for name, c := range map[string]struct {
		body map[string]any
		code string
	}{
		"ruolo inesistente": {policy(outcomes, map[string]any{"when": map[string]any{}, "steps": steps("non_esiste")}), "validation.who_approves.role_unknown"},
		"soglie non in ordine": {policy(outcomes,
			map[string]any{"when": map[string]any{"amount_lte": 25_000_000}, "steps": steps("sponsor")},
			map[string]any{"when": map[string]any{"amount_lte": 5_000_000}, "steps": steps("pmo")},
			map[string]any{"when": map[string]any{}, "steps": steps("pmo")}), "validation.who_approves.threshold_order"},
		"nessun passo":          {policy(outcomes, map[string]any{"when": map[string]any{}, "steps": []any{}}), "validation.who_approves.no_steps"},
		"soglia sul rischio":    {policy(outcomes, map[string]any{"when": map[string]any{"risk_lte": 3}, "steps": steps("sponsor")}, map[string]any{"when": map[string]any{}, "steps": steps("pmo")}), "validation.who_approves.threshold_kind"},
		"manca «Oltre»":         {policy(outcomes, map[string]any{"when": map[string]any{"amount_lte": 5_000_000}, "steps": steps("sponsor")}), "validation.who_approves.uncovered"},
		"fase di esito ignota":  {policy(map[string]any{"approve": "Fase immaginaria"}, map[string]any{"when": map[string]any{}, "steps": steps("sponsor")}), "validation.who_approves.outcome_phase"},
		"due scelte nello step": {policy(outcomes, map[string]any{"when": map[string]any{}, "steps": []any{map[string]any{"approvers": []any{map[string]any{"role": "sponsor", "body": "investment_committee"}}}}}), "validation.who_approves.approver_choice"},
	} {
		r := u["admin"].doRaw("PUT", gateURL, map[string]any{"version": ver, "rules": c.body})
		if r.status != http.StatusUnprocessableEntity || code(r) != c.code {
			t.Fatalf("%s: %d %s", name, r.status, r.body)
		}
	}
	// Budget: una soglia senza passi è lecita («nessuna approvazione»); i permessi d'area.
	budgetRules := policy(map[string]any{},
		map[string]any{"when": map[string]any{"amount_lte": 1_000_000}, "steps": []any{}},
		map[string]any{"when": map[string]any{}, "steps": steps("sponsor")})
	if r := u["pa"].doRaw("PUT", budgetURL, map[string]any{"version": 1, "rules": budgetRules}); r.status != http.StatusForbidden {
		t.Fatalf("process.admin sul budget: %d %s", r.status, r.body)
	}
	if r := u["fin"].doRaw("PUT", gateURL, map[string]any{"version": 1, "rules": rules}); r.status != http.StatusForbidden {
		t.Fatalf("finance.write sullo stage-gate: %d %s", r.status, r.body)
	}
	if r := u["viewer"].doRaw("POST", gateURL+"/preview", map[string]any{"rules": rules}); r.status != http.StatusForbidden {
		t.Fatalf("lettore: %d %s", r.status, r.body)
	}
	// Dai «quattro occhi» (docs/development/four-eyes.md): chi non amministra non pubblica una politica
	// da solo, la propone (202); il budget cambia quando un amministratore approva.
	prop := u["fin"].do("PUT", budgetURL, map[string]any{"version": 1, "rules": budgetRules}, http.StatusAccepted)
	u["fin"].do("POST", "/api/v1/config-proposals/"+prop["proposal_id"].(string)+"/approve", nil, http.StatusForbidden)
	u["admin"].do("POST", "/api/v1/config-proposals/"+prop["proposal_id"].(string)+"/approve", nil, http.StatusOK)
	if b := u["fin"].do("GET", budgetURL, nil, http.StatusOK); b["version"].(float64) != 2 {
		t.Fatalf("budget salvato: %v", b)
	}

	// Una richiesta aperta prima della modifica.
	run := func(fn func(tx pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, created.TenantID, db.TenantOpts{}, fn); err != nil {
			t.Fatal(err)
		}
	}
	admin := engine.Actor{MemberID: created.AdminMemberID, Permissions: []string{"*"}}
	openRequest := func(title string) string {
		var id string
		run(func(tx pgx.Tx) error {
			high := int64(1_000_000)
			el, err := dm.Create(ctx, tx, admin, demand.NewRequest{Title: title, SponsorID: ids["sponsor"], Data: demand.Data{EstimateHighCents: &high}})
			if err != nil {
				return err
			}
			id = el.ID
			if err := insertApprovedBudget(ctx, tx, el.ID); err != nil { // con il budget approvato
				return err
			}
			for _, to := range []string{"Inviata", "Triage", "Valutazione", "Prioritizzazione", demand.ApprovalStage} {
				if _, err := eng.Transition(ctx, tx, admin, el.ID, to, "", engine.TransitionOpts{}); err != nil {
					return err
				}
			}
			return nil
		})
		return id
	}
	approve := func(elID string) string {
		var state string
		run(func(tx pgx.Tx) error {
			reqs, err := ap.ForElement(ctx, tx, admin, elID)
			if err != nil {
				return err
			}
			sponsor := engine.Actor{MemberID: ids["sponsor"], Permissions: []string{"element.read"}}
			if err := ap.Decide(ctx, tx, sponsor, reqs[0].Steps[0].ID, approval.DecideInput{Decision: "approved"}); err != nil {
				return err
			}
			el, err := eng.Get(ctx, tx, admin, elID)
			if err != nil {
				return err
			}
			state = el.State
			return nil
		})
		return state
	}
	before := openRequest("Aperta prima della modifica")

	// Anteprima: l'esito «approvata» cambia e la richiesta aperta resta con le regole di prima.
	next := map[string]any{"outcomes": map[string]any{"approve": "Prioritizzazione", "reject": outcomes["reject"], "defer": outcomes["defer"]}, "rules": rules["rules"]}
	pv := u["pa"].do("POST", gateURL+"/preview", map[string]any{"rules": next}, http.StatusOK)
	if pv["open_requests"].(float64) != 1 {
		t.Fatalf("approvazioni aperte nell'anteprima: %v", pv)
	}
	codes := []string{}
	for _, c := range list(pv["changes"]) {
		codes = append(codes, obj(c)["code"].(string))
	}
	if strings.Join(codes, ",") != "outcome_changed,open_requests" {
		t.Fatalf("cambiamenti: %v", pv["changes"])
	}
	// Come sopra: la proposta di chi ha il permesso d'area entra in vigore con l'approvazione dell'amministratore.
	prop2 := u["pa"].do("PUT", gateURL, map[string]any{"version": 1, "rules": next}, http.StatusAccepted)
	u["admin"].do("POST", "/api/v1/config-proposals/"+prop2["proposal_id"].(string)+"/approve", nil, http.StatusOK)
	saved := u["pa"].do("GET", gateURL, nil, http.StatusOK)
	if saved["version"].(float64) != 2 || obj(saved["rules"])["outcomes"].(map[string]any)["approve"] != "Prioritizzazione" {
		t.Fatalf("salvataggio: %v", saved)
	}
	if r := u["admin"].doRaw("PUT", gateURL, map[string]any{"version": 1, "rules": next}); r.status != http.StatusConflict || code(r) != "approval.policy_changed" {
		t.Fatalf("versione superata: %d %s", r.status, r.body)
	}
	h := list(u["viewer"].do("GET", gateURL+"/history", nil, http.StatusOK)["items"])
	if len(h) != 2 || obj(h[0])["version"].(float64) != 2 || obj(h[0])["current"] != true || obj(h[1])["version"].(float64) != 1 || obj(h[1])["replaced_by"] != saved["updated_by"] {
		t.Fatalf("storico: %v", h)
	}
	var payload []byte
	if err := d.Owner.QueryRow(ctx, `select payload from audit_log where tenant_id = $1 and action = 'approval.policy.update' and entity_id = $2`,
		created.TenantID, gate["id"]).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var ev struct {
		Before, After struct {
			Rules approval.Policy `json:"rules"`
		}
	}
	if err := json.Unmarshal(payload, &ev); err != nil || ev.Before.Rules.Outcomes.Approve != "Pianificazione" || ev.After.Rules.Outcomes.Approve != "Prioritizzazione" || len(ev.After.Rules.Rules) != 3 {
		t.Fatalf("audit con prima e dopo: %s", payload)
	}

	// La richiesta aperta prima chiude con gli esiti di prima; una nuova con quelli nuovi.
	after := openRequest("Aperta dopo la modifica")
	if s := approve(before); s != "Pianificazione" {
		t.Fatalf("richiesta aperta prima: %s", s)
	}
	if s := approve(after); s != "Prioritizzazione" {
		t.Fatalf("richiesta aperta dopo: %s", s)
	}

	// La politica di un'area che nasce alla prima modifica (accettazione dei rischi): finance.write non basta.
	risk := map[string]any{"rules": []any{map[string]any{"when": map[string]any{"risk_lte": 8}, "steps": steps("sponsor")}, map[string]any{"when": map[string]any{}, "steps": steps("pmo")}}}
	if r := u["fin"].doRaw("POST", base, map[string]any{"stage": "@risk_acceptance", "rules": risk}); r.status != http.StatusForbidden {
		t.Fatalf("creazione senza risk.admin: %d %s", r.status, r.body)
	}
	if c := u["admin"].do("POST", base, map[string]any{"stage": "@risk_acceptance", "rules": risk}, http.StatusOK); c["area"] != "risk_acceptance" || c["thresholds"] != "risk" {
		t.Fatalf("creazione: %v", c)
	}
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
