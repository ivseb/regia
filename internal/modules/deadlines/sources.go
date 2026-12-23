package deadlines

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/deadlines/internal/deadlinessql"
	"regia/internal/platform/modules"
	"regia/internal/platform/rbac"
)

// seesVulns: le scadenze di eccezioni e piani di rimedio nominano CVE e applicazione, quindi le vede tutte chi
// legge le vulnerabilità (rbac/reads.go). I lavori interni, che non sono una persona, le vedono tutte.
func seesVulns(a engine.Actor) bool {
	return !a.Person || a.Has(rbac.VulnRead) || a.Has(rbac.TenantAdmin)
}

// TeamExceptionSQL è la condizione «l'eccezione x è del team di cui il membro è referente»: una delle sue
// vulnerabilità è di quel team, o lo è l'applicazione. È ciò che rivede il referente che non legge le
// vulnerabilità. member è un segnaposto di tipo uuid.
func TeamExceptionSQL(x, member string) string {
	return `(exists (select 1 from vuln_exception_findings tl
	           join findings tf on tf.tenant_id = tl.tenant_id and tf.id = tl.finding_id
	           join org_units tt on tt.tenant_id = tf.tenant_id and tt.id = tf.team_id
	           where tl.exception_id = ` + x + `.id and tt.manager_id = ` + member + `)
	  or exists (select 1 from ext_application ta
	           join org_units tt on tt.tenant_id = ta.tenant_id and tt.id = ta.owner_team_id
	           where ta.tenant_id = ` + x + `.tenant_id and ta.element_id = ` + x + `.application_id and tt.manager_id = ` + member + `))`
}

// vulnScope restituisce la condizione da aggiungere alle scadenze delle vulnerabilità per l'attore e il suo
// argomento: nessuna per chi le legge, «del mio team» per gli altri (nulla se l'attore non è un membro).
func vulnScope(a engine.Actor, x string, n int) (string, []any) {
	if seesVulns(a) {
		return "", nil
	}
	if a.MemberID == "" {
		return " and false", nil
	}
	return " and " + TeamExceptionSQL(x, fmt.Sprintf("$%d::uuid", n)), []any{a.MemberID}
}

// Le sorgenti di partenza: deroghe ai requisiti, eccezioni sulle vulnerabilità, piani di rimedio, tappe dei piani
// e override del gate. Leggono le tabelle direttamente (sotto RLS e con la visibilità degli elementi) per non
// dipendere dai moduli che le scrivono.

func init() {
	Register(Source{Kind: KindWaiver, Label: "Deroghe ai requisiti", Modules: []string{modules.Demand, modules.Projects}, Load: loadWaivers})
	Register(Source{Kind: KindException, Label: "Eccezioni sulle vulnerabilità", Modules: []string{modules.Devsecops}, Load: func(ctx context.Context, tx pgx.Tx, a engine.Actor, today time.Time) ([]Item, error) {
		return loadVuln(ctx, tx, a, today, "exception", KindException)
	}})
	Register(Source{Kind: KindPiano, Label: "Piani di rimedio", Modules: []string{modules.Devsecops}, Load: func(ctx context.Context, tx pgx.Tx, a engine.Actor, today time.Time) ([]Item, error) {
		return loadVuln(ctx, tx, a, today, "remediation_plan", KindPiano)
	}})
	Register(Source{Kind: KindTappa, Label: "Tappe dei piani di rimedio", Modules: []string{modules.Devsecops}, Load: loadStages})
	Register(Source{Kind: KindOverride, Label: "Override del gate di rilascio", Modules: []string{modules.Devsecops}, Load: loadOverrides})
}

func maxPtr(v *int) *int { return v }

// bodyOf: l'organo del primo passo con un organo della richiesta di approvazione (chi decide o ha deciso).
const bodyJoin = `
	left join lateral (select gb.id::text as id, gb.name, gb.kind from approval_steps st
	    join governance_bodies gb on gb.tenant_id = st.tenant_id and gb.id = st.approver_body_id
	    where st.request_id = %s order by st.ordinal limit 1) bd on true`

func loadWaivers(ctx context.Context, tx pgx.Tx, actor engine.Actor, today time.Time) ([]Item, error) {
	rows, err := deadlinessql.New(tx).WaiverItems(ctx, deadlinessql.WaiverItemsParams{Today: today, LookbackDays: LookbackDays})
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, r := range rows {
		it := Item{ID: r.ID, Key: r.Key, ObjectRef: r.ObjectRef, Object: r.Object, Renewals: int(r.Renewals), Class: r.Class, ClassKey: r.ClassKey,
			BodyID: r.BodyID, Body: r.Body, BodyKind: r.BodyKind}
		var maxR *int
		if r.MaxRenewals != nil {
			m := int(*r.MaxRenewals)
			maxR = &m
		}
		notice := int(r.NoticeDays)
		it.Kind, it.Ref, it.MaxRenewals = KindWaiver, it.Key, maxPtr(maxR)
		it.Object = it.ObjectRef + " · " + it.Object
		fill(&it, r.ExpiresOn, today, r.Stage == "expired")
		it.Actions = []string{ActionOpen}
		if !r.Renewing && CanRenew(it.DaysLeft, notice, it.Renewals, maxR) {
			it.Actions = append(it.Actions, ActionRenew)
		}
		if it.Status == statusInForce {
			it.Actions = append(it.Actions, ActionRevoke)
		}
		out = append(out, it)
	}
	return out, nil
}

func fill(it *Item, due, today time.Time, expired bool) {
	it.DueOn = due.Format(time.DateOnly)
	it.DaysLeft = daysBetween(today, due)
	it.Status = statusInForce
	if expired || it.DaysLeft < 0 {
		it.Status = statusOverdue
	}
}

// loadVuln e loadStages restano in SQL testuale: la condizione di visibilità («del mio team») si compone per
// attore con TeamExceptionSQL, che serve anche ad altri moduli, e ne cambia il testo e i parametri.
func loadVuln(ctx context.Context, tx pgx.Tx, actor engine.Actor, today time.Time, kind, itemKind string) ([]Item, error) {
	// Chi non legge le vulnerabilità rivede solo eccezioni e piani dei team di cui è referente.
	scope, scopeArgs := vulnScope(actor, "x", 4)
	rows, err := tx.Query(ctx, `
		select x.id::text, 'EV-' || x.number, e.ref, e.title, x.until, x.status, x.renewal_count,
		       coalesce(wc.name, ''), coalesce(wc.key, ''), wc.max_renewals,
		       coalesce(wc.notice_days, (select exception_notice_days from vuln_policy limit 1), 14),
		       coalesce(bd.id, ''), coalesce(bd.name, ''), coalesce(bd.kind, ''),
		       coalesce((select array_agg(c) from (select distinct f.cve as c from vuln_exception_findings l
		                  join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id
		                  where l.exception_id = x.id and f.cve is not null order by 1 limit 4) q), '{}'::text[]),
		       (select count(*) from vuln_exception_findings l where l.exception_id = x.id),
		       exists (select 1 from vuln_exceptions n where n.renewal_of = x.id and n.status = 'pending')
		from vuln_exceptions x
		join elements e on e.tenant_id = x.tenant_id and e.id = x.application_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join waiver_classes wc on wc.tenant_id = x.tenant_id and wc.id = x.waiver_class_id`+fmt.Sprintf(bodyJoin, "x.approval_request_id")+`
		where x.kind = $3 and x.status in ('approved', 'expired') and x.until >= $1::date - $2::int`+scope, append([]any{today, LookbackDays, kind}, scopeArgs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var it Item
		var title, status string
		var due time.Time
		var maxR *int
		var notice int
		var cves []string
		var n int
		var renewing bool
		if err := rows.Scan(&it.ID, &it.Key, &it.ObjectRef, &title, &due, &status, &it.Renewals, &it.Class, &it.ClassKey, &maxR, &notice,
			&it.BodyID, &it.Body, &it.BodyKind, &cves, &n, &renewing); err != nil {
			return nil, err
		}
		it.Kind, it.Ref, it.MaxRenewals, it.Application = itemKind, it.Key, maxPtr(maxR), it.ObjectRef
		it.Object = describeCVEs(cves, n) + " · " + title
		fill(&it, due, today, status == "expired")
		it.Actions = []string{ActionOpen}
		// Il referente che le rivede senza lavorare le vulnerabilità le apre e basta: rinnovo e revoca il
		// server glieli rifiuterebbe.
		works := seesVulns(actor) || actor.Has(rbac.ElementWrite)
		if works && !renewing && CanRenew(it.DaysLeft, notice, it.Renewals, maxR) {
			it.Actions = append(it.Actions, ActionRenew)
		}
		if works && it.Status == statusInForce {
			it.Actions = append(it.Actions, ActionRevoke)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func describeCVEs(cves []string, total int) string {
	if len(cves) == 0 {
		return fmt.Sprintf("%d vulnerabilità", total)
	}
	s := strings.Join(cves, ", ")
	if total > len(cves) {
		s += fmt.Sprintf(" (+%d)", total-len(cves))
	}
	return s
}

func loadStages(ctx context.Context, tx pgx.Tx, actor engine.Actor, today time.Time) ([]Item, error) {
	// Chi non legge le vulnerabilità vede le tappe che deve fare lui e quelle dei piani del suo team.
	scope, scopeArgs := "", []any(nil)
	if !seesVulns(actor) {
		if actor.MemberID == "" {
			return nil, nil
		}
		scope, scopeArgs = " and (st.owner_id = $1::uuid or "+TeamExceptionSQL("x", "$1::uuid")+")", []any{actor.MemberID}
	}
	rows, err := tx.Query(ctx, `
		select st.id::text, 'EV-' || x.number, st.ordinal, st.action, st.due, e.ref, coalesce(m.display_name, ''), coalesce(st.owner_id::text, ''),
		       coalesce(x.requested_by::text, '')
		from vuln_remediation_steps st
		join vuln_exceptions x on x.tenant_id = st.tenant_id and x.id = st.exception_id and x.status = 'approved'
		join elements e on e.tenant_id = x.tenant_id and e.id = x.application_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join members m on m.tenant_id = st.tenant_id and m.id = st.owner_id
		where not st.done`+scope, scopeArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var it Item
		var ord int
		var action string
		var due time.Time
		var requester string
		if err := rows.Scan(&it.ID, &it.Parent, &ord, &action, &due, &it.ObjectRef, &it.Owner, &it.OwnerID, &requester); err != nil {
			return nil, err
		}
		it.Kind, it.Key, it.Ref, it.Application = KindTappa, fmt.Sprintf("%s · tappa %d", it.Parent, ord), it.Parent, it.ObjectRef
		it.Object = action
		it.DueOn = due.Format(time.DateOnly)
		it.DaysLeft = daysBetween(today, due)
		it.Status = statusDaFare
		if it.DaysLeft < 0 {
			it.Status = statusDelay
		}
		it.Actions = []string{ActionOpen}
		// La tappa la segna chi la deve fare, chi ha chiesto il piano e chi lavora le vulnerabilità; al
		// referente che la rivede soltanto non si propone un pulsante che il server rifiuterebbe.
		if seesVulns(actor) || it.OwnerID == actor.MemberID || requester == actor.MemberID {
			it.Actions = append(it.Actions, ActionStepDone)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func loadOverrides(ctx context.Context, tx pgx.Tx, actor engine.Actor, today time.Time) ([]Item, error) {
	rows, err := deadlinessql.New(tx).OverrideItems(ctx, today)
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, r := range rows {
		it := Item{ID: r.ID, ObjectRef: r.ObjectRef, BodyID: r.BodyID, Body: r.Body, BodyKind: r.BodyKind}
		title, env, exp := r.Title, r.Environment, *r.ExpiresAt
		day := time.Date(exp.UTC().Year(), exp.UTC().Month(), exp.UTC().Day(), 0, 0, 0, 0, time.UTC)
		it.Kind, it.Key, it.Ref, it.Application = KindOverride, "Override "+it.ObjectRef+" · "+env, it.ObjectRef, it.ObjectRef
		it.Object = it.ObjectRef + " · " + title + " (" + env + ")"
		fill(&it, day, today, exp.Before(today))
		it.Actions = []string{ActionOpen, ActionRevoke}
		out = append(out, it)
	}
	return out, nil
}
