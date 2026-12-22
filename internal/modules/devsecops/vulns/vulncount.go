package vulns

import "strings"

// Come si contano le vulnerabilità, ovunque: la stessa CVE nello stesso servizio vale una, anche se sta in
// più pacchetti (gli scanner ne fanno una riga per pacchetto: 209 CVE di una libreria divisa in quattro
// pacchetti diventavano 836). Segreti, codice, configurazione e licenze contano uno per uno.
// L'elenco completo resta una riga per pacchetto, perché è lì che si corregge.

// VulnKey è la chiave con cui si contano i rilievi f; nulla se f non c'è (left join).
const VulnKey = `(case when f.category = 'vulnerability' and f.cve <> ''
	then hashtextextended(coalesce(f.service_id, f.application_element_id)::text || '|' || f.cve, 0) else hashtextextended(f.id::text, 0) end)`

// CountVulns conta le vulnerabilità diverse tra i rilievi f che rispettano la condizione (vuota: tutti).
func CountVulns(cond string) string {
	if cond == "" {
		return "count(distinct " + VulnKey + ")::int"
	}
	return "count(distinct " + VulnKey + ") filter (where " + cond + ")::int"
}

// CountSev conta le vulnerabilità di una gravità. Una CVE critica in un pacchetto e alta in un altro è
// critica e basta: le gravità si sommano senza contarla due volte. "other" è tutto ciò che non è critico né alto.
func CountSev(sev, cond string) string {
	if cond != "" {
		cond = " and " + cond
	}
	if sev == "other" {
		return "(" + CountVulns("true"+cond) + " - " + CountVulns("f.severity in ('critical','high')"+cond) + ")"
	}
	worse := ""
	for _, s := range []string{"critical", "high", "medium", "low"} {
		if s == sev {
			break
		}
		worse += "'" + s + "',"
	}
	if worse == "" {
		return CountVulns("f.severity = '" + sev + "'" + cond)
	}
	return "(" + CountVulns("f.severity in ("+worse+"'"+sev+"')"+cond) + " - " + CountVulns("f.severity in ("+strings.TrimSuffix(worse, ",")+")"+cond) + ")"
}

// VulnTally conta in memoria con la stessa regola: per ogni CVE resta la gravità peggiore.
type VulnTally map[string]string

// Add registra la gravità del rilievo per la chiave, tenendo la peggiore già vista.
func (t VulnTally) Add(key, sev string) {
	if old, ok := t[key]; !ok || SevRank[sev] > SevRank[old] {
		t[key] = sev
	}
}

// Severities conta le chiavi con gravità critica e alta.
func (t VulnTally) Severities() (critical, high int) {
	for _, s := range t {
		switch s {
		case "critical":
			critical++
		case "high":
			high++
		}
	}
	return critical, high
}
