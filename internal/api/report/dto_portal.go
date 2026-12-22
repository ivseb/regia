package report

import (
	"regia/internal/modules/docplan"
	"regia/internal/modules/report"
)

// Risposte del portale: gli elenchi hanno sempre la chiave «items».

// portalPeopleList sono le persone che si possono indicare come sponsor.
type portalPeopleList struct {
	Items []report.NamedField `json:"items"`
}

// portalDocList sono i documenti che la persona deve scrivere.
type portalDocList struct {
	Items []docplan.AuthorDoc `json:"items"`
}

// portalSupportResult è la chiave della richiesta a cui la persona si è aggiunta.
type portalSupportResult struct {
	Key string `json:"key"`
}
