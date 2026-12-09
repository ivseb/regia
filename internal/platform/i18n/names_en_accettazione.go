package i18n

// Nomi di sistema dell'accettazione sui test (internal/modules/testmgmt, fatti.go): in un file a parte, così
// chi lavora su altri moduli non tocca le stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"Accettazione del business firmata":                            "Business acceptance signed",
		"Cicli di test aperti con i criteri di uscita non soddisfatti": "Open test cycles with unmet exit criteria",
		"Casi falliti nei cicli di test aperti":                        "Failed cases in open test cycles",
		"Accettazione del business sui test":                           "Business acceptance on tests",
	} {
		namesEn[it] = en
	}
}
