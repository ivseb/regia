package i18n

// Nomi di sistema del change di esercizio (internal/modules/change): in un file a parte, così chi lavora su
// altri moduli non tocca le stesse righe di names_en.go.
func init() {
	for _, names := range []map[string]string{changeNamesEnRoles(), changeNamesEnLifecycle()} {
		for it, en := range names {
			if _, ok := namesEn[it]; !ok {
				namesEn[it] = en
			}
		}
	}
}

// changeNamesEnRoles raccoglie i nomi inglesi di ruoli, relazioni, pacchetto di partenza e primi stati del change.
func changeNamesEnRoles() map[string]string {
	return map[string]string{
		"Responsabile dell'applicazione":                "Application owner",
		"Responsabile in esercizio":                     "Operations owner",
		"riguarda":                                      "concerns",
		"è toccata dal change":                          "is affected by the change",
		"Autorizzazione del change":                     "Change authorization",
		"Iscrivi il change nell'anagrafica dei rilasci": "Register the change in the release registry",
		"Dà al change un numero nell'anagrafica dei rilasci, quello che le pipeline e il gate di rilascio usano.": "Gives the change a number in the release registry, the one pipelines and the release gate use.",
		"Change di esercizio": "Operational change",
		"Pacchetto di partenza: registrato, autorizzato (dal modello standard, dal responsabile, dal CAB o dal CAB ristretto), attuato con il rilascio, osservato con le verifiche e consegnato all'esercizio. L'autorizzazione di Regia basta al gate di rilascio, anche senza richiesta.": "Starter package: registered, authorized (by the standard model, the owner, the CAB or the restricted CAB), carried out with the release, observed with checks and handed over to operations. Regia's authorization is enough for the release gate, even without a request.",
		"Registrato": "Registered",
		"Il change è registrato: si compilano classe, finestra e strategia di rollback.": "The change is registered: class, window and rollback strategy are filled in.",
		"In autorizzazione": "In authorization",
		"Chi deve autorizzare lo sta valutando (responsabile, CAB o CAB ristretto).": "Whoever has to authorize is evaluating it (owner, CAB or restricted CAB).",
		"Autorizzato": "Authorized",
		"Il change può essere rilasciato: il gate di rilascio lo accetta.": "The change can be released: the release gate accepts it.",
		"In attuazione": "Being carried out",
		"Il rilascio in produzione è avvenuto: si verifica che l'intervento sia concluso.": "The release in production happened: we check the intervention is complete.",
		"In osservazione": "Under observation",
		"Il change è in produzione e si osserva per i giorni stabiliti, con le verifiche dopo il rilascio.": "The change is in production and is observed for the set days, with the post-release checks.",
		"Consegnato all'esercizio":                               "Handed over to operations",
		"Chi gestisce l'esercizio ha preso in carico il change.": "Whoever runs operations has taken the change over.",
		"Chiuso":                                   "Closed",
		"Il change è concluso e documentato.":      "The change is complete and documented.",
		"Respinto":                                 "Rejected",
		"L'autorizzazione è stata negata.":         "Authorization was denied.",
		"Annullato":                                "Cancelled",
		"Il change non si farà più.":               "The change will not happen anymore.",
		"Rollback eseguito":                        "Rolled back",
		"Si è tornati alla situazione precedente.": "The previous situation was restored.",
		"Classe indicata":                          "Class given",
		"indica la classe del change (standard, normale o emergenza)": "state the class of the change (standard, normal or emergency)",
		"Finestra indicata": "Window given",
		"indica quando inizia la finestra dell'intervento": "state when the intervention window starts",
		"Strategia di rollback":                            "Rollback strategy",
		"descrivi la strategia di rollback":                "describe the rollback strategy",
		"Modello standard valido":                          "Valid standard model",
		"il change non segue un modello standard valido":   "the change does not follow a valid standard model",
		"Verifiche complete":                               "Checks complete",
		"le verifiche dopo il rilascio non sono tutte chiuse o ce n'è una con esito negativo": "post-release checks are not all closed or one has a negative outcome",
		"indica il responsabile in esercizio che prende in carico il change":                  "name the operations owner who takes the change over",
		"Esito compilato":                   "Outcome filled in",
		"indica l'esito del change":         "state the outcome of the change",
		"Chiedi l'autorizzazione":           "Request authorization",
		"Autorizza con il modello standard": "Authorize with the standard model",
		"Esegui il rollback":                "Perform the rollback",
		"Consegna all'esercizio":            "Hand over to operations",
		"Chiudi il change":                  "Close the change",
	}
}

// changeNamesEnLifecycle raccoglie i nomi inglesi di azioni, controlli e periodi del change.
func changeNamesEnLifecycle() map[string]string {
	return map[string]string{
		"Annulla il change":                           "Cancel the change",
		"Riapri come registrato":                      "Reopen as registered",
		"Il change entra nell'anagrafica dei rilasci": "The change enters the release registry",
		"Classe del change":                           "Change class",
		"Standard: modello già approvato dal CAB. Normale: passa dall'autorizzazione. Emergenza: urgente, la decide il CAB ristretto, se l'avete.": "Standard: model already approved by the CAB. Normal: goes through authorization. Emergency: urgent, decided by the emergency CAB, if you have one.",
		"Standard: modello già approvato dal CAB. Normale: passa dall'autorizzazione. Emergenza: urgente, autorizzata dal CAB ristretto.":          "Standard: model already approved by the CAB. Normal: goes through authorization. Emergency: urgent, authorized by the restricted CAB.",
		"Normale":         "Normal",
		"Emergenza":       "Emergency",
		"Classificazione": "Classification",
		"Impatto":         "Impact",
		"Quanto sono gravi le conseguenze se il change va male.": "How serious the consequences are if the change goes wrong.",
		"Basso":       "Low",
		"Medio":       "Medium",
		"Alto":        "High",
		"Esposizione": "Exposure",
		"Quante persone, sistemi o clienti sono toccati dal change.": "How many people, systems or customers the change touches.",
		"Rischio del change": "Change risk",
		"Si ricava da impatto ed esposizione: non si scrive a mano.": "Derived from impact and exposure: it is not written by hand.",
		"Modello standard": "Standard model",
		"La chiave del modello standard approvato dal CAB, se il change ne segue uno. Lo controlla Regia al momento dell'autorizzazione.": "The key of the standard model approved by the CAB, if the change follows one. Regia checks it at authorization time.",
		"Inizio della finestra":                       "Window start",
		"Quando è previsto l'inizio dell'intervento.": "When the intervention is expected to start.",
		"Finestra":            "Window",
		"Fine della finestra": "Window end",
		"Quando è previsto che l'intervento sia concluso.":            "When the intervention is expected to be over.",
		"Istruzioni di rilascio":                                      "Release instructions",
		"I passi per mettere il change in esercizio.":                 "The steps to put the change into operation.",
		"Piano di attuazione":                                         "Implementation plan",
		"Come si torna indietro se qualcosa va storto, e chi decide.": "How to go back if something goes wrong, and who decides.",
		"File di configurazione":                                      "Configuration files",
		"I file o i parametri di configurazione che cambiano.":        "The configuration files or parameters that change.",
		"Giorni di osservazione":                                      "Observation days",
		"Quanti giorni dopo il rilascio in produzione si osserva il change prima di consegnarlo all'esercizio.": "How many days after the production release the change is observed before it is handed over to operations.",
		"Osservazione e esito": "Observation and outcome",
		"Esito del change":     "Change outcome",
		"Come è andato il change. Serve per consegnarlo all'esercizio.": "How the change went. Needed to hand it over to operations.",
		"Riuscito":                                      "Succeeded",
		"Riuscito con problemi":                         "Succeeded with problems",
		"Fallito":                                       "Failed",
		"Il change è autorizzato":                       "The change is authorized",
		"Via dell'autorizzazione":                       "Authorization route",
		"Segue un modello standard valido":              "Follows a valid standard model",
		"Perché il modello standard non vale":           "Why the standard model does not apply",
		"Verifiche dopo il rilascio ancora da fare":     "Post-release checks still to do",
		"Verifiche dopo il rilascio con esito negativo": "Post-release checks with a negative outcome",
		"È stato rilasciato in produzione":              "Has been released to production",
		"Fine del periodo di osservazione":              "End of the observation period",
		"Il periodo di osservazione è finito":           "The observation period is over",
	}
}
