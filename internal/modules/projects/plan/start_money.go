package plan

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/platform/i18n"
)

// Quando un progetto parte si dice se i soldi bastano: il piano costa più del budget, mancano stime, il piano è vuoto. È un
// avviso e non ferma: il blocco è una scelta del processo, e dove c'è già un controllo sul costo del piano qui non si ripete.

func init() {
	i18n.Register(map[string]i18n.Msg{
		"projects.start_money.name": {It: "I soldi del progetto", En: "Project money"},
		"projects.start_money.over": {It: "Il piano costa più del budget approvato.", En: "The plan costs more than the approved budget."},
		"projects.start_money.missing": {
			OneIt: "Manca la stima di una parte: il costo vero può essere più alto.",
			It:    "Mancano le stime di {count} parti: il costo vero può essere più alto.",
			OneEn: "One part has no estimate: the real cost may be higher.",
			En:    "{count} parts have no estimate: the real cost may be higher.",
		},
		"projects.start_money.empty": {It: "Il piano è vuoto: non si può dire quanto costa il lavoro.", En: "The plan is empty: nobody can tell how much the work costs."},
	})
}

// startsWork dice se il passaggio porta il progetto a lavorare. Conta il significato della fase, non il nome; se il processo non
// lo dichiara vale il primo ingresso in una fase in corso. Riprendere un progetto sospeso non è un avvio.
func startsWork(step engine.TransitionStep) bool {
	switch {
	case step.To.OffPath, step.To.Category != "in_progress", step.From.OffPath, step.From.Meaning == engine.MeaningExecution:
		return false
	case step.Confirm == engine.ConfirmStart, step.To.Meaning == engine.MeaningExecution:
		return true
	}
	return step.To.Meaning == "" && step.From.Category == "todo"
}

// StartMoney avvisa chi fa partire il progetto se i soldi possono non bastare. Il testo non porta importi: resta nella storia
// del passaggio, che legge anche chi non vede il budget; le cifre stanno nella Panoramica.
func (s *Service) StartMoney(ctx context.Context, tx pgx.Tx, el *engine.Element, step engine.TransitionStep) ([]engine.TransitionWarning, error) {
	if el.TypeKey != core.TypeProject || !startsWork(step) || step.Checks("planned_cost") {
		return nil, nil
	}
	m, err := MoneyOf(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	var out []engine.TransitionWarning
	lang := i18n.Lang(ctx)
	note := func(key string, p i18n.P) {
		out = append(out, engine.TransitionWarning{Key: "start_money_" + key, Name: i18n.T(lang, "projects.start_money.name"),
			Message: i18n.T(lang, "projects.start_money."+key, p), Remedy: &engine.Remedy{Kind: "tab", Target: "plan"}})
	}
	if m.Empty {
		note("empty", nil)
	}
	if m.OverCents() > 0 {
		note("over", nil)
	}
	// Senza un budget da confrontare una stima che manca non dice niente a chi avvia.
	if m.MissingEstimates > 0 && m.ApprovedCents != nil {
		note("missing", i18n.P{"count": m.MissingEstimates})
	}
	return out, nil
}
