package demand

import (
	"context"
	"net/http"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
)

const (
	estimateNudgeEvent = "estimate_nudge"
	estimateNudgeAgain = 24 * time.Hour
)

type awaitedEstimate struct {
	Key         string `json:"key"`
	Application string `json:"application"`
	Team        string `json:"team"`
	// Who: il referente del team sull'impatto (o il responsabile del team); vuoto se nessuno.
	Who string `json:"who"`
	// Nudged: il referente è già stato sollecitato nelle ultime 24 ore.
	Nudged bool `json:"nudged"`
	// CanNudge: chi guarda può sollecitare (c'è qualcuno da avvisare e non è lui).
	CanNudge bool `json:"can_nudge"`

	id       string
	memberID string
}

type nudgeOut struct {
	Sent    int  `json:"sent"`
	Already bool `json:"already"`
}

func (s *Server) estimatesAwaitedRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/elements/{ref}/estimates-awaited", shared.InTenant(s.estimatesAwaited))
	mux.HandleFunc("POST /api/v1/elements/{ref}/estimates-awaited/{impact}/nudge", shared.InTenant(s.nudgeEstimate))
}

// estimatesAwaited elenca gli impatti aperti della richiesta che aspettano ancora una stima, con team e referente.
func (s *Server) estimatesAwaited(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[awaitedEstimate], error) {
		items, err := s.awaitedEstimates(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return itemsOut[awaitedEstimate]{Items: items}, err
	})
}

// awaitedEstimates: gli impatti aperti della richiesta senza stima, con team e referente.
func (s *Server) awaitedEstimates(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]awaitedEstimate, error) {
	el, err := s.Engine.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	rows, err := demand.AwaitedImpacts(ctx, tx, el.ID, notify.KindReferent, estimateNudgeEvent, estimateNudgeAgain.Seconds())
	if err != nil {
		return nil, err
	}
	items := make([]awaitedEstimate, 0, len(rows))
	for _, x := range rows {
		a := awaitedEstimate{Key: x.Key, Application: x.Application, Team: x.Team, Who: x.Who, Nudged: x.Nudged, id: x.ID, memberID: x.MemberID}
		a.CanNudge = a.memberID != "" && a.memberID != actor.MemberID && actor.MemberID != ""
		items = append(items, a)
	}
	return items, nil
}

// nudgeEstimate sollecita il referente di un impatto a dare la stima attesa.
func (s *Server) nudgeEstimate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (nudgeOut, error) {
		ctx, actor := r.Context(), shared.ActorOf(r, p)
		var out nudgeOut
		items, err := s.awaitedEstimates(ctx, tx, actor, r.PathValue("ref"))
		if err != nil {
			return out, err
		}
		for _, a := range items {
			if a.Key != r.PathValue("impact") {
				continue
			}
			if !a.CanNudge {
				return out, engine.ErrForbidden
			}
			if a.Nudged {
				out.Already = true
				return out, nil
			}
			req, err := s.Engine.Get(ctx, tx, actor, r.PathValue("ref"))
			if err != nil {
				return out, err
			}
			sent, err := notify.EmitReferent(ctx, tx, a.id, actor.MemberID, a.memberID,
				estimateReminder{Event: estimateNudgeEvent, Request: req.Key, RequestTitle: req.Title, Application: a.Application})
			out.Sent = len(sent)
			return out, err
		}
		return out, engine.ErrNotFound
	})
}
