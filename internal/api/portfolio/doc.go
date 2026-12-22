// Package portfolio serve la valutazione e l'ordinamento delle richieste: schede di valutazione (/api/v1/scorecards),
// graduatoria con linea di budget (/api/v1/portfolio/ranking), impostazioni e verifiche periodiche
// (/api/v1/portfolio/checkpoints). Richiede una sessione con organizzazione attiva; punteggi e ordine
// sono calcolati da internal/modules/portfolio.
package portfolio
