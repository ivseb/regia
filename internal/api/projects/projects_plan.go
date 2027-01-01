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
	"regia/internal/platform/db"
)

// projectPlan restituisce il piano del progetto: fasi, voci e dipendenze.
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

// projectAutoPlan dà le date alle voci senza date, o a tutte con replan, rispettando le dipendenze, e restituisce le modifiche fatte.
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

// createPlanItem aggiunge una voce (work package, attività o milestone) al piano del progetto.
func (s *Server) createPlanItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ItemInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.CreateItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// planItem restituisce una voce del piano; risponde come per un elemento inesistente se l'elemento non è una voce di piano.
func (s *Server) planItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.ItemView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// updatePlanItem modifica una voce del piano con i soli campi presenti; i campi non indicati restano come sono. Serve poter pianificare.
func (s *Server) updatePlanItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ItemPatch
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.UpdateItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// removalAsked è la risposta quando togliere la voce aspetta una firma: la variazione che lo chiede.
type removalAsked struct {
	ChangeRequest string `json:"change_request"`
}

// deletePlanItem toglie la voce dal piano, con le sue attività (cancellazione logica). Se la voce è un impegno della
// baseline resta nel piano e la risposta dice quale variazione chiede di toglierla.
func (s *Server) deletePlanItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out removalAsked
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out.ChangeRequest, err = s.Projects.DeleteItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return err
	})
	switch {
	case err != nil:
		s.EngineError(w, r, err)
	case out.ChangeRequest == "":
		w.WriteHeader(http.StatusNoContent)
	default:
		shared.WriteJSON(w, http.StatusOK, out)
	}
}

// schedulePlanItem sposta o ridimensiona una voce del piano; per default (cascade) chi ne dipende slitta in avanti. Restituisce le modifiche alle date.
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

// planItemDeps sostituisce le dipendenze di una voce del piano con l'elenco indicato.
func (s *Server) planItemDeps(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in dependenciesInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.SetDependencies(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Deps)
	})
}

// planItemProgress elenca l'avanzamento dichiarato di una voce del piano, dal più recente.
func (s *Server) planItemProgress(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.ProgressHistory(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return itemList(items), err
	})
}

// recordPlanProgress registra l'avanzamento dichiarato di una voce del piano; sull'attività aggiorna anche la percentuale corrente. Un work package agile con epic prende l'avanzamento dagli epic.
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

// createPhase aggiunge una fase in fondo al piano del progetto, o nella posizione indicata.
func (s *Server) createPhase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PhaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.Phase, error) {
		return s.Projects.CreatePhase(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// updatePhase rinomina o sposta una fase, o ne accende e spegne il cancello. Spegnendo un cancello in approvazione, l'approvazione aperta si annulla.
func (s *Server) updatePhase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PhaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Phase, error) {
		return s.Projects.UpdatePhase(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// deletePhase toglie una fase: le sue voci restano nel piano, senza fase. Un'approvazione del cancello ancora aperta si annulla.
func (s *Server) deletePhase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Projects.DeletePhase(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// phaseWaiver chiede l'approvazione del cancello di una fase come deroga, cioè anche se non ha i requisiti. Serve un motivo con l'impatto, al massimo 500 caratteri.
func (s *Server) phaseWaiver(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PhaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Phase, error) {
		return s.Projects.RequestWaiver(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}
