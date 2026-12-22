// Package assignments serve gli incarichi su un'unità organizzativa (/api/v1/assignments, /api/v1/org/units): assegnazione
// e revoca di un ruolo, anteprima dell'effetto prima della conferma, condivisione di un elemento con
// altre unità e suo spostamento. Richiede una sessione con organizzazione attiva; i controlli,
// compresa la separazione dei compiti, stanno in internal/modules/assignments.
package assignments
