package vulns

import "strings"

// Condizioni di origine e di ambiente condivise dai filtri delle vulnerabilità.

// OriginCond è la condizione sull'origine dell'applicazione (col: la colonna, può essere nulla se
// non c'è l'applicazione: allora vale «sviluppata da noi»). Vuota se l'origine non filtra.
func OriginCond(origin, col string) string {
	switch strings.TrimSpace(origin) {
	case "third_party":
		return col + " = 'third_party'"
	case "internal":
		return "coalesce(" + col + ", 'internal') = 'internal'"
	}
	return ""
}

// OpenCond è la condizione «da correggere»: senza ambiente, gli stadi aperti; con un ambiente
// envOpenCond, perché lo stadio segue la produzione e in pre o in int la CVE può esserci ancora.
func (fl VulnFilter) OpenCond() string {
	switch strings.TrimSpace(fl.Env) {
	case "":
		return "f.stage in " + OpenStages
	case "*":
		// Tutti gli ambienti: le aperte di sempre più quelle che girano ancora da qualche parte.
		return "(f.stage in " + OpenStages + " or (" + EnvOpenCond + " and f.id in (select l.finding_id from vuln_report_findings l where l.report_id in (select er.report_id from (" +
			EnvReportsSQL("") + ") er))))"
	}
	return EnvOpenCond
}

// EnvOpenCond: da correggere in un ambiente. Oltre agli stadi aperti, le CVE chiuse da sole
// perché non sono più nella versione in produzione (closed_reason auto) e quelle segnate come
// risolte: altrove possono girare ancora. Eccezioni, falsi positivi, «non ci riguarda» e
// chiusure a mano sono decisioni sul finding e valgono ovunque.
const EnvOpenCond = `(f.stage in ('open','taken','in_progress','resolved') or (f.stage = 'closed' and f.closed_reason = 'auto'))`

// EnvRunningSQL: per ogni servizio e ambiente, la versione che gira (l'ultimo deploy riuscito o
// in corso, se l'installazione non è dismessa). cond restringe i deploy (per esempio ai servizi della pagina).
func EnvRunningSQL(cond string) string {
	if cond != "" {
		cond = " and " + cond
	}
	return `select distinct on (d.service_id, d.environment_id) d.service_id, d.environment_id, e.name, e.ordinal, e.is_production,
			d.version, d.started_at, d.release_id
		from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
		where d.service_id is not null and d.status in ('succeeded', 'running') and not e.ignored and not e.temporary` + cond + `
		order by d.service_id, d.environment_id, d.started_at desc`
}

// EnvReportsSQL: l'ultima analisi per scanner della versione che gira in ogni ambiente, con
// l'ambiente. Una vulnerabilità è presente in un ambiente se una di queste analisi la contiene.
func EnvReportsSQL(cond string) string {
	return `select distinct on (run.service_id, run.environment_id, r.scanner) r.id as report_id, r.scanned_at, run.service_id,
			run.environment_id, run.name, run.ordinal, run.is_production, run.version
		from (` + EnvRunningSQL(cond) + `) run
		join vuln_reports r on r.service_id = run.service_id and lower(r.version) = lower(run.version)
		order by run.service_id, run.environment_id, r.scanner, r.scanned_at desc, r.received_at desc, r.id desc`
}
