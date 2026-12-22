package grc

import (
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/grc"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) grcAuditRoutes(mux *http.ServeMux) {
	const b = "/api/v1/grc/audit"
	mux.HandleFunc("GET "+b+"/home", shared.InTenant(s.auditHome))
	mux.HandleFunc("GET "+b+"/engagements", shared.InTenant(s.auditEngagements))
	mux.HandleFunc("POST "+b+"/engagements", shared.InTenant(s.auditCreateEngagement))
	mux.HandleFunc("GET "+b+"/engagements/{id}", shared.InTenant(s.auditEngagement))
	mux.HandleFunc("POST "+b+"/engagements/{id}/close", shared.InTenant(s.auditCloseEngagement))
	mux.HandleFunc("GET "+b+"/engagements/{id}/pack", shared.InTenant(s.auditPack))
	mux.HandleFunc("PUT "+b+"/engagements/{id}/controls/{ref}/review", shared.InTenant(s.auditReview))
	mux.HandleFunc("POST "+b+"/engagements/{id}/samples", shared.InTenant(s.auditDraw))
	mux.HandleFunc("POST "+b+"/engagements/{id}/requests", shared.InTenant(s.auditCreateRequest))
	mux.HandleFunc("POST "+b+"/engagements/{id}/findings", shared.InTenant(s.auditOpenFinding))
	mux.HandleFunc("GET "+b+"/samples/{id}", shared.InTenant(s.auditSample))
	mux.HandleFunc("PUT "+b+"/samples/{id}/items/{pos}", shared.InTenant(s.auditAssess))
	mux.HandleFunc("GET "+b+"/requests/mine", shared.InTenant(s.auditMyRequests))
	mux.HandleFunc("POST "+b+"/requests/{id}/answer", shared.InTenant(s.auditAnswer))
	mux.HandleFunc("POST "+b+"/requests/{id}/close", shared.InTenant(s.auditCloseRequest))
	mux.HandleFunc("POST "+b+"/findings/{id}/plan", shared.InTenant(s.auditPlan))
	mux.HandleFunc("POST "+b+"/findings/{id}/close", shared.InTenant(s.auditCloseFinding))
	mux.HandleFunc("GET /api/v1/grc/controls/{ref}/audit", shared.InTenant(s.auditControl))
	mux.HandleFunc("POST /api/v1/grc/controls/{ref}/audit/comments", shared.InTenant(s.auditComment))
}

// auditHome restituisce la pagina iniziale dell'audit per un incarico; senza incarico indicato usa il primo.
func (s *Server) auditHome(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.AuditHome, error) {
		return s.GRC.Home(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("engagement"))
	})
}

// auditEngagements elenca gli incarichi di audit.
func (s *Server) auditEngagements(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.GRC.Engagements(r.Context(), tx, shared.ActorOf(r, p))
		return listOf(items), err
	})
}

// auditCreateEngagement crea un incarico di audit.
func (s *Server) auditCreateEngagement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.EngagementInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*grc.EngagementDetail, error) {
		return s.GRC.CreateEngagement(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// auditEngagement restituisce il dettaglio di un incarico di audit.
func (s *Server) auditEngagement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.EngagementDetail, error) {
		return s.GRC.EngagementDetail(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// auditCloseEngagement chiude un incarico di audit.
func (s *Server) auditCloseEngagement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.EngagementDetail, error) {
		return s.GRC.CloseEngagement(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// auditReview segna un controllo come esaminato, o da chiarire, nell'incarico.
func (s *Server) auditReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Conclusion string `json:"conclusion"`
		Note       string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.EngagementDetail, error) {
		return s.GRC.ReviewControl(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("ref"), in.Conclusion, in.Note)
	})
}

// auditDraw estrae un campione di evidenze di un controllo nel periodo dell'incarico.
func (s *Server) auditDraw(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.DrawInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*grc.Sample, error) {
		return s.GRC.DrawSample(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// auditSample restituisce un campione di evidenze con l'esito delle verifiche.
func (s *Server) auditSample(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.Sample, error) {
		return s.GRC.Sample(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// auditAssess registra l'esito della verifica di una voce del campione (posizione nel percorso), con una nota.
func (s *Server) auditAssess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Outcome string `json:"outcome"`
		Note    string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	pos, err := strconv.Atoi(r.PathValue("pos"))
	if err != nil {
		s.EngineError(w, r, engine.ErrNotFound)
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.Sample, error) {
		return s.GRC.AssessSampleItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), pos, in.Outcome, in.Note)
	})
}

// auditCreateRequest apre una richiesta di documentazione nell'incarico.
func (s *Server) auditCreateRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.RequestInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*grc.Request, error) {
		return s.GRC.CreateRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// auditMyRequests elenca le richieste di audit assegnate a chi chiama.
func (s *Server) auditMyRequests(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.GRC.MyRequests(r.Context(), tx, shared.ActorOf(r, p))
		return listOf(items), err
	})
}

// auditAnswer risponde a una richiesta di audit.
func (s *Server) auditAnswer(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.AnswerInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.Request, error) {
		return s.GRC.AnswerRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// auditCloseRequest chiude una richiesta di audit.
func (s *Server) auditCloseRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.Request, error) {
		return s.GRC.CloseRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// auditOpenFinding apre un rilievo nell'incarico.
func (s *Server) auditOpenFinding(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.FindingInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*grc.Finding, error) {
		return s.GRC.OpenFinding(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// auditPlan registra il piano d'azione di un rilievo; lo fa il responsabile del controllo o la conformità.
func (s *Server) auditPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.PlanInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.Finding, error) {
		return s.GRC.ProposePlan(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// auditCloseFinding chiude un rilievo con una nota; lo fa solo l'auditor.
func (s *Server) auditCloseFinding(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*grc.Finding, error) {
		return s.GRC.CloseFinding(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}

// auditControl restituisce la vista di audit di un controllo.
func (s *Server) auditControl(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*grc.ControlAudit, error) {
		return s.GRC.ControlAudit(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// auditComment aggiunge un commento di audit a un controllo e restituisce i commenti.
func (s *Server) auditComment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in grc.CommentInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		items, err := s.GRC.AddComment(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
		return listOf(items), err
	})
}

// auditPack: il pacchetto per l'audit sul perimetro e sul periodo dell'incarico.
func (s *Server) auditPack(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	f, err := os.CreateTemp("", "regia-audit-*.zip")
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	defer os.Remove(f.Name())
	defer f.Close()
	var files grc.FileSource
	if s.GRCFiles != nil {
		files = s.GRCFiles
	}
	fw := ""
	err = s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		fw, err = s.GRC.WriteEngagementPack(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), f, files)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		s.Internal(w, r, err)
		return
	}
	name := "audit-incarico"
	if fw != "" {
		name += "-" + fw
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+"-"+time.Now().Format(time.DateOnly)+`.zip"`)
	_, _ = io.Copy(w, f)
}
