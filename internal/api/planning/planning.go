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

// getPlan restituisce il piano di una richiesta.
func (s *Server) getPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*planning.Plan, error) {
		return s.Planning.GetPlan(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// autoPlan dà le date agli impatti di una richiesta che ne sono privi, o a tutti con replan, rispettando le dipendenze, e restituisce le modifiche fatte.
// La durata è la stima divisa per la capacità giornaliera del team.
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
		return changesOut{Changes: ch}, err
	})
}

// schedule sposta o ridimensiona un impatto e restituisce tutte le modifiche.
// Con cascade (attivo se non indicato) gli impatti che ne dipendono slittano in avanti quanto serve, mantenendo la loro durata in giorni lavorativi.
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
		return changesOut{Changes: ch}, err
	})
}

// shiftRequest sposta l'intera richiesta, finestra e impatti, e restituisce le modifiche fatte; senza impatti pianificati imposta la finestra indicata.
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
		return changesOut{Changes: ch}, err
	})
}

// roadmap elenca le richieste aperte, o tutte con closed=true, con finestra, fasi e scadenze.
// Chi legge solo alcune unità vede le richieste del proprio perimetro.
func (s *Server) roadmap(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	actor, closed := shared.ActorOf(r, p), r.URL.Query().Get("closed") == "true"
	// La roadmap ordina tutte le richieste aperte del tenant: cache breve (swr.go).
	key := strings.Join([]string{"roadmap", p.TenantID, fmt.Sprint(actor.Has("element.read")), actor.MemberID, fmt.Sprint(closed)}, "|")
	s.Cache.Serve(s.State, w, r, p, key, true, 5*time.Second, func(ctx context.Context, tx pgx.Tx) (any, error) {
		items, err := s.Planning.Roadmap(ctx, tx, actor, closed)
		return roadmapOut{Items: items}, err
	})
}

// teamLoad restituisce il carico dei team per settimana nel periodo indicato (from, to): la stima di ogni impatto pianificato distribuita sui giorni lavorativi, accanto alla capacità della settimana, festività escluse.
func (s *Server) teamLoad(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Planning.Load(r.Context(), tx, shared.ActorOf(r, p), q.Get("from"), q.Get("to"))
		return loadOut{Items: items}, err
	})
}

// Risposte dell'area: l'elenco degli spostamenti applicati, la roadmap e il carico dei team.
type changesOut struct {
	Changes []planning.Change `json:"changes"`
}

type roadmapOut struct {
	Items []planning.RequestWindow `json:"items"`
}

type loadOut struct {
	Items []planning.TeamLoad `json:"items"`
}
