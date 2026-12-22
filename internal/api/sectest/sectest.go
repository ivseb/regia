package sectest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/requirements"
	"regia/internal/modules/sectest"
	"regia/internal/platform/auth"
	"regia/internal/platform/strictjson"
)

// SectestInit registra i test di sicurezza solo quando sono disponibili il motore, i requisiti e DevSecOps.
func (s *Server) SectestInit(o shared.Options) {
	if o.Engine == nil || s.Requirements == nil || s.DevSecOps == nil {
		return
	}
	s.SecurityTests = sectest.Register(o.Engine, s.Requirements, s.DevSecOps)
}

// itemsResponse avvolge un elenco nella chiave «items».
type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

// dueResponse sono le scadenze con la finestra, in giorni, usata per calcolarle.
type dueResponse struct {
	Items  []sectest.DueItem `json:"items"`
	Within int               `json:"within"`
}

func (s *Server) sectestRoutes(mux *http.ServeMux) {
	const base = "/api/v1/security-tests"
	mux.HandleFunc("POST "+base, shared.InTenant(s.secCreate))
	mux.HandleFunc("GET "+base, shared.InTenant(s.secList))
	mux.HandleFunc("GET "+base+"/due", shared.InTenant(s.secDue))
	mux.HandleFunc("POST "+base+"/book", shared.InTenant(s.secBook))
	mux.HandleFunc("GET "+base+"/config", shared.InTenant(s.secConfig))
	mux.HandleFunc("PUT "+base+"/config", shared.InTenant(s.secSaveConfig))
	mux.HandleFunc("POST "+base+"/setup", shared.InTenant(s.secSetup))
	mux.HandleFunc("GET "+base+"/{ref}", shared.InTenant(s.secGet))
	mux.HandleFunc("PUT "+base+"/{ref}", shared.InTenant(s.secUpdate))
	mux.HandleFunc("PATCH "+base+"/{ref}", shared.InTenant(s.secUpdate))
	mux.HandleFunc("POST "+base+"/{ref}/transitions", shared.InTenant(s.secTransition))
	mux.HandleFunc("GET "+base+"/{ref}/checklist", shared.InTenant(s.secChecklist))
	mux.HandleFunc("POST "+base+"/{ref}/checklist", shared.InTenant(s.secChecklistAdd))
	mux.HandleFunc("PUT "+base+"/{ref}/checklist/{n}", shared.InTenant(s.secChecklistItem))
	mux.HandleFunc("DELETE "+base+"/{ref}/checklist/{n}", shared.InTenant(s.secChecklistRemove))
	mux.HandleFunc("GET "+base+"/{ref}/findings", shared.InTenant(s.secFindings))
	mux.HandleFunc("POST "+base+"/{ref}/findings", shared.InTenant(s.secAddFindings))
	mux.HandleFunc("POST "+base+"/{ref}/verify", shared.InTenant(s.secVerify))
	mux.HandleFunc("POST /api/v1/elements/{ref}/requirements/bulk", shared.InTenant(s.requirementsBulk))
}

func (s *Server) secCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sectest.CreateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*sectest.View, error) {
		return s.SecurityTests.Create(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) secList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := sectest.ListFilter{Application: q.Get("application"), Kind: q.Get("kind"), Stage: q.Get("stage"), Project: q.Get("project")}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.SecurityTests.List(r.Context(), tx, shared.ActorOf(r, p), f)
		return itemsResponse[sectest.Brief]{Items: items}, err
	})
}

func (s *Server) secDue(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	within, err := strconv.Atoi(r.URL.Query().Get("within"))
	if err != nil {
		within = 60
	}
	kind := r.URL.Query().Get("kind")
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.SecurityTests.Due(r.Context(), tx, shared.ActorOf(r, p), within, kind)
		return dueResponse{Items: items, Within: within}, err
	})
}

func (s *Server) secBook(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sectest.BookInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*sectest.View, error) {
		return s.SecurityTests.Book(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) secConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sectest.Config, error) {
		return s.SecurityTests.Config(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) secSaveConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sectest.ConfigInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*sectest.Config, error) {
		return s.SecurityTests.SaveConfig(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) secSetup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]bool, error) {
		return s.SecurityTests.Setup(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) secGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sectest.View, error) {
		return s.SecurityTests.View(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) secUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sectest.UpdateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*sectest.View, error) {
		return s.SecurityTests.Update(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) secTransition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		To       string `json:"to"`
		Comment  string `json:"comment"`
		Override bool   `json:"override"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*sectest.View, error) {
		ctx := shared.LangCtx(r.Context(), tx, p)
		v, err := s.SecurityTests.View(ctx, tx, shared.ActorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		if _, err := s.Engine.Transition(ctx, tx, shared.ActorOf(r, p), v.ID, in.To, in.Comment, engine.TransitionOpts{Override: in.Override}); err != nil {
			return nil, err
		}
		return s.SecurityTests.View(ctx, tx, shared.ActorOf(r, p), v.ID)
	})
}

func (s *Server) secChecklist(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.SecurityTests.Checklist(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return itemsResponse[sectest.ChecklistItem]{Items: items}, err
	})
}

func (s *Server) secChecklistAdd(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sectest.ChecklistInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		items, err := s.SecurityTests.AddChecklistItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
		return itemsResponse[sectest.ChecklistItem]{Items: items}, err
	})
}

func (s *Server) secChecklistRemove(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		shared.ValidationProblem(w, r, "n", "il numero della voce non è valido")
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.SecurityTests.RemoveChecklistItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), n)
		return itemsResponse[sectest.ChecklistItem]{Items: items}, err
	})
}

func (s *Server) secChecklistItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		shared.ValidationProblem(w, r, "n", "il numero della voce non è valido")
		return
	}
	var in sectest.ChecklistInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.SecurityTests.UpdateChecklistItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), n, in)
		return itemsResponse[sectest.ChecklistItem]{Items: items}, err
	})
}

func (s *Server) secFindings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.SecurityTests.Findings(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return itemsResponse[sectest.FindingBrief]{Items: items}, err
	})
}

// secAddFindings accetta un elenco di rilievi, nudo ([{…}]) oppure in {"findings": [{…}]}.
func (s *Server) secAddFindings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var raw json.RawMessage
	if !shared.DecodeJSON(w, r, &raw) {
		return
	}
	var list []sectest.FindingInput
	var err error
	if t := bytes.TrimSpace(raw); len(t) > 0 && t[0] == '[' {
		err = strictjson.Unmarshal(raw, &list)
	} else {
		var wrap struct {
			Findings []sectest.FindingInput `json:"findings"`
		}
		if err = strictjson.Unmarshal(raw, &wrap); err == nil {
			list = wrap.Findings
		}
	}
	if err != nil {
		shared.ValidationProblem(w, r, "findings", "elenco dei rilievi non valido: "+err.Error())
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*sectest.FindingsResult, error) {
		return s.SecurityTests.AddFindings(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), list)
	})
}

// secVerify: l'anteprima (dry_run) non scrive niente.
func (s *Server) secVerify(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.BulkVerifyInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.DryRun {
		// È un'anteprima: nulla cambia, non si avvisano le pagine aperte (events.go).
		shared.Quiet(r)
	}
	shared.TenantJSON(s.State, w, r, p, in.DryRun, http.StatusOK, func(tx pgx.Tx) (*requirements.BulkResult, error) {
		return s.Requirements.VerifyFromSecurityTest(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) requirementsBulk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.BulkActionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.DryRun {
		// È un'anteprima: nulla cambia, non si avvisano le pagine aperte (events.go).
		shared.Quiet(r)
	}
	shared.TenantJSON(s.State, w, r, p, in.DryRun, http.StatusOK, func(tx pgx.Tx) (*requirements.BulkResult, error) {
		return s.Requirements.BulkAction(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}
