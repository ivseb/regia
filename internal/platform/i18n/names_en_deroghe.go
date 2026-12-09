package i18n

// Nomi di sistema di deroghe ed eccezioni uniformi (internal/modules/deadlines): fatti nuovi per le regole.
func init() {
	for it, en := range map[string]string{
		"Tappe dei piani di rimedio in ritardo": "Overdue steps of remediation plans",
		"Decisione non ratificata dall'organo":  "Decision not ratified by the body",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
