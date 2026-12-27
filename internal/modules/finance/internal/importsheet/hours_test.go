package importsheet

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
		got, err := ParseHours(c.in, c.dec)
		if err != nil || got != c.want {
			t.Errorf("ParseHours(%q, %q) = %d, %v; atteso %d", c.in, c.dec, got, err, c.want)
		}
	}
	for _, in := range []string{"", "   ", "abc", "1,5,5", "1h75", "1e12"} {
		if _, err := ParseHours(in, ","); err == nil {
			t.Errorf("ParseHours(%q) senza errore", in)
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
		got, err := ParseDuration(c.field, c.in, ",")
		if (err != nil) != c.fail || (!c.fail && got != c.want) {
			t.Errorf("ParseDuration(%q, %q) = %d, %v; atteso %d (errore: %v)", c.field, c.in, got, err, c.want, c.fail)
		}
	}
}
