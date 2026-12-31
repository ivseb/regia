package finance

import (
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/importprofile"
)

// itemList è la risposta degli elenchi: `{"items": [...]}`. Una lista nulla resta `null`,
// come prima; i gestori che vogliono `[]` la passano già vuota.
type itemList[T any] struct {
	Items []T `json:"items"`
}

func listOf[T any](items []T) itemList[T] { return itemList[T]{Items: items} }

// profileList: i profili di import con i campi a cui si può mappare una colonna. I campi sono un
// catalogo di codici ed etichette, quindi una mappa tipizzata.
type profileList struct {
	Items  []importprofile.Profile `json:"items"`
	Fields map[string]string       `json:"fields"`
}

// emptyBudgetTree è l'albero senza periodo scelto: solo i periodi tra cui scegliere.
type emptyBudgetTree struct {
	Periods []finance.Period `json:"periods"`
	Items   []struct{}       `json:"items"`
}

// budgetTreeResponse è l'albero degli stanziamenti di un periodo con i totali dell'anno.
type budgetTreeResponse struct {
	Periods  []finance.Period    `json:"periods"`
	PeriodID string              `json:"period_id"`
	Items    []*finance.Node     `json:"items"`
	Year     *finance.YearTotals `json:"year"`
}

// amountChange è la risposta a una modifica dell'importo: il nodo e il padre, che mostra subito la nuova riserva.
type amountChange struct {
	Node   *finance.Node `json:"node"`
	Parent *finance.Node `json:"parent"`
}
