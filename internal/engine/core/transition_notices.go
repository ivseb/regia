package core

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Avvisi dei moduli su un passaggio.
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
	// Confirm: il tipo di passaggio importante (ConfirmStart = avvia il lavoro; vedi go_back.go).
	Confirm string
	// Conditions: le condizioni dei controlli che il processo mette già su questo passaggio, perché un modulo non ripeta ciò che
	// dice un controllo.
	Conditions []string
}

// StepOf descrive ai moduli un passaggio del processo.
func StepOf(w *Workflow, from, to State, tr Transition, confirm string) TransitionStep {
	step := TransitionStep{From: from, To: to, Label: tr.Label, Confirm: confirm}
	for _, key := range tr.Gates {
		if g, ok := w.Gate(key); ok && g.Condition != "" {
			step.Conditions = append(step.Conditions, g.Condition)
		}
	}
	return step
}

// Checks dice se un controllo del passaggio guarda già quel dato.
func (s TransitionStep) Checks(fact string) bool {
	return slices.ContainsFunc(s.Conditions, func(c string) bool { return strings.Contains(c, fact) })
}

// TransitionWarningFunc restituisce gli avvisi del modulo per il passaggio dell'elemento (nessuno =
// niente da dire).
type TransitionWarningFunc func(ctx context.Context, tx pgx.Tx, el *Element, step TransitionStep) ([]TransitionWarning, error)
