//go:build devtools

package fakealm

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
)

func compare(a, b string) int {
	x, e1 := strconv.ParseFloat(a, 64)
	y, e2 := strconv.ParseFloat(b, 64)
	if e1 == nil && e2 == nil {
		return cmp.Compare(x, y)
	}
	return cmp.Compare(a, b)
}

// parseQuery traduce un sottoinsieme della sintassi delle query di ALM: condizioni
// campo[espressione] unite da «;» (e). Un'espressione è un elenco di termini uniti da « or »;
// un termine è un valore (uguale), oppure un operatore (>=, <=, >, <, <>, =) e un valore;
// i valori possono stare tra virgolette doppie o semplici.
func parseQuery(q string, schema map[string]bool) (func(map[string]string) bool, error) {
	var conds []almCond
	q = strings.TrimSpace(q)
	for q != "" {
		open := strings.Index(q, "[")
		if open < 0 {
			return nil, fmt.Errorf("query non capita: %s", q)
		}
		field := strings.TrimSpace(strings.TrimPrefix(q[:open], ";"))
		end := strings.Index(q[open:], "]")
		if end < 0 {
			return nil, fmt.Errorf("query non chiusa: %s", q)
		}
		expr := q[open+1 : open+end]
		q = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(q[open+end+1:]), ";"))
		if !schema[field] {
			return nil, fmt.Errorf("Field %s not found", field)
		}
		terms := parseTerms(field, expr)
		conds = append(conds, func(e map[string]string) bool {
			for _, t := range terms {
				if t(e) {
					return true
				}
			}
			return false
		})
	}
	return func(e map[string]string) bool {
		for _, c := range conds {
			if !c(e) {
				return false
			}
		}
		return true
	}, nil
}

// almCond è una condizione su un'entità.
type almCond func(map[string]string) bool

// parseTerms traduce l'espressione di un campo: termini uniti da « or », ciascuno con il suo operatore.
func parseTerms(field, expr string) []almCond {
	var terms []almCond
	for _, t := range strings.Split(expr, " or ") {
		t = strings.TrimSpace(t)
		op := "="
		for _, o := range []string{">=", "<=", "<>", ">", "<", "="} {
			if strings.HasPrefix(t, o) {
				op, t = o, strings.TrimSpace(t[len(o):])
				break
			}
		}
		v := strings.Trim(t, `"'`)
		if c := termCond(op, field, v); c != nil {
			terms = append(terms, c)
		}
	}
	return terms
}

// termCond dà la condizione di un operatore su un campo; nil per un operatore sconosciuto.
func termCond(op, f, v string) almCond {
	switch op {
	case "=":
		return func(e map[string]string) bool { return e[f] == v }
	case "<>":
		return func(e map[string]string) bool { return e[f] != v }
	case ">=":
		return func(e map[string]string) bool { return e[f] != "" && compare(e[f], v) >= 0 }
	case ">":
		return func(e map[string]string) bool { return e[f] != "" && compare(e[f], v) > 0 }
	case "<=":
		return func(e map[string]string) bool { return e[f] != "" && compare(e[f], v) <= 0 }
	case "<":
		return func(e map[string]string) bool { return e[f] != "" && compare(e[f], v) < 0 }
	}
	return nil
}
