// Package charts calcola i grafici che ogni persona si costruisce: da una fonte (richieste, progetti e
// vulnerabilità aperti; rilasci e ore di un periodo), una misura e un raggruppamento ricava i valori e le voci da cui nascono.
// Conta solo ciò che chi guarda può aprire, quindi lo stesso grafico condiviso può dare numeri
// diversi a persone diverse.
//
// I dati delle richieste si leggono qui. Gli altri li leggono i moduli che li possiedono (devsecops,
// projects, work), con le loro regole di visibilità: l'API li traduce nei tipi di questo pacchetto, che
// non li importa.
package charts
