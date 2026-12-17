package audit

import (
	"slices"
	"strings"
)

// Aree del registro di audit (docs/sviluppo/registro-config.md).
//
// Ogni evento appartiene a un'area: le sette di config_owners (engine.Area*) più quelle del
// resto della configurazione. L'area serve al filtro del registro (`/api/v1/audit?area=`) e al
// riquadro «Ultime modifiche qui» (`/api/v1/config-audit`). AreaOf è l'unico punto in cui si
// decide; il filtro in SQL usa gli stessi prefissi (PrefissiArea), così le due strade non
// possono divergere (area_test.go lo verifica su tutte le azioni del codice).
const (
	AreaProcessi       = "processes"
	AreaValutazioni    = "reviews"
	AreaRequisiti      = "requirements"
	AreaDevSecOps      = "devsecops"
	AreaApprovazioni   = "approvals"
	AreaPortale        = "portal"
	AreaGovernance     = "governance"
	AreaRischi         = "risks"
	AreaGRC            = "grc"
	AreaFinanza        = "finance"
	AreaPersone        = "people"
	AreaSicurezza      = "security"
	AreaArchitetture   = "architecture"
	AreaConoscenza     = "knowledge"
	AreaProgetti       = "projects"
	AreaTest           = "testing"
	AreaIA             = "ai"
	AreaOrganizzazione = "organization"
	AreaContenuti      = "contents"
	AreaCalendari      = "calendars"
	// AreaAltro: azione senza regola. Non si può filtrare; il test delle aree impedisce che
	// ne restino nel codice.
	AreaAltro = "other"
)

// Aree nell'ordine in cui si mostrano nel selettore.
var Aree = []string{
	AreaProcessi, AreaValutazioni, AreaRequisiti, AreaDevSecOps, AreaApprovazioni, AreaPortale, AreaGovernance,
	AreaRischi, AreaGRC, AreaFinanza, AreaPersone, AreaSicurezza, AreaArchitetture, AreaConoscenza,
	AreaProgetti, AreaTest, AreaIA, AreaOrganizzazione, AreaCalendari, AreaContenuti,
}

// prefissiArea: per ogni area i prefissi delle azioni. Un prefisso «p» copre l'azione «p» e
// tutte le «p.qualcosa». Un'azione deve ricadere in un solo prefisso di un'sola area (o in
// prefissi annidati della stessa area): il test lo controlla.
var prefissiArea = map[string][]string{
	AreaProcessi:     {"process", "coinvolgi", "avvio.process", "notification_rule", "azione_pronta.campo", "azione_pronta.indietro"},
	AreaValutazioni:  {"review", "review_type", "review_team", "review_config", "questionnaire", "scorecard", "azione_pronta.domanda"},
	AreaRequisiti:    {"requirement", "requirement_catalog", "requirement_config", "requirement_settings", "exception", "exception_policy", "waiver_class"},
	AreaDevSecOps:    {"devsecops", "release_gate", "azione_pronta.sla", "supplier", "sectest"},
	AreaApprovazioni: {"approval"},
	AreaPortale:      {"portal"},
	AreaGovernance:   {"governance", "change_model"},
	AreaRischi:       {"risk", "risk_matrix", "risk_policy", "risk_settings", "risk_config"},
	AreaGRC: {"grc", "azione_pronta.norma", "privacy", "incident", "incident_scheme", "regulatory_notification", "continuity", "impact",
		"ict_contract", "ict_entity", "ict_provider", "ict_register"},
	AreaFinanza: {"budget", "cost", "rate", "exchange_rate", "funding_source", "finance", "fiscal_year", "cost_category"},
	AreaPersone: {"member", "role", "group", "delegation", "stakeholder_role", "config_owner", "org", "org_unit"},
	AreaSicurezza: {"auth", "tenant.security", "tenant.idp", "oauth", "api_token", "webhook", "scim", "idp", "access",
		"admin.by_admin", "tenant.platform_admin_join"},
	AreaArchitetture: {"application", "capability", "diagram", "technology", "relation", "relation_type", "architecture"},
	AreaConoscenza:   {"kb", "page", "wiki", "discovery"},
	AreaProgetti:     {"plan", "project", "projects", "pianodoc", "portfolio", "board", "demand", "problem", "status_report", "sprint"},
	AreaTest:         {"testing", "test"},
	AreaIA:           {"ai"},
	AreaOrganizzazione: {"tenant.create", "tenant.update", "tenant.appearance", "tenant.language", "tenant.modules", "tenant.cve_profile", "tenant.group_navigation", "tenant.cve_reconciled",
		"import", "import_profile", "fields", "field", "type", "view", "automation", "time", "space", "sandbox",
		"avvio.catalog", "avvio.model", "avvio.step", "report", "config"},
	AreaCalendari: {"calendar"},
	AreaContenuti: {"element", "comment", "attachment", "work", "work_log", "absence", "timesheet", "team", "assignment"},
}

// entitaArea: per un'azione che nessun prefisso conosce (scritta da poco), l'area si
// indovina dal tipo di entità. Serve solo a mostrare, non al filtro.
var entitaArea = map[string]string{
	"process": AreaProcessi, "questionnaire_template": AreaValutazioni, "review_type": AreaValutazioni,
	"requirement_catalog": AreaRequisiti, "approval_policy": AreaApprovazioni, "portal_entry": AreaPortale,
	"governance_body": AreaGovernance, "risk": AreaRischi, "budget": AreaFinanza, "member": AreaPersone,
}

// Corrisponde dice se l'azione ricade nel prefisso (stessa regola del filtro SQL).
func corrisponde(prefisso, azione string) bool {
	return azione == prefisso || strings.HasPrefix(azione, prefisso+".")
}

// AreaOf dà l'area di un evento: dall'azione, con il prefisso più lungo che la copre; se
// nessuno la copre, dal tipo di entità; altrimenti AreaAltro.
func AreaOf(action, entityType string) string {
	best, bestLen := "", -1
	for area, ps := range prefissiArea {
		for _, p := range ps {
			if corrisponde(p, action) && len(p) > bestLen {
				best, bestLen = area, len(p)
			}
		}
	}
	if best != "" {
		return best
	}
	if a, ok := entitaArea[entityType]; ok {
		return a
	}
	return AreaAltro
}

// AreaValida dice se è un'area che si può chiedere al registro.
func AreaValida(area string) bool { return slices.Contains(Aree, area) }

// PrefissiArea: i prefissi delle azioni dell'area, per il filtro SQL (audit_search_area).
func PrefissiArea(area string) []string {
	return slices.Clone(prefissiArea[area])
}
