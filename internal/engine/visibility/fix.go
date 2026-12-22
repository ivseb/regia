package visibility

// CorrectionRoles: i ruoli sull'elemento di chi ne è responsabile e può correggerne la fase.
var CorrectionRoles = map[string][]string{
	"business_request": {"demand_manager", "pmo"},
	"impact":           {"demand_manager", "pmo"},
	"project":          {"project_manager", "pmo"},
	"program":          {"program_manager", "pmo"},
	"work_package":     {"project_manager", "pmo"},
	"change_request":   {"project_manager", "pmo"},
	"milestone":        {"project_manager", "pmo"},
	"deliverable":      {"project_manager", "pmo"},
	"incident":         {"incident_lead"},
	// Lo sprint avviato per errore torna pianificato: il referente del team, se ha
	// il ruolo sullo sprint. Dal backlog il referente lo può anche annullare (CancelSprint).
	"sprint": {"team_lead"},
}
