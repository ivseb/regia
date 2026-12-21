package knowledge

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/knowledge"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) knowledgeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/kb/home", shared.InTenant(s.kbHome))
	mux.HandleFunc("GET /api/v1/kb/spaces", shared.InTenant(s.kbSpaces))
	mux.HandleFunc("POST /api/v1/kb/spaces", shared.InTenant(s.kbCreateSpace))
	mux.HandleFunc("GET /api/v1/kb/spaces/{key}", shared.InTenant(s.kbTree))
	mux.HandleFunc("PATCH /api/v1/kb/spaces/{key}", shared.InTenant(s.kbUpdateSpace))
	mux.HandleFunc("GET /api/v1/kb/spaces/{key}/access", shared.InTenant(s.kbAccess))
	mux.HandleFunc("POST /api/v1/kb/spaces/{key}/access", shared.InTenant(s.kbGrant))
	mux.HandleFunc("DELETE /api/v1/kb/spaces/{key}/access/{id}", shared.InTenant(s.kbRevoke))
	mux.HandleFunc("GET /api/v1/kb/spaces/{key}/search", shared.InTenant(s.kbSearch))
	mux.HandleFunc("GET /api/v1/kb/spaces/{key}/templates", shared.InTenant(s.kbTemplates))
	mux.HandleFunc("POST /api/v1/kb/spaces/{key}/templates", shared.InTenant(s.kbCreateTemplate))
	mux.HandleFunc("PATCH /api/v1/kb/templates/{id}", shared.InTenant(s.kbUpdateTemplate))
	// Modelli comuni a tutti gli spazi: amministratore e responsabili dell'area «Documenti».
	mux.HandleFunc("GET /api/v1/kb/common-templates", shared.InTenant(s.kbCommonTemplates))
	mux.HandleFunc("POST /api/v1/kb/common-templates", shared.InTenant(s.kbCreateCommonTemplate))
	mux.HandleFunc("POST /api/v1/kb/spaces/{key}/pages", shared.InTenant(s.kbCreatePage))
	mux.HandleFunc("GET /api/v1/kb/pages/{ref}", shared.InTenant(s.kbPage))
	mux.HandleFunc("PUT /api/v1/kb/pages/{ref}", shared.InTenant(s.kbSavePage))
	mux.HandleFunc("DELETE /api/v1/kb/pages/{ref}", shared.InTenant(s.kbDeletePage))
	mux.HandleFunc("POST /api/v1/kb/pages/{ref}/move", shared.InTenant(s.kbMovePage))
	mux.HandleFunc("GET /api/v1/kb/pages/{ref}/versions", shared.InTenant(s.kbVersions))
	mux.HandleFunc("GET /api/v1/kb/pages/{ref}/versions/{n}", shared.InTenant(s.kbVersion))
	mux.HandleFunc("POST /api/v1/kb/pages/{ref}/versions/{n}/restore", shared.InTenant(s.kbRestore))
	mux.HandleFunc("GET /api/v1/kb/pages/{ref}/diff", shared.InTenant(s.kbDiff))
	mux.HandleFunc("POST /api/v1/kb/pages/{ref}/lock", shared.InTenant(s.kbLock))
	mux.HandleFunc("DELETE /api/v1/kb/pages/{ref}/lock", shared.InTenant(s.kbUnlock))
	mux.HandleFunc("PUT /api/v1/kb/pages/{ref}/control", shared.InTenant(s.kbControl))
	mux.HandleFunc("POST /api/v1/kb/pages/{ref}/reviewed", shared.InTenant(s.kbReviewed))
	mux.HandleFunc("POST /api/v1/kb/pages/{ref}/links", shared.InTenant(s.kbLink))
	mux.HandleFunc("DELETE /api/v1/kb/pages/{ref}/links/{target}", shared.InTenant(s.kbUnlink))
	mux.HandleFunc("GET /api/v1/kb/elements/{ref}/documents", shared.InTenant(s.kbDocuments))
	mux.HandleFunc("GET /api/v1/kb/refs", shared.InTenant(s.kbRefs))
	// Commenti in linea, conferma di lettura, export e import in Markdown (knowledge_plus.go).
	s.knowledgePlusRoutes(mux)
	mux.HandleFunc("GET /api/v1/kb/drafts", shared.InTenant(s.kbDrafts))
	mux.HandleFunc("GET /api/v1/kb/drafts/{id}", shared.InTenant(s.kbDrafts))
	mux.HandleFunc("POST /api/v1/kb/drafts", shared.InTenant(s.kbDrafts))
	mux.HandleFunc("PUT /api/v1/kb/drafts/{id}", shared.InTenant(s.kbDrafts))
	mux.HandleFunc("DELETE /api/v1/kb/drafts/{id}", shared.InTenant(s.kbDrafts))
	mux.HandleFunc("POST /api/v1/kb/drafts/{id}/publish", shared.InTenant(s.kbDrafts))
}

// KbJSON è tenantJSON con gli errori del modulo (blocco e versione superata: 409).
func KbJSON[T any](s *Server, w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int, fn func(tx pgx.Tx) (T, error)) {
	var out T
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: readOnly}, func(tx pgx.Tx) error {
		var err error
		out, err = fn(tx)
		return err
	})
	var le *knowledge.LockedError
	switch {
	case errors.As(err, &le):
		shared.WriteProblemDetails(w, r, shared.Problem{Status: http.StatusConflict, Detail: le.Error(), Code: "page.locked", Lock: le.Lock})
		return
	case errors.Is(err, knowledge.ErrStale):
		shared.WriteProblem(w, r, http.StatusConflict, "page.stale", err.Error())
		return
	case err != nil:
		s.EngineError(w, r, err)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	shared.WriteJSON(w, status, out)
}

// kbPageDetail è la pagina con passaggi e approvazioni del documento controllato.
type kbPageDetail struct {
	*knowledge.PageView
	Transitions []engine.TransitionView `json:"transitions"`
	Phases      []engine.State          `json:"phases"`
	Approvals   []approval.RequestView  `json:"approvals"`
}

func (s *Server) kbDetail(r *http.Request, tx pgx.Tx, actor engine.Actor, v *knowledge.PageView) (*kbPageDetail, error) {
	out := &kbPageDetail{PageView: v, Transitions: []engine.TransitionView{}, Phases: []engine.State{}, Approvals: []approval.RequestView{}}
	if !v.Page.Controlled {
		return out, nil
	}
	ctx := r.Context()
	el, err := s.Engine.Get(ctx, tx, actor, v.Page.ID)
	if err != nil {
		return nil, err
	}
	if out.Transitions, err = s.Engine.Available(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if out.Phases, _, err = s.Engine.Phases(ctx, tx, el); err != nil {
		return nil, err
	}
	if s.Approvals != nil {
		if out.Approvals, err = s.Approvals.ForElement(ctx, tx, actor, el.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// KbPageJSON esegue fn (che restituisce la pagina) e risponde con il dettaglio completo.
func (s *Server) KbPageJSON(w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int,
	fn func(tx pgx.Tx, actor engine.Actor) (*knowledge.PageView, error)) {
	actor := shared.ActorOf(r, p)
	KbJSON(s, w, r, p, readOnly, status, func(tx pgx.Tx) (*kbPageDetail, error) {
		v, err := fn(tx, actor)
		if err != nil {
			return nil, err
		}
		return s.kbDetail(r, tx, actor, v)
	})
}

func (s *Server) kbHome(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*knowledge.Home, error) {
		return s.Knowledge.Home(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) kbSpaces(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Knowledge.Spaces(r.Context(), tx, shared.ActorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) kbCreateSpace(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.SpaceInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	KbJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*knowledge.Space, error) {
		return s.Knowledge.CreateSpace(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) kbTree(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out *knowledge.SpaceView
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		q := r.URL.Query()
		page := 0
		if q.Get("page") != "" {
			page, err = strconv.Atoi(q.Get("page"))
			if err != nil {
				return engine.Invalid("page", "Pagina non valida")
			}
		}
		out, err = s.Knowledge.Browse(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), knowledge.TreeWindow{
			Mode: q.Get("browse"), Page: page, Parent: q.Get("parent"), Search: q.Get("title")})
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSONCompressed(w, r, out)
}

func (s *Server) kbUpdateSpace(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.SpaceInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	KbJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*knowledge.Space, error) {
		return s.Knowledge.UpdateSpace(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
	})
}

func (s *Server) kbAccess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Knowledge.Access(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) kbGrant(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.GrantInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	KbJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Knowledge.Grant(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) kbRevoke(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Knowledge.Revoke(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), r.PathValue("id"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) kbSearch(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Knowledge.Search(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), r.URL.Query().Get("q"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) kbTemplates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Knowledge.Templates(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) kbCreateTemplate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.TemplateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	KbJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*knowledge.Template, error) {
		return s.Knowledge.CreateTemplate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
	})
}

func (s *Server) kbCommonTemplates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Knowledge.CommonTemplates(r.Context(), tx, shared.ActorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) kbCreateCommonTemplate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.TemplateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	KbJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*knowledge.Template, error) {
		return s.Knowledge.CreateCommonTemplate(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) kbUpdateTemplate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.TemplateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	KbJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*knowledge.Template, error) {
		return s.Knowledge.UpdateTemplate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) kbCreatePage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.CreateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.KbPageJSON(w, r, p, false, http.StatusCreated, func(tx pgx.Tx, actor engine.Actor) (*knowledge.PageView, error) {
		return s.Knowledge.CreatePage(r.Context(), tx, actor, r.PathValue("key"), in)
	})
}

func (s *Server) kbPage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.KbPageJSON(w, r, p, true, http.StatusOK, func(tx pgx.Tx, actor engine.Actor) (*knowledge.PageView, error) {
		return s.Knowledge.GetPage(r.Context(), tx, actor, r.PathValue("ref"))
	})
}

func (s *Server) kbSavePage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.SaveInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.KbPageJSON(w, r, p, false, http.StatusOK, func(tx pgx.Tx, actor engine.Actor) (*knowledge.PageView, error) {
		return s.Knowledge.SavePage(r.Context(), tx, actor, r.PathValue("ref"), in)
	})
}

func (s *Server) kbDeletePage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Knowledge.DeletePage(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) kbMovePage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.MoveInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.KbPageJSON(w, r, p, false, http.StatusOK, func(tx pgx.Tx, actor engine.Actor) (*knowledge.PageView, error) {
		return s.Knowledge.MovePage(r.Context(), tx, actor, r.PathValue("ref"), in)
	})
}

func (s *Server) kbVersions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Knowledge.Versions(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return map[string]any{"items": items}, err
	})
}

func versionParam(r *http.Request, name string) (int, bool) {
	v := r.PathValue(name)
	if v == "" {
		v = r.URL.Query().Get(name)
	}
	if v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	return n, err == nil && n > 0
}

func (s *Server) kbVersion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, ok := versionParam(r, "n")
	if !ok || n == 0 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "numero di versione non valido")
		return
	}
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*knowledge.VersionView, error) {
		return s.Knowledge.Version(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), n)
	})
}

func (s *Server) kbRestore(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, ok := versionParam(r, "n")
	if !ok || n == 0 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "numero di versione non valido")
		return
	}
	var in struct {
		Note string `json:"note"`
	}
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.KbPageJSON(w, r, p, false, http.StatusOK, func(tx pgx.Tx, actor engine.Actor) (*knowledge.PageView, error) {
		return s.Knowledge.Restore(r.Context(), tx, actor, r.PathValue("ref"), n, in.Note)
	})
}

func (s *Server) kbDiff(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	from, ok1 := versionParam(r, "from")
	to, ok2 := versionParam(r, "to")
	if !ok1 || !ok2 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "from e to sono numeri di versione")
		return
	}
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*knowledge.Comparison, error) {
		return s.Knowledge.Compare(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), from, to)
	})
}

func (s *Server) kbLock(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	force := r.URL.Query().Get("force") == "true"
	KbJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*knowledge.LockResult, error) {
		return s.Knowledge.AcquireLock(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), force)
	})
}

func (s *Server) kbUnlock(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Knowledge.ReleaseLock(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) kbControl(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.ControlInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.KbPageJSON(w, r, p, false, http.StatusOK, func(tx pgx.Tx, actor engine.Actor) (*knowledge.PageView, error) {
		return s.Knowledge.SetControl(r.Context(), tx, actor, r.PathValue("ref"), in)
	})
}

func (s *Server) kbReviewed(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.KbPageJSON(w, r, p, false, http.StatusOK, func(tx pgx.Tx, actor engine.Actor) (*knowledge.PageView, error) {
		return s.Knowledge.ReviewDone(r.Context(), tx, actor, r.PathValue("ref"), in.Note)
	})
}

func (s *Server) kbLink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Element string `json:"element"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.KbPageJSON(w, r, p, false, http.StatusOK, func(tx pgx.Tx, actor engine.Actor) (*knowledge.PageView, error) {
		return s.Knowledge.Link(r.Context(), tx, actor, r.PathValue("ref"), in.Element)
	})
}

func (s *Server) kbUnlink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.KbPageJSON(w, r, p, false, http.StatusOK, func(tx pgx.Tx, actor engine.Actor) (*knowledge.PageView, error) {
		return s.Knowledge.Unlink(r.Context(), tx, actor, r.PathValue("ref"), r.PathValue("target"))
	})
}

func (s *Server) kbDocuments(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Knowledge.Documents(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) kbRefs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	keys := strings.Split(r.URL.Query().Get("keys"), ",")
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Knowledge.Refs(r.Context(), tx, shared.ActorOf(r, p), keys)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) kbDrafts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	id := r.PathValue("id")
	ctx := r.Context()
	a := shared.ActorOf(r, p)
	var in knowledge.Draft
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
	}
	if r.Method == http.MethodPost && id != "" {
		s.KbPageJSON(w, r, p, false, http.StatusOK, func(tx pgx.Tx, a engine.Actor) (*knowledge.PageView, error) {
			return s.Knowledge.PublishDraft(ctx, tx, a, id, in.Revision)
		})
		return
	}
	KbJSON(s, w, r, p, r.Method == http.MethodGet, http.StatusOK, func(tx pgx.Tx) (any, error) {
		switch r.Method {
		case http.MethodGet:
			if id == "" {
				return s.Knowledge.Drafts(ctx, tx, a)
			}
			return s.Knowledge.Draft(ctx, tx, a, id, false)
		case http.MethodDelete:
			rev, _ := strconv.Atoi(r.URL.Query().Get("revision"))
			return struct{}{}, s.Knowledge.DiscardDraft(ctx, tx, a, id, rev)
		default:
			return s.Knowledge.WriteDraft(ctx, tx, a, id, in)
		}
	})
}
