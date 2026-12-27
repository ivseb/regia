package i18n

// Nomi dei ruoli su un'unità (rbac.UnitRoles, rbac.ImplicitUnitRoles) e dell'affidamento (rbac.SupplierRole).
func init() {
	for it, en := range map[string]string{
		"Lettura":               "Reading",
		"Sviluppo":              "Delivery",
		"Business":              "Business",
		"Collaudo":              "Acceptance testing",
		"Coordinamento":         "Coordination",
		"Responsabile d'unità":  "Unit manager",
		"Collaboratore":         "Contributor",
		"Fornitore":             "Supplier",
		"Persona della società": "Company member",
		"Aprire richieste":      "Open requests",
		"Apre nuove richieste, sull'organizzazione o nell'unità in cui vale. Le corregge finché non sono prese in carico; non modifica quelle degli altri.": "Opens new requests, across the organization or in the unit it applies to. Can correct them until they are taken on; cannot edit other people's requests.",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
