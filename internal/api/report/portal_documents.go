package report

import (
	"net/http"
	"time"

	pgx "github.com/jackc/pgx/v5"

	knowledgehttp "regia/internal/api/knowledge"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/docplan"
	"regia/internal/modules/knowledge"
	"regia/internal/platform/auth"
)

// Documenti da scrivere dal portale (modules/docplan/author.go): chi il piano documentale
// indica come autore scrive la sola pagina del suo documento, senza leggere lo spazio dei documenti.
//
//	GET    /api/v1/portal/documents                    i documenti richiesti di cui la persona è autrice
//	GET    /api/v1/portal/documents/{ref}              la pagina da scrivere, con l'ultima revisione decisa
//	PUT    /api/v1/portal/documents/{ref}              salva una nuova versione ({body, note, base_version})
//	POST   /api/v1/portal/documents/{ref}/lock         prende o rinnova il blocco dell'editor (?force=true subentra)
//	DELETE /api/v1/portal/documents/{ref}/lock         lascia il blocco
//	POST   /api/v1/portal/documents/{ref}/review       manda in revisione ({comment})
//	POST   /api/v1/portal/documents/{ref}/complete     segna completato un documento senza approvatori
//
// Chi non è autore riceve 404 (l'esistenza della pagina non si rivela); chi amministra l'organizzazione passa.
func (s *Server) portalDocumentsRoutes(mux *http.ServeMux) {
	b := "/api/v1/portal/documents"
	mux.HandleFunc("GET "+b, shared.InTenant(s.portalDocs))
	mux.HandleFunc("GET "+b+"/{ref}", shared.InTenant(s.portalDoc))
	mux.HandleFunc("PUT "+b+"/{ref}", shared.InTenant(s.portalDocSave))
	mux.HandleFunc("POST "+b+"/{ref}/lock", shared.InTenant(s.portalDocLock))
	mux.HandleFunc("DELETE "+b+"/{ref}/lock", shared.InTenant(s.portalDocUnlock))
	mux.HandleFunc("POST "+b+"/{ref}/review", shared.InTenant(s.portalDocReview))
	mux.HandleFunc("POST "+b+"/{ref}/complete", shared.InTenant(s.portalDocComplete))
}

// portalDocView è la pagina dell'autore con l'esito dell'ultima revisione (chi ha deciso e la nota).
type portalDocView struct {
	*docplan.AuthorPage
	LastReview *portalReview `json:"last_review"`
}

type portalReview struct {
	ID        string         `json:"id"`
	Status    string         `json:"status"` // pending | approved | rejected | …
	Requested time.Time      `json:"requested_at"`
	Steps     []portalReStep `json:"steps"`
	// Sollecito e ritiro: chi ha mandato il documento in revisione li fa dal portale.
	DueAt       *time.Time `json:"due_at"`
	Overdue     bool       `json:"overdue"`
	RemindedAt  *time.Time `json:"reminded_at"`
	CanRemind   bool       `json:"can_remind"`
	CanWithdraw bool       `json:"can_withdraw"`
}

type portalReStep struct {
	Approver  string     `json:"approver"`
	Decision  string     `json:"decision"`
	Comment   *string    `json:"comment"`
	DecidedBy *string    `json:"decided_by"`
	DecidedAt *time.Time `json:"decided_at"`
}

func (s *Server) portalDocDetail(r *http.Request, tx pgx.Tx, actor engine.Actor, pg *docplan.AuthorPage) (*portalDocView, error) {
	out := &portalDocView{AuthorPage: pg}
	if s.Approvals == nil || !pg.Doc.Controlled {
		return out, nil
	}
	// L'autore è verificato: le richieste della sua pagina si leggono come sistema.
	reqs, err := s.Approvals.ForElement(r.Context(), tx, engine.SystemReader, pg.PageID)
	if err != nil || len(reqs) == 0 {
		return out, err
	}
	rq := reqs[0]
	lr := &portalReview{ID: rq.ID, Status: rq.Status, Requested: rq.RequestedAt, Steps: []portalReStep{}, DueAt: rq.DueAt, Overdue: rq.Overdue, RemindedAt: rq.RemindedAt}
	if rq.Status == "pending" {
		var err error
		if lr.CanRemind, lr.CanWithdraw, err = s.Approvals.Powers(r.Context(), tx, actor, rq.ID); err != nil {
			return nil, err
		}
	}
	for _, st := range rq.Steps {
		lr.Steps = append(lr.Steps, portalReStep{Approver: st.Approver, Decision: st.Decision, Comment: st.Comment, DecidedBy: st.DecidedBy, DecidedAt: st.DecidedAt})
	}
	out.LastReview = lr
	return out, nil
}

func (s *Server) portalDocJSON(w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, fn func(tx pgx.Tx, actor engine.Actor) (*docplan.AuthorPage, error)) {
	actor := shared.ActorOf(r, p)
	knowledgehttp.KbJSON(&knowledgehttp.Server{State: s.State}, w, r, p, readOnly, http.StatusOK, func(tx pgx.Tx) (*portalDocView, error) {
		pg, err := fn(tx, actor)
		if err != nil {
			return nil, err
		}
		return s.portalDocDetail(r, tx, actor, pg)
	})
}

// portalDocs elenca i documenti che l'utente può redigere dal portale; senza il piano documentale configurato l'elenco è vuoto.
func (s *Server) portalDocs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.DocumentPlan == nil {
			return portalDocList{Items: []docplan.AuthorDoc{}}, nil
		}
		items, err := s.DocumentPlan.AuthoredDocs(r.Context(), tx, shared.ActorOf(r, p))
		return portalDocList{Items: items}, err
	})
}

// portalDoc restituisce la pagina di redazione di un documento, con il contenuto e lo stato del blocco di modifica.
func (s *Server) portalDoc(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.DocumentPlan == nil {
		s.EngineError(w, r, engine.ErrNotFound)
		return
	}
	s.portalDocJSON(w, r, p, true, func(tx pgx.Tx, actor engine.Actor) (*docplan.AuthorPage, error) {
		return s.DocumentPlan.AuthorPage(r.Context(), tx, actor, r.PathValue("ref"))
	})
}

// portalDocSave salva il contenuto di un documento in redazione e restituisce la pagina aggiornata.
func (s *Server) portalDocSave(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in knowledge.SaveInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if s.DocumentPlan == nil {
		s.EngineError(w, r, engine.ErrNotFound)
		return
	}
	s.portalDocJSON(w, r, p, false, func(tx pgx.Tx, actor engine.Actor) (*docplan.AuthorPage, error) {
		return s.DocumentPlan.AuthorSave(r.Context(), tx, actor, r.PathValue("ref"), in)
	})
}

// portalDocLock acquisisce il blocco di modifica di un documento; con `force=true` lo riprende a chi lo teneva.
func (s *Server) portalDocLock(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.DocumentPlan == nil {
		s.EngineError(w, r, engine.ErrNotFound)
		return
	}
	force := r.URL.Query().Get("force") == "true"
	knowledgehttp.KbJSON(&knowledgehttp.Server{State: s.State}, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*knowledge.LockResult, error) {
		return s.DocumentPlan.AuthorLock(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), force)
	})
}

// portalDocUnlock rilascia il blocco di modifica di un documento e risponde senza contenuto.
func (s *Server) portalDocUnlock(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.DocumentPlan == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	knowledgehttp.KbJSON(&knowledgehttp.Server{State: s.State}, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.DocumentPlan.AuthorUnlock(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// portalDocReview invia un documento in revisione, con un commento facoltativo.
func (s *Server) portalDocReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Comment string `json:"comment"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if s.DocumentPlan == nil {
		s.EngineError(w, r, engine.ErrNotFound)
		return
	}
	s.portalDocJSON(w, r, p, false, func(tx pgx.Tx, actor engine.Actor) (*docplan.AuthorPage, error) {
		return s.DocumentPlan.AuthorSend(r.Context(), tx, actor, r.PathValue("ref"), in.Comment)
	})
}

// portalDocComplete segna come completata la redazione di un documento e restituisce la pagina aggiornata.
func (s *Server) portalDocComplete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.DocumentPlan == nil {
		s.EngineError(w, r, engine.ErrNotFound)
		return
	}
	s.portalDocJSON(w, r, p, false, func(tx pgx.Tx, actor engine.Actor) (*docplan.AuthorPage, error) {
		return s.DocumentPlan.AuthorComplete(r.Context(), tx, actor, r.PathValue("ref"))
	})
}
