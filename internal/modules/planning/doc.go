// Package planning è la pianificazione nel tempo: piano di una richiesta (impatti con
// date e dipendenze), spostamenti a cascata, piano automatico, roadmap di portafoglio
// e carico dei team. Le date stanno in elements.start_at / due_at (giorni interi);
// i conti usano i giorni lavorativi (internal/platform/calendar).
//
// Non contiene dettagli HTTP e non importa internal/api: instradamento, permessi e risposte stanno
// in internal/api.
package planning
