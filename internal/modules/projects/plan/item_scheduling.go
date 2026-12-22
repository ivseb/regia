package plan

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/planning"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// Schedule sposta o ridimensiona una voce; con cascade chi ne dipende slitta in avanti.
func (s *Service) Schedule(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef, startS, endS string, cascade bool) ([]planning.Change, error) {
	el, projectID, err := s.Item(ctx, tx, actor, itemRef)
	if err != nil {
		return nil, err
	}
	if ok, err := core.CanUpdateItem(ctx, tx, actor, projectID, el); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	start, err1 := calendar.Parse(startS)
	end, err2 := calendar.Parse(endS)
	if err1 != nil || err2 != nil {
		return nil, engine.DateInvalid("start", "date non valide, formato AAAA-MM-GG")
	}
	if end.Before(start) {
		return nil, engine.InvalidCode("validation.planning.end_before_start", "end", "la fine è prima dell'inizio")
	}
	if end.Sub(start) > 5*365*24*time.Hour {
		return nil, engine.InvalidCode("validation.planning.duration_too_long", "end", "durata eccessiva (massimo 5 anni)")
	}
	proj, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, projectID)
	if err != nil {
		return nil, err
	}
	p, err := s.LoadPlan(ctx, tx, proj)
	if err != nil {
		return nil, err
	}
	sch := planning.NewScheduler(p.Tasks())
	changes := sch.Move(el.ID, start, end, cascade)
	return changes, s.saveChanges(ctx, tx, actor, proj.ID, sch, changes)
}

// AutoPlan dà le date alle voci senza date (o a tutte con replan), rispettando le dipendenze.
func (s *Service) AutoPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, replan bool, from string) ([]planning.Change, error) {
	proj, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := core.CanPlan(ctx, tx, actor, proj.ID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	base := calendar.NextWorkday(time.Now())
	if proj.StartAt != nil && proj.StartAt.After(base) {
		base = calendar.NextWorkday(*proj.StartAt)
	}
	if from != "" {
		t, err := calendar.Parse(from)
		if err != nil {
			return nil, engine.DateInvalid("from", "data non valida, formato AAAA-MM-GG")
		}
		base = calendar.NextWorkday(t)
	}
	p, err := s.LoadPlan(ctx, tx, proj)
	if err != nil {
		return nil, err
	}
	sch := planning.NewScheduler(p.Tasks())
	changes, err := sch.Auto(base, replan)
	if err != nil {
		return nil, err
	}
	return changes, s.saveChanges(ctx, tx, actor, proj.ID, sch, changes)
}

type planUpdated struct {
	Changes []planning.Change `json:"changes"`
}

// saveChanges scrive le date cambiate, allarga la finestra del progetto (inviluppo delle voci),
// registra storia e audit e controlla le tolleranze della baseline.
func (s *Service) saveChanges(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string, sch *planning.Scheduler, changes []planning.Change) error {
	for _, c := range changes {
		st, en := sch.Span(c.ID)
		if err := itemssql.New(tx).ScheduleItem(ctx, itemssql.ScheduleItemParams{ID: c.ID, StartAt: st, DueAt: en, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, c.ID, actor.MemberID, "schedule", c.Cause, core.ScheduledDates{Start: c.Start, End: c.End}, nil); err != nil {
			return err
		}
	}
	if err := itemssql.New(tx).SetProjectDates(ctx, projectID); err != nil {
		return err
	}
	if len(changes) == 0 {
		return nil
	}
	// Date nuove: conflitti con altri progetti sulle stesse applicazioni e dipendenze tra
	// progetti oltre la data che serve.
	if err := s.notifyConflicts(ctx, tx, actor, projectID); err != nil {
		return err
	}
	if err := s.NotifyDeps(ctx, tx, actor, projectID); err != nil {
		return err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.update", EntityType: core.TypeProject, EntityID: projectID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, planUpdated{Changes: changes}); err != nil {
		return err
	}
	// Oltre le tolleranze rispetto alla baseline nasce la change request.
	return s.CheckTolerances(ctx, tx, actor, projectID)
}
