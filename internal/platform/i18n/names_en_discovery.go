package i18n

// Nomi dei ruoli di sistema che valgono su una Discovery (rbac.DiscoveryRoles).
func init() {
	for it, en := range map[string]string{
		"Lettore della Discovery":      "Discovery reader",
		"Redattore della Discovery":    "Discovery editor",
		"Chi pubblica dalla Discovery": "Discovery publisher",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
