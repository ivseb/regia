// Package approval è il motore di approvazione: politiche per tipo e fase con soglie,
// passi sequenziali o paralleli, approvatori per persona, ruolo sull'elemento o organo
// di governance, deleghe a tempo. L'esito fa avanzare lo stato dell'elemento tramite
// il motore (transizioni "system" del workflow).
//
// Non importa i moduli né internal/api e non contiene codice di un solo modulo: ciò che serve a
// tutti i moduli sta qui, il resto nei moduli.
package approval
