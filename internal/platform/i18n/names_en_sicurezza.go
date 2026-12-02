package i18n

// Nomi di sistema del permesso e del ruolo di chi fa sicurezza sulle vulnerabilità (terza ondata di
// correzioni di usabilità, G21; rbac/devsecops.go): in un file a parte, così chi lavora su altri
// moduli non tocca le stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"Sicurezza operativa":      "Security operations",
		"Gestire le vulnerabilità": "Manage vulnerabilities",
		// Quinta ondata: chi fa sicurezza segnala rischi e incidenti (rbac/risk.go).
		"Segnalare rischi e incidenti": "Report risks and incidents",
		"Segnala un rischio o un incidente anche senza poter modificare gli elementi. Non valuta né tratta i rischi.":                                                                                 "Reports a risk or an incident even without being able to edit items. Does not assess or treat risks.",
		"Prende in carico e assegna le vulnerabilità, chiede le eccezioni, chiude anche le critiche, segna i falsi positivi e riapre quelle chiuse. Non cambia la politica né i tempi di correzione.": "Takes and assigns vulnerabilities, requests exceptions, closes critical ones too, marks false positives and reopens closed ones. Does not change the policy or the fix deadlines.",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
