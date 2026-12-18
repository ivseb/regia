// Package itest contiene i test d'integrazione: girano su un Postgres incluso, avviato in una
// cartella temporanea; se i binari di Postgres non ci sono, si saltano.
//
// Tutti i file di prova hanno il tag devtools perché usano i finti connettori e il fornitore AI
// finto di internal/devtools: si lanciano con `go test -tags devtools ./internal/itest`. Questo
// file non ha il tag per lasciare il pacchetto valido anche senza.
//
// Non contiene codice di produzione.
package itest
