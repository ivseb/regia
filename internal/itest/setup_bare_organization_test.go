//go:build devtools

package itest

import (
	"context"
	"slices"
	"strings"
	"testing"

	"regia/internal/api"
	"regia/internal/platform/secretbox"
)

func newBareEnv(t *testing.T) *adminEnv {
	t.Helper()
	return newAdminEnvWith(t, secretbox.Random(), api.BaseProvisioners())
}

// textRows legge una colonna di testo dell'organizzazione, in ordine; $1 è l'organizzazione.
func textRows(t *testing.T, tenantID, query string) []string {
	t.Helper()
	rows, err := needDB(t).Owner.Query(context.Background(), query, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	slices.Sort(out)
	return out
}

// structureQueries dicono quale struttura ha un'organizzazione: chi decide, chi valuta, chi segue e con quali regole.
var structureQueries = map[string]string{
	"groups":       `select name from groups where tenant_id=$1 and system_kind is null`,
	"units":        `select name from org_units where tenant_id=$1 and kind <> 'company'`,
	"opinions":     `select key from advice_areas where tenant_id=$1 and needed`,
	"bodies":       `select kind || ' ' || name from governance_bodies where tenant_id=$1`,
	"review types": `select key from review_types where tenant_id=$1`,
	"group rules": `select p.key || ' ' || (r->>'key') || ' ' || (a->>'role') || ' ' || (a->>'group') from process_definitions p
 join process_versions v on v.tenant_id=p.tenant_id and v.process_id=p.id and v.status='published',
 jsonb_array_elements(v.definition->'rules') r, jsonb_array_elements(r->'actions') a where p.tenant_id=$1 and a->>'group' <> ''`,
	"committee signatures": `select stage || ' ' || a::text from approval_policies, jsonb_path_query(rules, '$.rules[*].steps[*].approvers[*] ? (@.body != "" || @.role == "pmo" || @.role == "risk_committee")') a where tenant_id=$1`,
}

func structureOf(t *testing.T, tenantID string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for name, query := range structureQueries {
		out[name] = textRows(t, tenantID, query)
	}
	return out
}

// Un'organizzazione creata dall'interfaccia non ha gruppi, uffici, comitati né firme di chi non esiste, e resta così
// partendo da vuoto, per chi lavora da solo e per chi sceglie richieste e progetti in modo semplice.
func TestOrganizationIsBornWithoutStructure(t *testing.T) {
	for _, choice := range []string{"empty", "team", "standard"} {
		t.Run(choice, func(t *testing.T) {
			a := newBareEnv(t)
			assertNone := func(when string) {
				t.Helper()
				for name, got := range structureOf(t, a.ten.TenantID) {
					if name == "units" {
						got = slices.DeleteFunc(got, func(s string) bool { return s == "Home lab" })
					}
					if len(got) > 0 {
						t.Errorf("%s: %s già presenti: %v", when, name, got)
					}
				}
			}
			assertNone("alla nascita")
			a.admin.do("POST", startPath, map[string]any{"choice": choice}, 201)
			assertNone("dopo la scelta")
		})
	}
}

// Chi sceglie un modo di lavorare con controlli trova la stessa struttura di un'organizzazione nata completa, e la vede
// nell'anteprima prima di confermare.
func TestChosenModelBringsTheStructure(t *testing.T) {
	bare, full := newBareEnv(t), newAdminEnvWith(t, secretbox.Random(), api.Provisioners())
	body := map[string]any{"choice": "regulated", "finance": true}
	bare.admin.do("GET", startPath+"?choice=regulated&finance=true", nil, 200)
	if got := structureOf(t, bare.ten.TenantID)["groups"]; len(got) > 0 {
		t.Fatalf("l'anteprima ha scritto: %v", got)
	}
	bare.admin.do("POST", startPath, body, 201)
	full.admin.do("POST", startPath, body, 201)
	want := structureOf(t, full.ten.TenantID)
	for name, got := range structureOf(t, bare.ten.TenantID) {
		if name == "units" { // chi dà i pareri lo dice l'organizzazione: nessun ufficio nasce da sé
			if len(got) > 0 {
				t.Errorf("reparti creati senza chiederlo: %v", got)
			}
			continue
		}
		if len(got) == 0 || !slices.Equal(got, want[name]) {
			t.Errorf("%s:\n avuti  %s\n attesi %s", name, strings.Join(got, "; "), strings.Join(want[name], "; "))
		}
	}
	// Le sedute le pubblica chi gestisce l'organo: un'organizzazione appena preparata non ne ha.
	if got := textRows(t, bare.ten.TenantID, `select title || ' ' || scheduled_at::text from meetings where tenant_id=$1`); len(got) > 0 {
		t.Errorf("sedute create senza chiederlo: %v", got)
	}
	if again := bare.admin.do("POST", startPath, body, 201); again["new"] != float64(0) {
		t.Fatalf("la seconda volta crea ancora: %v", again["new"])
	}
}

// Chi parte in modo semplice e poi vuole i controlli trova comitati, uffici e firme, anche sulla verifica del budget.
func TestControlsAddedLaterBringTheStructure(t *testing.T) {
	a := newBareEnv(t)
	a.admin.do("POST", startPath, map[string]any{"choice": "standard"}, 201)
	a.admin.do("POST", startPath, map[string]any{"choice": "regulated"}, 201)
	got := structureOf(t, a.ten.TenantID)
	for _, name := range []string{"groups", "opinions", "bodies", "review types", "group rules"} {
		if len(got[name]) == 0 {
			t.Errorf("manca: %s", name)
		}
	}
	for _, stage := range []string{"Verifica del budget", "In autorizzazione", "@budget"} {
		if !slices.ContainsFunc(got["committee signatures"], func(s string) bool { return strings.HasPrefix(s, stage+" ") }) {
			t.Errorf("nessun comitato firma «%s»: %v", stage, got["committee signatures"])
		}
	}
}

// Un modello applicato dopo non rimette ciò che l'organizzazione ha tolto o cambiato.
func TestStructureKeepsWhatTheOrganizationChanged(t *testing.T) {
	a := newAdminEnvWith(t, secretbox.Random(), api.Provisioners())
	d, ctx := needDB(t), context.Background()
	p := a.admin.do("GET", "/api/v1/processes/demand_standard", nil, 200)
	def := p["current"].(map[string]any)
	def["rules"] = slices.DeleteFunc(def["rules"].([]any), func(r any) bool { return r.(map[string]any)["key"] == "pmo" })
	a.admin.do("PUT", "/api/v1/processes/demand_standard/draft", map[string]any{"definition": def, "notes": "Senza PMO"}, 200)
	a.admin.do("POST", "/api/v1/processes/demand_standard/publish", map[string]any{"notes": "Senza PMO"}, 200)
	if _, err := d.Owner.Exec(ctx, `update approval_policies set version = 2, rules = '{"rules":[{"when":{},"steps":[{"approvers":[{"role":"sponsor"}]}]}]}' where tenant_id=$1 and stage='@budget'`, a.ten.TenantID); err != nil {
		t.Fatal(err)
	}
	a.admin.do("POST", "/api/v1/setup/models/lean_demand", nil, 201)
	got := structureOf(t, a.ten.TenantID)
	if slices.ContainsFunc(got["group rules"], func(s string) bool { return strings.HasPrefix(s, "demand_standard pmo") }) {
		t.Errorf("la regola tolta è tornata: %v", got["group rules"])
	}
	if slices.ContainsFunc(got["committee signatures"], func(s string) bool { return strings.HasPrefix(s, "@budget ") }) {
		t.Errorf("le firme del budget sono tornate: %v", got["committee signatures"])
	}
}
