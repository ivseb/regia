// Package planning serve la pianificazione nel tempo delle richieste: piano degli impatti con date e dipendenze
// (/api/v1/demand/requests/{ref}/plan), roadmap del portafoglio (/api/v1/demand/roadmap) e carico dei
// team (/api/v1/teams/load). Richiede una sessione con organizzazione attiva e il permesso di lettura
// degli elementi; il calcolo è in internal/modules/planning.
package planning
