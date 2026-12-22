package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/planning"
	"regia/internal/modules/projects"
	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
)

func (s *Server) projectPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Plan, error) {
		return s.Projects.GetPlan(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// projectOverview è la Panoramica del PM: i numeri del progetto con il suo piano.
func (s *Server) projectOverview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		n, plan, err := s.Projects.Numbers(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		canRisks, err := risk.CanLinkToProject(r.Context(), tx, shared.ActorOf(r, p), &engine.Element{ID: plan.Project.ID, TypeKey: projects.TypeProject})
		if err != nil {
			return nil, err
		}
		return overviewOut{Numbers: n, Project: plan.Project, Phases: plan.Phases, CanEdit: plan.CanEdit, CanLinkRisks: canRisks}, nil
	})
}

func (s *Server) projectAutoPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in autoPlanInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ch, err := s.Projects.AutoPlan(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Replan, in.From)
		return scheduleOut{Changes: ch}, err
	})
}

func (s *Server) createPlanItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ItemInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.CreateItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) planItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.ItemView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) updatePlanItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ItemPatch
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.UpdateItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) deletePlanItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Projects.DeleteItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) schedulePlanItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in scheduleInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	cascade := in.Cascade == nil || *in.Cascade
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ch, err := s.Projects.Schedule(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Start, in.End, cascade)
		if ch == nil {
			ch = []planning.Change{}
		}
		return scheduleOut{Changes: ch}, err
	})
}

func (s *Server) planItemDeps(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in dependenciesInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.SetDependencies(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Deps)
	})
}

func (s *Server) planItemProgress(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.ProgressHistory(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return itemList(items), err
	})
}

func (s *Server) recordPlanProgress(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ProgressInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.RecordProgress(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// planItemEpic crea l'epic del work package agile sulla board del team (create_epic).
func (s *Server) planItemEpic(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Projects.Epic(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) createPhase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PhaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.Phase, error) {
		return s.Projects.CreatePhase(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) updatePhase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PhaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Phase, error) {
		return s.Projects.UpdatePhase(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) deletePhase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Projects.DeletePhase(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) phaseWaiver(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PhaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Phase, error) {
		return s.Projects.RequestWaiver(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}
