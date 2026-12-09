package approval

import "regia/internal/engine"

// Chi amministra un iter di approvazione (configurazione delegata, seconda ondata).
//
// La stessa regola vale per modificare la politica («Chi approva») e per riassegnare un
// passo fermo di una richiesta aperta con quella politica: oltre a tenant.admin, che può
// sempre, serve il permesso dell'area a cui l'iter appartiene. Le chiavi sono scritte qui
// e non importate dai moduli, perché il motore non dipende dai moduli di dominio.

const (
	permTenantAdmin  = "tenant.admin"
	permProcessAdmin = "process.admin"
	permFinanceWrite = "finance.write"
	permRiskAdmin    = "risk.admin"
	permDevsecops    = "devsecops.admin"
	permTestingAdmin = "testing.admin"
	permRequirements = "requirements.admin"
)

// AdminPerm è il permesso d'area che serve, oltre a tenant.admin, per amministrare l'iter
// indicato da stage (approval_policies.stage), subject (approval_requests.subject) e
// typeKey (chiave del tipo dell'elemento o della politica). Basta uno dei tre; stringa
// vuota vuol dire «solo tenant.admin».
//
//   - budget e trasferimenti (@budget, @budget_transfer): finance.write;
//   - accettazione dei rischi (@risk_acceptance): risk.admin;
//   - eccezioni sulle vulnerabilità e deroghe ai gate di rilascio (@vuln_exception,
//     @gate_override): devsecops.admin, come la configurazione DevSecOps;
//   - deroghe ai requisiti (@exception): requirements.admin, come la loro politica;
//   - documenti controllati della knowledge (soggetto kb_document, tipo page): solo tenant.admin;
//   - timesheet: solo tenant.admin (gli approvatori li sceglie il modulo del tempo);
//   - tutto il resto (stage-gate delle richieste, fasi e change request dei progetti):
//     process.admin.
//
// I permessi nuovi valgono anche per chi ha quelli di prima (rbac.Expand): process.admin
// porta requirements.admin, architecture.write porta devsecops.admin.
func AdminPerm(stage, subject, typeKey string) string {
	switch {
	case stage == "@budget" || stage == "@budget_transfer" || subject == "budget" || subject == "budget_transfer":
		return permFinanceWrite
	case stage == "@risk_acceptance" || subject == "risk_acceptance":
		return permRiskAdmin
	case stage == "@vuln_exception" || stage == "@gate_override" || subject == "vuln_exception" || subject == "gate_override":
		return permDevsecops
	case stage == "@test_acceptance" || subject == "test_acceptance":
		return permTestingAdmin
	case stage == "@exception":
		return permRequirements
	case subject == "kb_document" || typeKey == "page" || subject == "timesheet":
		return ""
	default:
		return permProcessAdmin
	}
}

// CanAdminister dice se l'attore amministra l'iter: tenant.admin oppure il permesso d'area.
func CanAdminister(a engine.Actor, stage, subject, typeKey string) bool {
	if a.Has(permTenantAdmin) {
		return true
	}
	p := AdminPerm(stage, subject, typeKey)
	return p != "" && a.Has(p)
}

// CanAdministerIn aggiunge ai poteri di CanAdminister quelli dei responsabili: di tutte le
// approvazioni (area) o di quell'iter (policyID, la politica con cui la richiesta si è aperta).
// scope si legge una volta con engine.LoadConfigScope.
func CanAdministerIn(scope *engine.ConfigScope, a engine.Actor, policyID, stage, subject, typeKey string) bool {
	return CanAdminister(a, stage, subject, typeKey) ||
		scope.Owns(engine.AreaApprovals, engine.KindApprovalPolicy, policyID)
}

// AdminDecides dice se l'attore decide d'ufficio i passi di approvazione: chi amministra
// l'organizzazione può tutto, anche decidere un passo che non è suo o una richiesta che ha fatto lui.
// Non passa dalla separazione dei compiti; la decisione resta segnata «d'ufficio» in storia e audit.
// È la regola unica del motore (engine.ActsAsAdmin).
func AdminDecides(a engine.Actor) bool { return engine.ActsAsAdmin(a) }
