package rbac

// Permesso della configurazione DevSecOps (configurazione delegata, terza ondata). Prima stava
// sotto architecture.write: chi ha architecture.write continua ad averlo (Implied).
const (
	// DevsecopsAdmin: gate di rilascio, SLA delle vulnerabilità, politica della pipeline, soglie
	// DORA, ambienti e associazioni dei servizi.
	DevsecopsAdmin = "devsecops.admin"
)

func init() {
	Known = append(Known, DevsecopsAdmin)
	permissionInfo[DevsecopsAdmin] = PermissionInfo{Name: "Configurare DevSecOps", Area: "DevSecOps",
		Description: "Decide le regole del gate di rilascio, i tempi per correggere le vulnerabilità, la politica della pipeline e le soglie DORA, e approva le eccezioni."}
	SystemRoles = append(SystemRoles,
		SystemRole{"devsecops_admin", "Responsabile DevSecOps", []string{ElementRead, CommentWrite, DevsecopsAdmin}},
	)
	Implied[ArchWrite] = append(Implied[ArchWrite], DevsecopsAdmin)
}
