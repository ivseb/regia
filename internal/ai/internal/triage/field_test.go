package triage

import (
	"reflect"
	"testing"

	"regia/internal/engine"
)

func TestFieldKeepsOnlyValuesTheFormAccepts(t *testing.T) {
	one := Field{Options: []engine.OptionView{{ID: "h", Name: "Alta"}, {ID: "l", Name: "Bassa"}}}
	many := one
	many.Multi = true
	for _, c := range []struct {
		f    Field
		raw  any
		want any
	}{
		{one, " alta ", "h"},
		{one, "Media", nil},
		{many, []any{"Alta", "h", "Bassa"}, []string{"h", "l"}},
		{Field{Kind: Date}, "2027-06-30", "2027-06-30"},
		{Field{Kind: Date}, "entro giugno", nil},
		{Field{Kind: Money}, 120000.0, int64(12_000_000)},
		{Field{Kind: Money}, "120000", int64(12_000_000)},
		{Field{Kind: Money}, "NaN", nil},
		{Field{Kind: Money}, -3.0, nil},
		{Field{Kind: Money}, "circa 100 mila", nil},
	} {
		if got, _ := c.f.Value(c.raw); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: got %v, want %v", c.raw, got, c.want)
		}
	}
}
