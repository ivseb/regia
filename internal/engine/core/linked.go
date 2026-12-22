package core

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Elementi collegati nelle regole dei processi. Due tipi di elemento che i moduli tengono
// collegati (per ora la richiesta e il suo progetto, tabella project_requests) possono avere nel
// processo regole che reagiscono a ciò che succede all'altro:
//
//	linked:enter:<fase>                      un elemento collegato entra nella fase (per nome)
//	linked:enter:meaning:<key>        ... in una fase con quel significato (esecuzione, chiusura…)
//	linked:enter:category:<category>       ... in una fase di quella categoria (done, cancelled…)
//
// e un'azione, set_linked_phase, che porta gli elementi collegati in una fase. Il motore non sa
// quali tipi sono collegati né come: lo dicono i moduli con LinkedElements.
//
// Nessun ciclo: una regola scattata da un evento «linked:» non fa scattare a sua volta altri
// eventi «linked:» (nemmeno attraverso i passaggi che le sue azioni provocano), e il limite di
// profondità della catena delle regole (automation.go) vale come per ogni altra regola.

// LinkedFunc dà gli id degli elementi collegati a un elemento.
type LinkedFunc func(ctx context.Context, tx pgx.Tx, el *Element) ([]string, error)

// --- Azione: porta gli elementi collegati in una fase ---

// ActionSetLinkedPhase porta gli elementi collegati in una fase.
const ActionSetLinkedPhase = "set_linked_phase"
