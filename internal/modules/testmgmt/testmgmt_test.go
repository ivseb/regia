package testmgmt

import (
	"errors"
	"strings"
	"testing"

	"regia/internal/engine"
)

func TestCleanSteps(t *testing.T) {
	got, err := cleanSteps([]Step{{Action: " Apri ", Expected: " Si apre "}, {}, {Action: "Salva", Data: " x "}})
	if err != nil || len(got) != 2 || got[0].Action != "Apri" || got[0].Expected != "Si apre" || got[1].Data != "x" {
		t.Fatalf("passi puliti: %v %v", got, err)
	}
	var ve *engine.ValidationError
	if _, err := cleanSteps([]Step{{Expected: "senza azione"}}); !errors.As(err, &ve) || ve.Code != "validation.testing.step_action" {
		t.Fatalf("passo senza azione: %v", err)
	}
	if _, err := cleanSteps([]Step{{Action: strings.Repeat("a", maxStepText+1)}}); err == nil {
		t.Fatal("passo troppo lungo")
	}
	many := make([]Step, maxSteps+1)
	for i := range many {
		many[i].Action = "x"
	}
	if _, err := cleanSteps(many); !errors.As(err, &ve) || ve.Code != "validation.testing.too_many_steps" {
		t.Fatalf("troppi passi: %v", err)
	}
}

func TestStarterParses(t *testing.T) {
	for _, f := range starterFiles {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := engine.ParseBundle(raw); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
}
