package rbac

// Permesso e ruolo di sistema di chi governa i rilasci (verifica per compiti, tema «Rilasci»;
// docs/rilasci.md). Il release manager pianifica i rilasci dall'interfaccia, collega a mano gli
// elementi e genera la certificazione del change, ma non ha i permessi delle macchine: l'invio
// dei dati della pipeline (devsecops.write) e la domanda del gate (devsecops.gate) restano ai
// token del ruolo «Pipeline». Migrazione 0190 per i tenant esistenti.
const (
	// ReleaseManage: pianificare e annullare i rilasci, collegare e togliere gli elementi,
	// collegare il change del rilascio a una richiesta e generare la certificazione.
	ReleaseManage = "release.manage"
)

func init() {
	Known = append(Known, ReleaseManage)
	SystemRoles = append(SystemRoles,
		SystemRole{"release_manager", "Release manager", []string{ElementRead, CommentWrite, ReleaseManage, IncidentRead, VulnRead}},
	)
	permissionInfo[ReleaseManage] = PermissionInfo{Name: "Gestire i rilasci", Area: "DevSecOps",
		Description: "Pianifica i rilasci, collega a mano gli elementi, collega il change a una richiesta e genera la certificazione del rilascio. Non invia i dati della pipeline e non chiede il gate."}
}
