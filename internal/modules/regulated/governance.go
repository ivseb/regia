package regulated

// Passi del modello che usano i servizi dei moduli invece di un formato importabile: chi approva, tempi di
// correzione delle vulnerabilità, gate di rilascio, test, classi di deroga, modelli di change standard. Le
// sedute degli organi non si creano: le pubblica chi li gestisce. Tutti «creano se manca»: ciò che
// l'organizzazione ha già scritto non si tocca (nell'anteprima è «già presente»).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/changemodel"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/projects"
	"regia/internal/modules/regulated/internal/regulatedsql"
	"regia/internal/modules/sectest"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/strictjson"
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
	// Cancello di fase: nessuna firma, si apre quando i documenti richiesti sono a posto. Ogni documento ha già
	// avuto il sì di chi ne risponde: una seconda firma sullo stesso lavoro non aggiunge un controllo.
	gate := approval.Policy{Rules: []approval.Rule{{Steps: []approval.Step{}, Automatic: true}}}
	if err := savePolicyOnce(ctx, tx, d, actor, res, approval.PolicyFilter{Stage: projects.GatePolicyStage}, projects.TypeProject,
		"phase_gate", "Cancello di fase del progetto", gate); err != nil {
		return err
	}
	// Change request del progetto: cambia ciò che il business ha chiesto, e la firma è una, la sua.
	cr := approval.Policy{Rules: []approval.Rule{{Steps: []approval.Step{step(appr("role", "business_owner"))}}}}
	if err := savePolicyOnce(ctx, tx, d, actor, res, approval.PolicyFilter{Stage: projects.CRPolicyStage}, projects.TypeProject,
		"project_change_request", "Change request del progetto", cr); err != nil {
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
	res.add("approval_policy", "change_by_class", "Autorizzazione del change per classe", false)
	res.add("approval_policy", "uat_acceptance", "Accettazione UAT del business", false)
	return nil
}

// applyVulnerabilities: tempi di correzione 30/60/90 giorni uguali per tutte le criticità, eccezioni fino a
// 365 giorni, e i gate di produzione e di collaudo.
func applyVulnerabilities(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	if d.Dso == nil {
		return nil
	}
	has, err := regulatedsql.New(tx).VulnPolicyExists(ctx)
	if err != nil {
		return err
	}
	if has {
		res.add("setting", "vulnerability_deadlines", "Tempi di correzione delle vulnerabilità", false)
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
		res.add("setting", "vulnerability_deadlines", "Tempi di correzione delle vulnerabilità", true)
	}
	// Chi approva le eccezioni sulle vulnerabilità (accettazione del rischio, piano di rimedio): il comitato rischi.
	// Senza una politica nessuna eccezione si può chiedere.
	ep, err := d.Dso.GetExceptionPolicy(ctx, tx)
	if err != nil {
		return err
	}
	if len(ep.Rules) > 0 {
		res.add("approval_policy", "vulnerability_exceptions", "Eccezioni sulle vulnerabilità", false)
	} else {
		rules := []approval.Rule{{When: approval.When{}, Steps: []approval.Step{{Approvers: []approval.Approver{{Body: "risk_committee"}}}}}}
		if _, err := d.Dso.UpdateExceptionPolicy(ctx, tx, actor, rules); err != nil {
			return fmt.Errorf("eccezioni sulle vulnerabilità: %w", err)
		}
		res.add("approval_policy", "vulnerability_exceptions", "Eccezioni sulle vulnerabilità", true)
	}
	return applyGates(ctx, tx, d, actor, res)
}

// starterGate è una voce di starter/release_gates.json: le regole di rilascio di un ambiente.
type starterGate struct {
	Key    string               `json:"key"`
	Name   string               `json:"name"`
	Policy devsecops.GatePolicy `json:"policy"`
}

// starterGates legge i gate di partenza. Il blocco di fine anno va dal 22 dicembre al 2 gennaio: {year} e
// {next_year} diventano gli anni del prossimo, o di quello in corso.
func starterGates(now time.Time) ([]starterGate, error) {
	raw, err := readFile("release_gates.json")
	if err != nil {
		return nil, err
	}
	year := now.Year()
	if now.Month() == time.January && now.Day() <= 2 {
		year--
	}
	text := strings.NewReplacer("{year}", strconv.Itoa(year), "{next_year}", strconv.Itoa(year+1)).Replace(string(raw))
	var list []starterGate
	if err := strictjson.Unmarshal([]byte(text), &list); err != nil {
		return nil, fmt.Errorf("release_gates.json: %w", err)
	}
	return list, nil
}

// applyGates scrive il gate di produzione (blocca) e quello di collaudo (avvisa) solo se l'ambiente non ha
// ancora regole.
func applyGates(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	list, err := starterGates(time.Now().UTC())
	if err != nil {
		return err
	}
	for _, g := range list {
		has, err := regulatedsql.New(tx).GatePolicyExists(ctx, g.Policy.Environment)
		if err != nil {
			return err
		}
		if !has {
			if _, err := d.Dso.SaveGatePolicy(ctx, tx, actor, g.Policy.Environment, g.Policy); err != nil {
				return fmt.Errorf("%s: %w", g.Name, err)
			}
		}
		res.add("gate_rule", g.Key, g.Name, !has, len(g.Policy.Rules))
	}
	return nil
}

// applyTests: criteri di uscita dei cicli di test e cadenza dei test di sicurezza (12, 24 e 36 mesi per
// criticità critica, alta e media).
func applyTests(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	if d.Tm != nil {
		has, err := regulatedsql.New(tx).TestExitDefaultsSet(ctx)
		if err != nil {
			return err
		}
		if has {
			res.add("setting", "test_exit_criteria", "Criteri di uscita dei test", false)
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
			res.add("setting", "test_exit_criteria", "Criteri di uscita dei test", true)
		}
	}
	if d.Sec != nil {
		has, err := regulatedsql.New(tx).SectestCadenceExists(ctx)
		if err != nil {
			return err
		}
		if has {
			res.add("setting", "security_test_cadence", "Cadenza dei test di sicurezza", false)
		} else {
			rows := []sectest.CadenceRow{
				{Kind: "pentest", Criticality: "critical", Months: 12},
				{Kind: "pentest", Criticality: "high", Months: 24},
				{Kind: "pentest", Criticality: "medium", Months: 36},
			}
			if _, err := d.Sec.SaveConfig(ctx, tx, actor, sectest.ConfigInput{Cadence: &rows}); err != nil {
				return fmt.Errorf("cadenza dei test di sicurezza: %w", err)
			}
			res.add("setting", "security_test_cadence", "Cadenza dei test di sicurezza", true)
		}
	}
	return nil
}

// applyWaiverClasses: tre classi di deroga d'esempio.
func applyWaiverClasses(ctx context.Context, tx pgx.Tx, actor engine.Actor, res *Result) error {
	one := 14
	for _, c := range []deadlines.ClassInput{
		{Key: "requirement_waiver", Name: "Deroga a un requisito", AppliesTo: []string{deadlines.RequirementKind}, Condition: "type: requirement",
			MaxDays: 90, MaxRenewals: 1, NoticeDays: &one, Source: "Scelta del modello"},
		{Key: "vulnerability_exception", Name: "Eccezione su una vulnerabilità", AppliesTo: []string{deadlines.VulnerabilityKind}, Condition: "type: vulnerability",
			MaxDays: 180, MaxRenewals: 1, NoticeDays: &one, BodyKind: "risk_committee", Source: "Scelta del modello"},
		{Key: "remediation_plan", Name: "Piano di rimedio", AppliesTo: []string{deadlines.RemediationPlanKind}, Condition: "type: remediation_plan",
			MaxDays: 365, MaxRenewals: 1, NoticeDays: &one, BodyKind: "risk_committee", RatifyInMeeting: true, Source: "Scelta del modello"},
	} {
		has, err := regulatedsql.New(tx).WaiverClassKeyExists(ctx, c.Key)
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

// applyDocumentSignature: un documento del piano ha un autore e un approvatore, quindi una firma. La politica di
// partenza dei documenti controllati chiede revisore e approvatore in due passi; senza un revisore il piano mette
// l'approvatore in tutti e due, e la separazione dei compiti gli impedirebbe di firmare la seconda volta. Il modello
// toglie il passo del revisore, solo se nessuno ha mai cambiato la politica (versione 1).
func applyDocumentSignature(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, res *Result) error {
	row, err := regulatedsql.New(tx).DocumentsReviewPolicy(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	id, version, raw := row.ID, int(row.Version), row.Rules
	const key, name = "documents_single_signature", "Documenti del piano: una firma dell'approvatore"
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
