// Package embeddedpg gestisce il Postgres incluso nel pacchetto: initdb al primo
// avvio, processo figlio sul solo socket unix (nessuna porta TCP), arresto pulito.
//
// Non contiene regole di dominio e non importa il nucleo, i moduli né internal/api.
package embeddedpg
