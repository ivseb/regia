//go:build devtools

package itest

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"regia/internal/modules/reorg"
)

// reorgSetup: reparti Pagamenti e Sinistri, il team Mobile sotto Pagamenti con una story, Mario editor su
// Pagamenti e Laura editor su Sinistri.
func reorgSetup(t *testing.T) (e *tracEnv, payments, claims, mobile, key string, mario, laura *user) {
	t.Helper()
	e = newTracEnv(t)
	unit := func(name string) string {
		return e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department"}, http.StatusCreated)["id"].(string)
	}
	payments, claims = unit("Reparto pagamenti"), unit("Reparto sinistri")
	space, key := teamStory(t, e, "Mobile", payments, "Pagamento con il telefono")
	mobile = teamOf(t, e, space)
	editor := func(name, unitID string) *user {
		u := unitMember(t, e, name)
		if _, err := testDB.Owner.Exec(context.Background(), `insert into role_assignments (tenant_id, role_id, member_id, unit_id)
			select m.tenant_id, r.id, m.id, $2 from members m join roles r on r.tenant_id = m.tenant_id and r.key = 'editor'
			where m.id = $1`, u.member, unitID); err != nil {
			t.Fatal(err)
		}
		return u
	}
	return e, payments, claims, mobile, key, editor("mario", payments), editor("laura", claims)
}

// Il team Mobile passa da Pagamenti a Sinistri con una riorganizzazione preparata in bozza: l'anteprima
// dice chi guadagna e chi perde; fino alla data non cambia niente; alla data il lavoro di Mobile passa nel
// perimetro di Sinistri. Un ciclo o la chiusura di un'unità con unità sotto si fermano già nell'anteprima.
func TestReorgDraftPreviewApply(t *testing.T) {
	e, payments, claims, mobile, key, mario, laura := reorgSetup(t)
	ctx := context.Background()
	tomorrow := time.Now().AddDate(0, 0, 1).Format(time.DateOnly)
	body := map[string]any{"title": "Mobile ai sinistri", "effective_on": tomorrow,
		"moves": []map[string]any{{"unit_id": mobile, "new_parent_id": claims}}}
	mario.do("POST", "/api/v1/org/reorgs", body, http.StatusForbidden)
	id := e.admin.do("POST", "/api/v1/org/reorgs", body, http.StatusCreated)["id"].(string)

	prev := e.admin.do("GET", "/api/v1/org/reorgs/"+id+"/preview", nil, http.StatusOK)
	change := func(name string) map[string]any {
		for _, p := range prev["people"].([]any) {
			if p := p.(map[string]any); p["name"] == name {
				return p
			}
		}
		t.Fatalf("%s manca nell'anteprima: %v", name, prev["people"])
		return nil
	}
	has := func(list any, unit string) bool { return slices.Contains(list.([]any), any(unit)) }
	if m := change("mario"); !has(m["loses_read"], "Mobile") || !has(m["loses_write"], "Mobile") || len(m["gains_read"].([]any)) > 0 {
		t.Fatalf("anteprima per Mario: %v", m)
	}
	if l := change("laura"); !has(l["gains_read"], "Mobile") || !has(l["gains_write"], "Mobile") {
		t.Fatalf("anteprima per Laura: %v", l)
	}
	if prev["elements"].(float64) < 1 {
		t.Fatalf("l'anteprima non conta gli oggetti di Mobile: %v", prev)
	}

	if st := e.admin.do("POST", "/api/v1/org/reorgs/"+id+"/schedule", nil, http.StatusOK)["status"]; st != "scheduled" {
		t.Fatalf("programmata con data futura: %v", st)
	}
	e.admin.do("PUT", "/api/v1/org/reorgs/"+id, body, http.StatusUnprocessableEntity)
	mario.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	laura.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)

	if _, err := testDB.Owner.Exec(ctx, `update org_reorgs set effective_on = current_date where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if n, err := reorg.ApplyDue(ctx, testDB); err != nil || n < 1 {
		t.Fatalf("giro periodico: %d %v", n, err)
	}
	mario.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	laura.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	var applied int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action = 'org.reorg.apply' and entity_id = $2`,
		e.tenantID, id).Scan(&applied); err != nil || applied != 1 {
		t.Fatalf("registro dell'applicazione: %d %v", applied, err)
	}

	bad := func(moves []map[string]any, want string) {
		t.Helper()
		id := e.admin.do("POST", "/api/v1/org/reorgs", map[string]any{"title": "Prova", "effective_on": tomorrow, "moves": moves}, http.StatusCreated)["id"].(string)
		if got := errCode(t, e.admin, "GET", "/api/v1/org/reorgs/"+id+"/preview", nil, http.StatusUnprocessableEntity); got != want {
			t.Fatalf("anteprima: %s, atteso %s", got, want)
		}
		e.admin.do("POST", "/api/v1/org/reorgs/"+id+"/cancel", nil, http.StatusNoContent)
	}
	bad([]map[string]any{{"unit_id": claims, "new_parent_id": mobile}}, "validation.reorg.cycle")
	bad([]map[string]any{{"unit_id": claims, "close": true}}, "validation.reorg.close_children")
	_ = payments
}

// «Chi poteva vedere la story in quella data?» si risponde dalla storia: prima della riorganizzazione
// Mario per l'incarico su Pagamenti, dopo Laura per quello su Sinistri.
func TestWhoCouldSeeAtDate(t *testing.T) {
	e, _, claims, mobile, key, mario, laura := reorgSetup(t)
	ctx := context.Background()
	for _, q := range []string{
		`update role_assignments set valid_from = now() - interval '10 days' where tenant_id = $1`,
		`update org_units set created_at = now() - interval '10 days' where tenant_id = $1`,
		`update elements set created_at = now() - interval '10 days' where tenant_id = $1`,
	} {
		if _, err := testDB.Owner.Exec(ctx, q, e.tenantID); err != nil {
			t.Fatal(err)
		}
	}
	id := e.admin.do("POST", "/api/v1/org/reorgs", map[string]any{"title": "Mobile ai sinistri", "effective_on": time.Now().Format(time.DateOnly),
		"moves": []map[string]any{{"unit_id": mobile, "new_parent_id": claims}}}, http.StatusCreated)["id"].(string)
	if st := e.admin.do("POST", "/api/v1/org/reorgs/"+id+"/schedule", nil, http.StatusOK)["status"]; st != "applied" {
		t.Fatalf("con la data di oggi si applica subito: %v", st)
	}
	if _, err := testDB.Owner.Exec(ctx, `update org_unit_history set valid_to = now() - interval '2 days' where tenant_id = $1`, e.tenantID); err != nil {
		t.Fatal(err)
	}
	viewers := func(day string) map[string]string {
		out := map[string]string{}
		res := e.admin.do("GET", "/api/v1/elements/"+key+"/viewers-at?at="+day, nil, http.StatusOK)
		for _, v := range res["viewers"].([]any) {
			v := v.(map[string]any)
			r := v["reasons"].([]any)[0].(map[string]any)
			unit, _ := r["unit"].(string)
			out[v["name"].(string)] = r["kind"].(string) + " " + unit
		}
		return out
	}
	before := viewers(time.Now().AddDate(0, 0, -5).Format(time.DateOnly))
	if before["mario"] != "assignment Reparto pagamenti" || before["laura"] != "" {
		t.Fatalf("cinque giorni fa: %v", before)
	}
	now := viewers(time.Now().Format(time.DateOnly))
	if now["laura"] != "assignment Reparto sinistri" || now["mario"] != "" {
		t.Fatalf("oggi: %v", now)
	}
	mario.do("GET", "/api/v1/elements/"+key+"/viewers-at?at="+time.Now().Format(time.DateOnly), nil, http.StatusForbidden)
	_ = laura
}
