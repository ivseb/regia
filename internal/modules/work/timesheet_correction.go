package work

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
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
	var approvedByMe bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from timesheets where member_id::text = $1 and week_start = $2::date
		and status = 'approved' and decided_by = $3::uuid)`, memberID, week, actor.MemberID).Scan(&approvedByMe); err != nil {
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
	rows, err := tx.Query(ctx, `
		select distinct x.id from (
		  select decided_by::text as id from timesheets where member_id = $1::uuid and week_start = $2::date and decided_by is not null
		  union all
		  select t.manager_id::text from unit_members tm join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team'
		  where $3::text = 'team_lead' and tm.member_id = $1::uuid and not t.archived and t.manager_id is not null
		  union all
		  select $4::text where $3::text = 'member' and $4::text is not null) x
		join members m on m.id::text = x.id and m.status = 'active'
		where x.id <> $1::text`, memberID, week, st.ApproverMode, st.ApproverID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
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
	tag, err := tx.Exec(ctx, `update timesheets set correction_reason = $3, correction_requested_at = now()
		where member_id = $1::uuid and week_start = $2::date and status = 'approved'`, actor.MemberID, w, reason)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, engine.InvalidCode("validation.work.week_not_approved", "week", "la settimana non è approvata: si corregge direttamente")
	}
	to, err := reopenAudience(ctx, tx, actor.MemberID, w)
	if err != nil {
		return nil, err
	}
	var name string
	if err := tx.QueryRow(ctx, "select display_name from members where id = $1", actor.MemberID).Scan(&name); err != nil {
		return nil, err
	}
	if _, err := notify.EmitDirect(ctx, tx, notify.KindTimesheet, to, map[string]any{"event": "correction", "member_id": actor.MemberID,
		"member": name, "week": w, "comment": reason}); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "timesheet.correction_request", EntityType: "member", EntityID: actor.MemberID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"week": w, "reason": reason, "notified": len(to)}}); err != nil {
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
		return nil, firstErr(err, engine.ErrForbidden)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, engine.Required("reason", "spiega perché la settimana resta chiusa")
	}
	var asked *string
	err = tx.QueryRow(ctx, `update timesheets t set correction_reason = null, correction_requested_at = null
		from (select correction_reason from timesheets where member_id::text = $1 and week_start = $2::date for update) old
		where t.member_id::text = $1 and t.week_start = $2::date and t.status = 'approved' and t.correction_requested_at is not null
		returning old.correction_reason`, member, w).Scan(&asked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidCode("validation.work.no_correction", "week", "per questa settimana non c'è una richiesta di correzione")
	}
	if err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "timesheet.correction_declined", EntityType: "member", EntityID: member,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"week": w, "reason": reason, "request": sqlval.Deref(asked)}}); err != nil {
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
	var c TSCorrection
	err := tx.QueryRow(ctx, `select correction_reason, to_char(correction_requested_at, 'YYYY-MM-DD"T"HH24:MI:SSTZH:TZM') from timesheets
		where member_id::text = $1 and week_start = $2::date and status = 'approved' and correction_requested_at is not null`, memberID, week).Scan(&c.Reason, &c.RequestedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// lockContacts: a chi chiedere se il periodo è chiuso. Chi ha salvato per ultimo le regole del
// tempo, poi chi amministra il tempo (finanza, amministratori), al massimo tre nomi.
func lockContacts(ctx context.Context, tx pgx.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, `
		select m.display_name from members m
		where m.status = 'active' and m.member_type = 'standard' and (
		  m.id = (select updated_by from time_settings limit 1)
		  or exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
		      where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.permissions && array['*', 'tenant.admin', 'finance.write']
		        and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)))
		order by (m.id = (select updated_by from time_settings limit 1)) desc nulls last, m.display_name limit 3`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if out == nil {
		out = []string{}
	}
	return out, err
}
