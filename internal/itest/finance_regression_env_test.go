//go:build devtools

package itest

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Prove di regressione sulle rotte che scrivono dell'area finanza: chi ha il permesso riesce e l'effetto si rilegge;
// chi non ce l'ha riceve il diniego e nel database non cambia nulla; chi è di un'altra organizzazione, con lo stesso
// ruolo, non tocca niente della prima. Qui si muovono importi: «niente è cambiato» si verifica con l'impronta di tutte
// le tabelle della finanza dell'organizzazione, non solo con il codice di stato.

var financeRegressionRoute = regexp.MustCompile(`"((?:POST|PUT|PATCH|DELETE) /[^"]+)"`)

// financeRegressionCovered elenca i casi delle tabelle e le eccezioni motivate.
func financeRegressionCovered(groups ...[]financeRegressionCase) map[string]bool {
	out := map[string]bool{}
	for _, g := range groups {
		for _, c := range g {
			out[c.route] = true
		}
	}
	return out
}

// financeRegressionExceptions sono le rotte che scrivono senza le tre prove, con il motivo.
var financeRegressionExceptions = map[string]string{}

// TestRegressionFinanceCoversWritingRoutes: ogni rotta che scrive di internal/api/finance ha le tre prove o
// un'eccezione motivata; una rotta nuova senza prove fa fallire la suite.
func TestRegressionFinanceCoversWritingRoutes(t *testing.T) {
	covered := financeRegressionCovered(financeRegressionBudgetCases, financeRegressionAllocationCases,
		financeRegressionClosingCases, financeRegressionCostCases, financeRegressionStructureCases, financeRegressionFundCases)
	root := filepath.Join("..", "api", "finance")
	routes := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range financeRegressionRoute.FindAllStringSubmatch(string(src), -1) {
			routes[m[1]] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) < 40 {
		t.Fatalf("rotte trovate troppo poche (%d): la lettura dei sorgenti non funziona", len(routes))
	}
	var missing []string
	for r := range routes {
		if !covered[r] && financeRegressionExceptions[r] == "" {
			missing = append(missing, r)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("rotte che scrivono senza le tre prove né un'eccezione motivata:\n  %s", strings.Join(missing, "\n  "))
	}
	for r := range covered {
		if !routes[r] {
			t.Errorf("il caso %q non corrisponde a nessuna rotta registrata", r)
		}
		if financeRegressionExceptions[r] != "" {
			t.Errorf("la rotta %q è sia nei casi sia nelle eccezioni", r)
		}
	}
	for r := range financeRegressionExceptions {
		if !routes[r] {
			t.Errorf("l'eccezione %q non corrisponde a nessuna rotta registrata", r)
		}
	}
}
