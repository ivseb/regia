package i18n

// Nomi dei ruoli su un'unità (rbac.UnitRoles, rbac.ImplicitUnitRoles) e dell'affidamento (rbac.SupplierRole).
func init() {
	for it, en := range map[string]string{
		"Lettura":              "Reading",
		"Sviluppo":             "Delivery",
		"Business":             "Business",
		"Collaudo":             "Acceptance testing",
		"Coordinamento":        "Coordination",
		"Responsabile d'unità": "Unit manager",
		"Collaboratore":        "Contributor",
		"Fornitore":            "Supplier",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
