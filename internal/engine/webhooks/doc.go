// Package webhooks consegna gli eventi del tenant a sistemi esterni.
//
//   - Configurazione (tenant.admin): URL, eventi scelti, filtro opzionale nel linguaggio
//     delle condizioni sull'elemento, segreto per la firma (mostrato una volta, cifrato
//     a riposo con la chiave applicativa).
//   - Gli eventi nascono dalla storia degli elementi: un trigger su activities scrive in
//     outbox_events, nella stessa transazione della modifica (migrazione 0022).
//   - Il worker (deliver.go) trasforma gli eventi dell'outbox in consegne, una per webhook
//     interessato, e le invia con firma HMAC-SHA256, retry ad attesa crescente e stato
//     visibile. "Reinvia" crea una nuova consegna con lo stesso corpo e lo stesso id evento.
//   - Protezione SSRF in ssrf.go.
//
// Non importa i moduli né internal/api e non contiene codice di un solo modulo: ciò che serve a
// tutti i moduli sta qui, il resto nei moduli.
package webhooks
