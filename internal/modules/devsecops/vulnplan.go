package devsecops

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/deadlines"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Piani di rimedio e rinnovi delle eccezioni sulle vulnerabilità. Un piano di rimedio è un'eccezione che
// invece di accettare il rischio si impegna a tappe con una scadenza ciascuna; il rinnovo prolunga un'eccezione o un
// piano oltre la sua scadenza, un numero limitato di volte secondo la classe di deroga.

// classFor assegna la classe a una richiesta su un'applicazione.
func (s *Service) classFor(ctx context.Context, tx pgx.Tx, appID, kind, worst string, renewal int) (*deadlines.Class, error) {
	return deadlines.Assign(ctx, tx, s.caseOf(ctx, tx, appID, kind, worst, renewal))
}

// caseOf descrive la richiesta per le classi e per «Chi approva»: gravità, criticità dell'applicazione, tipo e rinnovo.
func (s *Service) caseOf(ctx context.Context, tx pgx.Tx, appID, kind, worst string, renewal int) deadlines.Case {
	var crit *string
	_ = tx.QueryRow(ctx, "select criticality from ext_application where element_id = $1", appID).Scan(&crit)
	c := deadlines.Case{Tipo: deadlines.VulnerabilityKind, Gravita: worst, Rinnovo: renewal}
	if kind == KindPlan {
		c.Tipo = deadlines.RemediationPlanKind
	}
	if crit != nil {
		c.Criticita = *crit
	}
	return c
}

type stepRow struct {
	action string
	due    time.Time
	owner  string
}

// checkSteps controlla le tappe di un piano: da una a venti, ciascuna con un'azione, una data tra oggi e la data
// obiettivo, un responsabile che esiste. Per le eccezioni semplici non ce ne devono essere.
func (s *Service) checkSteps(ctx context.Context, tx pgx.Tx, kind string, in []StepInput, until, today time.Time) ([]stepRow, error) {
	if kind != KindPlan {
		if len(in) > 0 {
			return nil, engine.InvalidCode("validation.waivers.steps_only_plan", "steps", "le tappe si indicano solo per un piano di rimedio")
		}
		return nil, nil
	}
	if len(in) == 0 || len(in) > 20 {
		return nil, engine.InvalidCode("validation.waivers.plan_steps", "steps", "un piano di rimedio ha da 1 a 20 tappe")
	}
	out := make([]stepRow, 0, len(in))
	for i, st := range in {
		action := clip(strings.TrimSpace(st.Action), 500)
		if action == "" {
			return nil, engine.InvalidParams("validation.waivers.step_action", "steps", map[string]any{"step": i + 1}, "tappa %d: indica cosa si fa", i+1)
		}
		due, err := time.Parse(time.DateOnly, strings.TrimSpace(st.Due))
		if err != nil {
			return nil, engine.InvalidParams("validation.waivers.step_due", "steps", map[string]any{"step": i + 1}, "tappa %d: indica entro quando (AAAA-MM-GG)", i+1)
		}
		if due.Before(today) || due.After(until) {
			return nil, engine.InvalidParams("validation.waivers.step_due_range", "steps", map[string]any{"step": i + 1, "until": until.Format(time.DateOnly)},
				"tappa %d: la data sta tra oggi e la data obiettivo del piano (%s)", i+1, until.Format("02/01/2006"))
		}
		if o := strings.TrimSpace(st.Owner); o != "" {
			var ok bool
			if err := tx.QueryRow(ctx, "select exists (select 1 from members where id::text = $1 and status = 'active')", o).Scan(&ok); err != nil {
				return nil, err
			}
			if !ok {
				return nil, engine.NotFound("steps", "", "tappa %d: responsabile inesistente", i+1)
			}
		}
		out = append(out, stepRow{action: action, due: due, owner: strings.TrimSpace(st.Owner)})
	}
	return out, nil
}

func insertSteps(ctx context.Context, tx pgx.Tx, excID string, steps []stepRow) error {
	for i, st := range steps {
		var owner any
		if st.owner != "" {
			owner = st.owner
		}
		if _, err := tx.Exec(ctx, `insert into vuln_remediation_steps (tenant_id, id, exception_id, ordinal, action, due, owner_id)
			values (app_tenant(), $1, $2, $3, $4, $5, $6)`, db.NewID(), excID, i+1, st.action, st.due, owner); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) stepsOf(ctx context.Context, tx pgx.Tx, excID string) ([]StepView, error) {
	rows, err := tx.Query(ctx, `select st.id::text, st.ordinal, st.action, st.due, st.owner_id::text, om.display_name, st.done, dm.display_name,
		st.done_at, st.note from vuln_remediation_steps st
		left join members om on om.tenant_id = st.tenant_id and om.id = st.owner_id
		left join members dm on dm.tenant_id = st.tenant_id and dm.id = st.done_by
		where st.exception_id = $1 order by st.ordinal`, excID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	today := s.today()
	out := []StepView{}
	for rows.Next() {
		var v StepView
		var due time.Time
		if err := rows.Scan(&v.ID, &v.Ordinal, &v.Action, &due, &v.OwnerID, &v.Owner, &v.Done, &v.DoneBy, &v.DoneAt, &v.Note); err != nil {
			return nil, err
		}
		v.Due = due.Format(time.DateOnly)
		v.DaysLeft = int(due.Sub(today).Hours() / 24)
		v.Late = !v.Done && due.Before(today)
		out = append(out, v)
	}
	return out, rows.Err()
}

// StepDoneInput segna una tappa come fatta (o la riapre).
type StepDoneInput struct {
	Done *bool  `json:"done"` // default: fatta
	Note string `json:"note"`
}

// CompleteStep segna una tappa del piano come fatta, con una nota, o la riapre. Lo fa il responsabile della tappa,
// chi ha chiesto il piano, chi guida il team dell'applicazione o chi configura DevSecOps.
func (s *Service) CompleteStep(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID string, in StepDoneInput) (*ExceptionView, error) {
	var excID, appID string
	var owner, requester *string
	var status string
	err := tx.QueryRow(ctx, `select x.id::text, x.application_id::text, st.owner_id::text, x.requested_by::text, x.status
		from vuln_remediation_steps st join vuln_exceptions x on x.tenant_id = st.tenant_id and x.id = st.exception_id
		where st.id::text = $1 for update of st`, stepID).Scan(&excID, &appID, &owner, &requester, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	allowed := CanConfigure(actor) || (owner != nil && *owner == actor.MemberID) || (requester != nil && *requester == actor.MemberID)
	if !allowed {
		leads, err := teamLeads(ctx, tx, appID)
		if err != nil {
			return nil, err
		}
		for _, l := range leads {
			allowed = allowed || l == actor.MemberID
		}
	}
	if !allowed {
		return nil, engine.ErrForbidden
	}
	if status != "approved" {
		return nil, engine.InvalidCode("validation.waivers.plan_not_active", "status", "le tappe si segnano quando il piano è in vigore")
	}
	done := in.Done == nil || *in.Done
	note := clip(in.Note, 2000)
	if done {
		_, err = tx.Exec(ctx, `update vuln_remediation_steps set done = true, done_by = $2, done_at = $3, note = $4 where id::text = $1`,
			stepID, sqlval.NullableTrim(actor.MemberID), s.now(), note)
	} else {
		_, err = tx.Exec(ctx, `update vuln_remediation_steps set done = false, done_by = null, done_at = null, note = $2, late_notice_at = null where id::text = $1`,
			stepID, note)
	}
	if err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.vuln_plan_step", "vuln_exception", excID, map[string]any{"step": stepID, "done": done}); err != nil {
		return nil, err
	}
	v, err := s.exceptionsByID(ctx, tx, []string{excID})
	if err != nil || len(v) == 0 {
		return nil, err
	}
	return &v[0], nil
}

// NoticeLateSteps avvisa il responsabile delle tappe scadute e non fatte dei piani in vigore, una volta per tappa
// (chi non ha un responsabile avvisa chi ha chiesto il piano e chi guida il team). Restituisce quanti avvisi.
func (s *Service) NoticeLateSteps(ctx context.Context, tx pgx.Tx) (int, error) {
	rows, err := tx.Query(ctx, `select st.id::text, st.ordinal, st.due, x.number, x.application_id::text, st.owner_id::text, x.requested_by::text
		from vuln_remediation_steps st join vuln_exceptions x on x.tenant_id = st.tenant_id and x.id = st.exception_id
		where not st.done and st.due < $1 and st.late_notice_at is null and x.status = 'approved'
		order by st.due for update of st skip locked`, s.today())
	if err != nil {
		return 0, err
	}
	type late struct {
		id, app          string
		ord, number      int
		due              time.Time
		owner, requester *string
	}
	var list []late
	for rows.Next() {
		var l late
		if err := rows.Scan(&l.id, &l.ord, &l.due, &l.number, &l.app, &l.owner, &l.requester); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, l := range list {
		if _, err := tx.Exec(ctx, "update vuln_remediation_steps set late_notice_at = $2 where id::text = $1", l.id, s.now()); err != nil {
			return 0, err
		}
		var members []string
		if l.owner != nil {
			members = append(members, *l.owner)
		} else {
			if l.requester != nil {
				members = append(members, *l.requester)
			}
			leads, err := teamLeads(ctx, tx, l.app)
			if err != nil {
				return 0, err
			}
			members = append(members, leads...)
		}
		if err := s.notifyVuln(ctx, tx, l.app, "", members, nil, map[string]any{"event": "vuln_plan_step_late",
			"exception": fmt.Sprintf("EV-%d", l.number), "step": l.ord, "due": l.due.Format("02/01/2006")}); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}

// ---------------------------------------------------------------------------
// Rinnovo

// RenewInput chiede il rinnovo di un'eccezione o di un piano di rimedio approvato (o scaduto da poco).
type RenewInput struct {
	Reason       string      `json:"reason"`
	Until        string      `json:"until"`
	Compensating *string     `json:"compensating"`
	Steps        []StepInput `json:"steps"` // per un piano: le tappe nuove; senza, passano quelle non ancora fatte
}

// RenewException crea un'eccezione (o un piano) che rinnova quella indicata: stesse vulnerabilità ancora aperte,
// motivazione e scadenza nuove, approvazione secondo la classe. La precedente vale finché la nuova non è decisa e poi
// passa a «rinnovata». Si rinnova negli ultimi giorni di preavviso o fino a 30 giorni dopo la scadenza, fino al
// numero di rinnovi che la classe ammette.
func (s *Service) RenewException(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in RenewInput) (*ExceptionView, error) {
	if !canAct(actor) {
		return nil, engine.ErrForbidden
	}
	if s.ap == nil {
		return nil, engine.InvalidCode("validation.devsecops.approval_unavailable", "approval", "motore delle approvazioni non disponibile")
	}
	var appID, status, kind, compensating string
	var until time.Time
	var count int
	var classID, riskID *string
	err := tx.QueryRow(ctx, `select application_id::text, status, kind, compensating, until, renewal_count, waiver_class_id::text, risk_element_id::text
		from vuln_exceptions where id::text = $1 for update`, id).Scan(&appID, &status, &kind, &compensating, &until, &count, &classID, &riskID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "approved" && status != "expired" {
		return nil, engine.InvalidCode("validation.waivers.renew_stage", "status", "si rinnova un'eccezione in vigore o scaduta da poco")
	}
	pol, err := loadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	class, err := deadlines.ClassByID(ctx, tx, sqlval.Deref(classID))
	if err != nil {
		return nil, err
	}
	if class == nil {
		// Un'eccezione di prima delle classi, o nessuna classe la riguardava: se adesso ce n'è una, vale dal rinnovo.
		var worst *string
		if err := tx.QueryRow(ctx, `select (array_agg(f.severity order by case f.severity when 'critical' then 4 when 'high' then 3 when 'medium' then 2 else 1 end desc))[1]
			from vuln_exception_findings l join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id where l.exception_id::text = $1`, id).Scan(&worst); err != nil {
			return nil, err
		}
		if class, err = s.classFor(ctx, tx, appID, kind, sqlval.Deref(worst), count+1); err != nil {
			return nil, err
		}
	}
	notice, maxDays := pol.ExceptionNoticeDays, pol.MaxExceptionDays
	var maxR *int
	if class != nil {
		notice, maxDays, maxR = class.NoticeDays, class.MaxDays, &class.MaxRenewals
	}
	if maxR != nil && count >= *maxR {
		return nil, engine.InvalidParams("validation.waivers.max_renewals", "renewal", map[string]any{"max": *maxR, "used": count},
			"questa classe ammette %d rinnovi: %d già usati", *maxR, count)
	}
	today := s.today()
	if !deadlines.CanRenew(int(until.Sub(today).Hours()/24), notice, count, maxR) {
		return nil, engine.InvalidParams("validation.waivers.renew_window", "status", map[string]any{"notice": notice, "grace": deadlines.RenewGrace},
			"si rinnova negli ultimi %d giorni di validità o fino a %d giorni dopo la scadenza", notice, deadlines.RenewGrace)
	}
	var pending bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from vuln_exceptions where renewal_of::text = $1 and status = 'pending')", id).Scan(&pending); err != nil {
		return nil, err
	}
	if pending {
		return nil, engine.InvalidCode("validation.waivers.renew_pending", "status", "c'è già un rinnovo in corso")
	}
	reason := clip(in.Reason, 4000)
	if reason == "" {
		return nil, engine.Required("reason", "spiega perché si rinnova")
	}
	newUntil, err := time.Parse(time.DateOnly, strings.TrimSpace(in.Until))
	if err != nil {
		return nil, engine.Required("until", "indica fino a quando vale il rinnovo (AAAA-MM-GG)")
	}
	if !newUntil.After(today) {
		return nil, engine.InvalidCode("validation.devsecops.exception_until_past", "until", "la scadenza dell'eccezione deve essere futura")
	}
	if newUntil.After(today.AddDate(0, 0, maxDays)) {
		return nil, engine.InvalidParams("validation.devsecops.exception_too_long", "until", map[string]any{"max": daysText(maxDays)}, "un'eccezione dura al massimo %s", daysText(maxDays))
	}
	// Le vulnerabilità ancora da gestire: quelle già chiuse non servono più.
	rows, err := tx.Query(ctx, `select f.id::text, f.severity from vuln_exception_findings l join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id
		where l.exception_id::text = $1 and f.stage in ('open','taken','in_progress','exception')`, id)
	if err != nil {
		return nil, err
	}
	var fids []string
	score, worst := 1, "low"
	for rows.Next() {
		var fid, sev string
		if err := rows.Scan(&fid, &sev); err != nil {
			rows.Close()
			return nil, err
		}
		fids = append(fids, fid)
		if sevScore(sev) >= score {
			worst = sev
		}
		score = max(score, sevScore(sev))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(fids) == 0 {
		return nil, engine.InvalidCode("validation.waivers.renew_no_findings", "status", "tutte le vulnerabilità sono già state chiuse: non c'è nulla da rinnovare")
	}
	var steps []stepRow
	if kind == KindPlan {
		if len(in.Steps) > 0 {
			if steps, err = s.checkSteps(ctx, tx, kind, in.Steps, newUntil, today); err != nil {
				return nil, err
			}
		} else {
			// Passano le tappe non ancora fatte, con la data portata dentro la nuova data obiettivo.
			srows, err := tx.Query(ctx, `select action, due, coalesce(owner_id::text, '') from vuln_remediation_steps where exception_id::text = $1 and not done order by ordinal`, id)
			if err != nil {
				return nil, err
			}
			for srows.Next() {
				var r stepRow
				if err := srows.Scan(&r.action, &r.due, &r.owner); err != nil {
					srows.Close()
					return nil, err
				}
				if r.due.Before(today) {
					r.due = today
				}
				if r.due.After(newUntil) {
					r.due = newUntil
				}
				steps = append(steps, r)
			}
			srows.Close()
			if err := srows.Err(); err != nil {
				return nil, err
			}
			if len(steps) == 0 {
				return nil, engine.InvalidCode("validation.waivers.plan_steps", "steps", "un piano di rimedio ha da 1 a 20 tappe")
			}
		}
	}
	if err := lock(ctx, tx, "dso/vulnexc"); err != nil {
		return nil, err
	}
	var number int
	if err := tx.QueryRow(ctx, "select coalesce(max(number), 0) + 1 from vuln_exceptions").Scan(&number); err != nil {
		return nil, err
	}
	comp := compensating
	if in.Compensating != nil {
		comp = clip(*in.Compensating, 4000)
	}
	excID := db.NewID()
	var newClass any
	if class != nil {
		newClass = class.ID
	}
	if _, err := tx.Exec(ctx, `insert into vuln_exceptions (tenant_id, id, number, application_id, reason, compensating, until, risk_score, risk_element_id,
		requested_by, requested_at, kind, waiver_class_id, renewal_of, renewal_count)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::uuid, $14)`,
		excID, number, appID, reason, comp, newUntil, score, riskID, sqlval.NullableTrim(actor.MemberID), s.now(), kind, newClass, id, count+1); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into vuln_exception_findings (tenant_id, exception_id, finding_id) select app_tenant(), $1, unnest($2::uuid[])`, excID, fids); err != nil {
		return nil, err
	}
	if err := insertSteps(ctx, tx, excID, steps); err != nil {
		return nil, err
	}
	el, err := s.eng.Get(ctx, tx, asReader(actor.MemberID), appID)
	if err != nil {
		return nil, err
	}
	label := "Eccezione per vulnerabilità (rinnovo)"
	if kind == KindPlan {
		label = "Piano di rimedio (rinnovo)"
	}
	cs := s.caseOf(ctx, tx, appID, kind, worst, count+1)
	reqID, err := s.ap.OpenSubjectWith(ctx, tx, actor, el, SubjectVulnException, PolicyVulnException, label, approval.Facts{Risk: &score, Extra: cs.Extra(class)})
	if err != nil {
		return nil, err
	}
	if reqID == "" {
		return nil, engine.InvalidCode("validation.devsecops.exception_no_policy", "approval", "nessuna politica di approvazione delle eccezioni: configurala in Configurazione → Regole delle vulnerabilità")
	}
	if _, err := tx.Exec(ctx, "update vuln_exceptions set approval_request_id = $2 where id = $1", excID, reqID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
		select app_tenant(), f.id, $2, $3::uuid, 'exception_requested', f.stage, f.stage, $4 from findings f where f.id = any($1::uuid[])`,
		fids, s.now(), sqlval.NullableTrim(actor.MemberID), "EV-"+fmt.Sprint(number)+": rinnovo, "+clip(reason, 300)); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.vuln_exception_renewed", "vuln_exception", excID, map[string]any{
		"number": number, "renewal_of": id, "renewal_count": count + 1, "findings": len(fids), "until": newUntil.Format(time.DateOnly), "class": classKeyOf(class)}); err != nil {
		return nil, err
	}
	v, err := s.exceptionsByID(ctx, tx, []string{excID})
	if err != nil || len(v) == 0 {
		return nil, err
	}
	return &v[0], nil
}

func classKeyOf(c *deadlines.Class) string {
	if c == nil {
		return ""
	}
	return c.Key
}
