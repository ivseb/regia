package sonar

import (
	"encoding/json"
	"testing"
	"time"

	"regia/internal/modules/devsecops/connectors/sonar/internal/sonarsql"
)

// Il JSON di una lettura è quello del vecchio elenco: metriche assenti a null, condizioni vuote
// a [], rating vuoti come stringa vuota.
func TestQualityJSONContract(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	bugs, cov := 3, 81.5
	q := qualityFromRow(sonarsql.QualitiesRow{ProjectID: "p", ProjectKey: "k", Name: "n", GateStatus: "", Bugs: &bugs, Coverage: &cov,
		Conditions: []byte("null"), ReadAt: at, AppID: "a", AppName: "App"})
	b, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"project_id":"p","key":"k","name":"n","branch":"","gate":"","conditions":[],"bugs":3,"vulnerabilities":null,"hotspots":null,"code_smells":null,"coverage":81.5,"duplications":null,"ratings":{"reliability":"","security":"","maintainability":"","security_review":""},"lines_of_code":null,"analysis_at":null,"read_at":"2026-01-02T03:04:05Z","url":"","integration":"","application":{"id":"a","key":"","name":"App","code":""}}`
	if string(b) != want {
		t.Fatalf("\n%s\n%s", b, want)
	}
}
