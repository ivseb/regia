//go:build devtools

package itest

import (
	"sort"
	"testing"
)

func dsoVulnRegressionRun(t *testing.T, which string, pick func(c dsoVulnRegressionCase) func(e *dsoVulnRegressionEnv)) {
	e := newDsoVulnRegressionEnv(t)
	cases := dsoVulnRegressionCases()
	sort.Slice(cases, func(i, j int) bool { return cases[i].route < cases[j].route })
	for _, c := range cases {
		f := pick(c)
		if f == nil {
			if _, ok := dsoVulnRegressionPartial[c.route]; !ok {
				t.Errorf("%s: manca la prova «%s» e la rotta non è tra le parziali motivate", c.route, which)
			}
			continue
		}
		t.Run(c.route, func(t *testing.T) { f(e.sub(t)) })
	}
}

func TestRegressionDevSecOpsVulnAllowed(t *testing.T) {
	dsoVulnRegressionRun(t, "allowed", func(c dsoVulnRegressionCase) func(e *dsoVulnRegressionEnv) { return c.allowed })
}

func TestRegressionDevSecOpsVulnDenied(t *testing.T) {
	dsoVulnRegressionRun(t, "denied", func(c dsoVulnRegressionCase) func(e *dsoVulnRegressionEnv) { return c.denied })
}

func TestRegressionDevSecOpsVulnIsolated(t *testing.T) {
	dsoVulnRegressionRun(t, "isolated", func(c dsoVulnRegressionCase) func(e *dsoVulnRegressionEnv) { return c.isolated })
}
