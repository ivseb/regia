package audit

import (
	"slices"
	"strings"
)

// Aree del registro di audit (docs/development/config-log.md).
//
// Ogni evento appartiene a un'area: le aree di configurazione (engine.Area*) più quelle del
// resto della configurazione. L'area serve al filtro del registro (`/api/v1/audit?area=`) e al
// riquadro «Ultime modifiche qui» (`/api/v1/config-audit`). AreaOf è l'unico punto in cui si
// decide; il filtro in SQL usa gli stessi prefissi (PrefissiArea), così le due strade non
// possono divergere (area_test.go lo verifica su tutte le azioni del codice).
const (
	AreaProcesses      = "processes"
	AreaAssessments    = "reviews"
	AreaRequirements   = "requirements"
	AreaDevSecOps      = "devsecops"
	AreaApprovals      = "approvals"
	AreaPortal         = "portal"
	AreaGovernance     = "governance"
	AreaRisks          = "risks"
	AreaGRC            = "grc"
	AreaFinance        = "finance"
	AreaPeople         = "people"
	AreaSecurity       = "security"
	AreaArchitectures  = "architecture"
	AreaConoscenza     = "knowledge"
	AreaProjects       = "projects"
	AreaTest           = "testing"
	AreaIA             = "ai"
	AreaOrganizzazione = "organization"
	AreaContents       = "contents"
	AreaCalendars      = "calendars"
	// AreaOther: azione senza regola. Non si può filtrare; il test delle aree impedisce che
	// ne restino nel codice.
	AreaOther = "other"
)

// Aree nell'ordine in cui si mostrano nel selettore.
var Aree = []string{
	AreaProcesses, AreaAssessments, AreaRequirements, AreaDevSecOps, AreaApprovals, AreaPortal, AreaGovernance,
	AreaRisks, AreaGRC, AreaFinance, AreaPeople, AreaSecurity, AreaArchitectures, AreaConoscenza,
	AreaProjects, AreaTest, AreaIA, AreaOrganizzazione, AreaCalendars, AreaContents,
}

// prefissiArea: per ogni area i prefissi delle azioni. Un prefisso «p» copre l'azione «p» e
// tutte le «p.qualcosa». Un'azione deve ricadere in un solo prefisso di un'sola area (o in
// prefissi annidati della stessa area): il test lo controlla.
var prefissiArea = map[string][]string{
	AreaProcesses:    {"process", "element_link", "involve", "setup.process", "notification_rule", "ready_action.field", "ready_action.back"},
	AreaAssessments:  {"review", "advice_area", "review_type", "review_team", "review_config", "questionnaire", "ready_action.question"},
	AreaRequirements: {"requirement", "requirement_catalog", "requirement_config", "requirement_settings", "exception", "exception_policy", "waiver_class"},
	AreaDevSecOps:    {"devsecops", "release_gate", "ready_action.sla", "supplier", "sectest"},
	AreaApprovals:    {"approval"},
	AreaPortal:       {"portal"},
	AreaGovernance:   {"governance", "change_model", "calendar_feed"},
	AreaRisks:        {"risk", "risk_matrix", "risk_policy", "risk_settings", "risk_config"},
	AreaGRC: {"grc", "ready_action.regulation", "privacy", "incident", "incident_scheme", "regulatory_notification", "continuity", "impact",
		"ict_contract", "ict_entity", "ict_provider", "ict_register"},
	AreaFinance: {"budget", "cost", "rate", "exchange_rate", "funding_source", "finance", "fiscal_year", "cost_category"},
	AreaPeople:  {"member", "role", "group", "delegation", "stakeholder_role", "config_owner", "org", "org_unit"},
	AreaSecurity: {"auth", "tenant.security", "tenant.idp", "oauth", "api_token", "webhook", "scim", "idp", "access", "emergency",
		"admin.by_admin", "tenant.platform_admin_join"},
	AreaArchitectures: {"application", "capability", "diagram", "technology", "relation", "relation_type", "architecture", "external_service"},
	AreaConoscenza:    {"kb", "page", "wiki", "discovery"},
	AreaProjects:      {"plan", "project", "projects", "docplan", "portfolio", "scorecard", "board", "demand", "problem", "status_report", "sprint"},
	AreaTest:          {"testing", "test"},
	AreaIA:            {"ai"},
	AreaOrganizzazione: {"area", "tenant.create", "tenant.update", "tenant.appearance", "tenant.language", "tenant.modules", "tenant.browser_notifications", "tenant.cve_profile", "tenant.cve_reconciled",
		"import", "import_profile", "fields", "field", "type", "view", "automation", "time", "space", "sandbox",
		"setup.catalog", "setup.copy", "setup.model", "setup.start", "setup.step", "report", "config"},
	AreaCalendars: {"calendar"},
	AreaContents:  {"defect", "element", "comment", "attachment", "work", "work_log", "absence", "timesheet", "team", "assignment"},
}

// legacyPrefixes: i prefissi italiani delle azioni scritte prima che i codici passassero all'inglese.
// Le righe del registro non si riscrivono (catena di hash), quindi il filtro per area e AreaOf devono
// riconoscerle ancora; web/src/pages/audit/auditLabels.ts le mostra con l'etichetta del codice nuovo.
var legacyPrefixes = map[string][]string{
	AreaProcesses:      {"coinvolgi", "avvio.process", "azione_pronta.campo", "azione_pronta.indietro"},
	AreaAssessments:    {"azione_pronta.domanda"},
	AreaDevSecOps:      {"azione_pronta.sla"},
	AreaGRC:            {"azione_pronta.norma"},
	AreaProjects:       {"pianodoc"},
	AreaOrganizzazione: {"avvio.catalog", "avvio.model", "avvio.step"},
}

func init() {
	for area, ps := range legacyPrefixes {
		prefissiArea[area] = append(prefissiArea[area], ps...)
	}
}

// entityArea: per un'azione che nessun prefisso conosce (scritta da poco), l'area si
// indovina dal tipo di entità. Serve solo a mostrare, non al filtro.
var entityArea = map[string]string{
	"process": AreaProcesses, "questionnaire_template": AreaAssessments, "review_type": AreaAssessments,
	"requirement_catalog": AreaRequirements, "approval_policy": AreaApprovals, "portal_entry": AreaPortal,
	"governance_body": AreaGovernance, "risk": AreaRisks, "budget": AreaFinance, "member": AreaPeople,
}

// Corrisponde dice se l'azione ricade nel prefisso (stessa regola del filtro SQL).
func matches(prefisso, azione string) bool {
	return azione == prefisso || strings.HasPrefix(azione, prefisso+".")
}

// AreaOf dà l'area di un evento: dall'azione, con il prefisso più lungo che la copre; se
// nessuno la copre, dal tipo di entità; altrimenti AreaAltro.
func AreaOf(action, entityType string) string {
	best, bestLen := "", -1
	for area, ps := range prefissiArea {
		for _, p := range ps {
			if matches(p, action) && len(p) > bestLen {
				best, bestLen = area, len(p)
			}
		}
	}
	if best != "" {
		return best
	}
	if a, ok := entityArea[entityType]; ok {
		return a
	}
	return AreaOther
}

// AreaValid dice se è un'area che si può chiedere al registro.
func AreaValid(area string) bool { return slices.Contains(Aree, area) }

// PrefissiArea: i prefissi delle azioni dell'area, per il filtro SQL (audit_search_area).
func PrefissiArea(area string) []string {
	return slices.Clone(prefissiArea[area])
}
