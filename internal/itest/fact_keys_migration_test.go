//go:build devtools

package itest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/platform/tenant"
	"regia/migrations"
)

// La migrazione delle chiavi inglesi dei fatti riscrive le condizioni salvate con le chiavi italiane:
// dopo, le condizioni valgono sui fatti che il codice imposta con le chiavi nuove. Si riapplica il testo
// della migrazione a righe scritte con le chiavi di prima, in una transazione annullata alla fine.
func TestFactKeysMigration(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "fk-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Chiavi dei fatti", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	body, err := migrations.FS.ReadFile("0455_english_fact_keys.sql")
	if err != nil {
		t.Fatal(err)
	}
	// Una sessione propria: le funzioni in pg_temp restano fino alla sua chiusura.
	conn, err := pgx.Connect(ctx, testPG.OwnerURL())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	const filter = `stima_max: >50000 -stato: Bozza ruolo.sponsor: presente costo: <= {budget_approvato} importo.valuta: EUR`
	if _, err := tx.Exec(ctx, `insert into webhooks (tenant_id, url, secret_enc, events, filter) values ($1, 'https://esempio.test', '\x00', '{created}', $2)`,
		ten.TenantID, filter); err != nil {
		t.Fatal(err)
	}
	var typeID string
	if err := tx.QueryRow(ctx, `select id::text from element_types where tenant_id = $1 and key = $2`, ten.TenantID, demand.TypeKey).Scan(&typeID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `delete from type_data_locks where tenant_id = $1 and type_id = $2`, ten.TenantID, typeID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `insert into type_data_locks (tenant_id, type_id, data_key, editable_until) values ($1, $2, 'stima_max', 'Triage'), ($1, $2, 'driver', 'Triage')`,
		ten.TenantID, typeID); err != nil {
		t.Fatal(err)
	}
	// Un processo pubblicato con un controllo, una regola e un modello di testo scritti con le chiavi di prima.
	var versionID string
	if err := tx.QueryRow(ctx, `select v.id::text from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
		where v.tenant_id = $1 and v.definition ? 'gates' order by v.created_at limit 1`, ten.TenantID).Scan(&versionID); err != nil {
		t.Fatal(err)
	}
	def := `{"gates": [{"key": "x", "name": "X", "condition": "-impatti_da_stimare: >0 prima.importo: <15"}],
		"rules": [{"key": "r", "on": "change:stima_max", "when": "obbligatoria: sì", "actions": [{"kind": "comment", "when": "unita: presente",
		  "params": {"text": "{{titolo}}: {{stima_max}} (prima {{prima.importo}} {{importo.valuta}}, {{prima.titolo}}), {{ruolo.sponsor}}, {{campo.priorita}}"}}]}],
		"questionnaire": {"sections": [{"key": "s", "visible_when": "criticita: alta tipo: business_request",
		  "questions": [{"key": "criticita", "prefill": "criticita", "visible_when": "funzione_critica: sì"}]}]}}`
	if _, err := tx.Exec(ctx, `alter table process_versions disable trigger process_versions_immutable`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `update process_versions set definition = $2::jsonb where tenant_id = $1 and id = $3`, ten.TenantID, def, versionID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `alter table process_versions enable trigger process_versions_immutable`); err != nil {
		t.Fatal(err)
	}

	if _, err := tx.Exec(ctx, string(body)); err != nil {
		t.Fatalf("migrazione: %v", err)
	}

	var got string
	if err := tx.QueryRow(ctx, `select filter from webhooks where tenant_id = $1`, ten.TenantID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := `estimate_max: >50000 -state: Bozza role.sponsor: presente cost: <= {approved_budget} amount.currency: EUR`; got != want {
		t.Fatalf("filtro:\n%s\n%s", got, want)
	}
	f := engine.Facts{}
	f.Set("estimate_max", 60000)
	f.Set("state", "Triage")
	f.Set("role.sponsor", "Sara")
	f.Set("cost", 100)
	f.Set("approved_budget", 200)
	f.Set("amount.currency", "EUR")
	if !engine.MustCondition(got).Eval(f) {
		t.Fatalf("la condizione riscritta non vale sui fatti con le chiavi nuove: %s", got)
	}

	var locks []string
	rows, err := tx.Query(ctx, `select data_key from type_data_locks where tenant_id = $1 and type_id = $2 order by data_key`, ten.TenantID, typeID)
	if err != nil {
		t.Fatal(err)
	}
	if locks, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		t.Fatal(err)
	}
	if strings.Join(locks, ",") != "driver,estimate_max" {
		t.Fatalf("blocchi: %v", locks)
	}

	checks := map[string]string{
		`definition #>> '{gates,0,condition}'`:                                 "-impacts_to_estimate: >0 before.amount: <15",
		`definition #>> '{rules,0,on}'`:                                        "change:estimate_max",
		`definition #>> '{rules,0,when}'`:                                      "mandatory: sì",
		`definition #>> '{rules,0,actions,0,when}'`:                            "unit: presente",
		`definition #>> '{rules,0,actions,0,params,text}'`:                     "{{titolo}}: {{estimate_max}} (prima {{before.amount}} {{amount.currency}}, {{before.title}}), {{role.sponsor}}, {{campo.priorita}}",
		`definition #>> '{questionnaire,sections,0,visible_when}'`:             "criticita: alta type: business_request",
		`definition #>> '{questionnaire,sections,0,questions,0,visible_when}'`: "critical_function: sì",
		`definition #>> '{questionnaire,sections,0,questions,0,prefill}'`:      "criticality",
		`definition #>> '{questionnaire,sections,0,questions,0,key}'`:          "criticita",
	}
	for expr, want := range checks {
		var v string
		if err := tx.QueryRow(ctx, `select `+expr+` from process_versions where tenant_id = $1 and id = $2`, ten.TenantID, versionID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		if v != want {
			t.Errorf("%s = %q, atteso %q", expr, v, want)
		}
	}
	for _, src := range []string{"-impacts_to_estimate: >0 before.amount: <15", "mandatory: sì", "unit: presente"} {
		if _, err := engine.ParseCondition(src); err != nil {
			t.Errorf("%s: %v", src, err)
		}
	}
}
