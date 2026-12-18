package i18n

// Nomi di sistema del modello di avvio «SDLC regolato»: campi del progetto e loro opzioni, tipi di valutazione,
// processo correttivo e spazio dei documenti. In un file a parte, così chi lavora su altri moduli non tocca le
// stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		// Campi del progetto e opzioni
		"Dimensione del progetto":               "Project size",
		"Grande":                                "Large",
		"Media":                                 "Medium",
		"Piccola":                               "Small",
		"Motivo della dimensione scelta a mano": "Reason for the manually chosen size",
		"Metodologia":                           "Methodology",
		"Cascata":                               "Waterfall",
		"Agile":                                 "Agile",
		"Correttiva":                            "Corrective",
		"Esposizione":                           "Exposure",
		"Internet":                              "Internet",
		"Interna":                               "Internal",
		"Tratta dati personali":                 "Processes personal data",
		"Usa componenti di intelligenza artificiale": "Uses artificial intelligence components",
		"Usa servizi cloud":                          "Uses cloud services",
		"Coinvolge fornitori esterni":                "Involves external suppliers",
		"Tocca una funzione critica":                 "Affects a critical function",
		"Coinvolgimento della Design Authority":      "Design Authority involvement",
		"Coinvolta":                                  "Involved",
		"Non coinvolta":                              "Not involved",
		"Classe di sicurezza":                        "Security class",
		"Critica":                                    "Critical",
		"Medio-bassa":                                "Medium-low",
		"Giorni di sviluppo":                         "Development days",
		"Giorni di test":                             "Test days",
		"Budget di sviluppo":                         "Development budget",
		"Budget di automazione dei test":             "Test automation budget",
		// Tipi di valutazione
		"Sicurezza del progetto":      "Project security",
		"Checklist infrastrutturale":  "Infrastructure checklist",
		"Privacy del progetto":        "Project privacy",
		"Rischi dell'AI del progetto": "Project AI risks",
		// Processo correttivo e spazio dei documenti
		"Progetto correttivo":    "Corrective project",
		"Sospeso":                "Suspended",
		"Documenti dei progetti": "Project documents",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
