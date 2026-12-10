package devsecops

import "testing"

// Un link del gate chiede una scheda solo se il tipo di elemento la ha (R3): altrimenti la pagina si aprirebbe
// su un'altra senza dire niente.
func TestElementLinkOfTaceLeSchedeCheNonCi(t *testing.T) {
	s := &Service{}
	for _, c := range []struct{ typeKey, key, tab, want string }{
		{"application", "ARC-7", "gate", "/e/ARC-7?scheda=gate"},
		{"business_request", "DEM-6", "requisiti", "/e/DEM-6?scheda=requisiti"},
		{"impact", "IMP-2", "requisiti", "/e/IMP-2?scheda=requisiti"},
		{"change", "CHG-8", "dettagli", "/e/CHG-8?scheda=dettagli"},
		// Il change ha il gate (R2), ma non i requisiti; il progetto non ha né gate né requisiti.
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
