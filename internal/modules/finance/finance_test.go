package finance

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
)

// validationOf estrae l'errore di validazione dell'engine, se c'è.
func validationOf(t *testing.T, err error) *engine.ValidationError {
	t.Helper()
	var ve *engine.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("errore %v: atteso un *engine.ValidationError", err)
	}
	return ve
}

func TestNormCurrency(t *testing.T) {
	ok := []struct{ in, base, want string }{
		{"", "EUR", "EUR"},
		{"   ", "CHF", "CHF"},
		{"usd", "EUR", "USD"},
		{" gbp ", "EUR", "GBP"},
	}
	for _, c := range ok {
		got, err := normCurrency(c.in, c.base)
		if err != nil || got != c.want {
			t.Errorf("normCurrency(%q, %q) = %q, %v; atteso %q", c.in, c.base, got, err, c.want)
		}
	}
	for _, in := range []string{"EU", "EURO", "E1R", "€€€", "U$D"} {
		_, err := normCurrency(in, "EUR")
		if err == nil {
			t.Errorf("normCurrency(%q) senza errore", in)
			continue
		}
		if ve := validationOf(t, err); ve.Field != "currency" || ve.Code != "validation.invalid_value" {
			t.Errorf("normCurrency(%q): campo %q, codice %q", in, ve.Field, ve.Code)
		}
	}
}

func TestParseDate(t *testing.T) {
	got, err := parseDate("entry_date", " 2026-03-05 ")
	if err != nil || !got.Equal(time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("parseDate = %v, %v", got, err)
	}
	for _, in := range []string{"", "05/03/2026", "2026-13-01", "2026-02-30", "domani"} {
		_, err := parseDate("entry_date", in)
		if err == nil {
			t.Errorf("parseDate(%q) senza errore", in)
			continue
		}
		if ve := validationOf(t, err); ve.Field != "entry_date" || ve.Code != "validation.date_invalid" {
			t.Errorf("parseDate(%q): campo %q, codice %q", in, ve.Field, ve.Code)
		}
	}
}

func TestDateStr(t *testing.T) {
	if dateStr(nil) != nil {
		t.Error("dateStr(nil) deve restare nil")
	}
	d := time.Date(2026, 1, 9, 15, 30, 0, 0, time.UTC)
	if got := dateStr(&d); got == nil || *got != "2026-01-09" {
		t.Errorf("dateStr = %v; atteso 2026-01-09", got)
	}
}

func TestMonthBounds(t *testing.T) {
	cases := []struct{ in, start, end string }{
		{"2026-03-17", "2026-03-01", "2026-03-31"},
		{"2026-02-28", "2026-02-01", "2026-02-28"},
		{"2028-02-10", "2028-02-01", "2028-02-29"}, // anno bisestile
		{"2026-12-31", "2026-12-01", "2026-12-31"},
		{"2026-04-01", "2026-04-01", "2026-04-30"},
	}
	for _, c := range cases {
		in, _ := time.Parse(time.DateOnly, c.in)
		if got := monthStart(in).Format(time.DateOnly); got != c.start {
			t.Errorf("monthStart(%s) = %s; atteso %s", c.in, got, c.start)
		}
		if got := monthEnd(in).Format(time.DateOnly); got != c.end {
			t.Errorf("monthEnd(%s) = %s; atteso %s", c.in, got, c.end)
		}
	}
}

func TestNullableHelpers(t *testing.T) {
	if nullable("") != nil || nullable("x") != "x" {
		t.Error("nullable: la stringa vuota diventa nil, le altre restano")
	}
	empty, full := "", "y"
	if nullablePtr(nil) != nil || nullablePtr(&empty) != nil || nullablePtr(&full) != "y" {
		t.Error("nullablePtr: nil e vuoto diventano nil, il resto resta")
	}
}

func TestMoney(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0"},
		{100, "1"},
		{105, "1,05"},
		{5, "0,05"},
		{99999, "999,99"},
		{100000, "1.000"},
		{123456, "1.234,56"},
		{100000000, "1.000.000"},
		{-5, "-0,05"},
		{-123456, "-1.234,56"},
	}
	for _, c := range cases {
		if got := money(c.in); got != c.want {
			t.Errorf("money(%d) = %q; atteso %q", c.in, got, c.want)
		}
		if got := MoneyText(c.in); got != c.want {
			t.Errorf("MoneyText(%d) = %q; atteso %q", c.in, got, c.want)
		}
	}
}

func TestTogetherText(t *testing.T) {
	if got := togetherText("2026", 3, nil); got != "Approvata insieme al budget 2026 · v3" {
		t.Errorf("senza data: %q", got)
	}
	at := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	if got := togetherText("2026", 3, &at); got != "Approvata insieme al budget 2026 · v3 il 07/11/2026" {
		t.Errorf("con data: %q", got)
	}
}

func TestNormRole(t *testing.T) {
	if normRole(nil) != nil {
		t.Error("normRole(nil) deve restare nil")
	}
	for _, in := range []string{"", "   "} {
		if got := normRole(&in); got != nil {
			t.Errorf("normRole(%q) = %q; atteso nil", in, *got)
		}
	}
	in := "  Senior_Dev "
	if got := normRole(&in); got == nil || *got != "senior_dev" {
		t.Errorf("normRole(%q) = %v", in, got)
	}
}

func TestCompact(t *testing.T) {
	a, empty, b := "a", "", "b"
	got := compact(&a, nil, &empty, &b)
	if fmt.Sprint(got) != "[a b]" {
		t.Errorf("compact = %v; atteso [a b]", got)
	}
	if len(compact()) != 0 || len(compact(nil, &empty)) != 0 {
		t.Error("compact senza valori deve restituire un elenco vuoto")
	}
}

func TestPtrHelpers(t *testing.T) {
	a, a2, b, empty := "a", "a", "b", ""
	eq := []struct {
		x, y *string
		want bool
	}{
		{nil, nil, true},
		{&a, &a2, true},
		{&a, &b, false},
		{nil, &a, false},
		{&a, nil, false},
		{nil, &empty, false},
	}
	for i, c := range eq {
		if got := ptrEq(c.x, c.y); got != c.want {
			t.Errorf("ptrEq caso %d = %v; atteso %v", i, got, c.want)
		}
	}
	if blankNil(nil) != nil || blankNil(&empty) != nil {
		t.Error("blankNil: nil e vuoto diventano nil")
	}
	if got := blankNil(&a); got != &a {
		t.Error("blankNil deve restituire lo stesso puntatore quando il testo c'è")
	}
}

func TestFirstNonEmpty(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{"", "  ", "\t"}, ""},
		{[]string{"", "b", "c"}, "b"},
		{[]string{"a", "b"}, "a"},
		{[]string{" ", " x "}, " x "}, // il valore si restituisce com'è, non ripulito
	}
	for _, c := range cases {
		if got := firstNonEmpty(c.in...); got != c.want {
			t.Errorf("firstNonEmpty(%q) = %q; atteso %q", c.in, got, c.want)
		}
	}
}

func TestIsUnique(t *testing.T) {
	if !isUnique(&pgconn.PgError{Code: "23505"}) {
		t.Error("23505 è una violazione di unicità")
	}
	if !isUnique(fmt.Errorf("salvataggio: %w", &pgconn.PgError{Code: "23505"})) {
		t.Error("l'errore incapsulato deve essere riconosciuto")
	}
	if isUnique(&pgconn.PgError{Code: "23503"}) || isUnique(errors.New("altro")) || isUnique(nil) {
		t.Error("gli altri errori non sono violazioni di unicità")
	}
}

func TestPeriodClosedErr(t *testing.T) {
	ve := validationOf(t, periodClosedErr("2026-03"))
	if ve.Code != "validation.finance.cost_period_closed" || ve.Field != "entry_date" || ve.Params["period"] != "2026-03" {
		t.Errorf("errore inatteso: %+v", ve)
	}
}
