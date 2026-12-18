// Package db apre i pool di connessione e fornisce la transazione "con tenant":
// l'unico modo in cui il codice applicativo tocca i dati di un tenant.
//
// Non contiene regole di dominio e non importa il nucleo, i moduli né internal/api.
package db
