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

// Le migrazioni dei codici inglesi di demand, progetti, cruscotti, indicatori, conoscenza, import e viste
// riscrivono le righe salvate con i codici di prima: dopo, il codice le ritrova con le chiavi nuove. Si
// riapplicano a righe scritte con i codici italiani, in una transazione annullata alla fine.
func TestEnglishCodesMigrations(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "ec-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Codici inglesi", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}})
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

	ids := seedItalianCodes(ctx, t, tx, ten.TenantID)
	for _, name := range []string{"0480_english_condition_values.sql", "0481_english_codes_demand_project.sql",
		"0482_english_codes_portfolio_reports.sql", "0483_english_codes_demand_work_knowledge.sql"} {
		body, err := migrations.FS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	var filter string
	if err := tx.QueryRow(ctx, `select filter from webhooks where tenant_id = $1`, ten.TenantID).Scan(&filter); err != nil {
		t.Fatal(err)
	}
	if want := `budget_status: draft,submitted application.exposure: exposed role.project_pmo: presente driver: interna`; filter != want {
		t.Fatalf("filtro:\n%s\n%s", filter, want)
	}
	f := engine.Facts{}
	f.Set("budget_status", demand.BudgetSubmitted)
	f.Set("application.exposure", "exposed")
	f.Set("role.project_pmo", "Sara")
	f.Set("driver", "interna")
	if !engine.MustCondition(filter).Eval(f) {
		t.Fatalf("la condizione riscritta non vale sui fatti con i valori nuovi: %s", filter)
	}

	checks := []struct {
		q    string
		arg  string
		want string
	}{
		{`select model || '/' || key from setup_applied_models where tenant_id = $1 and kind = 'model' and key like 'demand%'`, "", "demand_project/demand_project"},
		{`select data_key from type_data_locks where tenant_id = $1 and data_key like 'period%'`, "", "period"},
		{`select key from stakeholder_roles where tenant_id = $1 and id = $2::uuid`, ids[0], "project_pmo"},
		{`select key from kb_templates where tenant_id = $1 and id = $2::uuid`, ids[1], "minutes"},
		{`select name || ':' || (layout -> 0 ->> 'key') || ',' || (layout -> 1 ->> 'key') from dashboards where tenant_id = $1 and id = $2::uuid`, ids[2], "portfolio:rag,budget"},
		{`select (numerator ->> 'measure') || ':' || (select string_agg(k, ',' order by k) from jsonb_object_keys(numerator -> 'params') k)
		   from indicators where tenant_id = $1 and id = $2::uuid`, ids[3], "applications:days,review_type,with_review"},
		{`select page from views where tenant_id = $1 and id = $2::uuid`, ids[4], "requests"},
	}
	for _, c := range checks {
		args := []any{ten.TenantID}
		if c.arg != "" {
			args = append(args, c.arg)
		}
		var got string
		if err := tx.QueryRow(ctx, c.q, args...).Scan(&got); err != nil {
			t.Fatalf("%s: %v", c.q, err)
		}
		if got != c.want {
			t.Fatalf("%s:\n%s\n%s", c.q, got, c.want)
		}
	}
}

// seedItalianCodes scrive righe con i codici di prima e restituisce gli id di ruolo, modello di pagina,
// cruscotto, indicatore e vista.
func seedItalianCodes(ctx context.Context, t *testing.T, tx pgx.Tx, tenantID string) []string {
	t.Helper()
	const filter = `budget_status: bozza,inviato application.exposure: esposta role.pmo_progetto: presente driver: interna`
	if _, err := tx.Exec(ctx, `insert into webhooks (tenant_id, url, secret_enc, events, filter) values ($1, 'https://esempio.test', '\x00', '{created}', $2)`,
		tenantID, filter); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `insert into setup_applied_models (tenant_id, model, kind, key) values ($1, 'demand_progetto', 'model', 'demand_progetto')`,
		tenantID); err != nil {
		t.Fatal(err)
	}
	var typeID string
	if err := tx.QueryRow(ctx, `select id::text from element_types where tenant_id = $1 and key = $2`, tenantID, demand.TypeKey).Scan(&typeID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `delete from type_data_locks where tenant_id = $1 and type_id = $2`, tenantID, typeID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `insert into type_data_locks (tenant_id, type_id, data_key, editable_until) values ($1, $2, 'periodo', 'Triage')`,
		tenantID, typeID); err != nil {
		t.Fatal(err)
	}
	inserts := []string{
		`insert into stakeholder_roles (tenant_id, key, name) values ($1, 'pmo_progetto', 'PMO di progetto') returning id::text`,
		`insert into kb_templates (tenant_id, key, name) values ($1, 'verbale', 'Verbale') returning id::text`,
		`insert into dashboards (tenant_id, name, owner_id, layout)
		   values ($1, 'portafoglio', (select id from members where tenant_id = $1 limit 1),
		           '[{"key": "semafori", "visible": true}, {"key": "budget", "visible": false}]') returning id::text`,
		`insert into indicators (tenant_id, key, name, aggregate, period, unit, numerator)
		   values ($1, 'app_valutate', 'Applicazioni valutate', 'count', 'now', 'count',
		           '{"measure": "applicazioni", "params": {"con_valutazione": true, "review_type": "security_review", "giorni": 365}}') returning id::text`,
		`insert into views (tenant_id, kind, name, page) values ($1, 'list', 'Le mie richieste', 'richieste') returning id::text`,
	}
	ids := make([]string, 0, len(inserts))
	for _, q := range inserts {
		var id string
		if err := tx.QueryRow(ctx, q, tenantID).Scan(&id); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		ids = append(ids, id)
	}
	return ids
}
