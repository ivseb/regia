package i18n

// Nomi di sistema dei modelli di change standard e del CAB (ondata 3, C7): tipo, spazio, fasi, politica,
// fatti e relazione con gli incidenti. In un file a parte, così chi lavora su altri moduli non tocca le
// stesse righe di names_en.go. Un nome già tradotto altrove resta com'è.
func init() {
	for it, en := range map[string]string{
		"Modello di change standard":                                   "Standard change model",
		"Modelli di change standard":                                   "Standard change models",
		"Change e CAB":                                                 "Change and CAB",
		"CAB ristretto":                                                "Emergency CAB",
		"Approvazione del modello standard":                            "Standard model approval",
		"Criticità delle applicazioni toccate":                         "Criticality of the applications touched",
		"Esposizione delle applicazioni toccate":                       "Exposure of the applications touched",
		"Vulnerabilità gravi ancora aperte nelle applicazioni toccate": "Serious vulnerabilities still open in the applications touched",
		"Deroghe alle vulnerabilità ancora aperte":                     "Vulnerability exceptions still open",
		"Gli ultimi controlli della pipeline sono tutti passati":       "The latest pipeline checks all passed",
		"Esito della revisione a posteriori del CAB":                   "Outcome of the CAB post-implementation review",
		"Bozza":                         "Draft",
		"In approvazione":               "In approval",
		"Approvato":                     "Approved",
		"Revocato":                      "Revoked",
		"Scaduto":                       "Expired",
		"Chiedi l'approvazione del CAB": "Ask the CAB for approval",
		"Riapri come bozza":             "Reopen as draft",
		"Condizione scritta":            "Condition written",
		"scrivi la condizione che i change devono rispettare": "write the condition that changes must meet",
		"Condizione del modello":                              "Model condition",
		"Scadenza del modello":                                "Model expiry",
		"Modello scaduto":                                     "Model expired",
		"Percentuale a campione":                              "Sampling percentage",
		"Revoca proposta":                                     "Revocation proposed",
		"causato dal change":                                  "caused by the change",
		"ha causato l'incidente":                              "caused the incident",
		"Il modello si scrive in bozza, il CAB lo approva e, finché è approvato e non scaduto, i change che lo rispettano si autorizzano da soli.": "The model is written as a draft, the CAB approves it and, while it is approved and not expired, the changes that meet it are authorized on their own.",
		"Si scrivono la condizione, la finestra e la scadenza del modello.":                                                                        "The model's condition, window and expiry are written.",
		"Il CAB decide: chi ha proposto il modello non lo approva.":                                                                                "The CAB decides: whoever proposed the model does not approve it.",
		"I change che rispettano il modello si autorizzano senza riunione.":                                                                        "Changes that meet the model are authorized without a meeting.",
		"Il CAB ha revocato il modello: non vale più.":                                                                                             "The CAB revoked the model: it no longer applies.",
		"La data di scadenza è passata: per riusarlo serve una nuova approvazione.":                                                                "The expiry date has passed: a new approval is needed to use it again.",
		"Pacchetto di partenza: il modello si scrive in bozza, il CAB lo approva e, finché è approvato e non scaduto, i change che lo rispettano si autorizzano da soli. Un modello approvato non si modifica: per cambiarlo si riapre come bozza e il CAB lo approva di nuovo.": "Starter package: the model is written as a draft, the CAB approves it and, while it is approved and not expired, the changes that meet it are authorized on their own. An approved model cannot be edited: to change it, reopen it as a draft and the CAB approves it again.",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
