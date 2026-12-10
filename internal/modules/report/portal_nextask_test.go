package report

import (
	"strings"
	"testing"
)

// «Cosa serve da te»: su una bozza dice di completarla e inviarla (N8), a chi la legge soltanto che non ha niente da
// fare; il rimando a «Cosa ti chiederemo» c'è solo quando la sezione c'è (N10).
func TestNextAskBozzaERimando(t *testing.T) {
	main := []string{"Bozza", "Inviata", "Triage", "Pianificazione"}
	if got := nextAsk(&PortalSettings{}, main, 0, nil, nil, "todo", true, false); got != "Completala e inviala." {
		t.Fatalf("bozza del richiedente: %q", got)
	}
	got := nextAsk(&PortalSettings{}, main, 0, nil, nil, "todo", true, true)
	if !strings.Contains(got, "chi l'ha aperta") || strings.Contains(got, "Per ora non devi fare niente") {
		t.Fatalf("bozza letta da chi non l'ha aperta: %q", got)
	}
	// Senza documenti la sezione non c'è: niente rimando.
	got = nextAsk(&PortalSettings{}, main, 2, nil, nil, "todo", false, false)
	if strings.Contains(got, "Cosa ti chiederemo") {
		t.Fatalf("rimando a una sezione assente: %q", got)
	}
	// Con documenti c'è.
	asks := []DocAsk{{Name: "Analisi", Status: "accepted"}}
	got = nextAsk(&PortalSettings{}, main, 2, nil, asks, "todo", false, false)
	if !strings.Contains(got, "Cosa ti chiederemo") {
		t.Fatalf("manca il rimando con la sezione presente: %q", got)
	}
}
