package vulns

import (
	"strings"
	"testing"
	"time"
)

// Il limite dell'elenco vale dopo i filtri: chi cerca le scadute senza assegnatario lo chiede nella query.
func TestUnassignedIsPartOfTheQuery(t *testing.T) {
	for _, on := range []bool{true, false} {
		where, _ := VulnFilter{Team: "t", Due: "overdue", Unassigned: on}.Where(1, "", false, time.Now(), 7)
		if got := strings.Contains(where, "f.assignee_id is null"); got != on {
			t.Errorf("Unassigned %v: %s", on, where)
		}
	}
}
