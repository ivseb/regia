// Package doctor controlla lo stato di un'istanza di Regia prima di un avvio, di un
// aggiornamento o dopo un ripristino: cartella dati, Postgres, migrazioni, chiavi
// applicative, spazio su disco, orologio e backup (comando `regia doctor`).
//
// Non contiene regole di dominio e non importa il nucleo, i moduli né internal/api.
package doctor
