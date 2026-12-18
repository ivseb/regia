package sqlval

import "testing"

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
