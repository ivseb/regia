package i18n

// Testi di sistema del pacchetto di partenza degli indicatori (ondata 5, C15): nomi, descrizioni e fonti.
// In un file a parte, così chi lavora su altri moduli non tocca le stesse righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"Requisiti rilavorati": "Reworked requirements",
		"Quota delle verifiche dei requisiti che sono state respinte almeno una volta prima di essere accettate.": "Share of requirement verifications that were rejected at least once before being accepted.",
		"Difetti per fase di rilevamento": "Defects by detection phase",
		"Difetti nati nel periodo, scomposti per la fase in cui sono stati trovati. Solo andamento.": "Defects raised in the period, broken down by the phase in which they were found. Trend only.",
		"Rilasci che causano incidenti": "Releases that cause incidents",
		"Rilasci in produzione seguiti da un incidente entro 30 giorni, sul totale dei rilasci in produzione.": "Production releases followed by an incident within 30 days, out of all production releases.",
		"Team con un referente di sicurezza":                                                    "Teams with a security contact",
		"Team attivi che hanno un membro con il ruolo di referente di sicurezza.":               "Active teams that have a member with the security contact role.",
		"Prodotti con valutazione del rischio":                                                  "Products with a risk assessment",
		"Applicazioni attive con una valutazione del rischio conclusa negli ultimi 365 giorni.": "Active applications with a risk assessment completed in the last 365 days.",
		"Vulnerabilità critiche aperte":                                                         "Open critical vulnerabilities",
		"Vulnerabilità critiche ancora da correggere.":                                          "Critical vulnerabilities still to be fixed.",
		"Vulnerabilità alte aperte":                                                             "Open high vulnerabilities",
		"Vulnerabilità di gravità alta ancora da correggere.":                                   "High-severity vulnerabilities still to be fixed.",
		"Età delle critiche e alte aperte":                                                      "Age of open critical and high vulnerabilities",
		"Giorni da quando sono state viste le vulnerabilità critiche e alte ancora aperte: il più vecchio, con la media nel dettaglio.": "Days since the open critical and high vulnerabilities were first seen: the oldest one, with the average in the detail.",
		"Pentest scaduti": "Overdue penetration tests",
		"Test di sicurezza periodici con la prossima esecuzione già passata, sulle applicazioni che li richiedono.": "Periodic security tests whose next run is already past, out of the applications that require them.",
		"Progetti fuori tolleranza": "Projects out of tolerance",
		"Progetti attivi con il semaforo rosso su tempi, budget, perimetro o qualità, sul totale dei progetti attivi.": "Active projects with a red light on schedule, budget, scope or quality, out of all active projects.",
		"Procedura SDLC locale, indicatori": "Local SDLC procedure, indicators",
		"Minimo di gruppo sulla sicurezza":  "Group minimum on security",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
