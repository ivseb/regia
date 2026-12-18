//go:build devtools

package itest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/architecture"
	"regia/internal/modules/continuity"
	"regia/internal/modules/demand"
	"regia/internal/modules/grc"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/tenant"
	"regia/migrations"
)

// Le migrazioni dei codici inglesi di rischi, architettura, conformità e continuità riscrivono i
// dati salvati con i codici italiani del pacchetto di partenza e lasciano com'è ciò che l'organizzazione
// ha scelto. Si riapplicano due volte a righe riportate ai codici di prima, in una transazione annullata.
func TestEnglishCodesModulesMigration(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "ec-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Codici inglesi", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision,
			risk.Provision, grc.Provision, knowledge.Provision, continuity.Provision}})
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
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, append([]any{ten.TenantID}, args...)...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	// Righe con i codici di prima.
	exec(`update risk_matrices set score_bands = '[{"key":"basso","name":"Basso","max":4},{"key":"alto","name":"Alto","max":12},{"key":"mia","name":"Mia","max":25}]'
		where tenant_id = $1`)
	exec(`update incident_schemes set definition = '{"criteria":[{"key":"servizi_critici","name":"S","condition":"critical_services: >0","primary":true},
		{"key":"perdita_dati","name":"P","condition":"data_loss: riservatezza, integrità"}],
		"when":"criterion.servizi_critici: sì criterion.perdita_dati: sì",
		"stages":[{"key":"iniziale","name":"I","due":[{"from":"classified","hours":4}]},{"key":"intermedia","name":"M","due":[{"from":"stage:iniziale","hours":72}]}]}'
		where tenant_id = $1 and key = 'dora'`)
	exec(`delete from risk_settings where tenant_id = $1`)
	exec(`insert into risk_settings (tenant_id, register_columns) values ($1,
		'[{"key":"contratto.riferimento","label":"R"},{"key":"fornitore.nome","label":"N"},{"key":"mia.colonna","label":"M"}]')`)
	exec(`insert into grc_applicability_rules (tenant_id, id, key, name, framework_key, scope_kind, condition) values
		($1, gen_random_uuid(), 'gdpr_dati_personali', 'GDPR', 'gdpr', 'application', 'data_classification: personali, particolari, sanitari, finanziari, credenziali'),
		($1, gen_random_uuid(), 'mia_regola', 'Mia', 'gdpr', 'application', 'data_classification: personali')`)
	exec(`update relation_types set attrs_schema = jsonb_set(attrs_schema, '{fields}', (select jsonb_agg(case when f ->> 'key' = 'classification'
		then jsonb_set(f, '{values}', '["pubblici","interni","riservati","personali","particolari"]') else f end) from jsonb_array_elements(attrs_schema -> 'fields') f))
		where tenant_id = $1 and key = 'calls_api'`)
	var versionID string
	if err := tx.QueryRow(ctx, `select id::text from process_versions where tenant_id = $1 order by created_at limit 1`, ten.TenantID).Scan(&versionID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `alter table process_versions disable trigger process_versions_immutable`); err != nil {
		t.Fatal(err)
	}
	exec(`update process_versions set definition = jsonb_set(definition, '{rules}', '[{"key":"r","on":"at:evidenze.prossima_scadenza:-30","actions":[]}]')
		where tenant_id = $1 and id = $2::uuid`, versionID)
	if _, err := tx.Exec(ctx, `alter table process_versions enable trigger process_versions_immutable`); err != nil {
		t.Fatal(err)
	}
	const italianCfg = `replace(replace(replace(replace(config::text, '"economic"', '"economico"'), '"customers"', '"clienti"'), '"1d"', '"1g"'), '"1w"', '"1s"')::jsonb`
	exec(`update continuity_settings set config = ` + italianCfg + ` where tenant_id = $1`)
	exec(`update continuity_settings_versions set config = ` + italianCfg + ` where tenant_id = $1`)

	for range 2 {
		for _, f := range []string{"0521_english_codes_risk.sql", "0522_english_codes_architecture.sql", "0523_english_codes_grc.sql", "0524_english_codes_continuity.sql"} {
			body, err := migrations.FS.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, string(body)); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
		}
	}

	checks := map[string]string{
		`select string_agg(b ->> 'key', ',' order by n) from risk_matrices, jsonb_array_elements(score_bands) with ordinality t(b, n) where tenant_id = $1 group by id limit 1`:              "low,high,mia",
		`select string_agg(c ->> 'key', ',' order by n) from incident_schemes, jsonb_array_elements(definition -> 'criteria') with ordinality t(c, n) where tenant_id = $1 and key = 'dora'`: "critical_services,data_losses",
		`select definition #>> '{criteria,1,condition}' from incident_schemes where tenant_id = $1 and key = 'dora'`:                                                                         "data_loss: confidentiality, integrity",
		`select definition ->> 'when' from incident_schemes where tenant_id = $1 and key = 'dora'`:                                                                                           "criterion.critical_services: sì criterion.data_losses: sì",
		`select (definition #>> '{stages,1,key}') || ' ' || (definition #>> '{stages,1,due,0,from}') from incident_schemes where tenant_id = $1 and key = 'dora'`:                            "intermediate stage:initial",
		`select string_agg(c ->> 'key', ',' order by n) from risk_settings, jsonb_array_elements(register_columns) with ordinality t(c, n) where tenant_id = $1`:                             "contract.reference,provider.name,mia.colonna",
		`select string_agg(key || '=' || condition, ' | ' order by key) from grc_applicability_rules where tenant_id = $1 and key in ('gdpr_personal_data', 'mia_regola')`:                   "gdpr_personal_data=data_classification: personal, special, financial, credentials | mia_regola=data_classification: personali",
		`select (select string_agg(v, ',') from jsonb_array_elements_text(f -> 'values') v) from relation_types, jsonb_array_elements(attrs_schema -> 'fields') f
			where tenant_id = $1 and key = 'calls_api' and f ->> 'key' = 'classification'`: "public,internal,confidential,personal,special",
		`select string_agg(c ->> 'key', ',' order by n) from continuity_settings, jsonb_array_elements(config -> 'categories') with ordinality t(c, n) where tenant_id = $1`:        "economic,regulatory,reputational,customers",
		`select string_agg(h ->> 'key', ',' order by n) from continuity_settings_versions, jsonb_array_elements(config -> 'horizons') with ordinality t(h, n) where tenant_id = $1`: "1h,4h,1d,3d,1w",
	}
	for sql, want := range checks {
		var got string
		if err := tx.QueryRow(ctx, sql, ten.TenantID).Scan(&got); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		if got != want {
			t.Errorf("%s\n= %q, atteso %q", sql, got, want)
		}
	}
	var on string
	if err := tx.QueryRow(ctx, `select definition #>> '{rules,0,on}' from process_versions where tenant_id = $1 and id = $2::uuid`, ten.TenantID, versionID).Scan(&on); err != nil {
		t.Fatal(err)
	}
	if on != "at:evidence.next_expiry:-30" {
		t.Errorf("regola a data: %q", on)
	}
}
