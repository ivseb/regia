//go:build devtools

package itest

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/platform/tenant"
	"regia/migrations"
)

// La migrazione dei codici inglesi del nucleo riscrive le definizioni dei processi salvate con i codici
// italiani: significati delle fasi, fasi indicate per significato o categoria, chiavi dei cancelli del
// budget. Si riapplica il testo della migrazione a una versione scritta con i codici di prima, in una
// transazione annullata alla fine.
func TestEngineCodesMigration(t *testing.T) {
	def := `{"phases": [{"name": "Approvata", "meaning": "approvata"}, {"name": "In corso", "meaning": "esecuzione"}, {"name": "Altro"}],
		"gates": [{"key": "budget_approvato", "name": "B"}, {"key": "budget_avvio", "name": "A"}, {"key": "descrizione", "name": "D"}],
		"transitions": [{"from": ["Approvata"], "to": "In corso", "gates": ["budget_approvato", "descrizione"]}],
		"rules": [{"key": "r1", "on": "linked:enter:significato:esecuzione", "actions": [{"kind": "set_linked_phase", "params": {"phase": "significato:chiusura"}}]},
		  {"key": "r2", "on": "linked:enter:categoria:done", "actions": [{"kind": "set_linked_phase", "params": {"phase": "Chiusa"}}]}]}`
	read := migrateVersion(t, "0500_english_engine_codes.sql", def)
	checks := map[string]string{
		`definition #>> '{phases,0,meaning}'`:               engine.MeaningApproved,
		`definition #>> '{phases,1,meaning}'`:               engine.MeaningExecution,
		`coalesce(definition #>> '{phases,2,meaning}', '')`: "",
		`definition #>> '{gates,0,key}'`:                    engine.BudgetGateKey,
		`definition #>> '{gates,1,key}'`:                    "start_budget",
		`definition #>> '{gates,2,key}'`:                    "descrizione",
		`definition #>> '{transitions,0,gates}'`:            `["approved_budget", "descrizione"]`,
		`definition #>> '{rules,0,on}'`:                     "linked:enter:meaning:execution",
		`definition #>> '{rules,0,actions,0,params,phase}'`: "meaning:closure",
		`definition #>> '{rules,1,on}'`:                     "linked:enter:category:done",
		`definition #>> '{rules,1,actions,0,params,phase}'`: "Chiusa",
	}
	for expr, want := range checks {
		if v := read(expr); v != want {
			t.Errorf("%s = %q, atteso %q", expr, v, want)
		}
	}
	if _, err := engine.ParseRuleEvent("linked:enter:meaning:execution"); err != nil {
		t.Errorf("evento riscritto non valido: %v", err)
	}
}

// migrateVersion scrive la definizione di processo def, con i codici di prima, nella prima versione di un tenant
// nuovo e le riapplica la migrazione file, in una transazione annullata alla fine della prova. Restituisce la
// lettura di un'espressione SQL sulla versione riscritta.
func migrateVersion(t *testing.T, file, def string) func(expr string) string {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := "ec-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Codici del nucleo", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	body, err := migrations.FS.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, testPG.OwnerURL())
	if err != nil {
		t.Fatal(err)
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		tx.Rollback(ctx) //nolint:errcheck
		conn.Close(ctx)  //nolint:errcheck
	})
	var versionID string
	if err := tx.QueryRow(ctx, `select v.id::text from process_versions v where v.tenant_id = $1 order by v.created_at limit 1`,
		ten.TenantID).Scan(&versionID); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`alter table process_versions disable trigger process_versions_immutable`,
		`update process_versions set definition = $2::jsonb where tenant_id = $1 and id = $3`,
		`alter table process_versions enable trigger process_versions_immutable`} {
		args := []any{}
		if strings.HasPrefix(q, "update") {
			args = []any{ten.TenantID, def, versionID}
		}
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, string(body)); err != nil {
		t.Fatalf("migrazione %s: %v", file, err)
	}
	return func(expr string) string {
		var v string
		if err := tx.QueryRow(ctx, `select `+expr+` from process_versions where tenant_id = $1 and id = $2`, ten.TenantID, versionID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// Le regole a tempo salvate con le date di prima («at:scadenza», «at:inizio», «at:campo.<chiave>») puntano alle
// chiavi inglesi; quelle dei moduli restano.
func TestAutomationDateKeysMigration(t *testing.T) {
	def := `{"phases": [{"name": "Bozza"}], "rules": [{"key": "r1", "on": "at:scadenza:-30"}, {"key": "r2", "on": "at:inizio:0"},
		{"key": "r3", "on": "at:campo.fine_contratto:+7"}, {"key": "r4", "on": "at:evidenza.scadenza:0"}, {"key": "r5", "on": "every:week:1"}]}`
	read := migrateVersion(t, "0502_english_automation_date_keys.sql", def)
	for i, want := range []string{"at:due:-30", "at:start:0", "at:field.fine_contratto:+7", "at:evidenza.scadenza:0", "every:week:1"} {
		if v := read(fmt.Sprintf(`definition #>> '{rules,%d,on}'`, i)); v != want {
			t.Errorf("regola %d: %q, atteso %q", i, v, want)
		}
		if _, err := engine.ParseRuleEvent(want); err != nil {
			t.Errorf("evento %q non valido: %v", want, err)
		}
	}
}

// La migrazione dei modelli di avvio e delle misure degli indicatori riscrive le chiavi salvate prima:
// il modello applicato e i suoi organi, il tipo dell'organo del CAB ristretto, la misura con i parametri.
func TestSetupCodesMigration(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "sc-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Codici dell'avvio", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	body, err := migrations.FS.ReadFile("0501_english_setup_and_indicator_codes.sql")
	if err != nil {
		t.Fatal(err)
	}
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

	for _, q := range []string{
		`insert into setup_applied_models (tenant_id, model, kind, key) values ($1, 'sdlc_regolato', 'model', 'sdlc_regolato'),
			($1, 'sdlc_regolato', 'body', 'comitato_investimenti'), ($1, 'restore', 'process', 'demand_standard')`,
		`insert into governance_bodies (tenant_id, name, kind) values ($1, 'CAB ristretto', 'cab_emergenza')`,
		`insert into indicators (tenant_id, key, name, numerator, denominator, aggregate, unit, period) values
			($1, 'prova_vuln', 'Vuln', '{"measure": "vulnerabilita_aperte", "params": {"gravita": ["critical"]}}', null, 'count', 'count', 'now'),
			($1, 'prova_test', 'Test', '{"measure": "test_sicurezza_scaduti", "params": {}}', '{"measure": "test_sicurezza_scaduti", "params": {"richiedenti": true}}', 'ratio', 'percent', 'now')`,
	} {
		if _, err := tx.Exec(ctx, q, ten.TenantID); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := tx.Exec(ctx, string(body)); err != nil {
		t.Fatalf("migrazione: %v", err)
	}

	checks := map[string]string{
		`select string_agg(model || ':' || kind || ':' || key, ',' order by kind, key) from setup_applied_models where tenant_id = $1`:           "regulated_sdlc:body:investment_committee,regulated_sdlc:model:regulated_sdlc,restore:process:demand_standard",
		`select kind from governance_bodies where tenant_id = $1 and name = 'CAB ristretto'`:                                                     "cab_emergency",
		`select numerator::text from indicators where tenant_id = $1 and key = 'prova_vuln'`:                                                     `{"params": {"severity": ["critical"]}, "measure": "open_vulnerabilities"}`,
		`select numerator ->> 'measure' || ' / ' || (denominator -> 'params')::text from indicators where tenant_id = $1 and key = 'prova_test'`: `overdue_security_tests / {"requiring": true}`,
	}
	for q, want := range checks {
		var v string
		if err := tx.QueryRow(ctx, q, ten.TenantID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		if v != want {
			t.Errorf("%s = %q, atteso %q", q, v, want)
		}
	}
}
