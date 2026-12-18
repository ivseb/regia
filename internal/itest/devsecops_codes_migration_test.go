//go:build devtools

package itest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/tenant"
	"regia/migrations"
)

// La migrazione dei codici inglesi di DevSecOps riscrive le chiavi delle classi della politica della
// pipeline, la classe ricordata dalle pull request di adozione e i valori del fatto pipeline_adherence
// nelle condizioni salvate. Si riapplica il testo della migrazione a righe scritte con i codici di prima,
// in una transazione annullata alla fine.
func TestDevsecopsCodesMigration(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "dso-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Codici DevSecOps", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	body, err := migrations.FS.ReadFile("0460_english_codes_devsecops.sql")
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

	const def = `{"format": "regia.pipeline-policy/v1", "controls": [{"key": "test", "name": "Test"}],
		"classes": [{"key": "funzione_critica", "name": "Funzione critica DORA", "modes": {"test": "block"}},
		            {"key": "criticita_alta", "name": "Criticità alta", "modes": {"test": "warn"}},
		            {"key": "dati", "name": "Dati personali", "modes": {"test": "warn"}}],
		"fallback": {"key": "altre", "name": "Tutte le altre", "modes": {"test": "off"}}}`
	if _, err := tx.Exec(ctx, `insert into pipeline_policy_versions (tenant_id, version, definition) values ($1, 1, $2::jsonb)`, ten.TenantID, def); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `insert into pipeline_adoptions (tenant_id, repository, base_branch, branch, pr_number, pr_url, title, policy_version, class_key)
		values ($1, 'org/ordini', 'main', 'regia/pipeline', 1, 'https://esempio.test/1', 'Pipeline', 1, 'funzione_critica'),
		       ($1, 'org/catalogo', 'main', 'regia/pipeline', 2, 'https://esempio.test/2', 'Pipeline', 1, 'dati')`, ten.TenantID); err != nil {
		t.Fatal(err)
	}
	const filter = `-pipeline_adherence: parziale, fuori_politica oppure pipeline_adherence: non_in_pipeline missing_controls: >0`
	if _, err := tx.Exec(ctx, `insert into webhooks (tenant_id, url, secret_enc, events, filter) values ($1, 'https://esempio.test', '\x00', '{created}', $2)`,
		ten.TenantID, filter); err != nil {
		t.Fatal(err)
	}

	if _, err := tx.Exec(ctx, string(body)); err != nil {
		t.Fatalf("migrazione: %v", err)
	}

	var keys string
	if err := tx.QueryRow(ctx, `select string_agg(c ->> 'key', ',' order by n) || '|' || (definition #>> '{fallback,key}')
		from pipeline_policy_versions, jsonb_array_elements(definition -> 'classes') with ordinality t(c, n)
		where tenant_id = $1 group by definition`, ten.TenantID).Scan(&keys); err != nil {
		t.Fatal(err)
	}
	if keys != "critical_function,high_criticality,dati|others" {
		t.Fatalf("chiavi delle classi: %s", keys)
	}
	var adopted string
	if err := tx.QueryRow(ctx, `select string_agg(class_key, ',' order by pr_number) from pipeline_adoptions where tenant_id = $1`, ten.TenantID).Scan(&adopted); err != nil {
		t.Fatal(err)
	}
	if adopted != "critical_function,dati" {
		t.Fatalf("classi delle adozioni: %s", adopted)
	}

	var got string
	if err := tx.QueryRow(ctx, `select filter from webhooks where tenant_id = $1`, ten.TenantID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := `-pipeline_adherence: partial, out_of_policy oppure pipeline_adherence: not_on_pipeline missing_controls: >0`; got != want {
		t.Fatalf("filtro:\n%s\n%s", got, want)
	}
	f := engine.Facts{}
	f.Set("pipeline_adherence", devsecops.StNone)
	f.Set("missing_controls", 2)
	if !engine.MustCondition(got).Eval(f) {
		t.Fatalf("la condizione riscritta non vale sul valore nuovo del fatto: %s", got)
	}
}
