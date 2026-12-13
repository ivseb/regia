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
	out, err := s.gateHold(ctx, tx, el.ID, el.StateCategory)
	if err != nil {
		return nil, err
	}
	if out.Held > 0 {
		if out.CanAsk, err = canPlan(ctx, tx, actor, el.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// gateHold usa la prima fase con approvazione ancora mancante, come closedGateOf.
// Le parti della stessa versione e nello stesso stato condividono il significato:
// una sola lettura per gruppo anche quando il piano contiene centinaia di parti.
func (s *Service) gateHold(ctx context.Context, tx pgx.Tx, projectID, category string) (*HeldParts, error) {
	out := &HeldParts{Running: category == "in_progress"}
	rows, err := tx.Query(ctx, `with first_gate as (
		select tenant_id, project_id, ordinal, name, gate_status from plan_phases
		where project_id=$1 and gate_enabled and gate_status <> 'approved' order by ordinal limit 1
	)
	select min(e.id::text),coalesce(o.category,''),g.name,g.gate_status,count(*)
	from first_gate g
	join plan_phases ph on ph.tenant_id=g.tenant_id and ph.project_id=g.project_id and ph.ordinal>g.ordinal
	join ext_work_package w on w.tenant_id=ph.tenant_id and w.phase_id=ph.id and w.project_id=ph.project_id
	join elements e on e.tenant_id=w.tenant_id and e.id=w.element_id and e.deleted_at is null
		and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	left join options o on o.tenant_id=e.tenant_id and o.id=e.state_id
	where coalesce(o.category,'') not in ('done','cancelled')
	group by e.process_version_id,e.state_id,o.category,g.name,g.gate_status`, projectID)
	if err != nil {
		return nil, err
	}
	type group struct {
		ID, Category, Phase, Status string
		Count                       int
	}
	groups, err := pgx.CollectRows(rows, pgx.RowToStructByPos[group])
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		meaning, _, err := s.eng.MeaningOfElement(ctx, tx, g.ID)
		if err != nil {
			return nil, err
		}
		if meaning == engine.MeaningAccettata {
			out.Accepted += g.Count
		} else if g.Category == "in_progress" {
			continue
		}
		out.Held += g.Count
		out.Phase, out.Status = g.Phase, g.Status
		if out.Status != "pending" && out.Status != "rejected" {
			out.Status = "open"
		}
	}
	return out, nil
}
