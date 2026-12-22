package numbers

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/modules/projects/plan"
	"regia/internal/platform/sqlval"
)

// Summary è un progetto nell'elenco, con i numeri principali (gli stessi della Panoramica).
type Summary struct {
	GateHeld      bool          `json:"gate_held,omitempty"`
	Coordinators  string        `json:"coordinators,omitempty"`
	ID            string        `json:"id"`
	Key           string        `json:"key"`
	Title         string        `json:"title"`
	State         string        `json:"state"`
	StateCategory string        `json:"state_category"`
	Template      string        `json:"template"`
	PM            *string       `json:"project_manager"`
	Requests      int           `json:"requests"`
	Progress      float64       `json:"progress"`
	Signal        string        `json:"signal"`
	Start         *string       `json:"start"`
	End           *string       `json:"end"`
	WorkPackages  int           `json:"work_packages"`
	NextMilestone *core.ItemRef `json:"next_milestone"`
	Late          int           `json:"late"`
	// Cancelli di fase in approvazione: quanti e da quanti giorni aspetta il più vecchio.
	GatesWaiting    int `json:"gates_waiting,omitempty"`
	GateWaitingDays int `json:"gate_waiting_days,omitempty"`
	// Report: il semaforo dell'ultimo status report inviato (green, amber, red); lo scrive il responsabile.
	Report string `json:"report,omitempty"`
}

// List elenca i progetti aperti (o tutti), i più recenti prima.
func (s *Service) List(ctx context.Context, tx pgx.Tx, actor engine.Actor, includeClosed bool) ([]Summary, error) {
	return s.ListPage(ctx, tx, actor, includeClosed, "", 200, 0, "")
}

// ListPage filtra per area e ruolo prima di applicare i limiti della pagina.
func (s *Service) ListPage(ctx context.Context, tx pgx.Tx, actor engine.Actor, includeClosed bool, filter string, limit, offset int, area string) ([]Summary, error) {
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	scope, err := engine.ProgramItems(ctx, tx, actor, area)
	if err != nil {
		return nil, err
	}
	hidden, err := s.Eng.HiddenSpaces(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	if hidden == nil {
		hidden = []string{}
	}
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlans)
	if err != nil {
		return nil, err
	}
	ids, err := projectsql.New(tx).ListIDs(ctx, projectsql.ListIDsParams{
		Hidden: hidden, Scope: scope, FilterText: filter, Roles: roles, IncludeClosed: includeClosed,
		PageSize: int64(limit), PageOffset: int64(offset),
	})
	if err != nil {
		return nil, err
	}
	return s.projectSummaries(ctx, tx, actor, ids, roles)
}

func (s *Service) projectSummaries(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids, roles []string) ([]Summary, error) {
	out := make([]Summary, 0, len(ids))
	rd := s.Reader(actor)
	for _, id := range ids {
		el, err := s.Eng.Get(ctx, tx, actor, id)
		if err != nil {
			continue // non visibile all'attore
		}
		p, err := s.LoadPlan(ctx, tx, el)
		if err != nil {
			return nil, err
		}
		n, err := s.NumbersOf(ctx, tx, actor, p, false)
		if err != nil {
			return nil, err
		}
		// Nell'elenco serve solo il titolo della prossima milestone: si controlla quella, non tutto il piano.
		if nm := n.NextMilestone; nm != nil {
			ok, err := rd.Can(ctx, tx, nm.ID)
			if err != nil {
				return nil, err
			}
			if !ok {
				nm.Title, nm.Team, nm.Restricted = "", nil, true
			}
		}
		sm := Summary{ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, StateCategory: el.StateCategory,
			Template: p.Project.Template, Requests: len(p.Project.Requests), Progress: n.Progress, Signal: n.Signal, GateHeld: slices.Contains(n.Reasons, "waiting_gate"),
			Start: n.Start, End: n.End, WorkPackages: n.WorkPackages, NextMilestone: n.NextMilestone, Late: len(n.Late)}
		if sm.Start == nil {
			sm.Start, sm.End = p.Project.Start, p.Project.End
		}
		for _, ph := range p.Phases {
			if ph.GateEnabled && ph.GateStatus == "pending" {
				sm.GatesWaiting++
				if ph.GateSince != nil {
					sm.GateWaitingDays = max(sm.GateWaitingDays, int(time.Since(*ph.GateSince).Hours()/24))
				}
			}
		}
		// Chiuso o annullato: il semaforo, i ritardi e i cancelli in attesa non dicono più niente.
		if el.StateCategory == "done" || el.StateCategory == "cancelled" {
			sm.Signal, sm.Late, sm.GatesWaiting, sm.GateWaitingDays = "none", 0, 0, 0
		}
		// Si distingue il ruolo formale di PM dagli altri ruoli abilitati a pianificare.
		queries := projectsql.New(tx)
		leads, err := queries.ProjectLeads(ctx, projectsql.ProjectLeadsParams{ElementID: &el.ID, Roles: roles})
		if err != nil {
			return nil, err
		}
		if leads.HasManager {
			sm.PM = &leads.Manager
		}
		sm.Coordinators = leads.Coordinators
		sm.Report, _ = queries.LatestReport(ctx, el.ID)
		out = append(out, sm)
	}
	return out, nil
}

// ProjectOfRequest restituisce il progetto in cui è confluita la richiesta (nil se non c'è).
func (s *Service) ProjectOfRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestRef string) (*core.Ref, bool, error) {
	req, err := s.Eng.Get(ctx, tx, actor, requestRef)
	if err != nil {
		return nil, false, err
	}
	r, err := projectsql.New(tx).ProjectOfRequest(ctx, req.ID)
	if err == pgx.ErrNoRows {
		ok := false
		if req.TypeKey == core.RequestType {
			if ok, err = plan.RequestApproved(ctx, tx, req); err != nil {
				return nil, false, err
			}
		}
		return nil, ok, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &core.Ref{ID: r.PID, Key: sqlval.Deref(r.Ref), Title: r.Title}, true, nil
}
