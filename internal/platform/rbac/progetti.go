package rbac

// Permesso dei progetti (terza ondata di correzioni di usabilità, G20). Prima bastava
// element.write per modificare il piano di qualsiasi progetto e per accettare i SAL del fornitore.
// Ora il piano lo cambia chi ne è responsabile: il PM e il PMO del progetto, chi ha la delega sul
// processo dei progetti e chi ha questo permesso, che vale su tutti i progetti (l'ufficio di PMO).
// Compatibilità: chi ha element.write continua a pianificare i progetti in cui ha già un ruolo
// (internal/modules/projects, canPlan) e chi governa il portafoglio ha anche questo permesso.
const (
	// ProjectsPlan: piano di tutti i progetti e decisione su SAL e deliverable dei fornitori.
	ProjectsPlan = "projects.plan"
)

func init() {
	Known = append(Known, ProjectsPlan)
	permissionInfo[ProjectsPlan] = PermissionInfo{Name: "Pianificare tutti i progetti", Area: "Lavoro",
		Description: "Modifica il piano di ogni progetto (fasi, work package, milestone, fornitori) e accetta o respinge SAL e deliverable come il PMO. Senza, si pianificano solo i progetti in cui si è PM o PMO."}
	Implied[PortfolioAdmin] = append(Implied[PortfolioAdmin], ProjectsPlan)
}
