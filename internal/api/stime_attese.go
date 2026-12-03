package api

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/auth"
)

// Stime attese dai team (verifica per compiti, ondata 2). Il passaggio della richiesta fermo per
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
	rows, err := tx.Query(ctx, `select e.id::text, s.key || '-' || e.number, coalesce(ap.title, ''), coalesce(t.name, ''),
			coalesce(ref.id::text, tl.id::text, ''), coalesce(ref.display_name, tl.display_name, ''),
			exists (select 1 from notifications n where n.element_id = e.id and n.kind = $2 and n.payload->>'event' = $3
				and n.created_at > now() - make_interval(secs => $4))
		from ext_impact x
		join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
			and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join elements ap on ap.tenant_id = x.tenant_id and ap.id = x.application_id
			and (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id))
		left join teams t on t.tenant_id = x.tenant_id and t.id = x.team_id
		left join members tl on tl.tenant_id = t.tenant_id and tl.id = t.lead_id and tl.status = 'active'
		left join lateral (select m.id, m.display_name from stakeholders sh
			join stakeholder_roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'team_lead'
			join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id and m.status = 'active'
			where sh.element_id = e.id order by sh.created_at limit 1) ref on true
		where x.request_id = $1 and x.estimate_effort_days is null and coalesce(o.category, '') not in ('done', 'cancelled')
		order by e.number`, el.ID, notify.KindReferent, estimateNudgeEvent, estimateNudgeAgain.Seconds())
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (awaitedEstimate, error) {
		var a awaitedEstimate
		err := r.Scan(&a.id, &a.Key, &a.Application, &a.Team, &a.memberID, &a.Who, &a.Nudged)
		a.CanNudge = a.memberID != "" && a.memberID != actor.MemberID && actor.MemberID != ""
		return a, err
	})
	if items == nil {
		items = []awaitedEstimate{}
	}
	return items, err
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
