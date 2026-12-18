// Package engine è il motore unico degli elementi: tipi, campi, stati, workflow,
// stakeholder, attività e query. Non conosce i moduli di dominio: i moduli
// registrano controlli (Guards) e reazioni ai cambi di stato (AfterTransition).
// Tutte le funzioni lavorano dentro una transazione già legata al tenant.
//
// Non importa i moduli né internal/api e non contiene codice di un solo modulo: ciò che serve a
// tutti i moduli sta qui, il resto nei moduli.
package engine
