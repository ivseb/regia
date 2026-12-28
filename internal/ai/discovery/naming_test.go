package discovery

import (
	"errors"
	"testing"
)

func TestCleanName(t *testing.T) {
	got, err := cleanName(" «App  per i clienti.» ", "Non richiesto", false)
	if err != nil || got != (Naming{Title: "App per i clienti"}) {
		t.Fatal(got, err)
	}
	got, err = cleanName("App", " I clienti chiamano. ", true)
	if err != nil || got != (Naming{Title: "App", Goal: "I clienti chiamano."}) {
		t.Fatal(got, err)
	}
	// Senza il problema la proposta è a metà: si ritenta invece di lasciarlo vuoto.
	if _, err = cleanName("App", " ", true); !errors.Is(err, ErrAnswer) {
		t.Fatal(err)
	}
	if _, err = cleanName("«»", "Problema", true); !errors.Is(err, ErrAnswer) {
		t.Fatal(err)
	}
}
