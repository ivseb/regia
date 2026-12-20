package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/suppliers"
	"regia/internal/platform/auth"
)

// Il lavoro nel portale del fornitore: story e difetti delle sole applicazioni affidate, oggi.
//
// Sono rotte apposite sotto /api/v1/supplier-portal/work e non le rotte generiche degli elementi: il
// confine del fornitore resta «nega tutto tranne» e nessuna ricerca o lettura per chiave si apre.
// Ogni chiamata ricontrolla nel database che l'elemento sia collegato a un'applicazione del perimetro
// (suppliers.PortalWorkID), quindi alla scadenza dell'affidamento le rotte rispondono 404 dalla richiesta
// successiva. Delle persone resta il nome dell'assegnatario.

func (s *Server) supplierWorkRoutes(mux *http.ServeMux) {
	const base = "/api/v1/supplier-portal/work"
	mux.HandleFunc("GET "+base, inTenant(s.supplierWorkList))
	mux.HandleFunc("POST "+base, inTenant(s.supplierWorkCreate))
	mux.HandleFunc("GET "+base+"/{ref}", inTenant(s.supplierWorkGet))
	mux.HandleFunc("PATCH "+base+"/{ref}", inTenant(s.supplierWorkUpdate))
	mux.HandleFunc("POST "+base+"/{ref}/transition", inTenant(s.supplierWorkTransition))
}

// supplierWorkPath dice se il percorso è una rotta del lavoro del portale, con il metodo ammesso.
func supplierWorkPath(method, path string) bool {
	const base = "/api/v1/supplier-portal/work"
	rest, ok := strings.CutPrefix(path, base)
	if !ok {
		return false
	}
	if rest == "" {
		return method == http.MethodGet || method == http.MethodPost
	}
	ref, action, hasAction := strings.Cut(strings.TrimPrefix(rest, "/"), "/")
	if !strings.HasPrefix(rest, "/") || ref == "" {
		return false
	}
	switch {
	case !hasAction:
		return method == http.MethodGet || method == http.MethodPatch
	case action == "transition":
		return method == http.MethodPost
	}
	return false
}

type supplierWorkView struct {
	ID            string                   `json:"id"`
	Key           string                   `json:"key"`
	Type          string                   `json:"type"`
	TypeName      string                   `json:"type_name"`
	Title         string                   `json:"title"`
	Body          string                   `json:"body_text"`
	State         string                   `json:"state"`
	StateCategory string                   `json:"state_category"`
	Version       int                      `json:"version"`
	Assignee      *string                  `json:"assignee"`
	AppKey        string                   `json:"application_key"`
	AppTitle      string                   `json:"application_title"`
	Transitions   []supplierWorkTransition `json:"transitions"`
}

type supplierWorkTransition struct {
	To              string `json:"to"`
	Label           string `json:"label"`
	CommentRequired bool   `json:"comment_required"`
}

func (s *Server) supplierWorkList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := suppliers.PortalWorkItems(r.Context(), tx, p.MemberID)
		return map[string]any{"items": items}, err
	})
}

// supplierWorkItem controlla il perimetro e restituisce l'elemento letto dal motore.
func (s *Server) supplierWorkItem(ctx context.Context, tx pgx.Tx, r *http.Request, p *auth.Principal, actor engine.Actor) (*supplierWorkView, error) {
	id, appKey, appTitle, err := suppliers.PortalWorkID(ctx, tx, p.MemberID, r.PathValue("ref"))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	el, err := s.eng.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	v := &supplierWorkView{ID: el.ID, Key: el.Key, Type: el.TypeKey, TypeName: el.TypeName, Title: el.Title, Body: el.BodyText,
		State: el.State, StateCategory: el.StateCategory, Version: el.Version, AppKey: appKey, AppTitle: appTitle,
		Transitions: []supplierWorkTransition{}}
	if el.AssigneeID != nil {
		if v.Assignee, err = suppliers.MemberName(ctx, tx, *el.AssigneeID); err != nil {
			return nil, err
		}
	}
	views, err := s.eng.Available(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	for _, t := range views {
		if len(t.Blocked) == 0 && len(t.Missing) == 0 {
			v.Transitions = append(v.Transitions, supplierWorkTransition{To: t.To, Label: t.Label, CommentRequired: t.CommentRequired})
		}
	}
	return v, nil
}

func (s *Server) supplierWorkGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*supplierWorkView, error) {
		return s.supplierWorkItem(r.Context(), tx, r, p, supplierActor(r, p, true))
	})
}

func (s *Server) supplierWorkUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	var in struct {
		Version  int     `json:"version"`
		Title    *string `json:"title"`
		BodyText *string `json:"body_text"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*supplierWorkView, error) {
		ctx, actor := r.Context(), supplierActor(r, p, true)
		v, err := s.supplierWorkItem(ctx, tx, r, p, actor)
		if err != nil {
			return nil, err
		}
		if in.Title != nil && strings.TrimSpace(*in.Title) == "" {
			return nil, engine.Required("title", "scrivi il titolo")
		}
		if _, err := s.eng.Update(ctx, tx, actor, v.ID, engine.UpdateInput{Version: in.Version, Title: in.Title, BodyText: in.BodyText, Manual: true}); err != nil {
			return nil, err
		}
		return s.supplierWorkItem(ctx, tx, r, p, actor)
	})
}

func (s *Server) supplierWorkTransition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	var in struct {
		To      string `json:"to"`
		Comment string `json:"comment"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*supplierWorkView, error) {
		ctx, actor := r.Context(), supplierActor(r, p, true)
		v, err := s.supplierWorkItem(ctx, tx, r, p, actor)
		if err != nil {
			return nil, err
		}
		if _, err := s.eng.Transition(ctx, tx, actor, v.ID, in.To, in.Comment, engine.TransitionOpts{}); err != nil {
			return nil, err
		}
		return s.supplierWorkItem(ctx, tx, r, p, actor)
	})
}

// supplierWorkCreate apre un difetto su un'applicazione affidata: lo spazio lo sceglie il server.
func (s *Server) supplierWorkCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	var in struct {
		Application string `json:"application"`
		Title       string `json:"title"`
		BodyText    string `json:"body_text"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*supplierWorkView, error) {
		ctx, actor := r.Context(), supplierActor(r, p, true)
		if strings.TrimSpace(in.Title) == "" {
			return nil, engine.Required("title", "scrivi il titolo")
		}
		appID, space, err := suppliers.CreateSpace(ctx, tx, p.MemberID, strings.TrimSpace(in.Application))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		if space == "" {
			return nil, engine.InvalidCode("validation.supplier_work.no_space", "application", "l'applicazione non ha ancora uno spazio di lavoro")
		}
		el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: space, TypeKey: "bug", Title: strings.TrimSpace(in.Title), BodyText: in.BodyText})
		if err != nil {
			return nil, err
		}
		if err := suppliers.LinkToApp(ctx, tx, el.ID, appID, p.MemberID); err != nil {
			return nil, err
		}
		r.SetPathValue("ref", el.ID)
		return s.supplierWorkItem(ctx, tx, r, p, actor)
	})
}
