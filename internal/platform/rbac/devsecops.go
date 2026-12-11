package rbac

// Permesso della configurazione DevSecOps (configurazione delegata, terza ondata). Prima stava
// sotto architecture.write: chi ha architecture.write continua ad averlo (Implied).
const (
	// DevsecopsAdmin: gate di rilascio, SLA delle vulnerabilità, politica della pipeline, soglie
	// DORA, ambienti e associazioni dei servizi.
	DevsecopsAdmin = "devsecops.admin"
	// DevsecopsVuln: lavorare sulle vulnerabilità da sicurezza (terza ondata di correzioni di
	// usabilità, G21): prendere in carico, assegnare, chiedere eccezioni, chiudere anche le
	// critiche, segnare i falsi positivi e riaprire. Non dà la politica né le SLA. Non viene da
	// devsecops.admin: chi configura DevSecOps per conto di architecture.write (gli architetti)
	// regola gate e SLA ma non agisce sulle vulnerabilità. Il ruolo «Responsabile DevSecOps» lo
	// ha in modo esplicito (migrazione 0189 per i ruoli già salvati).
	DevsecopsVuln = "devsecops.vuln"
)

func init() {
	Known = append(Known, DevsecopsAdmin, DevsecopsVuln)
	permissionInfo[DevsecopsAdmin] = PermissionInfo{Name: "Configurare DevSecOps", Area: "DevSecOps",
		Description: "Decide le regole del gate di rilascio, i tempi per correggere le vulnerabilità, la politica della pipeline e le soglie DORA, e approva le eccezioni."}
	permissionInfo[DevsecopsVuln] = PermissionInfo{Name: "Gestire le vulnerabilità", Area: "DevSecOps",
		Description: "Prende in carico e assegna le vulnerabilità, chiede le eccezioni, chiude anche le critiche, segna i falsi positivi e riapre quelle chiuse. Non cambia la politica né i tempi di correzione."}
	SystemRoles = append(SystemRoles,
		SystemRole{"devsecops_admin", "Responsabile DevSecOps", []string{ElementRead, CommentWrite, DevsecopsAdmin, DevsecopsVuln, IncidentRead, VulnRead}},
		// Sicurezza operativa segnala anche rischi e incidenti (quinta ondata, risk.report).
		SystemRole{"security_ops", "Sicurezza operativa", []string{ElementRead, CommentWrite, DevsecopsVuln, RiskReport, RiskRead, IncidentRead, VulnRead}},
	)
	Implied[ArchWrite] = append(Implied[ArchWrite], DevsecopsAdmin)
}
