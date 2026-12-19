package i18n

func init() {
	Register(map[string]Msg{
		"discovery.settings.current":             {It: "Regia · Configurazione effettiva dell’organizzazione", En: "Regia · Effective organisation settings"},
		"discovery.settings.production":          {It: "Pipeline · Commit rilevati in produzione", En: "Pipelines · Commits observed in production"},
		"validation.devsecops.source_reason":     {It: "Inserisci una motivazione da 10 a 500 caratteri per il registro.", En: "Enter an audit reason between 10 and 500 characters."},
		"validation.devsecops.source_branch":     {It: "Indica un ramo valido o lascia il campo vuoto per usare quello predefinito.", En: "Enter a valid branch or leave the field blank to use the default."},
		"validation.devsecops.source_repository": {It: "Seleziona un repository disponibile oppure indica un URL pubblico GitHub valido.", En: "Select an available repository or enter a valid public GitHub URL."},
	})
}
