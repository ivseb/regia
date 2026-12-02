package i18n

// Etichette uniche dei dati della richiesta (verifica di usabilità, G16 e F12): una sola forma per
// la motivazione principale (prima «Driver») e per la data desiderata di go-live (prima «Data
// desiderata» accanto a un campo «Data go-live richiesta»), e il ruolo «Referente IT». In un file a
// parte, così chi lavora su altri moduli non tocca le stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"Motivazione principale":     "Main driver",
		"Data desiderata di go-live": "Desired go-live date",
		"Referente IT":               "IT contact",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
