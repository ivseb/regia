package numbers

import (
	"cmp"
	"slices"
	"strings"
)

// listValue è il valore di una colonna dell'elenco: un testo o un numero. missing: il progetto non ha quel dato.
type listValue struct {
	text    string
	number  float64
	missing bool
}

// signalRank mette i semafori in ordine di gravità; «none» non è un semaforo.
var signalRank = map[string]float64{"green": 1, "amber": 2, "red": 3}

// listColumns sono le colonne per cui l'elenco dei progetti si può ordinare, con il valore che la pagina scrive per primo.
var listColumns = map[string]func(Summary) listValue{
	"title":    func(x Summary) listValue { return textValue(&x.Title) },
	"progress": func(x Summary) listValue { return listValue{number: x.Progress} },
	"signal": func(x Summary) listValue {
		rank, ok := signalRank[x.Signal]
		return listValue{number: rank, missing: !ok}
	},
	"lead": func(x Summary) listValue {
		if x.PM != nil {
			return textValue(x.PM)
		}
		return textValue(&x.Coordinators)
	},
	"dates": func(x Summary) listValue {
		if x.Start != nil {
			return textValue(x.Start)
		}
		return textValue(x.End)
	},
	"next": func(x Summary) listValue {
		if x.NextMilestone == nil {
			return listValue{missing: true}
		}
		return textValue(x.NextMilestone.Date)
	},
	"late": func(x Summary) listValue { return listValue{number: float64(x.Late)} },
}

func textValue(s *string) listValue {
	if s == nil || *s == "" {
		return listValue{missing: true}
	}
	return listValue{text: strings.ToLower(*s)}
}

// sortList ordina l'elenco per una colonna: chi non ha il dato resta in fondo nei due versi, a parità valgono i più recenti.
func sortList(items []Summary, column string, desc bool) {
	value := listColumns[column]
	if value == nil {
		return
	}
	slices.SortStableFunc(items, func(a, b Summary) int {
		x, y := value(a), value(b)
		switch {
		case x.missing && y.missing:
			return 0
		case x.missing:
			return 1
		case y.missing:
			return -1
		}
		order := cmp.Or(cmp.Compare(x.number, y.number), cmp.Compare(x.text, y.text))
		if desc {
			return -order
		}
		return order
	})
}
