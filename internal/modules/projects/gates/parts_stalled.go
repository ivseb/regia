package gates

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/suppliersql"
)

// Parti ferme a un cancello di fase (giro demand → progetto).
//
// Un work package non parte finché il cancello di una fase precedente non è approvato (start_gate.go):
// «Avvia» lo dice a chi segue la parte. Chi coordina, sulla pagina del progetto, leggeva solo «cancello da
// chiedere» e non capiva che era quello a tenere ferme le parti. HeldParts lo dice per il progetto intero:
// quante parti non ancora avviate aspettano il cancello, di quale fase, e se chi guarda può chiederlo.

// HeldParts sono le parti del progetto ferme al cancello di una fase.
type HeldParts struct {
	// Phase: la fase del cancello; Status: open (da chiedere), pending (in approvazione), rejected (respinto).
	Phase  string `json:"phase"`
	Status string `json:"status"`
	// Held: work package non ancora avviati che il cancello ferma; Accepted: quanti di questi l'area ha già accettato.
	Held     int `json:"held"`
	Accepted int `json:"accepted"`
	// Running: il progetto è in esecuzione (prima, a fermare le parti è l'avvio del progetto, non il cancello).
	Running bool `json:"running"`
	// CanAsk: chi guarda pianifica il progetto, quindi può chiedere l'approvazione del cancello.
	CanAsk bool `json:"can_ask"`
	// Automatic: il cancello non chiede firme e si apre da solo: non c'è niente da chiedere.
	Automatic bool `json:"automatic,omitempty"`

	phaseID, gateContext string
}

// HeldParts conta le parti del progetto ferme a un cancello di fase non approvato. Senza parti ferme
// restituisce Held = 0 (e nessuna fase).
func (s *Service) HeldParts(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*HeldParts, error) {
	el, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	out, err := s.GateHold(ctx, tx, el.ID, el.StateCategory)
	if err != nil {
		return nil, err
	}
	if out.Held > 0 {
		if out.CanAsk, err = core.CanPlan(ctx, tx, actor, el.ID); err != nil {
			return nil, err
		}
		if out.Status != "pending" {
			if out.Automatic, err = s.automaticGate(ctx, tx, el, out.phaseID, out.gateContext); err != nil {
				return nil, err
			}
			out.CanAsk = out.CanAsk && !out.Automatic
		}
	}
	return out, nil
}

// GateHold usa la prima fase con approvazione ancora mancante, come closedGateOf.
// Le parti della stessa versione e nello stesso stato condividono il significato:
// una sola lettura per gruppo anche quando il piano contiene centinaia di parti.
func (s *Service) GateHold(ctx context.Context, tx pgx.Tx, projectID, category string) (*HeldParts, error) {
	out := &HeldParts{Running: category == "in_progress"}
	groups, err := suppliersql.New(tx).HeldParts(ctx, &projectID)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		meaning, _, err := s.Eng.MeaningOfElement(ctx, tx, g.ID)
		if err != nil {
			return nil, err
		}
		if meaning == engine.MeaningAccepted {
			out.Accepted += int(g.Count)
		} else if g.Category == "in_progress" {
			continue
		}
		out.Held += int(g.Count)
		out.Phase, out.Status = g.Name, g.GateStatus
		out.phaseID, out.gateContext = g.PhaseID, g.GateContext
		if out.Status != "pending" && out.Status != "rejected" {
			out.Status = "open"
		}
	}
	return out, nil
}
