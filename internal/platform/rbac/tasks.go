package rbac

// «Chi fa cosa» (copertura dei ruoli): le azioni del lavoro di tutti i giorni, modulo per modulo, con
// il permesso che serve. Un'organizzazione appena configurata può avere un modulo acceso in cui
// nessuno, a parte l'amministratore, può fare un'azione necessaria (creare ed eseguire i test,
// approvare le BIA, lanciare le revisioni degli accessi...). Da questo elenco unico Regia lo dice a
// chi configura (Configurazione → Organizzazione → Chi può fare che cosa, «Inizia da qui», «Da fare») e a chi si
// trova davanti un'azione che non può fare (chi può farla, a chi chiedere il ruolo).
//
// L'amministratore può comunque tutto (d'ufficio, con motivazione e audit): qui conta chi lo può fare
// con un ruolo suo, perché il lavoro non dipenda dall'amministratore.

// Livelli di un'azione scoperta.
const (
	// DutyBlocking: senza nessuno il lavoro del modulo si ferma (o resta solo all'amministratore).
	DutyBlocking = "blocking"
	// DutyAdvised: una funzione resta all'amministratore; il modulo lavora lo stesso.
	DutyAdvised = "advised"
)

// Duty è un'azione del lavoro quotidiano. Module è la chiave del modulo (internal/api/shared/modules.go):
// vuota = sempre accesa. Basta uno dei permessi di Perms. Il nome e la spiegazione stanno nelle
// traduzioni dell'interfaccia (chifacosa.duty.<Key>).
type Duty struct {
	Key    string   `json:"key"`
	Module string   `json:"module"`
	Perms  []string `json:"perms"`
	Level  string   `json:"level"`
}

// Duties: nell'ordine in cui si mostrano. Un permesso nuovo che serve al lavoro di tutti i giorni va
// aggiunto qui (lo controlla TestDutiesCoverOperationalPermissions).
var Duties = []Duty{
	{"element_write", "", []string{ElementWrite}, DutyBlocking},
	{"demand_finance", "demand", []string{FinanceWrite}, DutyAdvised},
	{"demand_portfolio", "demand", []string{PortfolioAdmin}, DutyAdvised},
	{"demand_campaigns", "demand", []string{DemandCampaigns}, DutyAdvised},
	{"projects_plan", "projects", []string{ProjectsPlan}, DutyAdvised},
	{"architecture_catalog", "architecture", []string{ArchWrite}, DutyAdvised},
	{"testing_write", "testing", []string{TestingWrite}, DutyBlocking},
	{"testing_execute", "testing", []string{TestingExecute}, DutyBlocking},
	{"testing_admin", "testing", []string{TestingAdmin}, DutyAdvised},
	{"continuity_write", "continuity", []string{ContinuityWrite}, DutyBlocking},
	{"continuity_approve", "continuity", []string{ContinuityApprove}, DutyBlocking},
	{"devsecops_vuln", "devsecops", []string{DevsecopsVuln}, DutyBlocking},
	{"devsecops_admin", "devsecops", []string{DevsecopsAdmin}, DutyAdvised},
	{"release_manage", "devsecops", []string{ReleaseManage, DevsecopsAdmin}, DutyAdvised},
	{"risk_admin", "grc", []string{RiskAdmin}, DutyBlocking},
	{"incident_manage", "grc", []string{IncidentManage}, DutyBlocking},
	{"grc_admin", "grc", []string{GRCAdmin}, DutyBlocking},
	{"grc_audit", "grc", []string{GRCAudit}, DutyAdvised},
	{"privacy_write", "grc", []string{PrivacyWrite}, DutyAdvised},
	{"access_review", "grc", []string{AccessReview}, DutyAdvised},
}

// DutiesFor: le azioni che si fanno con il permesso p (anche come alternativa).
func DutiesFor(p string) []Duty {
	var out []Duty
	for _, d := range Duties {
		if contains(d.Perms, p) {
			out = append(out, d)
		}
	}
	return out
}

// Covers dice se un insieme di permessi (già espanso con Expand, senza "*") copre l'azione.
func (d Duty) Covers(perms []string) bool {
	for _, p := range d.Perms {
		if contains(perms, p) {
			return true
		}
	}
	return false
}
