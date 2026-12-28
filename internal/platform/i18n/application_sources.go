package i18n

func init() {
	Register(map[string]Msg{
		"validation.devsecops.repository_role":    {It: "Scegli un ruolo valido per il repository.", En: "Choose a valid repository role."},
		"validation.devsecops.repository_version": {It: "Il ruolo del repository esclude questa operazione sulle versioni. Verifica la configurazione nel catalogo applicativo.", En: "The repository role excludes this version operation. Check the application catalog."},
		"discovery.settings.current":              {It: "Regia · Configurazione effettiva dell’organizzazione", En: "Regia · Effective organisation settings"},
		"discovery.unnamed":                       {It: "Nuova Discovery", En: "New Discovery"},
		"discovery.picture.name":                  {It: "Il quadro", En: "The picture"},
		"discovery.picture.insight":               {It: "Deduzione da confermare: {text}", En: "Conclusion to confirm: {text}"},
		"discovery.reach.change":                  {It: "da cambiare", En: "to be changed"},
		"discovery.reach.same":                    {It: "resta com’è", En: "stays as it is"},
		"discovery.reach.ask":                     {It: "da chiedere", En: "to be asked"},
		"discovery.reach.unread":                  {It: "codice non letto", En: "code not read"},
		"discovery.reach.missing":                 {It: "In Architettura non risulta.", En: "Not recorded in Architecture."},
		"discovery.reach.shared":                  {It: "Nel codice di entrambe compare «{name}».", En: "“{name}” appears in the code of both."},
		"validation.discovery.reach_start":        {It: "Scegli da una a cinque applicazioni da cui parte il lavoro.", En: "Choose one to five applications where the work starts."},
		"validation.discovery.reach_code":         {It: "Di queste applicazioni Regia non può leggere il codice.", En: "Regia cannot read the code of these applications."},
		"discovery.settings.production":           {It: "Pipeline · Commit rilevati in produzione", En: "Pipelines · Commits observed in production"},
		"validation.devsecops.source_reason":      {It: "Inserisci una motivazione da 10 a 500 caratteri per il registro.", En: "Enter an audit reason between 10 and 500 characters."},
		"validation.devsecops.source_branch":      {It: "Indica un ramo valido o lascia il campo vuoto per usare quello predefinito.", En: "Enter a valid branch or leave the field blank to use the default."},
		"validation.devsecops.source_repository":  {It: "Seleziona un repository disponibile oppure indica un URL pubblico GitHub valido.", En: "Select an available repository or enter a valid public GitHub URL."},
	})
}
