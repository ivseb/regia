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

// dsoVulnRegressionExceptions elenca le rotte che scrivono e che non stanno nella tabella dei casi, con il motivo.
var dsoVulnRegressionExceptions = map[string]string{
	"POST /api/v1/devsecops/vuln/results":         "riceve file: permesso, diniego e isolamento sono in TestImportResults",
	"POST /api/v1/devsecops/vuln/results/preview": "riceve file: permesso, diniego e isolamento sono in TestImportResults",
}

// Ogni rotta che scrive e che i tre gestori registrano deve avere nella tabella le sue tre prove (o un motivo
// scritto per l'assenza): una rotta nuova senza prove fa fallire questa prova.
func TestRegressionDevSecOpsVulnCoversWritingRoutes(t *testing.T) {
	re := regexp.MustCompile(`"((?:POST|PUT|PATCH|DELETE) /[^"]+)"`)
	routes := map[string]bool{}
	for _, f := range []string{"devsecops_vuln.go", "devsecops_campaign.go", "devsecops_fix.go"} {
		src, err := os.ReadFile(filepath.Join("..", "api", "devsecops", f))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			routes[m[1]] = true
		}
	}
	if len(routes) == 0 {
		t.Fatal("nessuna rotta che scrive trovata nei gestori")
	}
	known := map[string]bool{}
	for _, c := range dsoVulnRegressionCases() {
		known[c.route] = true
		if !routes[c.route] {
			t.Errorf("%s è nella tabella ma non è registrata nei gestori", c.route)
		}
		missing := c.allowed == nil || c.denied == nil || c.isolated == nil
		if _, ok := dsoVulnRegressionPartial[c.route]; ok != missing {
			t.Errorf("%s: le prove mancanti non coincidono con l'elenco delle parziali motivate", c.route)
		}
	}
	var missing []string
	for r := range routes {
		if _, ok := dsoVulnRegressionExceptions[r]; !known[r] && !ok {
			missing = append(missing, r)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("rotte che scrivono senza le tre prove né un'eccezione motivata:\n%s", strings.Join(missing, "\n"))
	}
}
