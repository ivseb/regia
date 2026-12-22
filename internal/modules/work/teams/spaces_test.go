package teams

import "testing"

// La chiave proposta per lo spazio di un team viene dalle prime lettere del nome.
func TestProposeKey(t *testing.T) {
	if got := ProposeKey("Integrazioni"); got != "INT" {
		t.Fatalf("ProposeKey: %s", got)
	}
}
