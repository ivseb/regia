package discovery

import (
	"testing"
	"time"
)

func TestDateInName(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	for name, want := range map[string]string{
		"01-call-app-clienti-3-novembre.vtt":    "2026-11-03",
		"02 call con i tecnici 19 novembre.txt": "2026-11-19",
		"Call 30 dicembre.vtt":                  "2025-12-30",
		"Verbale 5 maggio 2025.docx":            "2025-05-05",
		"verbale_2026-11-19.pdf":                "2026-11-19",
		"20261103_call.vtt":                     "2026-11-03",
		"call 03.11.2026.txt":                   "2026-11-03",
		"Meeting 7 October 2026.docx":           "2026-10-07",
		"05-reclami-luglio-settembre.txt":       "",
		"reclami luglio 2026.txt":               "",
		"31 febbraio.txt":                       "",
		"consegna 30-06-2027.docx":              "",
		"3 marche da valutare.txt":              "",
		"preventivo 12345678.pdf":               "",
		"note.txt":                              "",
	} {
		got := ""
		if d := dateInName(name, now); d != nil {
			got = d.Format(time.DateOnly)
		}
		if got != want {
			t.Errorf("%s: %q, atteso %q", name, got, want)
		}
	}
}
