package reviews

import (
	"testing"
	"time"

	"regia/internal/engine"
)

// L'esito di una valutazione che nessuno decide: quello del punteggio, quello «con prescrizioni» se le risposte ne hanno
// proposte, oppure nessuno, e allora la esamina il team.
func TestPlanAnswersClose(t *testing.T) {
	best := map[string]any{"mfa": true, "cifratura": "totale", "maturita": 1.0, "controlli": map[string]any{"log": "si", "backup": "si"}}
	half := map[string]any{"mfa": true, "cifratura": "riposo", "maturita": 1.0, "controlli": map[string]any{"log": "si", "backup": "no"}}
	worst := map[string]any{"mfa": false, "extra": false, "cifratura": "nessuna", "maturita": 5.0, "controlli": map[string]any{"log": "no", "backup": "no"}}
	partial := map[string]any{"mfa": true, "cifratura": "totale", "maturita": 1.0}
	twoConditional := append(append([]Outcome{}, DefaultOutcomes...), Outcome{"deferred", "Rimandata con prescrizioni", "conditional"})
	plain := scoredDef()
	plain.Scoring = nil
	highOnly := scoredDef()
	highOnly.Scoring.Thresholds = highOnly.Scoring.Thresholds[2:]
	for name, c := range map[string]struct {
		def        *Definition
		answers    map[string]any
		outcomes   []Outcome
		directives int
		outcome    string
		why        string
	}{
		"favorable":                      {scoredDef(), best, DefaultOutcomes, 0, "favorable", ""},
		"favorable becomes conditional":  {scoredDef(), best, DefaultOutcomes, 2, "favorable_with_directives", ""},
		"two conditional outcomes":       {scoredDef(), best, twoConditional, 1, "", closeDirectives},
		"no conditional outcome":         {scoredDef(), best, DefaultOutcomes[:1], 1, "", closeDirectives},
		"conditional with directives":    {scoredDef(), half, DefaultOutcomes, 1, "favorable_with_directives", ""},
		"conditional without directives": {scoredDef(), half, DefaultOutcomes, 0, "", closeNoDirectives},
		"unfavorable":                    {scoredDef(), worst, DefaultOutcomes, 0, "unfavorable", ""},
		"unfavorable keeps directives":   {scoredDef(), worst, DefaultOutcomes, 3, "unfavorable", ""},
		"optional scored question empty": {scoredDef(), partial, DefaultOutcomes, 0, "", closeMissing},
		"nothing answered":               {scoredDef(), nil, DefaultOutcomes, 0, "", closeMissing},
		"template without scoring":       {plain, best, DefaultOutcomes, 0, "", closeNoScore},
		"below the lowest threshold":     {highOnly, half, DefaultOutcomes, 0, "", closeNoOutcome},
		"outcome missing from the type":  {scoredDef(), worst, DefaultOutcomes[:2], 0, "", closeNoOutcome},
		"conditional missing, no score":  {scoredDef(), half, DefaultOutcomes[:1], 0, "", closeNoOutcome},
	} {
		t.Run(name, func(t *testing.T) {
			p := planAnswersClose(c.def, Evaluate(c.def, engine.Facts{}, c.answers), c.outcomes, c.directives)
			got := ""
			if p.Outcome != nil {
				got = p.Outcome.Key
			}
			if got != c.outcome || p.Why != c.why {
				t.Fatalf("esito %q motivo %q, attesi %q e %q", got, p.Why, c.outcome, c.why)
			}
		})
	}
}

// Una domanda obbligatoria senza punti conta come le altre: senza risposta la valutazione non si chiude.
func TestPlanAnswersCloseWantsRequiredAnswers(t *testing.T) {
	d := scoredDef()
	d.Sections[0].Questions[4].Required = true // le note
	answers := map[string]any{"mfa": true, "cifratura": "totale", "maturita": 1.0, "controlli": map[string]any{"log": "si", "backup": "si"}}
	if p := planAnswersClose(d, Evaluate(d, engine.Facts{}, answers), DefaultOutcomes, 0); p.Why != closeMissing {
		t.Fatalf("manca una risposta obbligatoria: %+v", p)
	}
}

// Si chiude da sola solo al primo invio: una valutazione già stata al team resta al team.
func TestClosesByAnswersOnFirstSubmissionOnly(t *testing.T) {
	sent := time.Now()
	for name, c := range map[string]struct {
		r    reviewRow
		want bool
	}{
		"first submission":        {reviewRow{Deciders: DecidersAnswers, Stage: StageCompile}, true},
		"team decides":            {reviewRow{Deciders: DecidersTeam, Stage: StageCompile}, false},
		"already at the team":     {reviewRow{Deciders: DecidersAnswers, Stage: StageClarification, SubmittedAt: &sent}, false},
		"sent back to compile":    {reviewRow{Deciders: DecidersAnswers, Stage: StageCompile, SubmittedAt: &sent}, false},
		"team already working on": {reviewRow{Deciders: DecidersAnswers, Stage: StageExam, SubmittedAt: &sent}, false},
	} {
		if got := closesByAnswers(&c.r); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// La configurazione avvisa quando il modello non sempre porta a un esito del tipo.
func TestAnswersGap(t *testing.T) {
	plain := scoredDef()
	plain.Scoring = nil
	noPoints := &Definition{Sections: []Section{{Key: "a", Questions: []Question{{Key: "n", Type: QText}}}}, Scoring: scoredDef().Scoring}
	high := scoredDef()
	high.Scoring.Thresholds = high.Scoring.Thresholds[1:]
	proposing := scoredDef()
	proposing.Derivations = []Derivation{{Key: "p", When: "mfa: no", Text: "Accesso a due fattori"}}
	requirements := scoredDef()
	requirements.Derivations = []Derivation{{Key: "r", Kind: "requirement", When: "mfa: no", Text: "Accesso a due fattori"}}
	noConditional := []Outcome{{"favorable", "Sì", "positive"}, {"favorable_with_directives", "Sì, poi si vede", "positive"}, {"unfavorable", "No", "negative"}}
	for name, c := range map[string]struct {
		def      *Definition
		outcomes []Outcome
		want     string
	}{
		"complete":                      {scoredDef(), DefaultOutcomes, ""},
		"unpublished":                   {nil, DefaultOutcomes, gapUnpublished},
		"no thresholds":                 {plain, DefaultOutcomes, gapNoScore},
		"no question with points":       {noPoints, DefaultOutcomes, gapNoScore},
		"unknown outcome":               {scoredDef(), DefaultOutcomes[:2], gapOutcome},
		"low scores":                    {high, DefaultOutcomes, gapLowScores},
		"directives with one outcome":   {proposing, DefaultOutcomes, ""},
		"directives without an outcome": {proposing, noConditional, gapDirectives},
		"requirements need no outcome":  {requirements, noConditional, ""},
	} {
		if got := answersGap(c.def, c.outcomes); got != c.want {
			t.Errorf("%s: %q, atteso %q", name, got, c.want)
		}
	}
}
