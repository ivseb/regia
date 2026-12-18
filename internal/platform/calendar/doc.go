// Package calendar fa i conti con i giorni lavorativi. Le funzioni del pacchetto (Workday,
// Workdays, EndAfter...) usano il calendario predefinito: sabato, domenica e festività nazionali
// italiane (incluso il lunedì dell'Angelo) non contano. Dove c'è un'organizzazione si usa il suo
// calendario aziendale (Calendar, Set; docs/sviluppo/calendario-aziendale.md): giorni lavorativi
// della settimana, chiusure, santo patrono, calendari per sede. Le date sono giorni di calendario
// in UTC a mezzanotte.
//
// Non contiene regole di dominio e non importa il nucleo, i moduli né internal/api.
package calendar
