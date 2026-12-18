// Package audit scrive eventi nel registro a prova di manomissione.
// La catena di hash è calcolata nel database (funzione audit_append), dentro la
// stessa transazione della modifica: o si salvano entrambe o nessuna.
//
// Non contiene regole di dominio e non importa il nucleo, i moduli né internal/api.
package audit
