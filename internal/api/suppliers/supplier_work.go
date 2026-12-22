package suppliers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/suppliers"
	"regia/internal/platform/auth"
)

func (s *Server) supplierWorkRoutes(mux *http.ServeMux) {
	const base = "/api/v1/supplier-portal/work"
	mux.HandleFunc("GET "+base, shared.InTenant(s.supplierWorkList))
	mux.HandleFunc("POST "+base, shared.InTenant(s.supplierWorkCreate))
	mux.HandleFunc("GET "+base+"/{ref}", shared.InTenant(s.supplierWorkGet))
	mux.HandleFunc("PATCH "+base+"/{ref}", shared.InTenant(s.supplierWorkUpdate))
	mux.HandleFunc("POST "+base+"/{ref}/transition", shared.InTenant(s.supplierWorkTransition))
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

// supplierWorkList elenca le story e i difetti delle applicazioni affidate al fornitore che chiama, i più recenti per primi. Solo per i fornitori.
func (s *Server) supplierWorkList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := suppliers.PortalWorkItems(r.Context(), tx, p.MemberID)
		return itemsResponse[suppliers.PortalWork]{Items: items}, err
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
	el, err := s.Engine.Get(ctx, tx, actor, id)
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
	views, err := s.Engine.Available(ctx, tx, actor, el)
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

// supplierWorkGet restituisce una story o un difetto di un'applicazione affidata, con le transizioni disponibili.
// Solo per i fornitori; fuori dal loro perimetro l'elemento risulta inesistente.
func (s *Server) supplierWorkGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*supplierWorkView, error) {
		return s.supplierWorkItem(r.Context(), tx, r, p, shared.SupplierActor(r, p, true))
	})
}

// supplierWorkUpdate modifica titolo e testo di una story o di un difetto di un'applicazione affidata, indicando la versione letta.
// Solo per i fornitori; fuori dal loro perimetro l'elemento risulta inesistente.
func (s *Server) supplierWorkUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	var in struct {
		Version  int     `json:"version"`
		Title    *string `json:"title"`
		BodyText *string `json:"body_text"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*supplierWorkView, error) {
		ctx, actor := r.Context(), shared.SupplierActor(r, p, true)
		v, err := s.supplierWorkItem(ctx, tx, r, p, actor)
		if err != nil {
			return nil, err
		}
		if in.Title != nil && strings.TrimSpace(*in.Title) == "" {
			return nil, engine.Required("title", "scrivi il titolo")
		}
		if _, err := s.Engine.Update(ctx, tx, actor, v.ID, engine.UpdateInput{Version: in.Version, Title: in.Title, BodyText: in.BodyText, Manual: true}); err != nil {
			return nil, err
		}
		return s.supplierWorkItem(ctx, tx, r, p, actor)
	})
}

// supplierWorkTransition porta una story o un difetto di un'applicazione affidata in un nuovo stato, con un commento.
// Solo per i fornitori, fuori dal loro perimetro l'elemento risulta inesistente.
func (s *Server) supplierWorkTransition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	var in struct {
		To      string `json:"to"`
		Comment string `json:"comment"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*supplierWorkView, error) {
		ctx, actor := r.Context(), shared.SupplierActor(r, p, true)
		v, err := s.supplierWorkItem(ctx, tx, r, p, actor)
		if err != nil {
			return nil, err
		}
		if _, err := s.Engine.Transition(ctx, tx, actor, v.ID, in.To, in.Comment, engine.TransitionOpts{}); err != nil {
			return nil, err
		}
		return s.supplierWorkItem(ctx, tx, r, p, actor)
	})
}

// supplierWorkCreate apre un difetto su un'applicazione affidata: lo spazio lo sceglie il server.
func (s *Server) supplierWorkCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	var in struct {
		Application string `json:"application"`
		Title       string `json:"title"`
		BodyText    string `json:"body_text"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*supplierWorkView, error) {
		ctx, actor := r.Context(), shared.SupplierActor(r, p, true)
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
		el, err := s.Engine.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: space, TypeKey: "bug", Title: strings.TrimSpace(in.Title), BodyText: in.BodyText})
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
