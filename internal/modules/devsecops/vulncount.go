package devsecops

import "strings"

// Come si contano le vulnerabilità, ovunque: la stessa CVE nello stesso servizio vale una, anche se sta in
// più pacchetti (gli scanner ne fanno una riga per pacchetto: 209 CVE di una libreria divisa in quattro
// pacchetti diventavano 836). Segreti, codice, configurazione e licenze contano uno per uno.
// L'elenco completo resta una riga per pacchetto, perché è lì che si corregge.

// vulnKey è la chiave con cui si contano i rilievi f; nulla se f non c'è (left join).
const vulnKey = `(case when f.category = 'vulnerability' and f.cve <> ''
	then hashtextextended(coalesce(f.service_id, f.application_element_id)::text || '|' || f.cve, 0) else hashtextextended(f.id::text, 0) end)`

// countVulns conta le vulnerabilità diverse tra i rilievi f che rispettano la condizione (vuota: tutti).
func countVulns(cond string) string {
	if cond == "" {
		return "count(distinct " + vulnKey + ")::int"
	}
	return "count(distinct " + vulnKey + ") filter (where " + cond + ")::int"
}

// countSev conta le vulnerabilità di una gravità. Una CVE critica in un pacchetto e alta in un altro è
// critica e basta: le gravità si sommano senza contarla due volte. "other" è tutto ciò che non è critico né alto.
func countSev(sev, cond string) string {
	if cond != "" {
		cond = " and " + cond
	}
	if sev == "other" {
		return "(" + countVulns("true"+cond) + " - " + countVulns("f.severity in ('critical','high')"+cond) + ")"
	}
	worse := ""
	for _, s := range []string{"critical", "high", "medium", "low"} {
		if s == sev {
			break
		}
		worse += "'" + s + "',"
	}
	if worse == "" {
		return countVulns("f.severity = '" + sev + "'" + cond)
	}
	return "(" + countVulns("f.severity in ("+worse+"'"+sev+"')"+cond) + " - " + countVulns("f.severity in ("+strings.TrimSuffix(worse, ",")+")"+cond) + ")"
}

// vulnTally conta in memoria con la stessa regola: per ogni CVE resta la gravità peggiore.
type vulnTally map[string]string

func (t vulnTally) add(key, sev string) {
	if old, ok := t[key]; !ok || sevRank[sev] > sevRank[old] {
		t[key] = sev
	}
}

func (t vulnTally) severities() (critical, high int) {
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
