// Package changemodel è il catalogo dei modelli di change standard.
//
// Un modello è un elemento (tipo «change_model», prefisso MCS) con un processo: bozza, approvazione del
// CAB, approvato, revocato o scaduto. Dice quando un change è «standard»: una condizione sui fatti del
// change e della sua applicazione, una finestra in cui si può eseguire, una scadenza e quanti change
// rivedere a campione. Un change che rispetta un modello approvato si autorizza senza riunione.
//
// Check valuta un modello su un change e dice il perché in una frase: lo collega il modulo dei change.
// Una proposta di revoca (per esempio dopo un incidente) sospende il modello finché il CAB non decide.
//
// Non contiene dettagli HTTP e non importa internal/api: instradamento, permessi e risposte stanno
// in internal/api.
package changemodel
