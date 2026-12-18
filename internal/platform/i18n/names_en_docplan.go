package i18n

// Nomi di sistema del piano documentale dei progetti (modules/pianodoc): in un file a parte, così chi lavora su altri
// moduli non tocca le stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"Documenti richiesti dal piano documentale": "Documents required by the document plan",
		"Documenti richiesti non ancora approvati":  "Required documents not yet approved",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
