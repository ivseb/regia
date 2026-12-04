package i18n

// Passaggi aggiunti ai processi di partenza per tornare indietro (seconda ondata di correzioni di
// usabilità, engine/proposte.go): in un file a parte, così chi lavora su altri moduli non tocca le
// stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"Ritira":                  "Withdraw",
		"Descrizione del bisogno": "Description of the need",
		"Riprendi il lavoro":      "Resume the work",
		"Riapri l'incidente":      "Reopen the incident",
		"Riapri lo sprint":        "Reopen the sprint",
		"Ripristina come bozza":   "Restore as draft",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
