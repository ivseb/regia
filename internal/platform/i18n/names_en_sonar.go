package i18n

// Nomi di sistema del connettore Sonar in sola lettura (internal/modules/devsecops/core/sonarfacts.go):
// in un file a parte, così chi lavora su altri moduli non tocca le stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"Progetti Sonar letti dell'applicazione":                              "Sonar projects read for the application",
		"Quality gate Sonar superato da tutti i progetti dell'applicazione":   "Sonar quality gate passed by all the application's projects",
		"Progetti Sonar con il quality gate non superato":                     "Sonar projects that fail the quality gate",
		"Bug segnalati da Sonar":                                              "Bugs reported by Sonar",
		"Vulnerabilità segnalate da Sonar (analisi del codice)":               "Vulnerabilities reported by Sonar (code analysis)",
		"Security hotspot di Sonar da rivedere":                               "Sonar security hotspots to review",
		"Code smell segnalati da Sonar":                                       "Code smells reported by Sonar",
		"Copertura dei test secondo Sonar, la più bassa tra i progetti (%)":   "Test coverage according to Sonar, lowest across projects (%)",
		"Righe duplicate secondo Sonar, la quota più alta tra i progetti (%)": "Duplicated lines according to Sonar, highest share across projects (%)",
		"Rating di sicurezza di Sonar, il peggiore tra i progetti":            "Sonar security rating, worst across projects",
		"Giorni dall'analisi Sonar più vecchia tra i progetti":                "Days since the oldest Sonar analysis across projects",
	} {
		namesEn[it] = en
	}
}
