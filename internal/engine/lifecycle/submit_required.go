package lifecycle

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/process"
)

// FactsRequiredOnSend dice quali fatti il processo in vigore del tipo chiede per uscire dalla fase iniziale
// (l'«invio»): quelli delle condizioni dei controlli del primo passaggio che non va verso una fase annullata.
// Il portale lo usa per dire subito che cosa manca, invece di far fallire l'invio. Un tipo senza processo non
// chiede niente.
func (s *Service) FactsRequiredOnSend(ctx context.Context, tx pgx.Tx, typeKey string) (map[string]bool, error) {
	out := map[string]bool{}
	t, err := core.LoadType(ctx, tx, typeKey)
	if err != nil || t.Workflow == nil {
		return out, err
	}
	w := t.Workflow
	if t.Process != nil && t.Process.VersionID != "" {
		if w, err = core.LoadVersion(ctx, tx, t.Process.VersionID); err != nil {
			return nil, err
		}
	}
	initial := w.Initial
	if initial == "" && len(w.Phases) > 0 {
		initial = w.Phases[0].Name
	}
	for _, tr := range w.Transitions {
		if tr.System || tr.CommentRequired || !containsFold(tr.From, initial) {
			continue
		}
		if ph, ok := process.FindPhase(w, tr.To); ok && ph.Category == "cancelled" {
			continue
		}
		for _, k := range tr.Gates {
			if g, ok := w.Gate(k); ok && !g.Warn {
				// «unit: presente»: il fatto è la parte prima dei due punti.
				if i := strings.Index(g.Condition, ":"); i > 0 && strings.HasSuffix(strings.TrimSpace(g.Condition), "presente") {
					out[strings.TrimSpace(g.Condition[:i])] = true
				}
			}
		}
		break
	}
	return out, nil
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}
