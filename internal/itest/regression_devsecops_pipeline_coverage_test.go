//go:build devtools

package itest

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// Ogni rotta che scrive e che questi sei gestori registrano deve avere le tre prove (riesce chi può,
// niente cambia per chi non può, niente passa tra organizzazioni) oppure un'eccezione motivata:
// una rotta nuova senza prove fa fallire questa verifica.
var dsoPipelineRegressionFiles = []string{"devsecops.go", "devsecops_ops.go", "devsecops_env.go", "devsecops_board.go", "devsecops_dora.go", "devsecops_proofs.go"}

// dsoPipelineRegressionOwn sono le rotte provate da prove che non passano dalle tabelle di casi.
var dsoPipelineRegressionOwn = map[string]string{
	"POST /api/v1/devsecops/ops/requests/{id}/status": "TestRegressionDevSecOpsPipelineOpsStatus*",
	"POST /api/v1/supplier-portal/ops/requests":       "TestRegressionDevSecOpsPipelineOpsSupplier*",
	"PUT /api/v1/devsecops/elements/{ref}/sources":    "TestRegressionDevSecOpsPipelineSources*",
}

// dsoPipelineRegressionExceptions: rotte senza le tre prove, con il motivo.
var dsoPipelineRegressionExceptions = map[string]string{}

func TestRegressionDevSecOpsPipelineCoversWritingRoutes(t *testing.T) {
	route := regexp.MustCompile(`"((?:POST|PUT|PATCH|DELETE) /[^"\s]+)"`)
	covered := map[string]bool{}
	for _, c := range dsoPipelinePushCases() {
		covered[c.route] = true
	}
	for _, c := range dsoPipelineConfigCases() {
		covered[c.route] = true
	}
	for _, c := range dsoPipelineOpsCases() {
		covered[c.route] = true
	}
	for r := range dsoPipelineRegressionOwn {
		covered[r] = true
	}
	var missing []string
	found := 0
	for _, f := range dsoPipelineRegressionFiles {
		src, err := os.ReadFile(filepath.Join("..", "api", "devsecops", f))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range route.FindAllStringSubmatch(string(src), -1) {
			found++
			if r := m[1]; !covered[r] && dsoPipelineRegressionExceptions[r] == "" && !slices.Contains(missing, r) {
				missing = append(missing, r)
			}
		}
	}
	if found == 0 {
		t.Fatal("nessuna rotta che scrive trovata nei gestori: l'espressione regolare non legge più i sorgenti")
	}
	slices.Sort(missing)
	for _, r := range missing {
		t.Errorf("rotta senza prove di diniego e di isolamento, né eccezione motivata: %s", r)
	}
}
