//go:build devtools

package fakeservicenow

import "time"

// DemoRegia carica dati inventati allineati al tenant «demo» di Regia (scripts/dev-seed.sh e
// scripts/dev-demo-data.sh): servizi con il codice delle applicazioni del catalogo demo
// (PAY, API-CLI, WEB-AR, APP-MOB), incidenti P1-P3 e le change con gli stessi numeri dei
// rilasci demo, così la certificazione del rilascio mostra stato e approvazione da ServiceNow.
// Lo usa `regia dev fake-servicenow --regia-demo` (scripts/dev-demo-news.sh).
func DemoRegia(s *Server, now time.Time) {
	at := func(d time.Duration) string { return now.Add(-d).UTC().Format(Layout) }
	day := 24 * time.Hour
	svc := func(name, code string) string {
		return s.Put("cmdb_ci_service", map[string]string{"name": name, "sys_class_name": "cmdb_ci_service_auto", "u_codice": code,
			"operational_status": "1", "sys_updated_on": at(60 * day)})
	}
	pay := svc("Pagamenti online", "PAY")
	api := svc("API clienti", "API-CLI")
	web := svc("Area riservata clienti", "WEB-AR")
	mob := svc("App mobile clienti", "APP-MOB")
	_ = svc("Posta interna", "")

	inc := func(number, prio, state, title, service string, opened, resolved time.Duration) {
		rec := map[string]string{"number": number, "priority": prio, "state": state, "short_description": title,
			"business_service": service, "cmdb_ci": "", "opened_at": at(opened), "sys_updated_on": at(resolved)}
		if resolved > 0 && (state == "6" || state == "7") {
			rec["resolved_at"] = at(resolved)
		}
		if state == "7" {
			rec["closed_at"] = at(resolved)
		}
		s.Put("incident", rec)
	}
	// Dopo il rilascio 2.5.0 dei pagamenti (22 giorni fa) un P1 risolto in quattro ore: un
	// fallimento del change per DORA.
	inc("INC0052101", "1", "7", "Pagamenti con carta rifiutati dopo l'aggiornamento", pay, 21*day, 21*day-4*time.Hour)
	inc("INC0052117", "2", "6", "Download delle fatture lento nelle ore di punta", api, 7*day, 7*day-3*time.Hour)
	inc("INC0052130", "2", "7", "Errore 500 sull'elenco dei contratti", web, 13*day, 13*day-90*time.Minute)
	inc("INC0052144", "3", "2", "Logo sbagliato nella mail di benvenuto", web, 3*day, time.Hour)
	// Aperto adesso: Regia propone l'incidente.
	inc("INC0052151", "1", "2", "Accesso all'app impossibile per una parte dei clienti", mob, 5*time.Hour, 20*time.Minute)

	chg := func(number, state, approval, typ, title, service string, start time.Duration) {
		s.Put("change_request", map[string]string{"number": number, "state": state, "approval": approval, "type": typ,
			"short_description": title, "business_service": service, "start_date": at(start), "end_date": at(start - 2*time.Hour),
			"sys_updated_on": at(start + time.Hour)})
	}
	chg("CHG0041002", "3", "approved", "normal", "Rilascio API clienti 5.2.0", api, 38*day)
	chg("CHG0040977", "3", "approved", "standard", "Rilascio pagamenti 2.4.0", pay, 40*day)
	chg("CHG0041044", "3", "approved", "normal", "Rilascio pagamenti 2.5.1 (ex TMP-7731)", pay, 9*day)
	chg("CHG0041051", "3", "approved", "normal", "Rilascio app mobile 0.19.0", mob, 4*day)
	chg("CHG0041063", "-2", "approved", "normal", "Pagamenti 2.6.0: nuovo circuito", pay, -2*day)
	chg("CHG0041070", "-3", "requested", "emergency", "Correzione dell'accesso all'app", mob, -time.Hour)
}
