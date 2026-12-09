package i18n

// Nomi di sistema della campagna di demand (ondata 5, C11): le quattro fasi di partenza. In un file a parte, così
// chi lavora su altri moduli non tocca le stesse righe di names_en.go. Un nome già tradotto altrove resta com'è.
func init() {
	for it, en := range map[string]string{
		"Raccolta idee":                  "Idea collection",
		"Messa a punto":                  "Refinement",
		"Stime e pianificazione":         "Estimates and planning",
		"Consolidamento del portafoglio": "Portfolio consolidation",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
