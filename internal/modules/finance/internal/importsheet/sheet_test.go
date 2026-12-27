package importsheet

import (
	"errors"
	"testing"

	"regia/internal/engine"
)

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
	var ve *engine.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("errore inatteso: %v", err)
	}
	if ve.Code != "validation.finance.import_target" || ve.Field != "target" {
		t.Errorf("errore inatteso: %+v", ve)
	}
}

func TestFieldsFor(t *testing.T) {
	costs, hours := FieldsFor(""), FieldsFor(TargetHours)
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
	if len(CostFields()) != len(costs) || len(FieldsFor(TargetCosts)) != len(costs) {
		t.Error("CostFields è l'elenco dei costi")
	}
	if !ValidTarget(TargetCosts) || !ValidTarget(TargetHours) || ValidTarget("") || ValidTarget("x") {
		t.Error("ValidTarget ammette solo costi e ore")
	}
}

func TestDateFormatName(t *testing.T) {
	if DateFormatName("") != "AAAA-MM-GG" || DateFormatName("GG/MM/AAAA") != "GG/MM/AAAA" {
		t.Error("DateFormatName: vuoto = AAAA-MM-GG, altrimenti il formato indicato")
	}
}

func TestParseAmount(t *testing.T) {
	ok := []struct {
		in, dec string
		want    int64
	}{
		{"1.234,56", ",", 123456},
		{"1234,5", "", 123450},
		{"€ 12", ",", 1200},
		{"(50,00)", ",", -5000},
		{"-7,125", ",", -713},
		{"1,234.56", ".", 123456},
		{"0.005", ".", 1},
	}
	for _, c := range ok {
		got, err := ParseAmount(c.in, c.dec)
		if err != nil || got != c.want {
			t.Errorf("ParseAmount(%q, %q) = %d, %v; atteso %d", c.in, c.dec, got, err, c.want)
		}
	}
	for _, in := range []string{"", "abc", "0,00", "1,2,3"} {
		if _, err := ParseAmount(in, ","); err == nil {
			t.Errorf("ParseAmount(%q) senza errore", in)
		}
	}
}
