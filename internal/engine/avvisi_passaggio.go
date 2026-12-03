package engine

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Avvisi dei moduli su un passaggio (rifiniture dopo la quarta ondata).
//
// Un modulo può avvisare prima di un passaggio senza bloccarlo, con dati che il processo non vede: per
// esempio il modulo dei progetti, all'avvio dell'esecuzione, se la richiesta è stata approvata con
// condizioni non ancora soddisfatte. L'avviso compare tra i controlli del passaggio come controllo di
// conferma (GateResult.Warning): l'interfaccia chiede «procedi comunque?» e dice cosa manca. Con
// NeedsReason il passaggio chiede anche la motivazione (TransitionView.CommentRequired) e il motore la
// pretende; la motivazione resta nella storia (commento del passaggio) e nel registro, con gli avvisi.
//
// Gli avvisi valgono per le persone: i passaggi di sistema e quelli delle regole del processo non li
// valutano (non c'è nessuno a cui chiedere conferma).

// TransitionWarning è un avviso di un modulo su un passaggio.
type TransitionWarning struct {
	Key     string
	Name    string
	Message string
	Remedy  *Remedy
	// NeedsReason: si procede solo scrivendo perché.
	NeedsReason bool
	// Block: non è un avviso ma un blocco. Il passaggio non si fa, come con un controllo del processo
	// non superato: compare già bloccato prima del clic, con il motivo e il rimedio (per esempio il
	// cancello di una fase precedente ancora da approvare).
	Block bool
}

// TransitionStep è il passaggio su cui un modulo può avvisare.
type TransitionStep struct {
	From, To State
	Label    string
	// Confirm: il tipo di passaggio importante (ConfirmStart = avvia il lavoro; vedi indietro.go).
	Confirm string
}

// TransitionWarningFunc restituisce gli avvisi del modulo per il passaggio dell'elemento (nessuno =
// niente da dire).
type TransitionWarningFunc func(ctx context.Context, tx pgx.Tx, el *Element, step TransitionStep) ([]TransitionWarning, error)

// OnTransitionWarning registra gli avvisi di un modulo sui passaggi.
func (s *Service) OnTransitionWarning(fn TransitionWarningFunc) {
	s.hooks.Warnings = append(s.hooks.Warnings, fn)
}

// transitionWarnings raccoglie gli avvisi dei moduli per il passaggio.
func (s *Service) transitionWarnings(ctx context.Context, tx pgx.Tx, el *Element, step TransitionStep) ([]TransitionWarning, error) {
	var out []TransitionWarning
	for _, fn := range s.hooks.Warnings {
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
func warningGates(ws []TransitionWarning) []GateResult {
	out := make([]GateResult, 0, len(ws))
	for _, w := range ws {
		if w.Block {
			out = append(out, GateResult{Key: w.Key, Name: w.Name, Passed: false, Message: w.Message, Remedy: w.Remedy})
			continue
		}
		out = append(out, GateResult{Key: w.Key, Name: w.Name, Passed: true, Warning: true, Message: w.Message, Remedy: w.Remedy})
	}
	return out
}

// splitBlocks separa gli avvisi veri dai blocchi.
func splitBlocks(ws []TransitionWarning) (warnings, blocks []TransitionWarning) {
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
func warningsNeedReason(ws []TransitionWarning) bool {
	for _, w := range ws {
		if w.NeedsReason {
			return true
		}
	}
	return false
}

// warningMessages elenca i testi degli avvisi (per la storia).
func warningMessages(ws []TransitionWarning) []string {
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.Message)
	}
	return out
}
