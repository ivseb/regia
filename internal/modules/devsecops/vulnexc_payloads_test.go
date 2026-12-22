package devsecops

import (
	"encoding/json"
	"testing"
)

// I payload tipizzati devono dare lo stesso JSON delle mappe che sostituiscono.
func TestVulnPayloadsJSON(t *testing.T) {
	empty := ""
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"report counts", vulnReportCounts{Critical: 1, High: 2, Image: vulnLayerCounts{Critical: 1}, App: vulnLayerCounts{High: 2}},
			`{"critical":1,"high":2,"medium":0,"low":0,"unknown":0,"fixable_critical":0,"fixable_high":0,"image":{"critical":1},"app":{"high":2}}`},
		{"layer vuoto", vulnLayerCounts{}, `{}`},
		{"report audit", vulnReportAudit{Service: "s", Scanner: "trivy", Total: 3, Critical: 1, High: 2},
			`{"service":"s","scanner":"trivy","total":3,"critical":1,"high":2}`},
		{"close note", vulnCloseNote{SHA: "a", URL: "u", Keyword: "fixes", Key: "K-1", Source: "git"},
			`{"sha":"a","url":"u","keyword":"fixes","key":"K-1","source":"git"}`},
		{"close note con pr", vulnCloseNote{SHA: "a", URL: "u", Keyword: "fixes", Key: "K-1", Source: "git", PRNumber: 7, Reason: "ambiguous"},
			`{"sha":"a","url":"u","keyword":"fixes","key":"K-1","source":"git","pr_number":7,"reason":"ambiguous"}`},
		{"azione in blocco senza nota", vulnBulkAudit{Count: 2, Skipped: 1}, `{"count":2,"skipped":1}`},
		{"riapertura con nota vuota", vulnBulkAudit{Count: 2, Note: &empty}, `{"count":2,"skipped":0,"note":""}`},
		{"eccezione approvata", vulnExceptionDecisionAudit{Number: 4}, `{"number":4}`},
		{"eccezione respinta con esito vuoto", vulnExceptionDecisionAudit{Number: 4, Outcome: &empty}, `{"number":4,"outcome":""}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", c.name, got, err, c.want)
		}
	}
}
