package overview

import (
	"testing"

	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/risks"
)

func TestShownMatrixIsTheFirstWithOpenRisks(t *testing.T) {
	ms := []*config.Matrix{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	if m := shownMatrix(ms, []risks.RiskItem{{MatrixID: "c"}, {MatrixID: "b"}}); m.ID != "b" {
		t.Errorf("matrix %s, want b: the first one has no open risk", m.ID)
	}
	if m := shownMatrix(ms, nil); m.ID != "a" {
		t.Errorf("matrix %s, want a when nothing is open", m.ID)
	}
	if m := shownMatrix(nil, nil); m != nil {
		t.Errorf("matrix %v without any configured", m)
	}
}
