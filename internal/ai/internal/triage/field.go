// Package triage controlla i valori che il modello propone per i campi di un elemento in creazione: si tengono solo quelli
// che il modulo accetta.
package triage

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"regia/internal/engine"
)

// Kind dice che cosa ci si aspetta: vuoto, uno dei valori ammessi.
type Kind string

const (
	// Date è un giorno, aaaa-mm-gg.
	Date Kind = "date"
	// Money è un importo in euro; il valore accettato è in centesimi.
	Money Kind = "money"
)

// Asks è come si chiede al modello un valore che non sta in un elenco.
var Asks = map[Kind]string{Date: "una data", Money: "un importo in euro"}

// maxEuro: oltre, il numero letto non è l'importo di una richiesta.
const maxEuro = 1e10

// Field è un campo da proporre, con i valori ammessi.
type Field struct {
	Key, Name string
	Multi     bool
	Options   []engine.OptionView
	Kind      Kind
}

// Drivers sono le motivazioni della richiesta (campo di sistema del modulo).
var Drivers = []engine.OptionView{{ID: "strategic", Name: "strategico"}, {ID: "regulatory", Name: "normativo"},
	{ID: "operational", Name: "operativo"}, {ID: "efficiency", Name: "efficienza"}, {ID: "risk", Name: "rischio"}}

// Value è il valore proposto nella forma del campo, con il testo da mostrare; nil se il campo non lo accetta.
func (f Field) Value(raw any) (value any, display string) {
	switch f.Kind {
	case Date:
		return day(raw)
	case Money:
		return cents(raw)
	}
	var ids, names []string
	for _, v := range texts(raw) {
		i := slices.IndexFunc(f.Options, func(o engine.OptionView) bool {
			return strings.EqualFold(o.Name, v) || strings.EqualFold(o.ID, v)
		})
		if i >= 0 && !slices.Contains(ids, f.Options[i].ID) {
			ids, names = append(ids, f.Options[i].ID), append(names, f.Options[i].Name)
		}
	}
	switch {
	case len(ids) == 0:
		return nil, ""
	case f.Multi:
		return ids, strings.Join(names, ", ")
	}
	return ids[0], strings.Join(names, ", ")
}

func texts(raw any) (out []string) {
	switch v := raw.(type) {
	case string:
		out = []string{strings.TrimSpace(v)}
	case []any:
		for _, x := range v {
			out = append(out, strings.TrimSpace(fmt.Sprint(x)))
		}
	}
	return out
}

func day(raw any) (value any, display string) {
	d := strings.TrimSpace(fmt.Sprint(raw))
	if _, err := time.Parse(time.DateOnly, d); err != nil {
		return nil, ""
	}
	return d, d
}

func cents(raw any) (value any, display string) {
	n, ok := raw.(float64)
	if !ok {
		var err error
		if n, err = strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(raw)), 64); err != nil {
			return nil, ""
		}
	}
	// Il confronto scarta anche ciò che non è un numero.
	if !(n > 0 && n <= maxEuro) {
		return nil, ""
	}
	return int64(n * 100), strconv.FormatFloat(n, 'f', -1, 64)
}
