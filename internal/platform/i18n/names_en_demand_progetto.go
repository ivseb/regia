package i18n

// Nomi di sistema del modello «Dal demand al progetto» (modules/demandprogetto): la dimensione del progetto prima
// della pianificazione e il business che recepisce stime e piano prima dell'avvio. In un file a parte, così chi
// lavora su altri moduli non tocca le stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"La dimensione del progetto è indicata": "The project size is set",
		"Manca la dimensione del progetto: chi coordina la indica nei campi del progetto prima di passare alla pianificazione": "The project size is missing: whoever coordinates sets it in the project fields before moving to planning",
		"In attesa del business": "Waiting for the business",
		"Stime e piano sono pronti: chi rappresenta il business sul progetto li recepisce, e con questo il progetto parte.": "Estimates and plan are ready: whoever represents the business on the project acknowledges them, and with that the project starts.",
		"Il referente di business è nominato": "The business owner is appointed",
		"Serve nominare il referente di business del progetto: è lui a recepire stime e piano prima che il progetto parta": "The project needs a business owner: they acknowledge estimates and plan before the project starts",
		"Chiedi al business di recepire stime e piano":              "Ask the business to acknowledge estimates and plan",
		"Il business ha recepito stime e piano: avvia l'esecuzione": "The business has acknowledged estimates and plan: start execution",
		"Torna alla pianificazione":                                 "Back to planning",
		"Progetto annullato":                                        "Project cancelled",
		"Chiudi la richiesta":                                       "Close the request",
		"Rimetti in portafoglio":                                    "Put back in the portfolio",
		"Il progetto è annullato":                                   "The project is cancelled",
		"Riporta la richiesta: il progetto è annullato":             "Bring the request back: the project is cancelled",
		"La richiesta ha ancora un progetto aperto: torna a chi governa la domanda quando il progetto viene annullato": "The request still has an open project: it goes back to whoever governs demand when the project is cancelled",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
