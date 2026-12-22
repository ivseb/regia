// Package processes serve la definizione dei processi sotto /api/v1/processes: bozze e versioni pubblicate, editor,
// catalogo, anteprima delle regole e delle condizioni, automazioni e importazione. Richiede una
// sessione con organizzazione attiva; chi modifica un processo è verificato dal motore
// (internal/engine), che tiene versioni e pubblicazione.
package processes
