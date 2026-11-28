package i18n

// Nomi di sistema della revisione degli accessi (internal/modules/access, rbac/access.go): in un
// file a parte, così chi lavora su altri moduli non tocca le stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"Responsabile degli accessi":         "Access manager",
		"Gestire le revisioni degli accessi": "Manage access reviews",
		"Lancia e chiude le campagne di revisione degli accessi a Regia e alle applicazioni, importa i conti delle applicazioni e applica le revoche che i revisori non possono fare.": "Launches and closes access review campaigns on Regia and on the applications, imports application accounts and applies the revocations reviewers cannot apply themselves.",
		"Inviare i conti delle applicazioni": "Send application accounts",
		"Invia dall'API l'elenco dei conti e dei ruoli di un'applicazione del catalogo, per i token API.": "Sends through the API the list of accounts and roles of a catalog application, for API tokens.",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
