package i18n

// Nomi dei compiti su un'unità (rbac.UnitRoles).
func init() {
	for it, en := range map[string]string{
		"Lettura":       "Reading",
		"Sviluppo":      "Delivery",
		"Business":      "Business",
		"Collaudo":      "Acceptance testing",
		"Coordinamento": "Coordination",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
