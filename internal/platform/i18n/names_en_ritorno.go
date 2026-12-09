package i18n

// Nomi di sistema del ritorno alla richiesta («non fattibile così»): la fase «Da ridecidere» del processo
// di partenza del demand. In un file a parte, così chi lavora su altri moduli non tocca le stesse righe di
// names_en.go.
func init() {
	for it, en := range map[string]string{
		"Da ridecidere": "To be reconsidered",
		"Il progetto ha detto che così non si può: il business sceglie se proseguire con un'alternativa, chiedere una variazione o chiudere.": "The project said it cannot be done this way: the business chooses whether to go on with an alternative, ask for a variation or close it.",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
