package rbac

// ConfigManagerRole è il ruolo di sistema «Gestore …» di un'area di configurazione. Il ruolo d'area
// (Key) si assegna sull'organizzazione e vale per tutta l'area; il ruolo d'oggetto (ObjectKey, vuoto
// per le aree senza oggetti) si assegna su un solo oggetto di configurazione (un processo, un catalogo…)
// e non dà permessi: il perimetro lo decide chi controlla l'incarico.
type ConfigManagerRole struct {
	Area       string
	Key        string
	Name       string
	ObjectKey  string
	ObjectName string
	// Permissions: il permesso di modulo che l'incarico d'area dà, dove l'area ne ha uno.
	Permissions []string
}

// ConfigManagerRoles: un ruolo d'area per ogni area, nell'ordine in cui le aree si mostrano.
var ConfigManagerRoles = []ConfigManagerRole{
	{Area: "processes", Key: "config_processes", Name: "Gestore processi", ObjectKey: "config_object_processes", ObjectName: "Gestore di un processo"},
	{Area: "reviews", Key: "config_reviews", Name: "Gestore valutazioni", ObjectKey: "config_object_reviews", ObjectName: "Gestore di un modello o tipo di valutazione"},
	{Area: "requirements", Key: "config_requirements", Name: "Gestore requisiti", ObjectKey: "config_object_requirements", ObjectName: "Gestore di un catalogo dei requisiti",
		Permissions: []string{RequirementsAdmin}},
	{Area: "devsecops", Key: "config_devsecops", Name: "Gestore DevSecOps", Permissions: []string{DevsecopsAdmin}},
	{Area: "approvals", Key: "config_approvals", Name: "Gestore approvazioni", ObjectKey: "config_object_approvals", ObjectName: "Gestore di un iter di approvazione"},
	{Area: "portal", Key: "config_portal", Name: "Gestore portale", ObjectKey: "config_object_portal", ObjectName: "Gestore di una voce del portale"},
	{Area: "governance", Key: "config_governance", Name: "Gestore organi di governance", ObjectKey: "config_object_governance", ObjectName: "Gestore di un organo di governance"},
	{Area: "organization", Key: "config_organization", Name: "Gestore organizzazione"},
	{Area: "compliance", Key: "config_compliance", Name: "Gestore conformità", Permissions: []string{GRCAdmin}},
	{Area: "risks", Key: "config_risks", Name: "Gestore rischi", Permissions: []string{RiskAdmin}},
	{Area: "continuity", Key: "config_continuity", Name: "Gestore continuità", Permissions: []string{ContinuityAdmin}},
	{Area: "documents", Key: "config_documents", Name: "Gestore documenti"},
}

// AreaPermission: il permesso di modulo che l'incarico su tutta un'area dà (vuoto se l'area non ne ha uno).
func AreaPermission(area string) string {
	for _, r := range ConfigManagerRoles {
		if r.Area == area && len(r.Permissions) > 0 {
			return r.Permissions[0]
		}
	}
	return ""
}
