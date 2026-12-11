package i18n

// Nomi di sistema delle letture per modulo (rbac/letture.go): rischi, incidenti, fornitori ICT e
// vulnerabilità hanno un permesso di lettura proprio. In un file a parte, come gli altri moduli.
func init() {
	for it, en := range map[string]string{
		"Vedere i rischi":              "View risks",
		"Vedere gli incidenti":         "View incidents",
		"Vedere fornitori e contratti": "View providers and contracts",
		"Vedere le vulnerabilità":      "View vulnerabilities",
		"Consulta il registro dei rischi, il cruscotto e le matrici, ed esporta il registro. Senza, si vedono solo i rischi di cui si è titolari o che si sono segnalati.":                "Browses the risk register, the dashboard and the matrices, and exports the register. Without it, you only see the risks you own or reported.",
		"Consulta gli incidenti con la classificazione, la timeline, il postmortem e le notifiche normative. Senza, si vedono solo gli incidenti che si seguono o che si sono segnalati.": "Browses incidents with their classification, timeline, postmortem and regulatory notifications. Without it, you only see the incidents you follow or reported.",
		"Consulta i fornitori ICT, i contratti con costo e scadenze e il registro delle informazioni. Senza, del fornitore resta solo il nome dove serve a lavorare.":                     "Browses ICT providers, contracts with cost and deadlines, and the register of information. Without it, only the provider's name remains where it is needed to work.",
		"Consulta le vulnerabilità aperte, le eccezioni e i rimedi. Senza, restano i numeri d'insieme e le vulnerabilità assegnate a sé.":                                                 "Browses open vulnerabilities, exceptions and remedies. Without it, the overall numbers and the vulnerabilities assigned to you remain.",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
