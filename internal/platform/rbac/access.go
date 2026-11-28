package rbac

// Permessi e ruolo di sistema della revisione degli accessi (docs/sviluppo/revisione-accessi.md).
// In un file a parte, come quelli della conformità: si aggiungono a Known, ai ruoli e al catalogo.
const (
	// AccessReview: campagne di revisione degli accessi (Regia e applicazioni) e conti delle
	// applicazioni del catalogo. Le revoche seguono comunque le regole di escalation: si toglie solo
	// quello che si potrebbe dare.
	AccessReview = "access.review"
	// AccessImport: invio dei conti di un'applicazione dall'API (per i token di pipeline e connettori).
	AccessImport = "access.import"
)

func init() {
	Known = append(Known, AccessReview, AccessImport)
	SystemRoles = append(SystemRoles,
		SystemRole{"access_manager", "Responsabile degli accessi", []string{ElementRead, AccessReview}},
	)
	permissionInfo[AccessReview] = PermissionInfo{Name: "Gestire le revisioni degli accessi", Area: "Configurazione",
		Description: "Lancia e chiude le campagne di revisione degli accessi a Regia e alle applicazioni, importa i conti delle applicazioni e applica le revoche che i revisori non possono fare."}
	permissionInfo[AccessImport] = PermissionInfo{Name: "Inviare i conti delle applicazioni", Area: "Configurazione",
		Description: "Invia dall'API l'elenco dei conti e dei ruoli di un'applicazione del catalogo, per i token API."}
}
