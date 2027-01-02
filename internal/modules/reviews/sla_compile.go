package reviews

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// checkCompilers avvisa chi compila prima della sua scadenza e quando la supera. Il termine corre dall'apertura della
// valutazione, e riparte quando il team chiede chiarimenti.
func checkCompilers(ctx context.Context, tx pgx.Tx, q *reviewsql.Queries, cal *calendar.Calendar, today time.Time, rep *SLAReport) error {
	rows, err := q.ReviewsToCompile(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		late := cal.Late(r.DueOn, today)
		base := slaPayload{Team: r.Team, Due: r.DueOn.Format(time.DateOnly)}
		switch {
		case late > 0 && !r.Overdue:
			if err := tellCompilers(ctx, tx, r.ID, base.withEvent("compile_overdue")); err != nil {
				return err
			}
			if err := q.MarkCompileOverdue(ctx, r.ID); err != nil {
				return err
			}
			if err := engine.AddActivity(ctx, tx, r.ID, "", "sla", "compile_overdue", base, nil); err != nil {
				return err
			}
			rep.Overdue++
		case late == 0 && !r.Reminded && !cal.AddWorkdays(today, int(r.ReminderDays)).Before(r.DueOn):
			if err := tellCompilers(ctx, tx, r.ID, base.withEvent("compile_reminder")); err != nil {
				return err
			}
			if err := q.MarkCompileReminded(ctx, r.ID); err != nil {
				return err
			}
			rep.Reminders++
		}
		if err := notifyWatchers(ctx, tx, q, r.ID, late, base, rep); err != nil {
			return err
		}
	}
	return nil
}

// tellCompilers avvisa chi risponde della compilazione e chi ha delle domande assegnate.
func tellCompilers(ctx context.Context, tx pgx.Tx, reviewID string, payload slaPayload) error {
	rows, err := reviewsql.New(tx).OwnerAndCompilerHolders(ctx, reviewsql.OwnerAndCompilerHoldersParams{ElementID: reviewID, Roles: []string{RoleOwner, RoleCompiler}})
	if err != nil {
		return err
	}
	n := notify.Notice{Kind: notify.KindSLA, ElementID: reviewID}
	for _, h := range rows {
		n.Members, n.Groups = append(n.Members, sqlval.Deref(h.MemberID)), append(n.Groups, sqlval.Deref(h.GroupID))
	}
	_, err = notify.EmitPayload(ctx, tx, n, payload)
	return err
}

// notifyWatchers avvisa, una volta sola per ritardo, i ruoli che il tipo vuole informare oltre a chi deve muoversi.
func notifyWatchers(ctx context.Context, tx pgx.Tx, q *reviewsql.Queries, reviewID string, late int, base slaPayload, rep *SLAReport) error {
	if late == 0 {
		return nil
	}
	w, err := q.ReviewWatch(ctx, reviewID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil || w.WatchDays == nil || late < int(*w.WatchDays) {
		return err
	}
	rows, err := q.WatchHolders(ctx, reviewsql.WatchHoldersParams{ElementID: w.SubjectID, Roles: w.WatchRoles})
	if err != nil {
		return err
	}
	n := notify.Notice{Kind: notify.KindSLA, ElementID: reviewID}
	for _, h := range rows {
		n.Members, n.Groups = append(n.Members, sqlval.Deref(h.MemberID)), append(n.Groups, sqlval.Deref(h.GroupID))
	}
	// Senza nessuno con quel ruolo il ritardo resta da segnalare: lo saprà chi lo riceverà.
	if len(rows) == 0 {
		return nil
	}
	if _, err := notify.EmitPayload(ctx, tx, n, base.withEvent("watch").withLateDays(late)); err != nil {
		return err
	}
	rep.Escalations++
	return q.MarkWatched(ctx, reviewID)
}
