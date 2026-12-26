package discovery

import (
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
)

// askAllReadings mette in coda in una volta le fonti comuni con un testo che nessuno ha ancora fatto leggere, o la
// cui lettura non è riuscita o è di una versione precedente.
func askAllReadings(tx pgx.Tx, e *discoveryEnv, id string) (bool, error) {
	asked, err := queueReadings(tx, e, id)
	if err == nil && !asked {
		err = engine.InvalidValue("source", "Non c’è ancora un testo da leggere.")
	}
	return asked, err
}

// queueReadings mette in coda le fonti comuni mai lette o cambiate dopo la lettura; false se non ce n'erano.
func queueReadings(tx pgx.Tx, e *discoveryEnv, id string) (bool, error) {
	readings, err := dsc.Readings(e.ctx, tx, id)
	if err != nil {
		return false, err
	}
	read := map[string]int{}
	for _, r := range readings {
		if r.State != "failed" {
			read[r.SourceID] = r.Version
		}
	}
	sources, err := dsc.SourcesForAssistant(e.ctx, tx, id, false)
	if err != nil {
		return false, err
	}
	asked := false
	for _, s := range sources {
		if s.Kind == "code" || strings.TrimSpace(s.Body) == "" || read[s.ID] >= s.Version {
			continue
		}
		ok, err := dsc.AskReading(e.ctx, tx, id, s.ID, s.Version)
		if err != nil {
			return false, err
		}
		asked = asked || ok
	}
	return asked, nil
}

// decideAll conferma in una volta fatti, opinioni, idee e piste ancora aperti di una fonte, ognuno sull'argomento
// proposto. Le domande restano da scegliere una per una: ognuna diventerebbe un argomento nuovo.
func decideAll(tx pgx.Tx, e *discoveryEnv, id, source string) (bool, error) {
	if !engine.IsUUID(source) {
		return false, engine.ErrNotFound
	}
	list, err := dsc.Suggestions(e.ctx, tx, id, source, true)
	if err != nil {
		return false, err
	}
	kept := false
	for _, g := range list {
		if g.Kind == "question" || g.TopicID == "" && g.NewTopic == "" {
			continue
		}
		v := dsc.Verdict{ID: g.ID, Rev: g.Rev, State: "accepted", Text: g.Text, TopicID: g.TopicID}
		if g.TopicID == "" {
			v.NewTopic = g.NewTopic
		}
		if _, err := decide(tx, e, id, v); err != nil {
			return false, err
		}
		kept = true
	}
	if !kept {
		return false, engine.ErrConflict
	}
	return true, nil
}
