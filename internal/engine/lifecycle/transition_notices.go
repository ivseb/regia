package lifecycle

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/facts"
)

// OnTransitionWarning registra gli avvisi di un modulo sui passaggi.
func (s *Service) OnTransitionWarning(fn core.TransitionWarningFunc) {
	s.Hooks.Warnings = append(s.Hooks.Warnings, fn)
}

// transitionWarnings raccoglie gli avvisi dei moduli per il passaggio.
func (s *Service) transitionWarnings(ctx context.Context, tx pgx.Tx, el *core.Element, step core.TransitionStep) ([]core.TransitionWarning, error) {
	var out []core.TransitionWarning
	for _, fn := range s.Hooks.Warnings {
		ws, err := fn(ctx, tx, el, step)
		if err != nil {
			return nil, err
		}
		out = append(out, ws...)
	}
	return out, nil
}

// warningGates porta gli avvisi tra i controlli del passaggio, come controlli di conferma; i blocchi
// come controlli non superati.
func warningGates(ws []core.TransitionWarning) []facts.GateResult {
	out := make([]facts.GateResult, 0, len(ws))
	for _, w := range ws {
		if w.Block {
			out = append(out, facts.GateResult{Key: w.Key, Name: w.Name, Passed: false, Message: w.Message, Remedy: w.Remedy})
			continue
		}
		out = append(out, facts.GateResult{Key: w.Key, Name: w.Name, Passed: true, Warning: true, Message: w.Message, Remedy: w.Remedy})
	}
	return out
}

// splitBlocks separa gli avvisi veri dai blocchi.
func splitBlocks(ws []core.TransitionWarning) (warnings, blocks []core.TransitionWarning) {
	for _, w := range ws {
		if w.Block {
			blocks = append(blocks, w)
		} else {
			warnings = append(warnings, w)
		}
	}
	return warnings, blocks
}

// warningsNeedReason dice se almeno un avviso chiede la motivazione.
func warningsNeedReason(ws []core.TransitionWarning) bool {
	for _, w := range ws {
		if w.NeedsReason {
			return true
		}
	}
	return false
}

// warningMessages elenca i testi degli avvisi (per la storia).
func warningMessages(ws []core.TransitionWarning) []string {
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.Message)
	}
	return out
}
