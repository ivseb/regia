package process

import (
	"testing"

	"regia/internal/engine/element"
)

func TestInt32ListRifiutaFuoriIntervallo(t *testing.T) {
	if _, err := int32List([]int{1, 4294967297}); err == nil {
		t.Fatal("4294967297 non entra in un intero a 32 bit: serve un errore")
	}
	got, err := int32List([]int{1, 2})
	if err != nil || len(got) != 2 || got[1] != 2 {
		t.Fatalf("elenco valido: %v (%v)", got, err)
	}
}

func TestOptionalInt32RifiutaFuoriIntervallo(t *testing.T) {
	big := 4294967297
	if _, err := element.OptionalInt32(&big); err == nil {
		t.Fatal("serve un errore per un valore fuori intervallo")
	}
	if v, err := element.OptionalInt32(nil); v != nil || err != nil {
		t.Fatal("assente resta NULL")
	}
}
