//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"regia/internal/platform/tenant"
)

// Budget a tranche, a mano: con la scelta dell'organizzazione accesa (il modello «Dal demand al progetto» la
// accende) il budget disponibile di un progetto è ciò che chi governa il budget ha sbloccato, e le quote delle
// parti stanno lì dentro. Spenta la scelta tutto il budget approvato è disponibile, come prima. Sblocca chi
// gestisce budget e plafond e chi amministra; la somma delle tranche non supera il budget approvato.
func TestBudgetATranche(t *testing.T) {
	e := newDpEnv(t, "trn")
	d := needDB(t)
	ctx := context.Background()
	admin, coord, membro, estraneo := e.users["admin"], e.users["pmo"], e.users["membro"], e.users["estraneo"]
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: e.slug, Email: "finanza@" + e.slug + ".test", Name: "Finanza",
		Password: testPassword, Roles: []string{"editor", "finance"}}); err != nil {
		t.Fatal(err)
	}
	finanza := login(t, e.srv.URL, "finanza@"+e.slug+".test", testPassword)
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	list := func(v any) []any { l, _ := v.([]any); return l }
	const (
		settings     = "/api/v1/projects/settings"
		overUnlocked = "validation.projects.part_over_unlocked"
		overApproved = "validation.projects.tranche_over_approved"
		unprocessed  = http.StatusUnprocessableEntity
	)
	choice := func(on bool) {
		t.Helper()
		if st := admin.do("PUT", settings, map[string]any{"budget_tranches": on}, http.StatusOK); st["budget_tranches"] != on {
			t.Fatalf("la scelta del budget a tranche deve restare %v: %v", on, st["budget_tranches"])
		}
	}

	// Il modello accende la scelta; riapplicarlo dopo che l'organizzazione l'ha spenta non la riaccende (in fondo).
	if st := admin.do("GET", settings, nil, http.StatusOK); st["budget_tranches"] != true {
		t.Fatalf("il modello deve accendere il budget a tranche: %v", st["budget_tranches"])
	}

	// Un progetto con due parti, un budget approvato di 10.000 e chi lo coordina (nominato da un membro dell'organo).
	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Nuovo portale dei sinistri", "template": "agile", "no_phases": true}, http.StatusCreated)
	pk, pid := prj["key"].(string), prj["id"].(string)
	parts, tranches := "/api/v1/projects/"+pk+"/parts", "/api/v1/projects/"+pk+"/tranches"
	var part [2]string
	for i, title := range []string{"Area sinistri", "Area clienti"} {
		wp := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": title, "delivery_mode": "waterfall"}, http.StatusCreated)
		part[i] = "/api/v1/plan-items/" + wp["key"].(string) + "/part"
	}
	budgetApprovato(t, pid)
	if _, err := d.Owner.Exec(ctx, `insert into governance_body_members (tenant_id, body_id, member_id)
		select b.tenant_id, b.id, $2 from governance_bodies b where b.tenant_id = $1 and b.kind = 'investment_committee'`, e.tenID, membro.member); err != nil {
		t.Fatal(err)
	}
	membro.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/pmo_progetto", map[string]any{"member_id": coord.member}, http.StatusOK)
	quota := func(u *user, i int, cents int64, status int) map[string]any {
		t.Helper()
		return u.do("PUT", part[i], map[string]any{"budget_cents": cents}, status)
	}

	// --- Scelta spenta: come prima, tutto il budget approvato è disponibile -------------------------------
	choice(false)
	quota(coord, 0, 600_000, http.StatusOK)
	if r := quota(coord, 1, 500_000, unprocessed); r["code"] != "validation.projects.part_over_budget" {
		t.Fatalf("spenta, le quote si fermano al budget approvato: %v", r)
	}
	if all := coord.do("GET", parts, nil, http.StatusOK); all["approved_cents"] != float64(1_000_000) || all["budget_cents"] != float64(600_000) || all["unlocked_cents"] != nil {
		t.Fatalf("spenta, il quadro delle parti non parla di sbloccato: %v", all)
	}
	if tr := coord.do("GET", tranches, nil, http.StatusOK); tr["enabled"] != false || len(list(tr["tranches"])) != 0 {
		t.Fatalf("spenta, il progetto non ha un budget sbloccato da mostrare: %v", tr)
	}
	if r := finanza.do("POST", tranches, map[string]any{"amount_cents": 100_000}, unprocessed); r["code"] != "validation.projects.tranche_off" {
		t.Fatalf("spenta, non c'è niente da sbloccare: %v", r)
	}

	// --- Scelta accesa: le quote stanno dentro ciò che è sbloccato ----------------------------------------
	choice(true)
	all := coord.do("GET", parts, nil, http.StatusOK)
	if all["unlocked_cents"] != float64(0) || all["approved_cents"] != float64(1_000_000) || all["budget_cents"] != float64(600_000) {
		t.Fatalf("accesa senza tranche: niente di sbloccato, e la quota assegnata prima resta com'è: %v", all)
	}
	if r := quota(coord, 0, 700_000, unprocessed); r["code"] != overUnlocked || r["field"] != "budget_cents" {
		t.Fatalf("una quota alzata oltre lo sbloccato è rifiutata: %v", r)
	}
	if r := quota(coord, 1, 100_000, unprocessed); r["code"] != overUnlocked {
		t.Fatalf("una quota nuova oltre lo sbloccato è rifiutata: %v", r)
	}
	// È una regola sugli importi, non su chi: vale anche per chi amministra, che però può sbloccare una tranche.
	if r := quota(admin, 1, 100_000, unprocessed); r["code"] != overUnlocked {
		t.Fatalf("la quota oltre lo sbloccato è rifiutata a chiunque: %v", r)
	}
	// Abbassare una quota assegnata prima passa sempre: il controllo vale su ciò che si alza.
	quota(coord, 0, 500_000, http.StatusOK)

	// --- Sblocca solo chi governa il budget ------------------------------------------------------------------
	coord.do("POST", tranches, map[string]any{"amount_cents": 400_000, "note": "Non governo il budget"}, http.StatusForbidden)
	estraneo.do("POST", tranches, map[string]any{"amount_cents": 400_000}, http.StatusForbidden)
	if r := finanza.do("POST", tranches, map[string]any{"amount_cents": 0}, unprocessed); r["code"] != "validation.projects.tranche_amount" {
		t.Fatalf("una tranche ha un importo positivo: %v", r)
	}
	tr := finanza.do("POST", tranches, map[string]any{"amount_cents": 400_000, "note": "  Avvio dei lavori  "}, http.StatusCreated)
	first := obj(list(tr["tranches"])[0])
	if tr["unlocked_cents"] != float64(400_000) || tr["approved_cents"] != float64(1_000_000) || tr["assigned_cents"] != float64(500_000) || tr["can_unlock"] != true ||
		len(list(tr["tranches"])) != 1 || first["amount_cents"] != float64(400_000) || first["note"] != "Avvio dei lavori" || first["by"] != "Finanza" || first["at"] == nil {
		t.Fatalf("la prima tranche, con importo, nota, chi e quando: %v", tr)
	}
	// Le quote assegnate prima (5.000) superano ancora lo sbloccato (4.000): restano, ma non se ne aggiungono.
	if r := quota(coord, 1, 50_000, unprocessed); r["code"] != overUnlocked {
		t.Fatalf("finché lo sbloccato non copre le quote non se ne assegnano altre: %v", r)
	}
	finanza.do("POST", tranches, map[string]any{"amount_cents": 300_000, "note": "Seconda tranche"}, http.StatusCreated)
	quota(coord, 1, 150_000, http.StatusOK)
	r := quota(coord, 1, 250_000, unprocessed)
	if p := obj(r["params"]); r["code"] != overUnlocked || p["unlocked"] != "7.000" || p["approved"] != "10.000" || p["total"] != "7.500" || p["room"] != "2.000" {
		t.Fatalf("il rifiuto dice quanto è sbloccato e quanto resta da assegnare: %v", r)
	}
	// Chi coordina vede lo sbloccato e l'elenco, dalla più recente, ma non sblocca; chi non c'entra non vede importi.
	seen := coord.do("GET", tranches, nil, http.StatusOK)
	if seen["enabled"] != true || seen["can_see"] != true || seen["can_unlock"] != false || seen["unlocked_cents"] != float64(700_000) ||
		len(list(seen["tranches"])) != 2 || obj(list(seen["tranches"])[0])["note"] != "Seconda tranche" {
		t.Fatalf("il budget sbloccato visto da chi coordina: %v", seen)
	}
	if out := estraneo.do("GET", tranches, nil, http.StatusOK); out["enabled"] != true || out["can_see"] != false || out["approved_cents"] != nil || len(list(out["tranches"])) != 0 {
		t.Fatalf("chi non vede gli importi del progetto non vede le tranche: %v", out)
	}
	if all := coord.do("GET", parts, nil, http.StatusOK); all["unlocked_cents"] != float64(700_000) || all["budget_cents"] != float64(650_000) {
		t.Fatalf("il quadro delle parti porta lo sbloccato accanto all'approvato: %v", all)
	}

	// --- La somma delle tranche non supera il budget approvato; chi amministra passa ------------------------
	if r := finanza.do("POST", tranches, map[string]any{"amount_cents": 400_000}, unprocessed); r["code"] != overApproved || obj(r["params"])["room"] != "3.000" {
		t.Fatalf("le tranche non superano il budget approvato: %v", r)
	}
	if tr := admin.do("POST", tranches, map[string]any{"amount_cents": 300_000, "note": "Saldo"}, http.StatusCreated); tr["unlocked_cents"] != float64(1_000_000) || len(list(tr["tranches"])) != 3 {
		t.Fatalf("chi amministra l'organizzazione sblocca: %v", tr)
	}
	if r := admin.do("POST", tranches, map[string]any{"amount_cents": 1}, unprocessed); r["code"] != overApproved {
		t.Fatalf("nemmeno chi amministra sblocca oltre il budget approvato: %v", r)
	}
	quota(coord, 1, 500_000, http.StatusOK)
	// La panoramica del progetto porta lo sbloccato accanto al budget approvato.
	if b := obj(obj(admin.do("GET", "/api/v1/projects/"+pk+"/overview", nil, http.StatusOK)["numbers"])["budget"]); b["approved_cents"] != float64(1_000_000) || b["unlocked_cents"] != float64(1_000_000) {
		t.Fatalf("la panoramica porta lo sbloccato: %v", b)
	}
	var audited int
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action = 'projects.tranche' and entity_id::text = $2`, e.tenID, pid).Scan(&audited); err != nil || audited != 3 {
		t.Fatalf("ogni tranche resta nell'audit: %d %v", audited, err)
	}

	// --- Il modello non riaccende la scelta che l'organizzazione ha spento ----------------------------------
	choice(false)
	if b := obj(obj(admin.do("GET", "/api/v1/projects/"+pk+"/overview", nil, http.StatusOK)["numbers"])["budget"]); b["unlocked_cents"] != nil {
		t.Fatalf("spenta, la panoramica non parla di sbloccato: %v", b)
	}
	e.riapplica()
	if st := admin.do("GET", settings, nil, http.StatusOK); st["budget_tranches"] != false {
		t.Fatalf("riapplicare il modello non riaccende il budget a tranche: %v", st["budget_tranches"])
	}
	// Finché nessuno ha scelto, salvare le altre impostazioni dei progetti non vale come scelta: il modello la accende.
	if _, err := d.Owner.Exec(ctx, `update project_settings set budget_tranches = null where tenant_id = $1`, e.tenID); err != nil {
		t.Fatal(err)
	}
	admin.do("PUT", settings, map[string]any{"tolerance_days": 12, "budget_tranches": false}, http.StatusOK)
	e.riapplica()
	if st := admin.do("GET", settings, nil, http.StatusOK); st["budget_tranches"] != true || st["tolerance_days"] != float64(12) {
		t.Fatalf("mai scelta, il modello accende il budget a tranche: %v", st)
	}
}
