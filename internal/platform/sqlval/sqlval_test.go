package sqlval

import (
	"math"
	"testing"
)

func TestSqlval(t *testing.T) {
	if Nullable("") != nil || Nullable(" ") != " " {
		t.Error("Nullable")
	}
	if NullableTrim("  ") != nil || NullableTrim(" a ") != " a " {
		t.Error("NullableTrim")
	}
	s := "x"
	if Deref(nil) != "" || Deref(&s) != "x" {
		t.Error("Deref")
	}
}

func TestIntRejectsOutOfRange(t *testing.T) {
	if v, err := Int32(math.MaxInt32); err != nil || v != math.MaxInt32 {
		t.Fatalf("Int32 al limite: %d %v", v, err)
	}
	if v, err := Int32(math.MinInt32); err != nil || v != math.MinInt32 {
		t.Fatalf("Int32 al limite inferiore: %d %v", v, err)
	}
	// 4294967297 con una conversione diretta diventerebbe 1.
	for _, v := range []int{math.MaxInt32 + 1, math.MinInt32 - 1, 4294967297} {
		if _, err := Int32(v); err == nil {
			t.Fatalf("Int32(%d) deve dare errore", v)
		}
	}
	if v, err := Int16(math.MaxInt16); err != nil || v != math.MaxInt16 {
		t.Fatalf("Int16 al limite: %d %v", v, err)
	}
	for _, v := range []int{math.MaxInt16 + 1, math.MinInt16 - 1, 65537} {
		if _, err := Int16(v); err == nil {
			t.Fatalf("Int16(%d) deve dare errore", v)
		}
	}
}
