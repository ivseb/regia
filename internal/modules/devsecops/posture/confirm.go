package posture

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"

	"regia/internal/engine"
)

// standing dice quali problemi gravi ci sono ancora, e in quali ambienti.
type standing struct {
	running map[string]map[string]posturesql.ProblemsRunningRow
	stages  map[string]map[string]posturesql.ProblemStagesRow
	checked map[string]*time.Time
}

// remaining è ciò che resta di un gruppo di problemi. at: l'ultimo controllo che ne ha trovato uno.
type remaining struct {
	count   int
	decided bool // su almeno uno qualcuno ha deciso: il rischio è accettato, o non conta
	where   []string
	at      *time.Time
}

func loadStanding(ctx context.Context, q *posturesql.Queries, ids []string) (*standing, error) {
	s := &standing{running: map[string]map[string]posturesql.ProblemsRunningRow{}, stages: map[string]map[string]posturesql.ProblemStagesRow{}, checked: map[string]*time.Time{}}
	if len(ids) == 0 {
		return s, nil
	}
	running, err := q.ProblemsRunning(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range running {
		if s.running[r.ApplicationID] == nil {
			s.running[r.ApplicationID] = map[string]posturesql.ProblemsRunningRow{}
		}
		s.running[r.ApplicationID][r.Cve] = r
	}
	stages, err := q.ProblemStages(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range stages {
		if s.stages[r.ApplicationID] == nil {
			s.stages[r.ApplicationID] = map[string]posturesql.ProblemStagesRow{}
		}
		s.stages[r.ApplicationID][r.Cve] = r
	}
	signals, err := q.PipelineSignals(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range signals {
		s.checked[r.ApplicationID] = moment(r.CheckedAt)
	}
	return s, nil
}

// left conta quanti dei problemi ci sono ancora. Una richiesta di prima che si segnassero i problemi li guarda tutti.
func (s *standing) left(app string, asked []askProblem) remaining {
	r := remaining{where: []string{}}
	seen := map[string]bool{}
	look := func(cve string) {
		if seen[cve] {
			return
		}
		seen[cve] = true
		run, runs := s.running[app][cve]
		stage := s.stages[app][cve]
		if !runs && !stage.Open {
			r.decided = r.decided || stage.Decided
			return
		}
		r.count++
		r.where = addOnce(r.where, run.Environments...)
		at := moment(run.ScannedAt)
		if at == nil {
			at = s.checked[app]
		}
		if at != nil && (r.at == nil || at.After(*r.at)) {
			r.at = at
		}
	}
	for _, p := range asked {
		look(p.CVE)
	}
	if len(asked) == 0 {
		for cve := range s.running[app] {
			look(cve)
		}
		for cve := range s.stages[app] {
			look(cve)
		}
	}
	return r
}

// ConfirmActions chiude le richieste che i controlli confermano e rimanda a chi risponde quelle date per fatte che un
// controllo trova ancora. Con un servizio guarda solo la sua applicazione. Restituisce quante ne ha cambiate.
func (s *Service) ConfirmActions(ctx context.Context, tx pgx.Tx, serviceID string) (int, error) {
	return s.confirm(ctx, tx, posturesql.AsksToConfirmParams{ServiceID: sqlval.OptionalString(serviceID)})
}

func (s *Service) confirm(ctx context.Context, tx pgx.Tx, which posturesql.AsksToConfirmParams) (int, error) {
	q := posturesql.New(tx)
	open, err := q.AsksToConfirm(ctx, which)
	if err != nil || len(open) == 0 {
		return 0, err
	}
	ids := []string{}
	for _, a := range open {
		ids = addOnce(ids, a.ApplicationID)
	}
	there, err := loadStanding(ctx, q, ids)
	if err != nil {
		return 0, err
	}
	covered, err := s.covered(ctx, tx, open)
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, a := range open {
		v, err := s.verdict(a, there, covered)
		if err != nil {
			return 0, err
		}
		if v == nil {
			continue
		}
		changed++
		if err := s.settleAsk(ctx, tx, a, *v); err != nil {
			return 0, err
		}
	}
	return changed, nil
}

// verdict è ciò che i dati dicono di una richiesta: è finita (outcome), o c'è ancora (where).
type verdict struct {
	outcome string
	at      time.Time
	where   []string
}

func (s *Service) verdict(a posturesql.AsksToConfirmRow, there *standing, covered map[string]bool) (*verdict, error) {
	now := s.NowUTC()
	switch a.Kind {
	case AskWaiver:
		if a.Waiver != "pending" {
			return &verdict{outcome: OutcomeSeen, at: now}, nil
		}
		return nil, nil
	case AskControl:
		if covered[a.ApplicationID] {
			return &verdict{outcome: OutcomeChecked, at: now}, nil
		}
		return nil, nil
	}
	var asked []askProblem
	if err := json.Unmarshal(a.Problems, &asked); err != nil {
		return nil, err
	}
	left := there.left(a.ApplicationID, asked)
	if left.count > 0 {
		if done := moment(a.DoneAt); done != nil && left.at != nil && left.at.After(*done) {
			return &verdict{at: *left.at, where: left.where}, nil
		}
		return nil, nil
	}
	v := &verdict{outcome: OutcomeChecked, at: now}
	if left.decided {
		v.outcome = OutcomeAccepted
	} else if c := there.checked[a.ApplicationID]; c != nil && c.After(a.AskedAt.Time) {
		v.at = *c
	}
	return v, nil
}

// covered dice quali applicazioni, fra quelle a cui si è chiesto di collegare i controlli, li hanno tutti.
func (s *Service) covered(ctx context.Context, tx pgx.Tx, open []posturesql.AsksToConfirmRow) (map[string]bool, error) {
	wanted := map[string]bool{}
	for _, a := range open {
		if a.Kind == AskControl {
			wanted[a.ApplicationID] = true
		}
	}
	out := map[string]bool{}
	if len(wanted) == 0 {
		return out, nil
	}
	apps, err := s.fetch(ctx, tx, posturesql.ApplicationsParams{}, engine.Actor{})
	if err != nil {
		return nil, err
	}
	kept := []Application{}
	for _, a := range apps {
		if wanted[a.ID] {
			kept = append(kept, a)
		}
	}
	b := &builder{s: s, q: posturesql.New(tx), tx: tx, sc: newScope(kept), out: &Overview{}, now: s.NowUTC()}
	if err := b.coverage(ctx); err != nil {
		return nil, err
	}
	for _, c := range b.out.Coverage {
		out[c.Application.ID] = c.Complete
	}
	return out, nil
}

// settleAsk scrive l'esito e lo dice a chi ha chiesto e a chi doveva fare.
func (s *Service) settleAsk(ctx context.Context, tx pgx.Tx, a posturesql.AsksToConfirmRow, v verdict) error {
	q := posturesql.New(tx)
	event := "action_checked"
	if v.outcome == "" {
		event = "action_back"
		if err := q.BounceAsk(ctx, posturesql.BounceAskParams{ID: a.ID, At: stamp(v.at), Places: v.where}); err != nil {
			return err
		}
	} else if err := q.CloseAsk(ctx, posturesql.CloseAskParams{ID: a.ID, At: stamp(v.at), Outcome: v.outcome}); err != nil {
		return err
	}
	// Di un rischio accettato o di una risposta già letta avvisano altri.
	if v.outcome != "" && v.outcome != OutcomeChecked {
		return nil
	}
	contacts, err := vulns.ApplicationContacts(ctx, tx, a.ApplicationID)
	if err != nil {
		return err
	}
	return s.tellAsk(ctx, tx, a.ApplicationID, "", contacts, a.AskedBy, askNotice{Event: event, Ask: a.Kind})
}

// tellAsk avvisa chi risponde dell'applicazione e chi ha fatto la richiesta: una persona sola volta, ognuno con la sua pagina.
func (s *Service) tellAsk(ctx context.Context, tx pgx.Tx, app, actor string, contacts []string, askedBy string, n askNotice) error {
	if len(contacts) > 0 {
		if err := s.NotifyVuln(ctx, tx, app, actor, contacts, nil, n); err != nil {
			return err
		}
	}
	for _, id := range contacts {
		if id == askedBy {
			return nil
		}
	}
	if askedBy == "" {
		return nil
	}
	n.Security = true
	return s.NotifyVuln(ctx, tx, app, actor, []string{askedBy}, nil, n)
}
