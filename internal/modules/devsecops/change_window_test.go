package devsecops

import (
	"testing"
	"time"

	"regia/internal/platform/i18n"
)

func TestChangeFinestraLettura(t *testing.T) {
	for in, want := range map[string]string{"Emergenza": ChangeClassEmerg, "emergency": ChangeClassEmerg, "Standard": ChangeClassStandard,
		"Normale": ChangeClassNormal, "normal": ChangeClassNormal, "": "", "boh": ""} {
		if got := classOf(in); got != want {
			t.Errorf("classOf(%q) = %q, atteso %q", in, got, want)
		}
	}
	for _, c := range []struct {
		in  string
		end bool
		out string
	}{
		{"2026-12-10T20:00:00Z", false, "2026-12-10T20:00:00Z"},
		{"2026-12-10T20:00:00+01:00", false, "2026-12-10T19:00:00Z"},
		{"2026-12-10T20:00", false, "2026-12-10T20:00:00Z"},
		{"2026-12-10", false, "2026-12-10T00:00:00Z"},
		{"2026-12-10", true, "2026-12-10T23:59:00Z"},
		{"", false, ""},
		{"domani sera", false, ""},
	} {
		got := parseFlexTime(c.in, c.end)
		switch {
		case c.out == "" && got != nil:
			t.Errorf("%q: atteso nil, trovato %v", c.in, got)
		case c.out != "" && (got == nil || got.Format(time.RFC3339) != c.out):
			t.Errorf("%q: atteso %s, trovato %v", c.in, c.out, got)
		}
	}
	loc, _ := time.LoadLocation("Europe/Rome")
	a := time.Date(2026, 12, 10, 20, 0, 0, 0, loc)
	if got := windowSpanText(a, a.Add(3*time.Hour)); got != "gio 10/12, 20:00–23:00" {
		t.Errorf("finestra di un giorno: %q", got)
	}
	got := windowSpanText(a, a.Add(6*time.Hour))
	if got != "dal gio 10/12 20:00 al ven 11/12 02:00" {
		t.Errorf("finestra su due giorni: %q", got)
	}
	if en := i18n.Phrase(i18n.En, "Dentro la finestra autorizzata del change CHG-12 ("+got+")."); en != "Inside the authorized window of change CHG-12 (from Thu 10/12 20:00 to Fri 11/12 02:00)." {
		t.Errorf("inglese: %q", en)
	}
	if en := i18n.Phrase(i18n.En, "Condizione del CAB aperta: rollback provato in collaudo (responsabile A. Bassi, entro 15/12/2026)."); en != "Open CAB condition: rollback provato in collaudo (owner A. Bassi, by 15/12/2026)." {
		t.Errorf("inglese condizione: %q", en)
	}
}

func TestVerdettoFascicoloChange(t *testing.T) {
	d := &CertData{ChangeFile: &ChangeFile{
		Verifications: []ChangeFileCheck{{Item: "Log puliti", Outcome: "ok"}, {Item: "Conti tornano", Outcome: "ko"}},
		Conditions:    []ChangeFileCond{{Text: "rollback provato", Status: "open"}, {Text: "avviso ai clienti", Status: "met"}},
	}}
	v := certVerdict(d)
	got := map[string]int{}
	for _, f := range v.Findings {
		got[f.Kind] = f.Count
	}
	if v.Outcome != VerdictFindings || got["change_checks_ko"] != 1 || got["change_conditions_open"] != 1 {
		t.Fatalf("verdetto: %+v", v)
	}
	if v := certVerdict(&CertData{ChangeFile: &ChangeFile{}}); len(v.Findings) != 0 {
		t.Fatalf("fascicolo senza rilievi: %+v", v)
	}
}
