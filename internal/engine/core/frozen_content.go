package core

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Contenuto fermo.
//
// Un modulo può dire che, da un certo punto in poi, il contenuto di un elemento del suo tipo non si cambia più a
// mano: titolo, descrizione, campi, dati del modulo, perimetro. Il caso di partenza è la richiesta entrata in
// portafoglio, se l'organizzazione ha scelto così (modules/demand/frozen.go): da lì il perimetro lo cambia una
// change request del progetto. Commenti, allegati, osservatori e ruoli non passano da qui, come per CheckEditable.
//
// Il motore non conosce la regola: chiama i controlli registrati per il tipo. Chi amministra l'organizzazione
// passa d'ufficio, e la storia lo segna una volta.

// ContentLockFunc dice se il contenuto dell'elemento è fermo: nil se si può cambiare, altrimenti l'errore di
// validazione da mostrare (con il suo codice).
type ContentLockFunc func(ctx context.Context, tx pgx.Tx, el *Element) error
