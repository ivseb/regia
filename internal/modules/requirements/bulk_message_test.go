package requirements

import "testing"

// Ciò che resta fuori si nomina solo se c'è: «0 restano fuori» non dice niente a chi conferma.
func TestBulkMessageNamesLeftOutOnlyWhenPresent(t *testing.T) {
	for _, c := range []struct {
		action string
		dry    bool
		left   int
		want   string
	}{
		{"accept", true, 0, "Accetta 2 requisiti"},
		{"accept", true, 3, "Accetta 2 requisiti; restano fuori: 3"},
		{"ready", false, 0, "2 requisiti segnati come realizzati"},
		{"verify", false, 1, "2 verifiche registrate; fuori: 1"},
	} {
		if got := bulkMessage("it", c.action, c.dry, 2, c.left); got != c.want {
			t.Errorf("%s: «%s», attesa «%s»", c.action, got, c.want)
		}
	}
}
