package projects

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Parti ferme a un cancello di fase (giro demand → progetto).
//
// Un work package non parte finché il cancello di una fase precedente non è approvato (cancello_avvio.go):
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
}

// HeldParts conta le parti del progetto ferme a un cancello di fase non approvato. Senza parti ferme
// restituisce Held = 0 (e nessuna fase).
func (s *Service) HeldParts(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*HeldParts, error) {
	el, err := s.project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	out := &HeldParts{Running: el.StateCategory == "in_progress"}
	// Le parti non ancora avviate: né concluse né annullate, e non in corso. La parte accettata dall'area è presa in
	// carico ma non avviata (cancello_avvio.go), anche dove la sua fase conta tra quelle in corso.
	rows, err := tx.Query(ctx, `select w.element_id::text, coalesce(o.category, '') from ext_work_package w
		join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
		  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where w.project_id = $1 and coalesce(o.category, '') not in ('done', 'cancelled')
		order by e.number`, el.ID)
	if err != nil {
		return nil, err
	}
	type part struct{ id, category string }
	parts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (part, error) {
		var p part
		err := r.Scan(&p.id, &p.category)
		return p, err
	})
	if err != nil {
		return nil, err
	}
	for _, p := range parts {
		meaning, _, err := s.eng.MeaningOfElement(ctx, tx, p.id)
		if err != nil {
			return nil, err
		}
		accepted := meaning == engine.MeaningAccettata
		if p.category == "in_progress" && !accepted {
			continue
		}
		g, err := closedGateOf(ctx, tx, p.id)
		if err != nil {
			return nil, err
		}
		if g == nil {
			continue
		}
		// Il cancello che ferma è il primo non approvato del piano: lo stesso per tutte le parti che vengono dopo.
		if out.Held == 0 {
			out.Phase, out.Status = g.Phase, g.Status
			if out.Status != "pending" && out.Status != "rejected" {
				out.Status = "open"
			}
		}
		out.Held++
		if accepted {
			out.Accepted++
		}
	}
	if out.Held > 0 {
		if out.CanAsk, err = canPlan(ctx, tx, actor, el.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}
