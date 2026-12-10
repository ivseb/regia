package i18n

// Nomi dei dati usabili nelle condizioni dei documenti (verifica di usabilità, K7).
func init() {
	for it, en := range map[string]string{
		"Nome del documento": "Document name",
		"Monitoraggio":       "Monitoring",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
