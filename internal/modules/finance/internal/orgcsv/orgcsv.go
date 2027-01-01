// Package orgcsv legge il file CSV dell'organigramma e ne riconosce le colonne. Non legge e non scrive il database.
package orgcsv

import (
	"encoding/csv"
	"errors"
	"io"
	"strings"

	"regia/internal/engine"
)

// Colonne riconosciute (intestazione italiana o inglese): codice, nome, padre (codice
// dell'unità padre), tipo, responsabile (email), referente (email del referente finanziario).
var columns = map[string]string{
	"codice": "code", "code": "code", "nome": "name", "name": "name", "padre": "parent", "parent": "parent",
	"tipo": "kind", "kind": "kind", "responsabile": "manager", "manager": "manager",
	"referente": "finance_ref", "referente finanziario": "finance_ref", "finance_ref": "finance_ref",
}

// Row è una riga del file, con i campi delle colonne riconosciute; gli Has dicono quali colonne ci sono.
type Row struct {
	Line                                          int
	Code, Name, Parent, Kind, Manager, FinanceRef string
	HasKind, HasParent, HasManager, HasFinanceRef bool
}

// newReader apre il CSV con il separatore indicato o, se manca, quello più frequente nella prima riga (virgola, punto e virgola, tabulazione).
func newReader(data, delim string) *csv.Reader {
	r := csv.NewReader(strings.NewReader(data))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	switch {
	case delim != "":
		r.Comma = []rune(delim)[0]
	default:
		first, _, _ := strings.Cut(data, "\n")
		switch {
		case strings.Count(first, ";") > strings.Count(first, ","):
			r.Comma = ';'
		case strings.Count(first, "\t") > strings.Count(first, ","):
			r.Comma = '\t'
		}
	}
	return r
}

// rowOf legge una riga del CSV nei campi delle colonne riconosciute; empty è vero se tutte le celle sono vuote.
func rowOf(rec []string, cols map[int]string, has map[string]bool, line int) (o Row, empty bool) {
	o = Row{Line: line, HasKind: has["kind"], HasParent: has["parent"], HasManager: has["manager"], HasFinanceRef: has["finance_ref"]}
	empty = true
	for i, v := range rec {
		v = strings.TrimSpace(v)
		if v != "" {
			empty = false
		}
		switch cols[i] {
		case "code":
			o.Code = v
		case "name":
			o.Name = v
		case "parent":
			o.Parent = v
		case "kind":
			o.Kind = strings.ToLower(v)
		case "manager":
			o.Manager = strings.ToLower(v)
		case "finance_ref":
			o.FinanceRef = strings.ToLower(v)
		}
	}
	return o, empty
}

// Parse legge il file; il separatore vuoto si riconosce dalla prima riga.
func Parse(data string, delim string) ([]Row, error) {
	data = strings.TrimPrefix(data, "\ufeff")
	if strings.TrimSpace(data) == "" {
		return nil, engine.InvalidCode("validation.finance.csv_empty", "csv", "il file è vuoto")
	}
	r := newReader(data, delim)
	head, err := r.Read()
	if err != nil {
		return nil, engine.InvalidCode("validation.finance.csv_header_unreadable", "csv", "intestazione non leggibile")
	}
	cols := map[int]string{}
	for i, h := range head {
		if f, ok := columns[strings.ToLower(strings.TrimSpace(h))]; ok {
			cols[i] = f
		}
	}
	has := map[string]bool{}
	for _, f := range cols {
		has[f] = true
	}
	if !has["name"] {
		return nil, engine.Required("csv", "serve la colonna «nome»")
	}
	var out []Row
	line := 1
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		line++
		if err != nil {
			return nil, engine.InvalidParams("validation.finance.csv_row_unreadable", "csv", map[string]any{"row": line}, "riga %d non leggibile", line)
		}
		o, empty := rowOf(rec, cols, has, line)
		if !empty {
			out = append(out, o)
		}
		if len(out) > 5000 {
			return nil, engine.InvalidParams("validation.finance.csv_too_many_rows", "csv", map[string]any{"max": 5000}, "al massimo 5000 righe per file")
		}
	}
	if len(out) == 0 {
		return nil, engine.InvalidCode("validation.finance.csv_no_rows", "csv", "il file non ha righe")
	}
	return out, nil
}
