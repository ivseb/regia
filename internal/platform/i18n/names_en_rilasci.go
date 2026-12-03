package i18n

// Nomi di sistema del permesso e del ruolo di chi governa i rilasci (verifica per compiti, tema
// «Rilasci»; rbac/rilasci.go): in un file a parte, così chi lavora su altri moduli non tocca le
// stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"Release manager":   "Release manager",
		"Gestire i rilasci": "Manage releases",
		"Pianifica i rilasci, collega a mano gli elementi, collega il change a una richiesta e genera la certificazione del rilascio. Non invia i dati della pipeline e non chiede il gate.": "Plans releases, links items by hand, links the change to a request and generates the release certification. Does not send pipeline data and does not ask the gate.",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
