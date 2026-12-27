package rbac

import "slices"

// Lettura per modulo: rischi, incidenti, fornitori ICT con i contratti e vulnerabilità non si leggono
// più con il solo element.read. Ognuno ha un permesso di lettura suo, come già finanza, conformità e
// privacy: il registro dei rischi, il costo di un contratto o l'elenco delle vulnerabilità aperte non
// sono cose per tutta l'organizzazione.
//
// Chi gestisce un modulo lo legge (Implied, sotto). Chi è coinvolto in un oggetto (lo ha segnalato, ne è
// titolare o responsabile, lo deve approvare) lo legge comunque: la regola sta nel motore
// (engine/type_reads.go). I ruoli che un'organizzazione si è creata tengono le quattro letture
// (migrazione 0400): si stringono solo i ruoli predefiniti.
const (
	// RiskRead: registro dei rischi, cruscotto e matrici, in sola lettura.
	RiskRead = "risk.read"
	// IncidentRead: incidenti, con classificazione, timeline e notifiche normative, in sola lettura.
	IncidentRead = "incident.read"
	// ProviderRead: fornitori ICT, contratti e registro delle informazioni, in sola lettura.
	ProviderRead = "provider.read"
	// VulnRead: vulnerabilità, eccezioni e rimedi, in sola lettura.
	VulnRead = "vuln.read"
)

// ModuleReads sono le quattro letture per modulo, nell'ordine in cui si mostrano.
var ModuleReads = []string{RiskRead, IncidentRead, ProviderRead, VulnRead}

// ReadName è il nome con cui la pagina dei ruoli chiama una lettura per modulo («Vedere i rischi»): lo usano i
// messaggi che dicono a una persona quale permesso le serve. Vuoto se il permesso non è una lettura per modulo.
func ReadName(perm string) string {
	if !slices.Contains(ModuleReads, perm) && perm != GRCRead {
		return ""
	}
	return permissionInfo[perm].Name
}

func init() {
	Known = append(Known, ModuleReads...)
	permissionInfo[RiskRead] = PermissionInfo{Name: "Vedere i rischi", Area: "Governo", Sensitive: true,
		Description: "Consulta il registro dei rischi, il cruscotto e le matrici, ed esporta il registro. Senza, si vedono solo i rischi di cui si è titolari o che si sono segnalati."}
	permissionInfo[IncidentRead] = PermissionInfo{Name: "Vedere gli incidenti", Area: "Governo", Sensitive: true,
		Description: "Consulta gli incidenti con la classificazione, la timeline, il postmortem e le notifiche normative. Senza, si vedono solo gli incidenti che si seguono o che si sono segnalati."}
	permissionInfo[ProviderRead] = PermissionInfo{Name: "Vedere fornitori e contratti", Area: "Governo", Sensitive: true,
		Description: "Consulta i fornitori ICT, i contratti con costo e scadenze e il registro delle informazioni. Senza, del fornitore resta solo il nome dove serve a lavorare."}
	permissionInfo[VulnRead] = PermissionInfo{Name: "Vedere le vulnerabilità", Area: "DevSecOps", Sensitive: true,
		Description: "Consulta le vulnerabilità aperte, le eccezioni e i rimedi. Senza, restano i numeri d'insieme e le vulnerabilità assegnate a sé."}

	// Chi gestisce legge: nessun ruolo esistente perde la lettura di ciò che amministra.
	// Chi gestisce i rischi sceglie i controlli che li mitigano: legge anche quelli.
	Implied[RiskAdmin] = append(Implied[RiskAdmin], RiskRead, ProviderRead, GRCRead)
	Implied[IncidentManage] = append(Implied[IncidentManage], IncidentRead)
	Implied[DevsecopsVuln] = append(Implied[DevsecopsVuln], VulnRead)
	Implied[DevsecopsAdmin] = append(Implied[DevsecopsAdmin], VulnRead)
	// Il revisore vede tutto, come per le richieste riservate.
	Implied[AuditRead] = append(Implied[AuditRead], ModuleReads...)
}
