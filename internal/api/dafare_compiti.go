package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
)

// Verifica per compiti («Partenza e Da fare»): il lavoro che aspetta la persona e che «Da fare» non
// mostrava ancora, ognuno con il pulsante che porta dove si fa.
//
//	risks       rischi da valutare o da trattare, per il titolare e per il comitato che li valuta
//	meetings    sedute da preparare, convocare, registrare e verbalizzare (presidente e segretario)
//	audit_watch richieste dell'auditor aperte nel perimetro, in sola lettura per la compliance
//
// In più: la richiesta approvata il cui progetto è appena nato non propone «Avvia l'esecuzione» ma
// «Imposta il progetto» (projectToSetUp), e dopo «Accetta il work package» «Da fare» dice quale epic
// è nato e su quale board (GET /api/v1/todo/born-epics/{ref}).

// ---------------------------------------------------------------------
// Rischi da valutare o da trattare

func (s *Server) todoRisks(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if actor.MemberID == "" || !actor.Has("element.read") {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		with mine as (
			select sh.element_id, r.key, sh.member_id is not null personal
			from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
			where r.key in ('risk_owner', 'risk_committee') and (sh.member_id = $1 or sh.group_id in (select member_groups($1))))
		select e.id::text, e.ref, e.title, coalesce(o.name, ''), coalesce(o.category, ''),
		       x.treatment, x.treatment_due, x.review_due, coalesce(x.acceptance_stage, ''),
		       coalesce(rm.display_name, ''), e.created_at, e.updated_at,
		       exists (select 1 from mine where mine.element_id = e.id and mine.key = 'risk_owner'),
		       exists (select 1 from mine where mine.element_id = e.id and mine.key = 'risk_committee'),
		       exists (select 1 from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		               where sh.element_id = e.id and r.key = 'risk_owner')
		from ext_risk x
		join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and e.resolved_at is null and not e.is_draft
		     and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join members rm on rm.tenant_id = e.tenant_id and rm.id = coalesce(e.reporter_id, e.created_by)
		where e.id in (select element_id from mine)
		order by e.created_at limit 300`, actor.MemberID)
	if err != nil {
		return nil, err
	}
	today := time.Now().UTC().Format(time.DateOnly)
	day := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.Format(time.DateOnly)
	}
	var out []todoItem
	var (
		id, key, title, phase, cat, acceptance, by string
		treatment                                  *string
		treatDue, reviewDue                        *time.Time
		created, updated                           time.Time
		owner, committee, hasOwner                 bool
	)
	_, err = pgx.ForEachRow(rows, []any{&id, &key, &title, &phase, &cat, &treatment, &treatDue, &reviewDue, &acceptance, &by, &created, &updated,
		&owner, &committee, &hasOwner}, func() error {
		if acceptance == "pending" || cat == "done" || cat == "cancelled" {
			return nil // l'accettazione la decidono gli approvatori («Decisioni»)
		}
		it := todoItem{ID: id, Key: key, Title: title, State: phase}
		ph := strings.ToLower(phase)
		// Le variabili della riga si riusano: le date si copiano.
		c, u := created, updated
		switch {
		case cat == "todo":
			// Appena segnalato: lo valutano il titolare e il comitato.
			it.Kind, it.By = "risk_assess", by
			it.Since = &c
		case treatment == nil || ph == "valutato":
			it.Kind = "risk_treat"
			it.Since = &u
		case treatDue != nil && day(treatDue) < today && ph == "in trattamento":
			it.Kind, it.Due, it.Late = "risk_treatment_late", day(treatDue), true
		case reviewDue != nil && day(reviewDue) <= today:
			it.Kind, it.Due, it.Late = "risk_review", day(reviewDue), day(reviewDue) < today
		default:
			return nil
		}
		// Il comitato valuta i rischi nuovi; il resto è del titolare, o del comitato finché non c'è.
		if !owner && !(committee && (it.Kind == "risk_assess" || !hasOwner)) {
			return nil
		}
		out = append(out, it)
		return nil
	})
	return out, err
}

// ---------------------------------------------------------------------
// Sedute degli organi

// quietWindowDays: una finestra di seduta senza prenotazioni entra in «Da fare» solo quando mancano meno
// di questi giorni; prima è rumore (verifica di usabilità, P8). Le finestre ancora quiete si contano in una riga.
const quietWindowDays = 3

func (s *Server) todoMeetings(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, int, error) {
	if actor.MemberID == "" || !actor.Has("element.read") {
		return nil, 0, nil
	}
	rows, err := tx.Query(ctx, `
		select m.id::text, m.title, b.name, m.status, m.scheduled_at, m.held_at,
		       b.chair_id is not distinct from $1::uuid, b.secretary_id is not distinct from $1::uuid,
		       (select count(*) from meeting_items i where i.tenant_id = m.tenant_id and i.meeting_id = m.id)::int,
		       coalesce(btrim(m.minutes_text), '') <> '',
		       (select count(*) from meeting_items i where i.tenant_id = m.tenant_id and i.meeting_id = m.id and not i.proposed)::int
		         + (select count(*) from meeting_bookings k where k.tenant_id = m.tenant_id and k.meeting_id = m.id and k.status = 'booked')::int
		from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id and not b.archived
		where (b.chair_id = $1 or b.secretary_id = $1) and m.status in ('planned', 'convened', 'held')
		order by m.scheduled_at limit 100`, actor.MemberID)
	if err != nil {
		return nil, 0, err
	}
	now := time.Now()
	quiet := 0
	var out []todoItem
	var (
		id, title, body, status string
		at                      time.Time
		held                    *time.Time
		chair, secretary        bool
		items                   int
		minutes                 bool
		// own: punti messi da una persona e prenotazioni attive; i punti composti dal sistema non contano (P8).
		own int
	)
	_, err = pgx.ForEachRow(rows, []any{&id, &title, &body, &status, &at, &held, &chair, &secretary, &items, &minutes, &own}, func() error {
		it := todoItem{ID: id, Title: title, Context: body, State: status, Due: at.UTC().Format(time.RFC3339)}
		if it.Title == "" {
			it.Title = body
		}
		var since *time.Time
		if held != nil {
			h := *held // la variabile della riga si riusa
			since = &h
		}
		switch {
		case status == "held" && chair:
			it.Kind, it.Since, it.Due = "meeting_approve", since, ""
		case status == "held" && !minutes:
			it.Kind, it.Since, it.Due = "meeting_minutes", since, ""
		case status == "held":
			return nil // il verbale è scritto: tocca al presidente
		case at.Before(now):
			// La data è passata e la seduta non risulta svolta: presenze, decisioni, poi il verbale.
			it.Kind, it.Late = "meeting_record", true
		case own == 0 && status == "planned" && at.After(now.AddDate(0, 0, quietWindowDays)):
			// Finestra pubblicata, senza prenotazioni né punti messi da una persona, ancora lontana: una riga sola
			// in «Da fare». Anche se il sistema ha già composto l'ordine del giorno, non c'è niente da convocare (P8).
			quiet++
			return nil
		case items == 0:
			it.Kind = "meeting_agenda"
		case status == "planned":
			it.Kind = "meeting_convene"
		default:
			return nil
		}
		out = append(out, it)
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	props, err := s.todoCommitteeProposals(ctx, tx, actor)
	return append(props, out...), quiet, err
}

// todoCommitteeProposals (C33): le richieste proposte a un organo di cui sono segretario (o presidente, se
// manca il segretario) e che attendono di essere messe all'ordine del giorno. Sparisce quando il punto
// è aggiunto o la proposta è respinta.
func (s *Server) todoCommitteeProposals(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	rows, err := tx.Query(ctx, `
		select p.id::text, e.ref, e.title, b.name, p.ask, coalesce(pb.display_name, ''), p.created_at,
		       coalesce(nm.id::text, ''), coalesce(to_char(nm.scheduled_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '')
		from meeting_proposals p
		join governance_bodies b on b.tenant_id = p.tenant_id and b.id = p.body_id and not b.archived
		join elements e on e.tenant_id = p.tenant_id and e.id = p.element_id and e.deleted_at is null
		     and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join members pb on pb.tenant_id = p.tenant_id and pb.id = p.proposed_by
		left join lateral (select m.id, m.scheduled_at from meetings m where m.tenant_id = b.tenant_id and m.body_id = b.id
		     and m.status in ('planned', 'convened') and m.scheduled_at >= now() order by m.scheduled_at limit 1) nm on true
		where p.status = 'open' and (b.secretary_id = $1 or (b.secretary_id is null and b.chair_id = $1))
		order by p.created_at`, actor.MemberID)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	var (
		id, key, title, body, ask, by, nextID, nextAt string
		at                                            time.Time
	)
	_, err = pgx.ForEachRow(rows, []any{&id, &key, &title, &body, &ask, &by, &at, &nextID, &nextAt}, func() error {
		since := at
		out = append(out, todoItem{Kind: "meeting_proposal", ID: id, Key: key, Title: title, Context: body, ContextID: nextID, Due: nextAt,
			Note: ask, By: by, Since: &since})
		return nil
	})
	return out, err
}

// ---------------------------------------------------------------------
// Richieste dell'auditor nel perimetro (sola lettura)

func (s *Server) todoAuditWatch(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.grc == nil {
		return nil, nil
	}
	reqs, err := s.grc.OpenRequests(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, q := range reqs {
		at := q.RequestedAt
		out = append(out, todoItem{Kind: "audit_watch", ID: q.ID, Title: q.Title, Context: q.Control.Title, ContextKey: q.Control.Key, ContextID: q.Control.ID,
			Due: q.Due, Late: q.Overdue, By: q.RequestedBy, Since: &at, Note: q.Engagement, Assignee: q.Assignee})
	}
	return out, nil
}

// ---------------------------------------------------------------------
// Progetto appena nato dalla richiesta

// projectToSetUp: il progetto nato dalla richiesta, se è ancora da impostare (in pianificazione,
// senza PM o senza piano). Finché è così «Avvia l'esecuzione» della richiesta è prematuro: il passo
// giusto è impostare il progetto.
func projectToSetUp(ctx context.Context, tx pgx.Tx, requestID string) (*todoItem, error) {
	var it todoItem
	err := tx.QueryRow(ctx, `select p.id::text, p.ref, p.title
		from project_requests pr
		join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
		join spaces s on s.tenant_id = p.tenant_id and s.id = p.space_id
		join options o on o.tenant_id = p.tenant_id and o.id = p.state_id and o.category = 'todo'
		where pr.request_id = $1 and (
		  not exists (select 1 from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
		              where sh.element_id = p.id)
		  or not exists (select 1 from ext_work_package w where w.tenant_id = p.tenant_id and w.project_id = p.id
		                 union all select 1 from ext_plan_activity a where a.tenant_id = p.tenant_id and a.project_id = p.id
		                 union all select 1 from ext_milestone mi where mi.tenant_id = p.tenant_id and mi.project_id = p.id))
		order by p.created_at limit 1`, requestID).Scan(&it.ContextID, &it.ContextKey, &it.Context)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &it, nil
}

// projectOfRequest: il progetto nato dalla richiesta, se c'è ed è ancora aperto. Quando c'è, l'esecuzione
// si avvia sul progetto e la richiesta «avanza con il progetto» (project_follow).
func projectOfRequest(ctx context.Context, tx pgx.Tx, requestID string) (*todoItem, error) {
	var it todoItem
	err := tx.QueryRow(ctx, `select p.id::text, p.ref, p.title
		from project_requests pr
		join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null and p.resolved_at is null
		     and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
		where pr.request_id = $1
		order by p.created_at limit 1`, requestID).Scan(&it.ContextID, &it.ContextKey, &it.Context)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &it, nil
}

// ---------------------------------------------------------------------
// Epic nati da un work package

type bornEpic struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Board string `json:"board"`
}

// bornEpics: gli epic del work package (o del suo impatto), con la board su cui stanno. Dopo
// «Accetta il work package» «Da fare» porta all'epic appena nato, dove si aggiungono le story.
func (s *Server) bornEpics(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		el, err := s.eng.Get(ctx, tx, actorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		ids, err := work.EpicsOfWorkPackage(ctx, tx, el.ID)
		if err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, `select e.ref, e.title, s.name from elements e
			join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
			where e.id = any($1::uuid[]) and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
			order by e.created_at desc`, ids)
		if err != nil {
			return nil, err
		}
		items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[bornEpic])
		if items == nil {
			items = []bornEpic{}
		}
		return map[string]any{"items": items}, err
	})
}

// ---------------------------------------------------------------------
// Menu: «Comitati» per chi siede in un organo

// sitsInBody: il membro è presidente, segretario o membro di un organo attivo.
func sitsInBody(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	bodies, err := bodiesOf(ctx, tx, memberID)
	return len(bodies) > 0, err
}
