// Package architecture è la parte minima dell'architettura enterprise che serve al
// ciclo di vita della richiesta: asset logici, applicazioni con il team
// owner, composizione, e impatti di una business request sulle applicazioni.
//
// Non contiene dettagli HTTP e non importa internal/api: instradamento, permessi e risposte stanno
// in internal/api.
package architecture
