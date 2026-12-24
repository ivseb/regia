package demand

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Le descrizioni dei modelli di partenza le legge chi usa Regia: non rimandano a documenti che non può aprire.
func TestStarterTextsHaveNoDocumentReferences(t *testing.T) {
	files, err := filepath.Glob("../*/starter/*.json")
	if err != nil || len(files) < 5 {
		t.Fatalf("modelli di partenza non trovati: %v %v", files, err)
	}
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, ref := range []string{".md", "§"} {
			if strings.Contains(string(text), ref) {
				t.Errorf("%s rimanda a un documento interno (%q)", f, ref)
			}
		}
	}
}
