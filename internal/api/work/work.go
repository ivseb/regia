package work

import (
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/finance"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) workRoutes(mux *http.ServeMux) {
	s.workBoardTeamRoutes(mux)
	s.manageableWorkRoutes(mux)
	mux.HandleFunc("GET /api/v1/work/spaces", shared.InTenant(shared.InternalOnly(s.workSpaces)))
	mux.HandleFunc("POST /api/v1/work/spaces", shared.InTenant(s.createWorkSpace))
	mux.HandleFunc("GET /api/v1/work/spaces/{key}/board", shared.InTenant(s.workBoard))
	mux.HandleFunc("PUT /api/v1/work/spaces/{key}/board/settings", shared.InTenant(s.workBoardSettings))
	mux.HandleFunc("POST /api/v1/work/spaces/{key}/board/move", shared.InTenant(s.workMove))
	mux.HandleFunc("POST /api/v1/work/spaces/{key}/items", shared.InTenant(s.workCreateItem))
	mux.HandleFunc("GET /api/v1/work/spaces/{key}/backlog", shared.InTenant(s.workBacklog))
	mux.HandleFunc("POST /api/v1/work/spaces/{key}/sprints", shared.InTenant(s.workCreateSprint))
	mux.HandleFunc("PATCH /api/v1/work/sprints/{ref}", shared.InTenant(s.workUpdateSprint))
	mux.HandleFunc("POST /api/v1/work/sprints/{ref}/start", shared.InTenant(s.workStartSprint))
	mux.HandleFunc("POST /api/v1/work/sprints/{ref}/close", shared.InTenant(s.workCloseSprint))
	mux.HandleFunc("POST /api/v1/work/sprints/{ref}/reopen", shared.InTenant(s.workReopenSprint))
	mux.HandleFunc("POST /api/v1/work/sprints/{ref}/cancel", shared.InTenant(s.workCancelSprint))
	mux.HandleFunc("GET /api/v1/work/sprints/{ref}/burndown", shared.InTenant(s.workBurndown))
	mux.HandleFunc("PUT /api/v1/work/elements/{ref}/rank", shared.InTenant(s.workRank))
	mux.HandleFunc("PUT /api/v1/work/elements/{ref}/assignee", shared.InTenant(s.workAssign))
	mux.HandleFunc("PUT /api/v1/work/elements/{ref}/sprint", shared.InTenant(s.workPlan))
	mux.HandleFunc("PUT /api/v1/work/elements/{ref}/parent", shared.InTenant(s.workSetParent))
	mux.HandleFunc("GET /api/v1/work/elements/{ref}/time", shared.InTenant(s.workTime))
	mux.HandleFunc("POST /api/v1/work/elements/{ref}/time", shared.InTenant(s.workLogTime))
	mux.HandleFunc("DELETE /api/v1/work/time/{id}", shared.InTenant(s.workDeleteTime))
	mux.HandleFunc("GET /api/v1/work/elements/{ref}/delivery", shared.InTenant(s.workDelivery))
	mux.HandleFunc("POST /api/v1/work/impacts/{ref}/epic", shared.InTenant(s.workCreateEpic))
	mux.HandleFunc("GET /api/v1/work/me", shared.InTenant(s.workMine))
}

func (s *Server) workSpaces(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (spacesResponse, error) {
		spaces, without, err := s.Work.Spaces(r.Context(), tx, shared.ActorOf(r, p))
		return spacesResponse{Items: spaces, TeamsWithoutSpace: without}, err
	})
}

func (s *Server) createWorkSpace(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in work.SpaceInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*work.TeamSpace, error) {
		return s.Work.CreateTeamSpace(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) workBoard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	var out *work.Board
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		bq := work.BoardQuery{Q: q.Get("q"), Sprint: q.Get("sprint"), Swimlane: q.Get("swimlane"), After: q.Get("after")}
		if v := q.Get("col"); v != "" {
			n, perr := strconv.Atoi(v)
			if perr != nil {
				return engine.InvalidValue("col", "colonna non valida")
			}
			bq.Col = &n
		}
		bq.Limit, _ = strconv.Atoi(q.Get("limit"))
		out, err = s.Work.GetBoard(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), bq)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSONCompressed(w, r, out)
}

func (s *Server) workBoardSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in work.BoardSettings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.BoardSettings, error) {
		return s.Work.SaveSettings(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
	})
}

func (s *Server) workMove(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in work.MoveInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.MoveResult, error) {
		return s.Work.Move(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
	})
}

func (s *Server) workCreateItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		work.ItemInput
		Plan string `json:"release_plan"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.Element, error) {
		el, err := s.Work.CreateItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.ItemInput)
		if err == nil && in.Plan != "" {
			if s.DevSecOps == nil {
				return nil, engine.ErrNotFound
			}
			err = s.DevSecOps.SetScope(r.Context(), tx, shared.ActorOf(r, p), devsecops.ScopeInput{Action: "assign", Plan: in.Plan, Keys: []string{el.Key}})
		}
		return el, err
	})
}

func (s *Server) workBacklog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out *work.Backlog
	// limit e offset (facoltativi) paginano il solo backlog; gli sprint arrivano sempre interi.
	limit, offset := shared.PageParams(r)
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Work.GetBacklogPage(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), r.URL.Query().Get("q"), work.BacklogPage{Limit: limit, Offset: offset})
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSONCompressed(w, r, out)
}

func (s *Server) workCreateSprint(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in work.SprintInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Work.CreateSprint(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
	})
}

func (s *Server) workUpdateSprint(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in work.SprintInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Work.UpdateSprint(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) workStartSprint(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Work.StartSprint(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) workCloseSprint(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MoveTo string `json:"move_to"` // next | backlog | chiave di uno sprint
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Work.CloseSprint(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.MoveTo)
	})
}

func (s *Server) workReopenSprint(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Comment string `json:"comment"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Work.ReopenSprint(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Comment)
	})
}

func (s *Server) workCancelSprint(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Comment string `json:"comment"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Work.CancelSprint(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Comment)
	})
}

func (s *Server) workBurndown(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.Burndown, error) {
		return s.Work.SprintBurndown(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) workRank(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		After  string `json:"after"`
		Before string `json:"before"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		rank, err := s.Work.SetRank(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.After, in.Before)
		return map[string]string{"rank": rank}, err
	})
}

func (s *Server) workAssign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MemberID string `json:"member_id"` // vuoto = nessuno
		Version  int    `json:"version"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		el, err := s.Work.SetAssignee(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.MemberID, in.Version)
		if err != nil {
			return nil, err
		}
		return s.Engine.Get(r.Context(), tx, shared.ActorOf(r, p), el.ID)
	})
}

// workSetParent cambia l'epic o la story a cui appartiene un elemento (vuoto = nessuno).
func (s *Server) workSetParent(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Parent string `json:"parent"` // chiave o id; vuoto = nessuno
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Work.SetParent(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Parent)
	})
}

func (s *Server) workPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Sprint string `json:"sprint"` // chiave o id; vuoto = backlog
		After  string `json:"after"`
		Before string `json:"before"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Work.PlanInSprint(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Sprint, in.After, in.Before)
	})
}

func (s *Server) workTime(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.TimeSummary, error) {
		return s.Work.TimeOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// workLogTime registra le ore e poi, in una transazione di sistema separata (come il worker),
// ne calcola il costo: chi registra non vede tariffe né importi. Se il calcolo non riesce le
// ore restano registrate senza costo e il ricalcolo della Finanza le sistema.
func (s *Server) workLogTime(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in work.TimeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var id string
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		id, err = s.Work.LogTime(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	costed := false
	if err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{Finance: true}, func(tx pgx.Tx) error {
		res, err := finance.CostWorkLogs(r.Context(), tx, p.MemberID, []string{id})
		costed = res.Costed > 0
		return err
	}); err != nil {
		s.Log.Warn("costo delle ore non calcolato", "error", err, "work_log", id, "request_id", shared.RequestID(r.Context()))
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusCreated, func(tx pgx.Tx) (loggedTimeResponse, error) {
		sum, err := s.Work.TimeOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return loggedTimeResponse{ID: id, Costed: costed, Time: sum}, err
	})
}

func (s *Server) workDeleteTime(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Work.DeleteTime(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) workDelivery(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.Delivery, error) {
		return s.Work.DeliveryOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) workCreateEpic(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Work.CreateEpicFor(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) workMine(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*myWorkResponse, error) {
		items, err := s.Work.MyWork(r.Context(), tx, shared.ActorOf(r, p))
		if err != nil {
			return nil, err
		}
		// Le voci di piano dei progetti in cui lavora; i doppioni con items li toglie l'interfaccia.
		plan, err := s.Work.PlanItems(r.Context(), tx, shared.ActorOf(r, p))
		return &myWorkResponse{Items: items, Plan: plan}, err
	})
}
