package i18n

// Nomi di sistema dei test di sicurezza pianificati (internal/modules/sectest): in un file a parte, così
// chi lavora su altri moduli non tocca le stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		// Spazio, tipo, ruoli.
		"Test di sicurezza":                  "Security tests",
		"Responsabile del test di sicurezza": "Security test owner",
		"Esecutore del test di sicurezza":    "Security test executor",
		// Processo di partenza.
		"Ciclo di vita del test di sicurezza": "Security test lifecycle",
		"Richiesto":                           "Requested",
		"In preparazione":                     "In preparation",
		"Pianificato":                         "Planned",
		"Concluso":                            "Concluded",
		"Il test è stato chiesto: perimetro e applicazioni sono decisi, la preparazione non è partita.": "The test has been requested: scope and applications are decided, preparation has not started.",
		"Si prepara tutto quello che serve al fornitore: la lista di controllo guida i preparativi.":    "Everything the provider needs is being prepared: the checklist guides the work.",
		"Finestra e fornitore confermati.":                              "Window and provider confirmed.",
		"Il test è in corso.":                                           "The test is under way.",
		"Esito registrato; i rilievi sono vulnerabilità come le altre.": "Outcome recorded; findings are vulnerabilities like any other.",
		"Il test non si fa.":                                            "The test will not take place.",
		"Preparazione completa":                                         "Preparation complete",
		"Esito registrato":                                              "Outcome recorded",
		"Avvia la preparazione":                                         "Start preparation",
		"Conferma la finestra":                                          "Confirm the window",
		"Avvia il test":                                                 "Start the test",
		"Concludi il test":                                              "Conclude the test",
		"Annulla":                                                       "Cancel",
		"Riapri":                                                        "Reopen",
		// Azione e fatti per le regole.
		"Imposta lo stadio del test di sicurezza": "Set the security test stage",
		"Usata dal processo dei test di sicurezza: requested, preparing (prepara la lista di controllo), planned, running, concluded, cancelled.": "Used by the security test process: requested, preparing (builds the checklist), planned, running, concluded, cancelled.",
		"Data del prossimo pentest":                 "Date of the next pentest",
		"Pentest prenotato per il progetto":         "Pentest booked for the project",
		"Pentest scaduto o mai fatto":               "Pentest overdue or never done",
		"Rilievi alti aperti":                       "Open high findings",
		"Rilievi aperti":                            "Open findings",
		"Rilievi critici aperti":                    "Open critical findings",
		"Stadio del test":                           "Test stage",
		"Voci della lista di controllo da chiudere": "Checklist items still open",
		"Voci della lista di controllo in ritardo":  "Checklist items overdue",
		// Lista di controllo di partenza.
		"Indirizzi e ambienti da provare":                                   "Addresses and environments to test",
		"Utenze di prova per ogni ruolo":                                    "Test accounts for each role",
		"Specifiche delle API":                                              "API specifications",
		"Referente tecnico durante la finestra":                             "Technical contact during the window",
		"Autorizzazione al test firmata dal responsabile dell'applicazione": "Test authorization signed by the application owner",
		"Accesso al codice sorgente":                                        "Access to the source code",
		"Referente tecnico per le domande":                                  "Technical contact for questions",
		"Documenti e politiche da consegnare":                               "Documents and policies to hand over",
		"Referente per le interviste":                                       "Contact for interviews",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
