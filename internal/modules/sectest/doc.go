// Package sectest è il test di sicurezza pianificato (pentest, DAST, revisione del codice, audit): un
// elemento «PT-n» con il suo ciclo di vita, la lista di controllo della preparazione, i rilievi che
// diventano vulnerabilità come le altre, la verifica in blocco dei requisiti coperti dall'esito e la
// ripetizione periodica secondo la criticità dell'applicazione (docs/security-testing.md).
//
// Non contiene dettagli HTTP e non importa internal/api: instradamento, permessi e risposte stanno
// in internal/api.
package sectest
