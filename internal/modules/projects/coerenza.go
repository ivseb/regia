package projects

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
)

// Coerenza tra progetto, work package e richiesta (verifica di usabilità, G28) e scadenza del
// progetto (G27).
//
// Progetto, work package e richiesta d'origine andavano ognuno per conto suo: PRJ-1 «In
// pianificazione» con due work package «In corso», la richiesta ferma in Pianificazione con il suo
// «Avvia l'esecuzione», un progetto chiuso con la richiesta e i work package ancora aperti.
//
//   - Quando il progetto va in esecuzione la richiesta che è ancora prima dell'esecuzione la segue;
//     quando il progetto si chiude, la richiesta in esecuzione si chiude. Lo fa il motore, con un
//     passaggio di sistema del processo della richiesta: se il processo non lo prevede o un gate lo
//     blocca, la richiesta resta dov'è e la Panoramica lo dice.
//   - Il progetto annullato non tocca la richiesta (può continuare in un altro progetto) né i work
//     package: la Panoramica chiede di decidere.
//   - Coherence elenca ciò che non torna, con la voce o la richiesta da aprire.

// Coherence è una cosa che non torna tra progetto, work package, richieste e date.
type Coherence struct {
	// Code: wp_started_project_planning | open_wps_project_closed | request_behind |
	// request_open_project_closed | request_open_project_cancelled | request_closed_project_open |
	// items_outside_dates | deadline_after_regulatory.
	Code  string  `json:"code"`
	Count int     `json:"count"`
	Ref   *Ref    `json:"ref,omitempty"`   // la voce o la richiesta da aprire (la prima, se sono più)
	State string  `json:"state,omitempty"` // la fase della richiesta (o del primo work package partito)
	Date  *string `json:"date,omitempty"`  // la data che non torna
}

// coherence calcola i segnali di coerenza dal piano già caricato (e ristretto a ciò che l'attore legge).
func (s *Service) coherence(ctx context.Context, tx pgx.Tx, p *Plan) ([]Coherence, error) {
	out := []Coherence{}
	pc := p.Project.StateCategory
	projOffPath, err := s.offPath(ctx, tx, p.Project.ID)
	if err != nil {
		return nil, err
	}
	// Work package rispetto alla fase del progetto.
	var started, open []*Item
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind != TypeWorkPackage {
			continue
		}
		if pc == "todo" && it.StateCategory == "in_progress" {
			// La presa in carico è un prerequisito della pianificazione, non un avvio.
			m, _, err := s.eng.MeaningOfElement(ctx, tx, it.ID)
			if err != nil {
				return nil, err
			}
			if m == engine.MeaningAccettata {
				continue
			}
		}
		if it.StateCategory == "in_progress" || it.StateCategory == "done" {
			started = append(started, it)
		}
		if it.StateCategory != "done" && it.StateCategory != "cancelled" {
			open = append(open, it)
		}
	}
	if pc == "todo" && len(started) > 0 {
		out = append(out, Coherence{Code: "wp_started_project_planning", Count: len(started), Ref: itemRef(started[0]), State: started[0].State})
	}
	if (pc == "done" || pc == "cancelled") && len(open) > 0 {
		out = append(out, Coherence{Code: "open_wps_project_closed", Count: len(open), Ref: itemRef(open[0])})
	}
	// Richieste rispetto alla fase del progetto.
	for _, rq := range p.Project.Requests {
		if rq.Restricted {
			continue
		}
		req, err := s.eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, rq.ID)
		if err != nil {
			if errors.Is(err, engine.ErrNotFound) {
				continue
			}
			return nil, err
		}
		ref := &Ref{ID: rq.ID, Key: rq.Key, Title: rq.Title}
		rc := req.StateCategory
		reqOpen := rc != "done" && rc != "cancelled"
		switch {
		case pc == "done" && reqOpen:
			out = append(out, Coherence{Code: "request_open_project_closed", Count: 1, Ref: ref, State: req.State})
		case pc == "cancelled" && reqOpen:
			out = append(out, Coherence{Code: "request_open_project_cancelled", Count: 1, Ref: ref, State: req.State})
		case (pc == "todo" || pc == "in_progress") && !reqOpen:
			out = append(out, Coherence{Code: "request_closed_project_open", Count: 1, Ref: ref, State: req.State})
		case pc == "in_progress" && !projOffPath:
			behind, _, err := s.requestBehind(ctx, tx, req)
			if err != nil {
				return nil, err
			}
			if behind {
				out = append(out, Coherence{Code: "request_behind", Count: 1, Ref: ref, State: req.State})
			}
		}
	}
	// Date delle voci fuori dalle date del progetto.
	if ps, pe := parse(p.Project.Start), parse(p.Project.End); ps != nil && pe != nil {
		var outside []*Item
		for i := range p.Items {
			it := &p.Items[i]
			if it.StateCategory == "cancelled" || it.Restricted {
				continue
			}
			if st := parse(it.Start); st != nil && st.Before(*ps) {
				outside = append(outside, it)
			} else if en := parse(it.End); en != nil && en.After(*pe) {
				outside = append(outside, it)
			}
		}
		if len(outside) > 0 {
			out = append(out, Coherence{Code: "items_outside_dates", Count: len(outside), Ref: itemRef(outside[0])})
		}
	}
	// La scadenza del progetto dopo la scadenza normativa di una richiesta.
	if d, r := parse(p.Project.Deadline), parse(p.Project.RequestTarget); d != nil && r != nil && p.Project.RequestTargetKind == "regulatory" && d.After(*r) {
		out = append(out, Coherence{Code: "deadline_after_regulatory", Count: 1, Date: p.Project.RequestTarget})
	}
	return out, nil
}

func itemRef(it *Item) *Ref {
	if it.Restricted {
		return &Ref{ID: it.ID, Key: it.Key}
	}
	return &Ref{ID: it.ID, Key: it.Key, Title: it.Title}
}

// offPath dice se l'elemento è in una fase fuori dal percorso (Sospeso).
func (s *Service) offPath(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	el, err := s.eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, id)
	if err != nil {
		return false, err
	}
	states, _, err := s.eng.Phases(ctx, tx, el)
	if err != nil {
		return false, err
	}
	for _, st := range states {
		if el.StateID != nil && st.ID == *el.StateID {
			return st.OffPath, nil
		}
	}
	return false, nil
}

// execState è la fase «di esecuzione» del processo della richiesta: l'ultima fase in corso del
// percorso principale prima della prima fase conclusa (nel processo di partenza, «In esecuzione»).
// Restituisce anche la posizione della richiesta sul percorso (-1 se è fuori percorso).
func execState(states []engine.State, stateID string) (exec engine.State, execAt, cur int) {
	execAt, cur = -1, -1
	path, done := 0, false
	for _, st := range states {
		if st.OffPath {
			continue
		}
		if st.ID == stateID {
			cur = path
		}
		if st.Category == "done" {
			done = true
		}
		if !done && st.Category == "in_progress" {
			exec, execAt = st, path
		}
		path++
	}
	return exec, execAt, cur
}

// requestBehind: la richiesta è sul percorso prima della sua fase di esecuzione.
func (s *Service) requestBehind(ctx context.Context, tx pgx.Tx, req *engine.Element) (bool, string, error) {
	if req.StateID == nil {
		return false, "", nil
	}
	states, _, err := s.eng.Phases(ctx, tx, req)
	if err != nil {
		return false, "", err
	}
	exec, execAt, cur := execState(states, *req.StateID)
	return execAt >= 0 && cur >= 0 && cur < execAt, exec.Name, nil
}

// firstDone è la prima fase conclusa del percorso principale (nel processo di partenza «Chiusa»).
func firstDone(states []engine.State) string {
	for _, st := range states {
		if !st.OffPath && st.Category == "done" {
			return st.Name
		}
	}
	return ""
}

// projectMoved allinea le richieste del progetto quando il progetto va in esecuzione o si chiude.
// Ogni passaggio sta in un savepoint: se il processo della richiesta non lo consente (passaggio
// mancante, gate, campi obbligatori) la richiesta resta dov'è e la Panoramica lo segnala.
func (s *Service) projectMoved(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	el := ev.Element
	if ev.System || (el.StateCategory != "in_progress" && el.StateCategory != "done") {
		return nil
	}
	if el.StateCategory == "in_progress" {
		if off, err := s.offPath(ctx, tx, el.ID); err != nil || off {
			return err
		}
	}
	rows, err := tx.Query(ctx, "select request_id::text from project_requests where project_id = $1 order by created_at", el.ID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	sys := sysActor(ev.Actor)
	for _, id := range ids {
		req, err := s.eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, id)
		if err != nil {
			if errors.Is(err, engine.ErrNotFound) {
				continue
			}
			return err
		}
		if req.StateID == nil || req.StateCategory == "done" || req.StateCategory == "cancelled" {
			continue
		}
		states, _, err := s.eng.Phases(ctx, tx, req)
		if err != nil {
			return err
		}
		target := ""
		exec, execAt, cur := execState(states, *req.StateID)
		switch el.StateCategory {
		case "in_progress":
			if execAt >= 0 && cur >= 0 && cur < execAt {
				target = exec.Name
			}
		case "done":
			if cur >= 0 {
				target = firstDone(states)
			}
		}
		if target == "" || strings.EqualFold(target, req.State) {
			continue
		}
		sp, err := tx.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := s.eng.Transition(ctx, sp, sys, req.ID, target, "", engine.TransitionOpts{System: true}); err != nil {
			if rbErr := sp.Rollback(ctx); rbErr != nil {
				return rbErr
			}
			continue
		}
		if err := sp.Commit(ctx); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, req.ID, ev.Actor.MemberID, "project", "aligned", map[string]any{"project": el.Key, "to": target}, nil); err != nil {
			return err
		}
	}
	return nil
}

// SetDeadline imposta la scadenza del progetto ("" la toglie: torna a valere quella delle richieste).
func (s *Service) SetDeadline(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, deadline string) (*Plan, error) {
	el, err := s.project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canPlan(ctx, tx, actor, el.ID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	var d *time.Time
	if deadline = strings.TrimSpace(deadline); deadline != "" {
		v, err := calendar.Parse(deadline)
		if err != nil {
			return nil, engine.DateInvalid("deadline", "data non valida, formato AAAA-MM-GG")
		}
		d = &v
	}
	if _, err := tx.Exec(ctx, "update ext_project set deadline = $2 where element_id = $1", el.ID, d); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "project", "deadline", map[string]any{"deadline": deadline}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "project.deadline", EntityType: TypeProject, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"deadline": deadline}}); err != nil {
		return nil, err
	}
	return s.GetPlan(ctx, tx, actor, el.ID)
}

// RequestCandidate è una richiesta che si può collegare al progetto (F4).
type RequestCandidate struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	State string `json:"state"`
}

// RequestCandidates elenca le richieste approvate, senza progetto, che l'attore legge: quelle che
// «Collega una richiesta» propone nel selettore (verifica di usabilità, F4). Solo per chi pianifica.
func (s *Service) RequestCandidates(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, q string) ([]RequestCandidate, error) {
	el, err := s.project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := canPlan(ctx, tx, actor, el.ID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	rows, err := tx.Query(ctx, `select e.id::text from elements e
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = $1
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		  and coalesce(o.category, '') not in ('done', 'cancelled')
		  and not exists (select 1 from project_requests pr where pr.request_id = e.id)
		  and ($2 = '' or e.title ilike '%' || $2 || '%' or (e.ref) ilike $2 || '%')
		order by e.number desc limit 200`, RequestType, likeEscape(strings.TrimSpace(q)))
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := []RequestCandidate{}
	rd := s.reader(actor)
	for _, id := range ids {
		if ok, err := rd.can(ctx, tx, id); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		req, err := s.eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, id)
		if err != nil {
			return nil, err
		}
		ok, err := requestApproved(ctx, tx, req)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, RequestCandidate{ID: req.ID, Key: req.Key, Title: req.Title, State: req.State})
		}
		if len(out) >= 50 {
			break
		}
	}
	return out, nil
}

// likeEscape protegge % e _ nei filtri ilike.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s)
}
