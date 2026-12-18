package finance

import "testing"

func TestParseHours(t *testing.T) {
	ok := []struct {
		in, dec string
		want    int
	}{
		{"1,5", ",", 90},
		{"1,5", "", 90},
		{"1.5", ".", 90},
		{"0.25", ".", 15},
		{"2", ",", 120},
		{"1.234,5", ",", 74070}, // il punto è il separatore delle migliaia
		{"1,234.5", ".", 74070},
		{"1'000", ",", 60000},
		{"-1,5", ",", -90},
		{"0,0083", ",", 0},   // 0,498 minuti
		{"0,0084", ",", 1},   // 0,504 minuti
		{"-0,0084", ",", -1}, // mezzo lontano da zero anche in negativo
		{"1h30", ",", 90},
		{"1:30", ",", 90},
		{"2h", ",", 120},
		{"45m", ",", 45},
	}
	for _, c := range ok {
		got, err := parseHours(c.in, c.dec)
		if err != nil || got != c.want {
			t.Errorf("parseHours(%q, %q) = %d, %v; atteso %d", c.in, c.dec, got, err, c.want)
		}
	}
	for _, in := range []string{"", "   ", "abc", "1,5,5", "1h75", "1e12"} {
		if _, err := parseHours(in, ","); err == nil {
			t.Errorf("parseHours(%q) senza errore", in)
		}
	}
}

func TestParseDuration(t *testing.T) {
	cases := []struct {
		field, in string
		want      int
		fail      bool
	}{
		{"hours", "1,5", 90, false},
		{"hours", "1:30", 90, false},
		{"minutes", "90", 90, false},
		{"minutes", " 45 ", 45, false},
		{"minutes", "0", 0, false},
		{"minutes", "1,5", 0, true},
		{"minutes", "", 0, true},
		{"minutes", "1h", 0, true},
		{"hours", "", 0, true},
	}
	for _, c := range cases {
		got, err := parseDuration(c.field, c.in, ",")
		if (err != nil) != c.fail || (!c.fail && got != c.want) {
			t.Errorf("parseDuration(%q, %q) = %d, %v; atteso %d (errore: %v)", c.field, c.in, got, err, c.want, c.fail)
		}
	}
}

func TestNormTarget(t *testing.T) {
	ok := map[string]string{"": TargetCosts, "  ": TargetCosts, "cost_entries": TargetCosts, " work_logs ": TargetHours}
	for in, want := range ok {
		got, err := NormTarget(in)
		if err != nil || got != want {
			t.Errorf("NormTarget(%q) = %q, %v; atteso %q", in, got, err, want)
		}
	}
	_, err := NormTarget("members")
	if err == nil {
		t.Fatal("NormTarget(members) senza errore")
	}
	if ve := validationOf(t, err); ve.Code != "validation.finance.import_target" || ve.Field != "target" {
		t.Errorf("errore inatteso: %+v", ve)
	}
}

func TestImportFieldsFor(t *testing.T) {
	costs, hours := ImportFieldsFor(""), ImportFieldsFor(TargetHours)
	if _, ok := costs["amount"]; !ok {
		t.Error("i campi dei costi hanno l'importo")
	}
	if _, ok := costs["hours"]; ok {
		t.Error("i campi dei costi non hanno le ore")
	}
	if _, ok := hours["hours"]; !ok {
		t.Error("i campi delle ore hanno le ore")
	}
	if _, ok := hours["amount"]; ok {
		t.Error("i campi delle ore non hanno l'importo")
	}
	if len(ImportFields()) != len(costs) || len(ImportFieldsFor(TargetCosts)) != len(costs) {
		t.Error("ImportFields è l'elenco dei costi")
	}
	if !validTarget(TargetCosts) || !validTarget(TargetHours) || validTarget("") || validTarget("x") {
		t.Error("validTarget ammette solo costi e ore")
	}
}

func TestDateFormatName(t *testing.T) {
	if dateFormatName("") != "AAAA-MM-GG" || dateFormatName("GG/MM/AAAA") != "GG/MM/AAAA" {
		t.Error("dateFormatName: vuoto = AAAA-MM-GG, altrimenti il formato indicato")
	}
}
