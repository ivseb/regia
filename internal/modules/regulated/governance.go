package regulated

// Passi del modello che usano i servizi dei moduli invece di un formato importabile: chi approva, tempi di
// correzione delle vulnerabilità, gate di rilascio, test, classi di deroga, modelli di change standard,
// finestra della Design Authority. Tutti «creano se manca»: ciò che l'organizzazione ha già scritto non si
// tocca (nell'anteprima è «già presente»).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/changemodel"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/governance"
	"regia/internal/modules/projects"
	"regia/internal/modules/sectest"
	"regia/internal/modules/testmgmt"
)

// Soglia di budget oltre la quale decide il comitato investimenti: 500.000 euro, in centesimi. È un valore
// d'esempio: si cambia da Configurazione, Chi approva.
const budgetThresholdCents int64 = 50_000_000

func appr(kind, v string) approval.Approver {
	if kind == "role" {
		return approval.Approver{Role: v}
	}
	return approval.Approver{Body: v}
}

func step(a ...approval.Approver) approval.Step { return approval.Step{Approvers: a} }

// savePolicyOnce riscrive le regole di una politica solo se nessuno l'ha mai modificata (versione 1): così
// riapplicare il modello non cancella le scelte dell'organizzazione.
func savePolicyOnce(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result, f approval.PolicyFilter, typeKey, key, name string, pol approval.Policy) error {
	list, err := d.Approvals.Policies(ctx, tx, actor, approval.PolicyFilter{Stage: f.Stage})
	if err != nil {
		return err
	}
	for _, p := range list {
		if p.Stage != f.Stage || p.Type != typeKey {
			continue
		}
		if p.Version > 1 {
			res.add("approval_policy", key, name, false)
			return nil
		}
		if _, err := d.Approvals.SavePolicy(ctx, tx, actor, p.ID, p.Version, pol); err != nil {
			return fmt.Errorf("chi approva «%s»: %w", name, err)
		}
		res.add("approval_policy", key, name, true)
		return nil
	}
	// La politica non esiste (area che nasce alla prima modifica): si crea.
	if typeKey == "" {
		if _, err := d.Approvals.CreateStagePolicy(ctx, tx, actor, f.Stage, pol); err != nil {
			return fmt.Errorf("chi approva «%s»: %w", name, err)
		}
		res.add("approval_policy", key, name, true)
	}
	return nil
}

func applyApprovals(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	if d.Approvals == nil {
		return nil
	}
	rule := func(cond string, steps ...approval.Step) approval.Rule {
		return approval.Rule{When: approval.When{If: cond}, Steps: steps}
	}
	// Cancello di fase: il progetto grande ha due firme (sponsor e PMO), con la Design Authority al posto del
	// PMO se è coinvolta; il medio e il piccolo una firma, dello sponsor.
	gate := approval.Policy{Rules: []approval.Rule{
		rule("dimensione_progetto: Grande coinvolgimento_da: Coinvolta", step(appr("role", "sponsor")), step(appr("body", "architecture_board"))),
		rule("dimensione_progetto: Grande", step(appr("role", "sponsor")), step(appr("role", "pmo"))),
		rule("", step(appr("role", "sponsor"))),
	}}
	if err := savePolicyOnce(ctx, tx, d, actor, res, approval.PolicyFilter{Stage: projects.GatePolicyStage}, projects.TypeProject,
		"gate_fase", "Cancello di fase del progetto", gate); err != nil {
		return err
	}
	// Change request del progetto: per dimensione.
	cr := approval.Policy{Rules: []approval.Rule{
		rule("dimensione_progetto: Grande", step(appr("role", "sponsor")), step(appr("role", "pmo"))),
		rule("dimensione_progetto: Media", step(appr("role", "sponsor"))),
		rule("", step(appr("role", "pmo"))),
	}}
	if err := savePolicyOnce(ctx, tx, d, actor, res, approval.PolicyFilter{Stage: projects.CRPolicyStage}, projects.TypeProject,
		"change_request_progetto", "Change request del progetto", cr); err != nil {
		return err
	}
	// Budget: oltre la soglia decide il comitato investimenti; sotto, nessuna approvazione aggiuntiva.
	gt := budgetThresholdCents
	budget := approval.Policy{Rules: []approval.Rule{
		{When: approval.When{AmountGT: &gt}, Steps: []approval.Step{step(appr("body", "investment_committee"))}},
		{When: approval.When{}, Steps: []approval.Step{}},
	}}
	if err := savePolicyOnce(ctx, tx, d, actor, res, approval.PolicyFilter{Stage: "@budget"}, "",
		"budget", "Budget", budget); err != nil {
		return err
	}
	// Autorizzazione del change per classe e accettazione UAT al referente di business: sono già così nelle
	// politiche di partenza dei moduli (emergenza al CAB ristretto, rischio alto al CAB, il resto al responsabile
	// dell'applicazione; UAT al referente di business). Si dicono nell'anteprima come presenti.
	if err := applyDocumentSignature(ctx, tx, d, actor, res); err != nil {
		return err
	}
	res.add("approval_policy", "change_per_classe", "Autorizzazione del change per classe", false)
	res.add("approval_policy", "accettazione_uat", "Accettazione UAT del business", false)
	return nil
}

// applyVulnerabilities: tempi di correzione 30/60/90 giorni uguali per tutte le criticità, eccezioni fino a
// 365 giorni, e i gate di produzione e di collaudo.
func applyVulnerabilities(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	if d.Dso == nil {
		return nil
	}
	has, err := exists(ctx, tx, `select exists (select 1 from vuln_policy)`)
	if err != nil {
		return err
	}
	if has {
		res.add("setting", "tempi_vulnerabilita", "Tempi di correzione delle vulnerabilità", false)
	} else {
		p := devsecops.DefaultVulnPolicy()
		days := map[string]int{"critical": 30, "high": 60, "medium": 90}
		for sev := range p.Matrix {
			for crit := range p.Matrix[sev] {
				if n, ok := days[sev]; ok {
					v := n
					p.Matrix[sev][crit] = &v
				} else {
					p.Matrix[sev][crit] = nil
				}
			}
		}
		// «Uguale per tutte»: né la funzione critica né l'esposizione accorciano i tempi.
		p.DoraPercent, p.ExposedPercent = 100, 100
		p.MaxExceptionDays = 365
		if _, _, err := d.Dso.SaveVulnPolicy(ctx, tx, actor, p); err != nil {
			return fmt.Errorf("tempi delle vulnerabilità: %w", err)
		}
		res.add("setting", "tempi_vulnerabilita", "Tempi di correzione delle vulnerabilità", true)
	}
	// Chi approva le eccezioni sulle vulnerabilità (accettazione del rischio, piano di rimedio): il comitato rischi.
	// Senza una politica nessuna eccezione si può chiedere.
	ep, err := d.Dso.GetExceptionPolicy(ctx, tx)
	if err != nil {
		return err
	}
	if len(ep.Rules) > 0 {
		res.add("approval_policy", "eccezioni_vulnerabilita", "Eccezioni sulle vulnerabilità", false)
	} else {
		rules := []approval.Rule{{When: approval.When{}, Steps: []approval.Step{{Approvers: []approval.Approver{{Body: "risk_committee"}}}}}}
		if _, err := d.Dso.UpdateExceptionPolicy(ctx, tx, actor, rules); err != nil {
			return fmt.Errorf("eccezioni sulle vulnerabilità: %w", err)
		}
		res.add("approval_policy", "eccezioni_vulnerabilita", "Eccezioni sulle vulnerabilità", true)
	}
	return applyGates(ctx, tx, d, actor, res)
}

func rawJSON(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

// applyGates scrive il gate di produzione (blocca) e quello di collaudo (avvisa) solo se l'ambiente non ha
// ancora regole.
func applyGates(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	now := time.Now().UTC()
	// Blocco di fine anno: dal 22 dicembre al 2 gennaio.
	year := now.Year()
	if now.Month() == time.January && now.Day() <= 2 {
		year--
	}
	blackout := map[string]any{"from": fmt.Sprintf("%d-12-22", year), "to": fmt.Sprintf("%d-01-02", year+1), "label": "Fine anno"}
	rule := func(kind, level, label string, params any) devsecops.GateRule {
		return devsecops.GateRule{Kind: kind, Enabled: true, Level: level, Label: label, Params: rawJSON(params)}
	}
	prod := devsecops.GatePolicy{Mode: "block", OverrideEnabled: true, OverrideHours: 24, Rules: []devsecops.GateRule{
		rule(devsecops.RuleRequirements, "block", "Requisiti verificati o con deroga", struct{}{}),
		rule(devsecops.RuleVulnerabilities, "block", "Nessuna vulnerabilità critica o alta", map[string]any{"severity": "high", "only_fixable": false, "max": 0, "require_report": false}),
		rule(devsecops.RuleVulnerabilities, "block", "Nessuna vulnerabilità media: regola locale, più severa del minimo di gruppo", map[string]any{"severity": "medium", "only_fixable": false, "max": 0, "require_report": false}),
		rule(devsecops.RuleChangeApproved, "block", "Change autorizzato", map[string]any{"phases": []string{}, "require_change": true}),
		rule(devsecops.RuleWindow, "block", "Finestra di rilascio: martedì e giovedì sera", map[string]any{
			"days": []int{2, 4}, "from": "18:00", "to": "23:00", "timezone": "Europe/Rome",
			"blackouts": []any{blackout}, "use_change_window": true, "emergency_ignores_window": true, "emergency_ignores_blackout": true}),
		rule(devsecops.RuleAcceptance, "block", "UAT firmato dal business (non per le emergenze e i change standard)", map[string]any{
			"kinds": []string{"acceptance"}, "when": `-classe_change: Emergenza, Standard`}),
		rule(devsecops.RuleSectest, "block", "Test di sicurezza fatto (prodotti nuovi e cambi maggiori)", map[string]any{
			"kinds": []string{"pentest"}, "when": `tipo_intervento: "Prodotto nuovo", "Cambio maggiore"`}),
	}}
	collaudo := devsecops.GatePolicy{Mode: "warn", OverrideEnabled: true, OverrideHours: 24, Rules: []devsecops.GateRule{
		rule(devsecops.RuleVulnerabilities, "warn", "Vulnerabilità critiche o alte", map[string]any{"severity": "high", "only_fixable": true, "max": 0, "require_report": false}),
	}}
	for _, g := range []struct {
		env, key, name string
		pol            devsecops.GatePolicy
	}{
		{"production", "gate_produzione", "Gate di rilascio in produzione", prod},
		{"collaudo", "gate_collaudo", "Gate di rilascio in collaudo (ad avviso)", collaudo},
	} {
		has, err := exists(ctx, tx, `select exists (select 1 from gate_policies where environment = $1)`, g.env)
		if err != nil {
			return err
		}
		if has {
			res.add("gate_rule", g.key, g.name, false, len(g.pol.Rules))
			continue
		}
		if _, err := d.Dso.SaveGatePolicy(ctx, tx, actor, g.env, g.pol); err != nil {
			return fmt.Errorf("%s: %w", g.name, err)
		}
		res.add("gate_rule", g.key, g.name, true, len(g.pol.Rules))
	}
	return nil
}

// applyTests: criteri di uscita dei cicli di test e cadenza dei test di sicurezza (12, 24 e 36 mesi per
// criticità critica, alta e media).
func applyTests(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	if d.Tm != nil {
		has, err := exists(ctx, tx, `select exists (select 1 from testing_settings where exit_defaults <> '{}'::jsonb)`)
		if err != nil {
			return err
		}
		if has {
			res.add("setting", "criteri_uscita_test", "Criteri di uscita dei test", false)
		} else {
			n := func(v int) *int { return &v }
			yes := true
			in := testmgmt.SettingsInput{ExitDefaults: map[string]*testmgmt.ExitCriteria{
				testmgmt.KindSystem: {MinExecutedPct: n(100), MaxFailed: n(0), MaxBlocked: n(0), RequirementsCovered: &yes,
					MaxOpenDefects: &testmgmt.DefectLimits{Critical: n(0), High: n(0), Medium: n(5)}},
				testmgmt.KindAcceptance: {MinExecutedPct: n(100), MaxFailed: n(0), MaxBlocked: n(0),
					MaxOpenDefects: &testmgmt.DefectLimits{Critical: n(0), High: n(0), Medium: n(3)}},
				testmgmt.KindRegression: {MinExecutedPct: n(95), MaxFailed: n(0),
					MaxOpenDefects: &testmgmt.DefectLimits{Critical: n(0), High: n(0)}},
			}}
			if _, err := d.Tm.SaveSettings(ctx, tx, actor, in); err != nil {
				return fmt.Errorf("criteri di uscita: %w", err)
			}
			res.add("setting", "criteri_uscita_test", "Criteri di uscita dei test", true)
		}
	}
	if d.Sec != nil {
		has, err := exists(ctx, tx, `select exists (select 1 from sectest_cadence)`)
		if err != nil {
			return err
		}
		if has {
			res.add("setting", "cadenza_test_sicurezza", "Cadenza dei test di sicurezza", false)
		} else {
			rows := []sectest.CadenceRow{
				{Kind: "pentest", Criticality: "critical", Months: 12},
				{Kind: "pentest", Criticality: "high", Months: 24},
				{Kind: "pentest", Criticality: "medium", Months: 36},
			}
			if _, err := d.Sec.SaveConfig(ctx, tx, actor, sectest.ConfigInput{Cadence: &rows}); err != nil {
				return fmt.Errorf("cadenza dei test di sicurezza: %w", err)
			}
			res.add("setting", "cadenza_test_sicurezza", "Cadenza dei test di sicurezza", true)
		}
	}
	return nil
}

// applyWaiverClasses: tre classi di deroga d'esempio.
func applyWaiverClasses(ctx context.Context, tx pgx.Tx, actor engine.Actor, res *Result) error {
	one := 14
	for _, c := range []deadlines.ClassInput{
		{Key: "deroga_requisito", Name: "Deroga a un requisito", AppliesTo: []string{deadlines.RequirementKind}, Condition: "type: requirement",
			MaxDays: 90, MaxRenewals: 1, NoticeDays: &one, Source: "Scelta del modello"},
		{Key: "eccezione_vulnerabilita", Name: "Eccezione su una vulnerabilità", AppliesTo: []string{deadlines.VulnerabilityKind}, Condition: "type: vulnerability",
			MaxDays: 180, MaxRenewals: 1, NoticeDays: &one, BodyKind: "risk_committee", Source: "Scelta del modello"},
		{Key: "piano_rimedio", Name: "Piano di rimedio", AppliesTo: []string{deadlines.RemediationPlanKind}, Condition: "type: remediation_plan",
			MaxDays: 365, MaxRenewals: 1, NoticeDays: &one, BodyKind: "risk_committee", RatifyInMeeting: true, Source: "Scelta del modello"},
	} {
		has, err := exists(ctx, tx, `select exists (select 1 from waiver_classes where key = $1)`, c.Key)
		if err != nil {
			return err
		}
		if has {
			res.add("waiver_class", c.Key, c.Name, false)
			continue
		}
		if _, err := deadlines.CreateClass(ctx, tx, actor, c); err != nil {
			return fmt.Errorf("classe di deroga %s: %w", c.Key, err)
		}
		res.add("waiver_class", c.Key, c.Name, true)
	}
	return nil
}

// applyChangeModels: due modelli standard d'esempio, creati in bozza e non approvati (li approva il CAB).
func applyChangeModels(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	if d.Cab == nil {
		return nil
	}
	list, err := d.Cab.List(ctx, tx, actor)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, m := range list {
		have[m.Title] = true
	}
	win := &changemodel.ModelWindow{Days: []int{2, 4}, From: "18:00", To: "23:00", Timezone: "Europe/Rome"}
	for _, m := range []changemodel.CreateInput{
		{Title: "Rinnovo di un certificato", Description: "Sostituzione di un certificato in scadenza con uno equivalente, senza altre modifiche, su un'applicazione non critica. Esempio da adattare.",
			DefinitionInput: changemodel.DefinitionInput{Condition: strp(`tipo_intervento: "Aggiornamento di sicurezza" -application.criticality: critical`), Window: win}},
		{Title: "Modifica di un parametro di configurazione", Description: "Cambio di un valore di configurazione già previsto dal manuale operativo. Esempio da adattare.",
			DefinitionInput: changemodel.DefinitionInput{Condition: strp(`tipo_intervento: Configurazione`), Window: win}},
	} {
		if have[m.Title] {
			res.add("change_model", m.Title, m.Title, false)
			continue
		}
		if _, err := d.Cab.Create(ctx, tx, actor, m); err != nil {
			return fmt.Errorf("modello di change «%s»: %w", m.Title, err)
		}
		res.add("change_model", m.Title, m.Title, true)
	}
	return nil
}

func strp(s string) *string { return &s }

// applyAgenda: la finestra della Design Authority, prenotabile, nel mese successivo (ogni mercoledì).
func applyAgenda(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	if d.Gov == nil {
		return nil
	}
	var id, name string
	err := tx.QueryRow(ctx, `select id::text, name from governance_bodies where kind = 'architecture_board' and bookable and not archived
		order by id limit 1`).Scan(&id, &name)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	from := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	r, err := d.Gov.PublishSlots(ctx, tx, actor, id, governance.SlotsInput{From: from, Weeks: 4, Weekday: 3, Time: "10:00", Duration: 180, Capacity: 3})
	if err != nil {
		return fmt.Errorf("finestre della Design Authority: %w", err)
	}
	res.add("agenda", "finestra_design_authority", name, len(r.Created) > 0, len(r.Created)+r.Existing)
	return nil
}

// applyDocumentSignature: un documento del piano ha un autore e un approvatore, quindi una firma. La politica di
// partenza dei documenti controllati chiede revisore e approvatore in due passi; senza un revisore il piano mette
// l'approvatore in tutti e due, e la separazione dei compiti gli impedirebbe di firmare la seconda volta. Il modello
// toglie il passo del revisore, solo se nessuno ha mai cambiato la politica (versione 1).
func applyDocumentSignature(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	var id string
	var version int
	var raw []byte
	err := tx.QueryRow(ctx, `select p.id::text, p.version, p.rules from approval_policies p
		join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
		where t.key = 'page' and lower(p.stage) = lower('In revisione') limit 1`).Scan(&id, &version, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	const key, name = "documenti_una_firma", "Documenti del piano: una firma dell'approvatore"
	if version > 1 {
		res.add("approval_policy", key, name, false)
		return nil
	}
	var pol approval.Policy
	if err := json.Unmarshal(raw, &pol); err != nil {
		return fmt.Errorf("politica dei documenti controllati: %w", err)
	}
	changed := false
	for i, r := range pol.Rules {
		keep := []approval.Step{}
		for _, st := range r.Steps {
			for _, a := range st.Approvers {
				if a.Role == "doc_approver" {
					keep = append(keep, st)
					break
				}
			}
		}
		if len(keep) > 0 && len(keep) < len(r.Steps) {
			pol.Rules[i].Steps = keep
			changed = true
		}
	}
	if !changed {
		res.add("approval_policy", key, name, false)
		return nil
	}
	if _, err := d.Approvals.SavePolicy(ctx, tx, actor, id, version, pol); err != nil {
		return fmt.Errorf("chi approva «%s»: %w", name, err)
	}
	res.add("approval_policy", key, name, true)
	return nil
}
