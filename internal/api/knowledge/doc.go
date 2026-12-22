// Package knowledge serve la base di conoscenza sotto /api/v1/kb: spazi, pagine con versioni, bozze, discussioni,
// template comuni, documenti controllati con le conferme di lettura, ed esportazione e importazione.
// Richiede una sessione con organizzazione attiva; la visibilità di spazi e pagine è verificata da
// internal/modules/knowledge. Il deposito degli allegati si collega al modulo di collaborazione.
package knowledge
