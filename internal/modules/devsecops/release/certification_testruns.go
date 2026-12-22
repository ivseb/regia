package release

import (
	"regexp"
	"strconv"
	"strings"

	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/vulns"
)

var testNames = []string{"test", "tests", "unit", "junit", "integration", "e2e", "unit-tests", "unit_tests"}

func isTestCheck(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, t := range testNames {
		if n == t {
			return true
		}
	}
	return strings.HasPrefix(n, "test") || strings.HasSuffix(n, "tests") || strings.HasSuffix(n, "test")
}

func isSonarCheck(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "sonar") || n == "quality" || n == "quality_gate" || n == "quality-gate"
}

// I numeri dei test si leggono, se ci sono, dalla riga di sintesi del controllo («120 passed,
// 2 failed», «118 passati, 2 falliti, 3 saltati», «Tests: 120»).
var (
	reTestPassed  = regexp.MustCompile(`(?i)(\d+)\s*(?:passed|passati|superati|ok)\b`)
	reTestFailed  = regexp.MustCompile(`(?i)(\d+)\s*(?:failed|falliti|errors?|errori)\b`)
	reTestSkipped = regexp.MustCompile(`(?i)(\d+)\s*(?:skipped|saltati|ignorati|pending)\b`)
	reTestTotal   = regexp.MustCompile(`(?i)(?:(\d+)\s*(?:tests?|test eseguiti|eseguiti)\b|\btests?\s*[:=]\s*(\d+))`)
)

func firstInt(re *regexp.Regexp, s string) *int {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	for _, g := range m[1:] {
		if g != "" {
			if n, err := strconv.Atoi(g); err == nil {
				return &n
			}
		}
	}
	return nil
}

func testRunOf(origin string, r vulns.ReleaseView, c contract.CheckResult) TestRun {
	t := TestRun{Origin: origin, Service: r.Service, Version: r.Version, Name: c.Name, Outcome: c.Outcome, Summary: c.Summary, URL: c.URL}
	t.Passed, t.Failed, t.Skipped = firstInt(reTestPassed, c.Summary), firstInt(reTestFailed, c.Summary), firstInt(reTestSkipped, c.Summary)
	t.Executed = firstInt(reTestTotal, c.Summary)
	if t.Executed == nil && (t.Passed != nil || t.Failed != nil || t.Skipped != nil) {
		n := devboard.IntOr(t.Passed) + devboard.IntOr(t.Failed) + devboard.IntOr(t.Skipped)
		t.Executed = &n
	}
	return t
}
