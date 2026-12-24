package portfolio

import (
	"strings"
	"testing"
)

// La descrizione della scorecard di partenza la legge chi la usa: non rimanda a documenti che non vede.
func TestStarterScorecardHasNoDocumentReferences(t *testing.T) {
	for _, ref := range []string{".md", "§"} {
		if strings.Contains(string(starterScorecard), ref) {
			t.Errorf("la scorecard di partenza rimanda a un documento interno (%q)", ref)
		}
	}
}
