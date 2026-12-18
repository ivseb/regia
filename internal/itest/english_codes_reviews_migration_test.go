//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/architecture"
	"regia/internal/modules/continuity"
	"regia/internal/modules/demand"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/reviews"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/tenant"
	"regia/migrations"
)

// Le migrazioni dei codici inglesi delle valutazioni, dei processi e del modello regolato riportano i dati
// scritti con i codici italiani dei pacchetti di partenza a quelli che il codice usa ora. Si parte da un
// tenant appena creato, si riportano alcune voci ai codici di prima e si riapplicano le migrazioni, due
// volte, in una transazione annullata: le voci tornano identiche a quelle dei pacchetti di adesso.
func TestEnglishCodesReviewsMigration(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "er-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Codici delle valutazioni", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, reviews.Provision, architecture.Provision, work.Provision,
			risk.Provision, knowledge.Provision, continuity.Provision}})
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
	str := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := tx.QueryRow(ctx, sql, append([]any{ten.TenantID}, args...)...).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	// back riporta ai codici di prima i valori stringa di un documento JSON (non i nomi delle proprietà).
	back := func(doc string, pairs [][2]string) string {
		for _, p := range pairs {
			doc = strings.ReplaceAll(doc, `"`+p[0]+`",`, `"`+p[1]+`",`)
			doc = strings.ReplaceAll(doc, `"`+p[0]+`"]`, `"`+p[1]+`"]`)
			doc = strings.ReplaceAll(doc, `"`+p[0]+`"}`, `"`+p[1]+`"}`)
		}
		return doc
	}
	sameJSON := func(what, got, want string) {
		t.Helper()
		var a, b any
		if err := json.Unmarshal([]byte(got), &a); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(want), &b); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("%s dopo la migrazione:\n%s\natteso:\n%s", what, got, want)
		}
	}
	for _, s := range []string{"process_versions_immutable", "questionnaire_templates_immutable"} {
		table := strings.TrimSuffix(s, "_immutable")
		if _, err := tx.Exec(ctx, "alter table "+table+" disable trigger "+s); err != nil {
			t.Fatal(err)
		}
	}

	// Il questionario della DPIA preliminare, il suo tipo e il team della sicurezza con le chiavi di prima.
	dpia := [][2]string{{"consent", "consenso"}, {"contract", "contratto"}, {"countries", "paesi"}, {"customers", "clienti"},
		{"data_subjects", "interessati"}, {"data_subjects: minors", "interessati: minori"}, {"employees", "dipendenti"},
		{"full_dpia", "dpia_completa"}, {"large_scale", "larga_scala"}, {"legal_basis", "base_giuridica"},
		{"legal_obligation", "obbligo_legale"}, {"legitimate_interest", "legittimo_interesse"}, {"measures", "misure"},
		{"minors", "minori"}, {"outside_eu", "extra_ue"}, {"outside_eu: sì", "extra_ue: sì"}, {"privacy_notice", "informativa"},
		{"processing", "trattamento"}, {"profiling", "profilazione"}, {"purpose", "finalita"}, {"purpose: presente", "finalita: presente"},
		{"register", "registro"}, {"retention", "conservazione"}, {"retention_months", "conservazione_mesi"},
		{"retention_months: >120", "conservazione_mesi: >120"}, {"special_data", "dati_particolari"},
		{"special_data: sì oppure profiling: sì oppure large_scale: sì", "dati_particolari: sì oppure profilazione: sì oppure larga_scala: sì"},
		{"suppliers", "fornitori"}, {"transfers", "trasferimenti"}}
	dpiaDef := str(`select definition::text from questionnaire_templates where tenant_id = $1 and key = 'preliminary_dpia'`)
	exec(`update questionnaire_templates set key = 'dpia_preliminare', definition = $2::jsonb where tenant_id = $1 and key = 'preliminary_dpia'`, back(dpiaDef, dpia))
	outcomes := str(`select outcomes::text from review_types where tenant_id = $1 and key = 'preliminary_dpia'`)
	exec(`update review_types set key = 'dpia_preliminare', template_key = 'dpia_preliminare', outcomes = $2::jsonb where tenant_id = $1 and key = 'preliminary_dpia'`,
		back(outcomes, [][2]string{{"favorable", "favorevole"}, {"favorable_with_directives", "favorevole_con_prescrizioni"}, {"unfavorable", "non_favorevole"}}))
	exec(`update review_teams set key = 'sicurezza' where tenant_id = $1 and key = 'security'`)
	// Un team dell'organizzazione con la chiave inglese già presa: la voce di partenza resta com'è.
	exec(`update review_teams set key = 'architetture' where tenant_id = $1 and key = 'architecture'`)
	exec(`insert into review_teams (tenant_id, id, key, name, group_id) select $1, gen_random_uuid(), 'architecture', 'Architettura nostra', group_id from review_teams where tenant_id = $1 and key = 'architetture'`)

	// Una DPIA aperta su una richiesta, con risposte e storia scritte con le chiavi e i valori di prima.
	space := str(`select id::text from spaces where tenant_id = $1 order by created_at limit 1`)
	newElement := func(typeKey string) string {
		return str(`insert into elements (tenant_id, space_id, type_id, number, title)
			select $1, $2, t.id, coalesce((select max(number) from elements where tenant_id = $1 and space_id = $2), 0) + 1, 'Prova'
			  from element_types t where t.tenant_id = $1 and t.key = $3 returning id::text`, space, typeKey)
	}
	request, review := newElement("business_request"), newElement("review")
	exec(`insert into ext_review (tenant_id, element_id, review_type_id, team_id, template_id, request_id, mandatory, stage, outcome, answers, opened_by_rule)
		select $1, $2, rt.id, rt.team_id, q.id, $3, true, 'concluded', 'non_favorevole',
		       '{"interessati": {"v": ["clienti", "minori"], "src": "manual"}, "finalita": {"v": "Profilo dei clienti", "src": "manual"}}', 'valutazione_privacy'
		  from review_types rt join questionnaire_templates q on q.tenant_id = rt.tenant_id and q.key = rt.template_key
		 where rt.tenant_id = $1 and rt.key = 'dpia_preliminare' limit 1`, review, request)
	exec(`insert into questionnaire_answers (tenant_id, review_id, question_key, value) values
		($1, $2, 'interessati', '["clienti", "minori"]'), ($1, $2, 'base_giuridica', '"contratto"'), ($1, $2, 'nota_libera', '"x"')`, review)
	exec(`insert into review_prescriptions (tenant_id, id, review_id, source, rule_key, text, category) values ($1, gen_random_uuid(), $2, 'rule', 'dpia_completa', 'Serve la DPIA', 'Privacy')`, review)

	// Processi: la prova di continuità e il rischio con le chiavi dei cancelli e delle regole di prima.
	procs := map[string][][2]string{
		"resilience_test_standard": {{"outcome", "esito"}, {"test_outcome", "esito_test"}},
		"risk_standard": {{"acceptance", "accettazione"}, {"acceptance_approved", "accettazione_approvata"}, {"acceptance_requested", "accettazione_richiesta"},
			{"committee", "comitato"}, {"inherent_assessment", "valutazione_inerente"}, {"plan", "piano"}, {"reassessment", "rivalutazione"}, {"residual", "residuo"},
			{"treatment: accept residual_score: presente", "treatment: accettare residual_score: presente"},
			{"treatment: mitigate, transfer, avoid treatment_plan: presente treatment_due: presente", "treatment: mitigare, trasferire, evitare treatment_plan: presente treatment_due: presente"}},
	}
	procDefs := map[string]string{}
	for key, pairs := range procs {
		procDefs[key] = str(`select v.definition::text from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
			where v.tenant_id = $1 and p.key = $2 and v.status = 'published'`, key)
		exec(`update process_versions v set definition = $3::jsonb from process_definitions p
			where p.tenant_id = v.tenant_id and p.id = v.process_id and v.tenant_id = $1 and p.key = $2 and v.status = 'published'`, key, back(procDefs[key], pairs))
	}

	// Il modello regolato: un campo del progetto con il valore su un elemento, una riga del piano
	// documentale con la sua condizione, un modello di piano e una classe di deroga.
	exec(`insert into field_defs (tenant_id, id, key, name, data_type) values ($1, gen_random_uuid(), 'dimensione_progetto', 'Dimensione', 'text'),
		($1, gen_random_uuid(), 'giorni_sviluppo', 'Giorni di sviluppo', 'integer'), ($1, gen_random_uuid(), 'giorni_test', 'Giorni di test', 'computed')`)
	exec(`update field_defs set settings = '{"formula": {"kind": "percent", "of": "giorni_sviluppo", "rate": 25}}' where tenant_id = $1 and key = 'giorni_test'`)
	exec(`update elements set fields = '{"dimensione_progetto": "Grande", "giorni_sviluppo": 10}' where tenant_id = $1 and id = $2`, request)
	exec(`insert into document_plan_rows (tenant_id, id, key, name, condition, phase_name) values ($1, gen_random_uuid(), 'requisiti_business', 'Requisiti', 'dimensione_progetto: Grande -giorni_sviluppo: <5', 'Analisi')`)
	exec(`insert into plan_templates (tenant_id, key, name, phases) values ($1, 'cascata_sdlc', 'Cascata', '[{"name": "Analisi", "when": "dimensione_progetto: Grande"}]')`)
	exec(`insert into waiver_classes (tenant_id, id, key, name, applies_to, condition, max_days) values ($1, gen_random_uuid(), 'piano_rimedio', 'Piano', '{remediation_plan}', 'dimensione_progetto: Grande', 30)`)

	for _, s := range []string{"process_versions_immutable", "questionnaire_templates_immutable"} {
		table := strings.TrimSuffix(s, "_immutable")
		if _, err := tx.Exec(ctx, "alter table "+table+" enable trigger "+s); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		for _, f := range []string{"0470_english_codes_reviews.sql", "0471_english_codes_processes.sql", "0472_english_codes_regulated.sql"} {
			body, err := migrations.FS.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, string(body)); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
		}
	}

	// Configurazione delle valutazioni.
	sameJSON("questionario della DPIA", str(`select definition::text from questionnaire_templates where tenant_id = $1 and key = 'preliminary_dpia'`), dpiaDef)
	sameJSON("esiti del tipo", str(`select outcomes::text from review_types where tenant_id = $1 and key = 'preliminary_dpia' and template_key = 'preliminary_dpia'`), outcomes)
	if got := str(`select string_agg(key, ',' order by key) from review_teams where tenant_id = $1`); got != "architecture,architetture,compliance,privacy,security" {
		t.Fatalf("team: %s", got)
	}
	// Valutazione, risposte e storia.
	if got := str(`select outcome || ' ' || opened_by_rule || ' ' || answers::text from ext_review where tenant_id = $1 and element_id = $2`, review); got !=
		`unfavorable privacy_assessment {"purpose": {"v": "Profilo dei clienti", "src": "manual"}, "data_subjects": {"v": ["customers", "minors"], "src": "manual"}}` {
		t.Fatalf("valutazione: %s", got)
	}
	if got := str(`select string_agg(question_key || '=' || value::text, ' ' order by id) from questionnaire_answers where tenant_id = $1 and review_id = $2`, review); got !=
		`data_subjects=["customers", "minors"] legal_basis="contract" nota_libera="x"` {
		t.Fatalf("storia delle risposte: %s", got)
	}
	if got := str(`select rule_key from review_prescriptions where tenant_id = $1 and review_id = $2`, review); got != "full_dpia" {
		t.Fatalf("prescrizione: %s", got)
	}
	// Processi.
	for key := range procs {
		sameJSON("processo "+key, str(`select v.definition::text from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
			where v.tenant_id = $1 and p.key = $2 and v.status = 'published'`, key), procDefs[key])
	}
	// Modello regolato.
	if got := str(`select fields::text from elements where tenant_id = $1 and id = $2`, request); got != `{"project_size": "Grande", "development_days": 10}` {
		t.Fatalf("valori dei campi: %s", got)
	}
	if got := str(`select settings::text from field_defs where tenant_id = $1 and key = 'test_days'`); !strings.Contains(got, `"of": "development_days"`) {
		t.Fatalf("formula: %s", got)
	}
	if got := str(`select key || ' | ' || condition from document_plan_rows where tenant_id = $1 and name = 'Requisiti'`); got != "business_requirements | project_size: Grande -development_days: <5" {
		t.Fatalf("riga del piano: %s", got)
	}
	if got := str(`select key || ' ' || phases::text from plan_templates where tenant_id = $1 and name = 'Cascata'`); got != `waterfall_sdlc [{"name": "Analisi", "when": "project_size: Grande"}]` {
		t.Fatalf("modello di piano: %s", got)
	}
	if got := str(`select key || ' | ' || condition from waiver_classes where tenant_id = $1 and name = 'Piano'`); got != "remediation_plan | project_size: Grande" {
		t.Fatalf("classe di deroga: %s", got)
	}
}
