package discovery

import "testing"

func TestFileTitleAndKind(t *testing.T) {
	for name, want := range map[string]string{
		"01-call_app-clienti.vtt": "01 call app clienti",
		"Verbale CAB 12-03.docx":  "Verbale CAB 12-03",
		"note":                    "note",
		".vtt":                    ".vtt",
	} {
		if got := fileTitle(name); got != want {
			t.Errorf("%s: %q, atteso %q", name, got, want)
		}
	}
	if fileKind("document", "Call.VTT") != "minutes" || fileKind("document", "a.pdf") != "document" {
		t.Error("tipo del file sbagliato")
	}
}
