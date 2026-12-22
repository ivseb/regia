package timesheet

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/timesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Correzione delle ore approvate (migrazione 0178).
//
// Una settimana approvata non si scrive più. Chi ha registrato le ore chiede di correggerla con un
// motivo; la richiesta arriva a chi l'ha approvata e al referente del team. Chi può riaprire (chi
// ha approvato, chi decide le settimane della persona secondo le regole del tempo, chi amministra
// il tempo) la riapre, e la settimana torna in bozza: la persona corregge e la reinvia, così la
// correzione passa da una nuova approvazione. Oppure la lascia chiusa, con un motivo. Ogni passo
// finisce nel registro.

// TSCorrection è la richiesta di correzione in attesa su una settimana approvata.
type TSCorrection struct {
	Reason      string `json:"reason"`
	RequestedAt string `json:"requested_at"`
}

// mayReopen: chi può riaprire la settimana approvata della persona. Chi amministra il tempo
// sempre; gli altri non la propria: chi l'ha approvata o chi la decide secondo le regole del tempo
// (il referente del team, la persona scelta).
func mayReopen(ctx context.Context, tx pgx.Tx, actor engine.Actor, memberID, week string) (bool, error) {
	if canAdminTime(actor) {
		return true, nil
	}
	if actor.MemberID == "" || actor.MemberID == memberID {
		return false, nil
	}
	approvedByMe, err := timesql.New(tx).ApprovedByMe(ctx, timesql.ApprovedByMeParams{MemberID: memberID, Week: week, DecidedBy: actor.MemberID})
	if err != nil {
		return false, err
	}
	if approvedByMe {
		return true, nil
	}
	return isApproverOf(ctx, tx, actor.MemberID, memberID)
}

// reopenAudience: chi riceve la richiesta di correzione. Chi ha approvato e chi decide le
// settimane della persona secondo le regole del tempo; se non c'è nessuno, chi amministra il tempo.
func reopenAudience(ctx context.Context, tx pgx.Tx, memberID, week string) ([]string, error) {
	st, err := loadTimeSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	out, err := timesql.New(tx).ReopenAudience(ctx, timesql.ReopenAudienceParams{MemberID: memberID, Week: week, Mode: st.ApproverMode, ApproverID: st.ApproverID})
	if err != nil || len(out) > 0 {
		return out, err
	}
	pool, err := approverPool(ctx, tx, st, memberID)
	return pool, err
}

// RequestCorrection: chi ha registrato le ore chiede di riaprire la sua settimana approvata.
func (s *Service) RequestCorrection(ctx context.Context, tx pgx.Tx, actor engine.Actor, weekS, reason string) (*Timesheet, error) {
	week, err := parseWeek(weekS)
	if err != nil {
		return nil, err
	}
	w := week.Format(time.DateOnly)
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, engine.Required("reason", "scrivi cosa va corretto")
	}
	if len([]rune(reason)) > 2000 {
		return nil, engine.TooLong("reason", 2000, "al massimo 2000 caratteri")
	}
	q := timesql.New(tx)
	changed, err := q.RequestCorrection(ctx, timesql.RequestCorrectionParams{Reason: reason, MemberID: actor.MemberID, Week: w})
	if err != nil {
		return nil, err
	}
	if changed == 0 {
		return nil, engine.InvalidCode("validation.work.week_not_approved", "week", "la settimana non è approvata: si corregge direttamente")
	}
	to, err := reopenAudience(ctx, tx, actor.MemberID, w)
	if err != nil {
		return nil, err
	}
	name, err := q.MemberNameByID(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	if _, err := notify.EmitDirectPayload(ctx, tx, notify.KindTimesheet, to,
		correctionNotice{Event: "correction", MemberID: actor.MemberID, Member: name, Week: w, Comment: reason}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "timesheet.correction_request", EntityType: "member", EntityID: actor.MemberID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		correctionAudit{Week: w, Reason: reason, Notified: len(to)}); err != nil {
		return nil, err
	}
	return s.GetTimesheet(ctx, tx, actor, w, "")
}

// DeclineCorrection lascia chiusa la settimana approvata: la richiesta di correzione si chiude con
// un motivo, che arriva alla persona.
func (s *Service) DeclineCorrection(ctx context.Context, tx pgx.Tx, actor engine.Actor, member, weekS, reason string) (*Timesheet, error) {
	week, err := parseWeek(weekS)
	if err != nil {
		return nil, err
	}
	w := week.Format(time.DateOnly)
	if ok, err := mayReopen(ctx, tx, actor, member, w); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, engine.Required("reason", "spiega perché la settimana resta chiusa")
	}
	asked, err := timesql.New(tx).DeclineCorrection(ctx, timesql.DeclineCorrectionParams{MemberID: member, Week: w})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidCode("validation.work.no_correction", "week", "per questa settimana non c'è una richiesta di correzione")
	}
	if err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "timesheet.correction_declined", EntityType: "member", EntityID: member,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		correctionDeclinedAudit{Week: w, Reason: reason, Request: sqlval.Deref(asked)}); err != nil {
		return nil, err
	}
	if err := notify.TimesheetOutcome(ctx, tx, actor.MemberID, member, "correction_declined", w, reason); err != nil {
		return nil, err
	}
	return s.GetTimesheet(ctx, tx, actor, w, member)
}

// correctionOf legge la richiesta di correzione in attesa sulla settimana (nil se non c'è).
// La data va in RFC3339 (TZH:TZM, «+00:00»): con OF Postgres scrive «+00», che il browser non legge.
func correctionOf(ctx context.Context, tx pgx.Tx, memberID, week string) (*TSCorrection, error) {
	c, err := timesql.New(tx).CorrectionOf(ctx, timesql.CorrectionOfParams{MemberID: memberID, Week: week})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &TSCorrection{Reason: sqlval.Deref(c.CorrectionReason), RequestedAt: c.RequestedAt}, nil
}

// lockContacts: a chi chiedere se il periodo è chiuso. Chi ha salvato per ultimo le regole del
// tempo, poi chi amministra il tempo (finanza, amministratori), al massimo tre nomi.
func lockContacts(ctx context.Context, tx pgx.Tx) ([]string, error) {
	return timesql.New(tx).LockContacts(ctx)
}
