package i18n

// Nome del ruolo di sistema del revisore esterno (tenant/external_reviewer.go).
func init() {
	if _, ok := namesEn["Revisore esterno"]; !ok {
		namesEn["Revisore esterno"] = "External reviewer"
	}
}
