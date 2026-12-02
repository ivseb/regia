package i18n

// Nomi dei dati della richiesta che si bloccano per fase (engine.Lockable, modulo demand), mostrati nel
// confronto dell'ambiente di prova (rifiniture dopo la quarta ondata). In un file a parte, così chi
// lavora su altri moduli non tocca le stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"Modifiche del richiedente": "Changes by the requester",
		"Obbligo normativo":         "Regulatory obligation",
		"Stima massima":             "Maximum estimate",
		"Stima minima":              "Minimum estimate",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
