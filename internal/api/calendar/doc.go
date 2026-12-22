// Package calendar serve i calendari lavorativi dell'organizzazione (/api/v1/calendars e l'anteprima
// /api/v1/calendars/preview): giorni lavorativi della settimana e festività, che il motore usa per
// contare i giorni lavorativi. Richiede una sessione con organizzazione attiva. Le regole di calcolo e
// la validazione sono in internal/platform/calendar.
package calendar
