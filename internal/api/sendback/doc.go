// Package sendback serve il «non fattibile così» del progetto, che torna alla richiesta (/api/v1/projects/{ref}/return,
// /close-return e /api/v1/portal/requests), le impostazioni di demand collegate e la chiusura che
// restituisce il budget non impegnato. Richiede una sessione con organizzazione attiva; le regole
// stanno in internal/modules/sendback.
package sendback
