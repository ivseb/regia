package api

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
)

// Stime attese dai team. Il passaggio della richiesta fermo per
// «ci sono impatti sulle applicazioni ancora da stimare» rimandava all'analisi, cioè alla scheda già
// aperta, senza dire chi deve stimare. Ora il blocco dice, impatto per impatto, quale team e quale
// referente deve dare la stima («Stima attesa dal team Payments (Davide Costa)»), e chi segue la
// richiesta può sollecitarlo: il referente riceve un avviso (tipo «referent», evento «estimate_nudge»).
// Un secondo sollecito sullo stesso impatto nello stesso giorno non avvisa di nuovo.
//
//	GET  /api/v1/elements/{ref}/estimates-awaited               → {items}
//	POST /api/v1/elements/{ref}/estimates-awaited/{impact}/nudge → {sent, already}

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
	mux.HandleFunc("GET /api/v1/elements/{ref}/estimates-awaited", inTenant(s.estimatesAwaited))
	mux.HandleFunc("POST /api/v1/elements/{ref}/estimates-awaited/{impact}/nudge", inTenant(s.nudgeEstimate))
}

func (s *Server) estimatesAwaited(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string]any, error) {
		items, err := s.awaitedEstimates(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
		return map[string]any{"items": items}, err
	})
}

// awaitedEstimates: gli impatti aperti della richiesta senza stima, con team e referente.
func (s *Server) awaitedEstimates(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]awaitedEstimate, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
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

func (s *Server) nudgeEstimate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (nudgeOut, error) {
		ctx, actor := r.Context(), actorOf(r, p)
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
			req, err := s.eng.Get(ctx, tx, actor, r.PathValue("ref"))
			if err != nil {
				return out, err
			}
			sent, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: a.id, ActorID: actor.MemberID, Members: []string{a.memberID},
				Payload: map[string]any{"event": estimateNudgeEvent, "request": req.Key, "request_title": req.Title, "application": a.Application}})
			out.Sent = len(sent)
			return out, err
		}
		return out, engine.ErrNotFound
	})
}
