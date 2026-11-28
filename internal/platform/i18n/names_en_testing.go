package i18n

// Nomi di sistema della gestione dei test (internal/modules/testmgmt): in un file a parte, così
// chi lavora su altri moduli non tocca le stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		// Tipo, ruoli, relazione, processo di partenza.
		"Caso di test":                     "Test case",
		"Responsabile dei test":            "Test manager",
		"Tester":                           "Tester",
		"verifica":                         "verifies",
		"è verificato da":                  "is verified by",
		"Ciclo di vita del caso di test":   "Test case lifecycle",
		"Bozza":                            "Draft",
		"In revisione":                     "In review",
		"Pronto":                           "Ready",
		"Obsoleto":                         "Obsolete",
		"Invia in revisione":               "Send for review",
		"Segna come pronto":                "Mark as ready",
		"Riporta in bozza":                 "Back to draft",
		"Rendi obsoleto":                   "Make obsolete",
		"Riprendi":                         "Resume",
		"Scrivere i casi di test":          "Write test cases",
		"Eseguire i test":                  "Run tests",
		"Configurare la gestione dei test": "Configure test management",
		"Crea e modifica casi di test, passi e cartelle del piano dei test, e pianifica i cicli.":                                             "Creates and edits test cases, steps and folders of the test plan, and plans cycles.",
		"Esegue i test passo per passo, registra gli esiti e apre i bug dai passi falliti.":                                                   "Runs tests step by step, records the results and opens bugs from failed steps.",
		"Prepara il modulo e sceglie lo strumento dei test (ALM o Regia) per organizzazione e applicazione.":                                  "Sets up the module and chooses the test tool (ALM or Regia) for the organization and for each application.",
		"Pacchetto di partenza: un caso di test si scrive in bozza, si rivede, è pronto per i cicli e diventa obsoleto quando non serve più.": "Starter package: a test case is written as a draft, reviewed, is ready for cycles and becomes obsolete when no longer needed.",
		"Il caso si sta scrivendo.":                                 "The case is being written.",
		"Passi e risultati attesi da rivedere.":                     "Steps and expected results to review.",
		"Il caso si può pianificare nei cicli.":                     "The case can be planned in cycles.",
		"Il caso non si esegue più; le esecuzioni passate restano.": "The case is no longer run; past runs remain.",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
