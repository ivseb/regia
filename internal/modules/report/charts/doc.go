// Package charts calcola i grafici che ogni persona si costruisce: da una fonte (richieste aperte,
// vulnerabilità aperte), una misura e un raggruppamento ricava i valori e le voci da cui nascono.
// Conta solo ciò che chi guarda può aprire, quindi lo stesso grafico condiviso può dare numeri
// diversi a persone diverse.
//
// I dati delle richieste si leggono qui. Quelli delle vulnerabilità li legge il modulo devsecops:
// l'API li traduce nei tipi di questo pacchetto, che non lo importa.
package charts
