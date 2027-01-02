//go:build devtools

package itest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/modules/projects"
	"regia/internal/modules/regulated"
	"regia/internal/platform/tenant"
)

// Modello «SDLC regolato»: applicato a un'organizzazione nuova accende il processo regolato con i
// contenuti d'esempio; riapplicato non duplica niente.
func TestSdlcRegulated(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("sdlcr-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "SDLC regolato", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
		t.Fatal(err)
	}
	apply := func() *regulated.Result {
		t.Helper()
		var res *api.ModelResult
		if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, adminID string) error {
			var err error
			res, err = api.ApplyModelFull(ctx, tx, adminID, regulated.ModelKey)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if res == nil || res.Regulated == nil {
			t.Fatalf("il modello non ha dato un esito: %+v", res)
		}
		return res.Regulated
	}
	count := func(r *regulated.Result, kind string, isNew bool) int {
		n := 0
		for _, it := range r.Items {
			if it.Kind == kind && it.New == isNew {
				n++
			}
		}
		return n
	}

	// --- 1. Primo giro: tutto nuovo ---------------------------------------------------------------
	first := apply()
	for kind, want := range map[string]int{"review_type": 6, "document_plan": 13, "plan_template": 2, "process": 1, "catalog": 1,
		"approval_policy": 5, "gate_rule": 2, "waiver_class": 3, "change_model": 2, "setting": 5, "space": 1} {
		if got := count(first, kind, true); got != want {
			t.Errorf("voci nuove %s: %d, attese %d", kind, got, want)
		}
	}
	if got := count(first, "field", true); got < 14 {
		t.Errorf("campi nuovi: %d", got)
	}

	// Lo stato scritto: classi di deroga, modelli di change non approvati, gate, tempi.
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, _ string) error {
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from waiver_classes where key in ('requirement_waiver','vulnerability_exception','remediation_plan')`).Scan(&n); err != nil || n != 3 {
			t.Errorf("classi di deroga: %d (%v)", n, err)
		}
		// L'UAT del gate di produzione non vale per i change d'emergenza né per quelli standard (preapprovati e collaudati).
		var uat bool
		if err := tx.QueryRow(ctx, `select rules::text like '%-classe_change: Emergenza, Standard%' from gate_policies where environment = 'production'`).Scan(&uat); err != nil || !uat {
			t.Errorf("condizione dell'UAT al gate: %v (%v)", uat, err)
		}
		var days, maxExc int
		if err := tx.QueryRow(ctx, `select (matrix->'high'->>'high')::int, max_exception_days from vuln_policy`).Scan(&days, &maxExc); err != nil || days != 60 || maxExc != 365 {
			t.Errorf("tempi: alta/alta %d, eccezioni %d (%v)", days, maxExc, err)
		}
		if err := tx.QueryRow(ctx, `select count(*) from gate_policies where environment in ('production','collaudo')`).Scan(&n); err != nil || n != 2 {
			t.Errorf("gate: %d (%v)", n, err)
		}
		// Una firma per ogni decisione: il cancello di fase si apre con i documenti, la modifica al progetto la firma il business.
		var gate, change string
		if err := tx.QueryRow(ctx, `select (select rules->'rules' from approval_policies p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id where t.key = 'project' and p.stage = $1)::text,
			(select rules->'rules' from approval_policies p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id where t.key = 'project' and p.stage = $2)::text`,
			projects.GatePolicyStage, projects.CRPolicyStage).Scan(&gate, &change); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(gate, `"automatic": true`) || strings.Contains(gate, `"role"`) {
			t.Errorf("il cancello di fase parte senza firme: %s", gate)
		}
		if strings.Count(change, `"role"`) != 1 || !strings.Contains(change, `"business_owner"`) {
			t.Errorf("la modifica al progetto la firma il solo business: %s", change)
		}
		// Le valutazioni si aprono una volta sul progetto, non su ogni applicazione toccata.
		if err := tx.QueryRow(ctx, `select count(*) from process_definitions d join process_versions v on v.tenant_id = d.tenant_id and v.process_id = d.id and v.status = 'published',
			jsonb_array_elements(v.definition->'rules') r where r->'actions' @> '[{"kind": "open_review"}]' and r->'actions'->0->>'ref' in (select key from review_types where scope = 'work_package')`).Scan(&n); err != nil || n != 0 {
			t.Errorf("regole che aprono una valutazione per applicazione: %d (%v)", n, err)
		}
		if err := tx.QueryRow(ctx, `select count(*) from elements e join element_types t on t.id = e.type_id and t.tenant_id = e.tenant_id
			where t.key = 'change_model' and e.title in ('Rinnovo di un certificato','Modifica di un parametro di configurazione')`).Scan(&n); err != nil || n != 2 {
			t.Errorf("modelli di change: %d (%v)", n, err)
		}
		// Il tipo di intervento non ha opzioni doppie (né «Evolutivo» accanto a cambio maggiore e minore).
		if err := tx.QueryRow(ctx, `select count(*) from options o join field_defs f on f.tenant_id = o.tenant_id and f.option_set_id = o.option_set_id
			where f.key = 'tipo_intervento' and not o.archived and (o.name like 'Cambio%' or o.name like 'Evolutivo%')`).Scan(&n); err != nil || n != 2 {
			t.Errorf("opzioni evolutive del tipo di intervento: %d (%v)", n, err)
		}
		if err := tx.QueryRow(ctx, `select count(*) from sectest_cadence`).Scan(&n); err != nil || n != 3 {
			t.Errorf("cadenza: %d (%v)", n, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// --- 2. Secondo giro: niente di nuovo ------------------------------------------------------------
	second := apply()
	for _, it := range second.Items {
		if it.New {
			t.Errorf("riapplicato: «%s» (%s) risulta ancora nuovo", it.Key, it.Kind)
		}
	}
	if len(second.Items) != len(first.Items) {
		t.Errorf("le voci cambiano tra il primo e il secondo giro: %d e %d", len(first.Items), len(second.Items))
	}
}
