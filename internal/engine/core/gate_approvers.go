package core

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Chi sblocca un cancello (GateResult.Items).
//
// Il messaggio di un cancello è un testo del processo («servono le valutazioni obbligatorie chiuse»):
// dice cosa manca ma non cosa, né chi deve agire. I moduli registrano qui chi lo sa: per un cancello non
// superato restituiscono le voci che lo bloccano, ciascuna con chi deve agire («VAL-8 Security review: la
// compila il team Sicurezza: Giulia Sala»). Le persone (Members) ricevono l'avviso se chi amministra
// scavalca il cancello d'ufficio.

// GateItem è una voce che blocca un cancello.
type GateItem struct {
	Key   string `json:"key,omitempty"`  // chiave dell'elemento (VAL-8), se è un elemento
	Title string `json:"title"`          // cosa è («Security review del progetto»)
	Who   string `json:"who,omitempty"`  // chi deve agire, in una frase
	Link  string `json:"link,omitempty"` // dove si agisce (percorso dell'interfaccia), se diverso da /e/{key}
	// Head: se il modulo sa dire meglio del testo del processo cosa manca («Mancano 3 valutazioni»), la frase che
	// sostituisce il messaggio del cancello quando ci sono voci (la prima voce che la porta vince). Non esce.
	Head string `json:"-"`
	// Members: le persone che devono agire (avvisate se il cancello si scavalca d'ufficio); non escono.
	Members []string `json:"-"`
}

// GateItemsFunc restituisce le voci che bloccano il cancello g sull'elemento el (nessuna se non lo riguarda).
type GateItemsFunc func(ctx context.Context, tx pgx.Tx, el *Element, g Gate) ([]GateItem, error)
