package reviews

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/reviews/internal/reviewsql"
)

// Un tipo che nessuno decide ha bisogno di un questionario che calcoli un suo esito. Se il modello non ci riesce la
// configurazione si salva lo stesso, perché modello e tipo si cambiano uno alla volta: si dice soltanto che cosa manca,
// e intanto le valutazioni vanno al team.
const (
	gapUnpublished = "unpublished"     // il modello non ha una versione pubblicata
	gapNoScore     = "no_score"        // nessuna soglia, o nessuna domanda che dà punti
	gapOutcome     = "unknown_outcome" // una soglia porta a un esito che il tipo non ha
	gapLowScores   = "low_scores"      // sotto la soglia più bassa non c'è nessun esito
	gapDirectives  = "directives"      // il modello propone prescrizioni, e il tipo non ha un solo esito «con prescrizioni»
)

// answersGap dice il primo motivo per cui il modello non sempre porta a un esito del tipo; vuoto se ci porta.
func answersGap(def *Definition, outcomes []Outcome) string {
	if def == nil {
		return gapUnpublished
	}
	if def.Scoring == nil || len(def.Scoring.Thresholds) == 0 || !slices.ContainsFunc(def.Sections, Section.scores) {
		return gapNoScore
	}
	lowest := 100.0
	for _, t := range def.Scoring.Thresholds {
		if !slices.ContainsFunc(outcomes, func(o Outcome) bool { return o.Key == t.Outcome }) {
			return gapOutcome
		}
		lowest = min(lowest, t.Min)
	}
	if lowest > 0 {
		return gapLowScores
	}
	proposes := slices.ContainsFunc(def.Derivations, func(x Derivation) bool { return x.Kind == "" || x.Kind == "prescription" })
	if proposes && len(conditionalOutcomes(outcomes)) != 1 {
		return gapDirectives
	}
	return ""
}

// scores dice se almeno una domanda della sezione conta nel punteggio.
func (s Section) scores() bool {
	return slices.ContainsFunc(s.Questions, func(q Question) bool {
		_, top := q.points(nil)
		return top > 0 && (q.Weight == nil || *q.Weight > 0)
	})
}

// fillAnswersGap controlla il modello dei tipi che nessuno decide.
func fillAnswersGap(ctx context.Context, tx pgx.Tx, types []ReviewType) error {
	for i := range types {
		t := &types[i]
		if t.Deciders != DecidersAnswers || t.Archived {
			continue
		}
		var def *Definition
		if t.TemplateIDCu != nil {
			var err error
			if def, _, err = loadTemplateVersion(ctx, tx, *t.TemplateIDCu); err != nil {
				return err
			}
		}
		t.AnswersGap = answersGap(def, t.Outcomes)
	}
	return nil
}

var gapProblems = map[string]string{
	gapNoScore:    "nessuna domanda con punti e soglie",
	gapOutcome:    "una soglia porta a un esito che il tipo non ha",
	gapLowScores:  "sotto la soglia più bassa non c'è nessun esito",
	gapDirectives: "le risposte possono proporre prescrizioni, e il tipo non ha un solo esito «con prescrizioni»",
}

// answersProblems avvisa chi modifica un modello che un tipo lo usa per chiudere da sole le sue valutazioni.
func answersProblems(ctx context.Context, tx pgx.Tx, key string, d *Definition) ([]Problem, error) {
	types, err := reviewsql.New(tx).AnswersTypesOfTemplate(ctx, key)
	if err != nil {
		return nil, err
	}
	var ps []Problem
	for _, t := range types {
		var outcomes []Outcome
		if err := json.Unmarshal(t.Outcomes, &outcomes); err != nil {
			return nil, err
		}
		if gap := answersGap(d, outcomes); gap != "" {
			ps = append(ps, Problem{"warning", "scoring", "«" + t.Name + "» si chiude con l'esito calcolato dalle risposte, ma non sempre ce n'è uno: " +
				gapProblems[gap] + ". In quei casi la esamina il team"})
		}
	}
	return ps, nil
}
