package gate

import (
	"testing"

	"regia/internal/modules/devsecops/core"
)

// Un link del gate chiede una scheda solo se il tipo di elemento la ha: altrimenti la pagina si aprirebbe
// su un'altra senza dire niente.
func TestElementLinkOfSilencesTabsThatAreNotThere(t *testing.T) {
	s := New(&core.Service{})
	for _, c := range []struct{ typeKey, key, tab, want string }{
		{"application", "ARC-7", "gate", "/e/ARC-7?tab=gate"},
		{"business_request", "DEM-6", "requirements", "/e/DEM-6?tab=requirements"},
		{"impact", "IMP-2", "requirements", "/e/IMP-2?tab=requirements"},
		{"change", "CHG-8", "details", "/e/CHG-8?tab=details"},
		// Il change ha il gate, ma non i requisiti; il progetto non ha né gate né requisiti.
		{"change", "CHG-8", "requisiti", "/e/CHG-8"},
		{"project", "PRJ-5", "requisiti", "/e/PRJ-5"},
		{"application", "ARC-7", "requisiti", "/e/ARC-7"},
		{"security_test", "TST-3", "", "/e/TST-3"},
	} {
		if got := s.elementLinkOf(c.typeKey, c.key, c.tab); got != c.want {
			t.Errorf("elementLinkOf(%s, %s, %s) = %s, atteso %s", c.typeKey, c.key, c.tab, got, c.want)
		}
	}
}
