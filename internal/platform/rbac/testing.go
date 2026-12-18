package rbac

// Permessi e ruoli di sistema della gestione dei test (docs/development/test-management.md). In un
// file a parte, come quelli della continuità: si aggiungono a Known, ai ruoli e al catalogo.
const (
	// TestingWrite: casi di test, passi, cartelle, cicli.
	TestingWrite = "testing.write"
	// TestingExecute: eseguire i test (runner) e aprire i bug dai passi.
	TestingExecute = "testing.execute"
	// TestingAdmin: configurazione della gestione dei test e preparazione del modulo.
	TestingAdmin = "testing.admin"
)

func init() {
	Known = append(Known, TestingWrite, TestingExecute, TestingAdmin)
	SystemRoles = append(SystemRoles,
		SystemRole{"test_manager", "Responsabile dei test", []string{ElementRead, ElementWrite, CommentWrite, TestingWrite, TestingExecute, TestingAdmin}},
		SystemRole{"tester", "Tester", []string{ElementRead, ElementWrite, CommentWrite, TestingExecute}},
	)
	permissionInfo[TestingWrite] = PermissionInfo{Name: "Scrivere i casi di test", Area: "Lavoro",
		Description: "Crea e modifica casi di test, passi e cartelle del piano dei test, e pianifica i cicli."}
	permissionInfo[TestingExecute] = PermissionInfo{Name: "Eseguire i test", Area: "Lavoro",
		Description: "Esegue i test passo per passo, registra gli esiti e apre i bug dai passi falliti."}
	permissionInfo[TestingAdmin] = PermissionInfo{Name: "Configurare la gestione dei test", Area: "Configurazione",
		Description: "Prepara il modulo e sceglie lo strumento dei test (ALM o Regia) per organizzazione e applicazione."}
}
