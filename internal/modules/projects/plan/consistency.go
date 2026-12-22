package plan

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
)

// Coerenza tra progetto, work package e richiesta e scadenza del
// progetto.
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
	Code  string    `json:"code"`
	Count int       `json:"count"`
	Ref   *core.Ref `json:"ref,omitempty"`   // la voce o la richiesta da aprire (la prima, se sono più)
	State string    `json:"state,omitempty"` // la fase della richiesta (o del primo work package partito)
	Date  *string   `json:"date,omitempty"`  // la data che non torna
}

// workPackageCoherence confronta i work package con la fase del progetto: avviati a progetto in pianificazione, aperti a progetto chiuso.
func (s *Service) workPackageCoherence(ctx context.Context, tx pgx.Tx, p *core.Plan, pc string) ([]Coherence, error) {
	out := []Coherence{}
	var started, open []*core.Item
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind != core.TypeWorkPackage {
			continue
		}
		if pc == "todo" && it.StateCategory == "in_progress" {
			// La presa in carico è un prerequisito della pianificazione, non un avvio.
			m, _, err := s.Eng.MeaningOfElement(ctx, tx, it.ID)
			if err != nil {
				return nil, err
			}
			if m == engine.MeaningAccepted {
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
		out = append(out, Coherence{Code: "wp_started_project_planning", Count: len(started), Ref: RefOfItem(started[0]), State: started[0].State})
	}
	if (pc == "done" || pc == "cancelled") && len(open) > 0 {
		out = append(out, Coherence{Code: "open_wps_project_closed", Count: len(open), Ref: RefOfItem(open[0])})
	}
	return out, nil
}

// requestCoherence confronta lo stato di ogni richiesta del progetto con la fase del progetto.
func (s *Service) requestCoherence(ctx context.Context, tx pgx.Tx, p *core.Plan, pc string, projOffPath bool) ([]Coherence, error) {
	out := []Coherence{}
	for _, rq := range p.Project.Requests {
		if rq.Restricted {
			continue
		}
		req, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, rq.ID)
		if err != nil {
			if errors.Is(err, engine.ErrNotFound) {
				continue
			}
			return nil, err
		}
		ref := &core.Ref{ID: rq.ID, Key: rq.Key, Title: rq.Title}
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
	return out, nil
}

// datesCoherence segnala le voci con date fuori da quelle del progetto.
func datesCoherence(p *core.Plan) []Coherence {
	out := []Coherence{}
	if ps, pe := Parse(p.Project.Start), Parse(p.Project.End); ps != nil && pe != nil {
		var outside []*core.Item
		for i := range p.Items {
			it := &p.Items[i]
			if it.StateCategory == "cancelled" || it.Restricted {
				continue
			}
			if st := Parse(it.Start); st != nil && st.Before(*ps) {
				outside = append(outside, it)
			} else if en := Parse(it.End); en != nil && en.After(*pe) {
				outside = append(outside, it)
			}
		}
		if len(outside) > 0 {
			out = append(out, Coherence{Code: "items_outside_dates", Count: len(outside), Ref: RefOfItem(outside[0])})
		}
	}
	return out
}

// Coherence calcola i segnali di coerenza dal piano già caricato (e ristretto a ciò che l'attore legge).
func (s *Service) Coherence(ctx context.Context, tx pgx.Tx, p *core.Plan) ([]Coherence, error) {
	out := []Coherence{}
	pc := p.Project.StateCategory
	projOffPath, err := s.offPath(ctx, tx, p.Project.ID)
	if err != nil {
		return nil, err
	}
	wp, err := s.workPackageCoherence(ctx, tx, p, pc)
	if err != nil {
		return nil, err
	}
	out = append(out, wp...)
	rq, err := s.requestCoherence(ctx, tx, p, pc, projOffPath)
	if err != nil {
		return nil, err
	}
	out = append(out, rq...)
	out = append(out, datesCoherence(p)...)
	// La scadenza del progetto dopo la scadenza normativa di una richiesta.
	if d, r := Parse(p.Project.Deadline), Parse(p.Project.RequestTarget); d != nil && r != nil && p.Project.RequestTargetKind == "regulatory" && d.After(*r) {
		out = append(out, Coherence{Code: "deadline_after_regulatory", Count: 1, Date: p.Project.RequestTarget})
	}
	return out, nil
}

// RefOfItem riduce una voce a un riferimento, senza il titolo se la voce è riservata.
func RefOfItem(it *core.Item) *core.Ref {
	if it.Restricted {
		return &core.Ref{ID: it.ID, Key: it.Key}
	}
	return &core.Ref{ID: it.ID, Key: it.Key, Title: it.Title}
}

// offPath dice se l'elemento è in una fase fuori dal percorso (Sospeso).
func (s *Service) offPath(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	el, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, id)
	if err != nil {
		return false, err
	}
	states, _, err := s.Eng.Phases(ctx, tx, el)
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
	states, _, err := s.Eng.Phases(ctx, tx, req)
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

// alignRequest porta la richiesta allo stato che segue il nuovo stato del progetto (esecuzione o chiusura); se il
// passaggio non è consentito la richiesta resta dov'è.
func (s *Service) alignRequest(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent, sys engine.Actor, id string) error {
	el := ev.Element
	req, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, id)
	if err != nil {
		if errors.Is(err, engine.ErrNotFound) {
			return nil
		}
		return err
	}
	if req.StateID == nil || req.StateCategory == "done" || req.StateCategory == "cancelled" {
		return nil
	}
	states, _, err := s.Eng.Phases(ctx, tx, req)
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
		return nil
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	if _, err := s.Eng.Transition(ctx, sp, sys, req.ID, target, "", engine.TransitionOpts{System: true}); err != nil {
		if rbErr := sp.Rollback(ctx); rbErr != nil {
			return rbErr
		}
		return nil
	}
	if err := sp.Commit(ctx); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, req.ID, ev.Actor.MemberID, "project", "aligned", AlignmentEvent{Project: el.Key, To: target}, nil); err != nil {
		return err
	}
	return nil
}

// ProjectMoved allinea le richieste del progetto quando il progetto va in esecuzione o si chiude.
// Ogni passaggio sta in un savepoint: se il processo della richiesta non lo consente (passaggio
// mancante, gate, campi obbligatori) la richiesta resta dov'è e la Panoramica lo segnala.
func (s *Service) ProjectMoved(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	el := ev.Element
	if ev.System || (el.StateCategory != "in_progress" && el.StateCategory != "done") {
		return nil
	}
	if el.StateCategory == "in_progress" {
		if off, err := s.offPath(ctx, tx, el.ID); err != nil || off {
			return err
		}
	}
	ids, err := projectsql.New(tx).RequestIDs(ctx, el.ID)
	if err != nil {
		return err
	}
	sys := core.SysActor(ev.Actor)
	for _, id := range ids {
		if err := s.alignRequest(ctx, tx, ev, sys, id); err != nil {
			return err
		}
	}
	return nil
}

// SetDeadline imposta la scadenza del progetto ("" la toglie: torna a valere quella delle richieste).
func (s *Service) SetDeadline(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, deadline string) (*core.Plan, error) {
	el, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := core.CanPlan(ctx, tx, actor, el.ID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	var d *time.Time
	if deadline = strings.TrimSpace(deadline); deadline != "" {
		v, err := calendar.Parse(deadline)
		if err != nil {
			return nil, engine.DateInvalid("deadline", "data non valida, formato AAAA-MM-GG")
		}
		d = &v
	}
	if err := projectsql.New(tx).SetDeadline(ctx, projectsql.SetDeadlineParams{ElementID: el.ID, Deadline: d}); err != nil {
		return nil, err
	}
	event := DeadlineEvent{Deadline: deadline}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "project", "deadline", event, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "project.deadline", EntityType: core.TypeProject, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, event); err != nil {
		return nil, err
	}
	return s.GetPlan(ctx, tx, actor, el.ID)
}

// RequestCandidate è una richiesta che si può collegare al progetto.
type RequestCandidate struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	State string `json:"state"`
}

// RequestCandidates elenca le richieste approvate, senza progetto, che l'attore legge: quelle che
// «Collega una richiesta» propone nel selettore. Solo per chi pianifica.
func (s *Service) RequestCandidates(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, q string) ([]RequestCandidate, error) {
	el, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := core.CanPlan(ctx, tx, actor, el.ID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	ids, err := projectsql.New(tx).RequestCandidates(ctx, projectsql.RequestCandidatesParams{Key: core.RequestType, FilterText: likeEscape(strings.TrimSpace(q))})
	if err != nil {
		return nil, err
	}
	out := []RequestCandidate{}
	rd := s.Reader(actor)
	for _, id := range ids {
		if ok, err := rd.Can(ctx, tx, id); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		req, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, id)
		if err != nil {
			return nil, err
		}
		ok, err := RequestApproved(ctx, tx, req)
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

// AlignmentEvent è il contenuto dell'evento di storia scritto quando le date del progetto si riallineano.
type AlignmentEvent struct {
	Project string `json:"project"`
	To      string `json:"to"`
}

// DeadlineEvent è il contenuto dell'evento di storia che segnala una scadenza.
type DeadlineEvent struct {
	Deadline string `json:"deadline"`
}
