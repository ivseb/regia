package planning

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/planning"
	"regia/internal/platform/auth"
)

func (s *Server) getPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*planning.Plan, error) {
		return s.Planning.GetPlan(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) autoPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Replan bool   `json:"replan"`
		From   string `json:"from"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ch, err := s.Planning.AutoPlan(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Replan, in.From)
		return map[string]any{"changes": ch}, err
	})
}

func (s *Server) schedule(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Start   string `json:"start"`
		End     string `json:"end"`
		Cascade *bool  `json:"cascade"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	cascade := in.Cascade == nil || *in.Cascade
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ch, err := s.Planning.Schedule(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Start, in.End, cascade)
		return map[string]any{"changes": ch}, err
	})
}

func (s *Server) shiftRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Start string `json:"start"`
		End   string `json:"end"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ch, err := s.Planning.ShiftRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Start, in.End)
		return map[string]any{"changes": ch}, err
	})
}

func (s *Server) roadmap(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	actor, closed := shared.ActorOf(r, p), r.URL.Query().Get("closed") == "true"
	// La roadmap ordina tutte le richieste aperte del tenant: cache breve (swr.go).
	key := strings.Join([]string{"roadmap", p.TenantID, fmt.Sprint(actor.Has("element.read")), actor.MemberID, fmt.Sprint(closed)}, "|")
	s.Cache.Serve(s.State, w, r, p, key, true, 5*time.Second, func(ctx context.Context, tx pgx.Tx) (any, error) {
		items, err := s.Planning.Roadmap(ctx, tx, actor, closed)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) teamLoad(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Planning.Load(r.Context(), tx, shared.ActorOf(r, p), q.Get("from"), q.Get("to"))
		return map[string]any{"items": items}, err
	})
}
