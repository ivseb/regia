package projects

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Il progetto visto dal portale (giro demand → progetto).
//
// Il referente di business segue la sua richiesta dal portale e non apre il progetto: non ne vedeva
// l'avanzamento. PortalProgress dà al portale ciò che la Panoramica già calcola (computeNumbers), in sola
// lettura e senza ciò che al business non serve: niente importi, niente voci del piano, nessun nome oltre a
// chi coordina. Chi può leggerlo lo decide il portale (la richiesta è sua, o la segue): qui non si guarda
// il permesso sul progetto, solo la riservatezza.

// PortalPhase è una fase del piano per il portale: quanto basta a dire «Requisiti, 1 di 7».
type PortalPhase struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Ordinal     int     `json:"ordinal"`
	GateEnabled bool    `json:"gate_enabled"`
	GateStatus  string  `json:"gate_status"`
	Progress    float64 `json:"progress"`
}

// PortalMilestone è la prossima milestone: titolo e data.
type PortalMilestone struct {
	Title string  `json:"title"`
	Date  *string `json:"date"`
}

// PortalCoordinator è chi coordina il progetto, con il suo ruolo.
type PortalCoordinator struct {
	Role string `json:"role"`
	Name string `json:"name"`
}

// PortalProgress è l'avanzamento del progetto nato da una richiesta.
type PortalProgress struct {
	ID            string `json:"-"`
	Key           string `json:"key"`
	Title         string `json:"title"`
	State         string `json:"state"`
	StateCategory string `json:"state_category"`
	// Phases: le fasi del piano (vuoto se il piano non ne ha); Planned: il piano ha almeno un work package.
	Phases        []PortalPhase       `json:"phases"`
	Planned       bool                `json:"planned"`
	Progress      float64             `json:"progress"`
	NextMilestone *PortalMilestone    `json:"next_milestone,omitempty"`
	Coordinators  []PortalCoordinator `json:"coordinators"`
}

// PortalProgress restituisce l'avanzamento del progetto in cui è confluita la richiesta; nil se non c'è
// un progetto (o è riservato a chi guarda).
func (s *Service) PortalProgress(ctx context.Context, tx pgx.Tx, requestID string) (*PortalProgress, error) {
	var projectID string
	err := tx.QueryRow(ctx, `select pr.project_id::text from project_requests pr
		join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null
		  and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
		where pr.request_id = $1 order by pr.created_at limit 1`, requestID).Scan(&projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	el, err := s.eng.Get(ctx, tx, engine.SystemReader, projectID)
	if errors.Is(err, engine.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p, err := s.loadPlan(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	n := computeNumbers(p, today())
	out := &PortalProgress{ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, StateCategory: el.StateCategory,
		Phases: make([]PortalPhase, 0, len(p.Phases)), Planned: n.WorkPackages > 0, Progress: n.Progress, Coordinators: []PortalCoordinator{}}
	for _, ph := range p.Phases {
		out.Phases = append(out.Phases, PortalPhase{ID: ph.ID, Name: ph.Name, Ordinal: ph.Ordinal, GateEnabled: ph.GateEnabled,
			GateStatus: ph.GateStatus, Progress: ph.Progress})
	}
	if m := n.NextMilestone; m != nil {
		out.NextMilestone = &PortalMilestone{Title: m.Title, Date: m.Date}
	}
	// Chi coordina: chi ha sul progetto un ruolo che lo pianifica (persone o gruppi).
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlans)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select r.name, coalesce(m.display_name, g.name, '') from stakeholders sh
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = any($2::text[])
		left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
		left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
		where sh.element_id = $1 and coalesce(m.display_name, g.name, '') <> ''
		order by array_position($2::text[], r.key), 2`, el.ID, roles)
	if err != nil {
		return nil, err
	}
	if out.Coordinators, err = pgx.CollectRows(rows, pgx.RowToStructByPos[PortalCoordinator]); err != nil {
		return nil, err
	}
	return out, nil
}
