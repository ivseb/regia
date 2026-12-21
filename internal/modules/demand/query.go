package demand

import (
	"regia/internal/engine"
	"regia/internal/modules/demand/internal/requestsql"
)

// Campi del linguaggio di query offerti dal demand: le date della
// domanda, con gli indici della migrazione 0015.
func registerQueryFields(eng *engine.Service) {
	eng.QueryField(engine.QueryField{
		Key: "deadline", Names: []string{"scadenza", "scadenza_normativa", "deadline"},
		Label: "Scadenza normativa della richiesta (oggi, +30g, 2027-04-30…)",
		Kind:  "date", DateOnly: true, Types: []string{TypeKey},
		Source: requestsql.DeadlineDates,
	})
	eng.QueryField(engine.QueryField{
		Key: "desired", Names: []string{"desiderata", "data_desiderata", "desired"},
		Label: "Data desiderata di go-live",
		Kind:  "date", DateOnly: true, Types: []string{TypeKey},
		Source: requestsql.DesiredDates,
	})
}
