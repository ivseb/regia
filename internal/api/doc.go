// Package api espone l'API REST /api/v1 e serve il frontend incluso nel binario.
//
// Non contiene SQL nuovo né regole di dominio: le query e le regole stanno nei moduli
// (internal/modules) e nel nucleo (internal/engine). Il server decide sempre permessi, visibilità
// e riservatezza, anche quando l'interfaccia nasconde il pulsante.
package api
