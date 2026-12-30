package report

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/report"
)

// Le risposte degli indicatori devono restare quelle delle vecchie mappe: stesse chiavi, interi, zeri compresi.
func TestIndicatorSummaryJSON(t *testing.T) {
	var s indicatorSummaryResponse
	got, _ := json.Marshal(s)
	if want := `{"alert":0,"warn":0,"ok":0,"nodata":0,"total":0,"off_threshold":0,"projects":false,"can_configure":false}`; string(got) != want {
		t.Fatalf("vuoto: %s", got)
	}
	for _, st := range []string{"alert", "warn", "warn", "ok", "nodata"} {
		s.count(st)
	}
	got, _ = json.Marshal(s)
	if want := `{"alert":1,"warn":2,"ok":1,"nodata":1,"total":5,"off_threshold":3,"projects":false,"can_configure":false}`; string(got) != want {
		t.Fatalf("conteggi: %s", got)
	}
}

func TestSimpleResponsesJSON(t *testing.T) {
	cases := map[string]struct {
		v    any
		want string
	}{
		"ok":           {okResponse{OK: true}, `{"ok":true}`},
		"pannelli":     {panelsResponse{}, `{"panels":null}`},
		"simili":       {report.SimilarFound{}, `{"items":null,"others":false}`},
		"pacchetto":    {starterResponse{Added: []string{}, Skipped: 2}, `{"added":[],"skipped":2}`},
		"soglia":       {qualitySettingsResponse{QualityBlockersMax: 3, CanConfigure: true}, `{"quality_blockers_max":3,"can_configure":true}`},
		"registro":     {qualityAudit{QualityBlockersMax: 3}, `{"quality_blockers_max":3}`},
		"elenco":       {indicatorListResponse{}, `{"items":null,"can_configure":false,"starter_missing":0}`},
		"monitoraggio": {monitoringResponse{}, `{"indicators":null,"projects":null,"budgets":null,"projects_total":0}`},
	}
	for name, c := range cases {
		got, err := json.Marshal(c.v)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", name, got, err, c.want)
		}
	}
}
