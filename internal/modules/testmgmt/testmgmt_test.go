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

func TestHTMLText(t *testing.T) {
	for in, want := range map[string]string{
		"<html><body><p>Apri <b>la pagina</b></p><p>Poi&nbsp;conferma</p></body></html>": "Apri la pagina\nPoi conferma",
		"Riga uno<br>Riga due<br/>":         "Riga uno\nRiga due",
		"<ul><li>uno</li><li>due</li></ul>": "- uno\n- due",
		"&lt;tag&gt; &amp; &egrave;":        "<tag> & è",
		"":                                  "",
		"<div>   spazi    tanti   </div>\n\n\n\n<div>x</div>": "spazi tanti\n\nx",
	} {
		if got := htmlText(in); got != want {
			t.Errorf("%q: %q, atteso %q", in, got, want)
		}
	}
}

func TestParseJUnit(t *testing.T) {
	raw := `<testsuite name="S" timestamp="2026-11-28T10:00:00"><testcase classname="a.B" name="ok" time="1.6"/>
		<testcase name="senza classe"><error message="boom"/></testcase><testcase classname="a.B" name="salta"><skipped/></testcase>
		<testsuite name="annidata"><testcase classname="c.D" name="dentro"><failure>no</failure></testcase></testsuite></testsuite>`
	got, err := ParseJUnit([]byte(raw))
	if err != nil || len(got) != 4 {
		t.Fatalf("lettura: %v %v", got, err)
	}
	if got[0].Key != "a.B.ok" || got[0].Status != "passed" || got[0].Duration == nil || *got[0].Duration != 2 || got[0].At == nil {
		t.Errorf("primo: %+v", got[0])
	}
	if got[1].Key != "S.senza classe" || got[1].Status != "failed" || got[1].Message != "boom" {
		t.Errorf("errore: %+v", got[1])
	}
	if got[2].Status != "na" || got[3].Key != "c.D.dentro" || got[3].Status != "failed" || got[3].Suite != "annidata" {
		t.Errorf("saltato e annidato: %+v %+v", got[2], got[3])
	}
	for _, bad := range []string{"<html/>", "<testsuites></testsuites>", "non xml"} {
		if _, err := ParseJUnit([]byte(bad)); err == nil {
			t.Errorf("%q dovrebbe essere rifiutato", bad)
		}
	}
}
