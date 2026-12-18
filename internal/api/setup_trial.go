package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/doctor"
	"regia/internal/platform/rbac"
)

type launchCase struct {
	Key    string `json:"key"`
	Status string `json:"status"`
	Step   int    `json:"step"`
	Detail string `json:"detail,omitempty"`
	Amount int64  `json:"amount,omitempty"`
}

type launchReport struct {
	Checks []launchCase `json:"checks"`
	Ready  bool         `json:"ready"`
}

func (out *launchReport) add(key string, ok, required bool, step int, detail string) {
	status := "ok"
	if !ok {
		status = "warning"
		if required {
			out.Ready = false
			status = "blocked"
		}
	}
	out.Checks = append(out.Checks, launchCase{Key: key, Status: status, Detail: detail, Step: step})
}

type pilotInput struct {
	Revision  int    `json:"revision"`
	Requester string `json:"requester"`
	Sponsor   string `json:"sponsor"`
	Unit      string `json:"unit"`
}

func (s *Server) launchTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in pilotInput
	if !decodeJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	tenantJSON(s, w, r, p, false, 200, func(tx pgx.Tx) (any, error) {
		d, err := loadLaunch(ctx, tx)
		if err != nil {
			return nil, err
		}
		if d.Revision != in.Revision || d.Revision == 0 {
			return nil, staleGuide()
		}
		out := &launchReport{Ready: true}
		if err = s.checkPilot(ctx, tx, d.Plan, in, out); err != nil {
			return nil, err
		}
		blocked, warnings := 0, 0
		for _, c := range out.Checks {
			switch c.Status {
			case "blocked":
				blocked++
			case "warning":
				warnings++
			}
		}
		// Le prove sono già annullate. Resta solo l'esito aggregato.
		if err = avvioAudit(ctx, tx, r, p, "avvio.step.collaudo", map[string]any{"revision": d.Revision, "blocked": blocked, "warnings": warnings, "ready": out.Ready}); err != nil {
			return nil, err
		}
		return out, nil
	})
}

func (s *Server) checkPilot(ctx context.Context, tx pgx.Tx, plan launchPlan, in pilotInput, out *launchReport) error {
	off, err := offModules(ctx, tx)
	if err != nil {
		return err
	}
	scope := map[string]bool{}
	for _, m := range moduleDefs {
		scope[m.Key] = !slices.Contains(plan.Modules, m.Key) || off[m.Key]
	}
	for _, k := range plan.Modules {
		out.add("module", !off[k], true, 1, k)
	}
	access := plan.Access
	if access == "oidc" || access == "mixed" {
		out.add("sso", s.oidc != nil, true, 2, "")
	}
	if access == "local" || access == "mixed" {
		out.add("password", !s.auth.PasswordLoginDisabled(), true, 2, "")
	}
	out.add("smtp", s.adm.inviteMail != nil, false, 2, "")
	out.add("https", strings.HasPrefix(strings.ToLower(s.adm.baseURL), "https://"), false, -1, "")
	var backups doctor.Report
	if s.backupDir != "" {
		doctor.Backups(&backups, s.backupDir, time.Now())
	}
	out.add("backups", backups.Count(doctor.OK) > 0, false, -1, "")
	type pilotCheck struct {
		key, module, sql string
		step             int
		required         bool
	}
	checks := []pilotCheck{
		{"delegation", "", "not exists(select from setup_assignments where state<>'done')", 4, true},
		{"teamReady", "work", `exists(select from teams t join spaces s on s.id=t.delivery_space_id and not s.archived
 join members lead on lead.id=t.lead_id and lead.status='active'
 join team_members tm on tm.team_id=t.id join members m on m.id=tm.member_id and m.status='active'
 where not t.archived)`, 2, true},
		{"discoveryCreators", "discovery", "exists(select from discovery_config d join members m on m.id=any(d.creators) and m.tenant_id=d.tenant_id where m.status='active' and m.member_type='standard')", 3, false},
		{"documents", "knowledge", "exists(select from spaces s join members m on m.id=s.lead_id and m.status='active' where not s.archived and s.kind='knowledge')", 3, true},
		{"apps", "architecture", "exists(select from ext_application)", 3, false},
		{"framework", "grc", "exists(select from frameworks f join framework_versions v on v.framework_id=f.id where f.owner_tenant_id=app_tenant() and v.status='published')", 3, false},
		{"connector", "devsecops", "exists(select from integrations where active and kind in ('github','gitlab','gitea'))", 3, false},
		{"project", "projects", "exists(select from process_versions v join process_definitions d on d.id=v.process_id join element_types t on t.id=d.type_id where t.key='project' and v.status='published')", 3, true},
	}
	if access == "scim" {
		checks = append(checks, pilotCheck{"sync", "", "exists(select from scim_tokens where revoked_at is null)", 2, true})
	}
	for _, check := range checks {
		if scope[check.module] {
			continue
		}
		var ok bool
		if err := tx.QueryRow(ctx, "select "+check.sql).Scan(&ok); err != nil {
			return err
		}
		out.add(check.key, ok, check.required, check.step, "")
	}
	people, err := loadDutyHolders(ctx, tx)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `select id::text from members where status='active' and member_type in ('standard','requester')
 and account_id is not null and (access_until is null or access_until>now())`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	active := map[string]bool{}
	for _, id := range ids {
		active[id] = true
	}
	people = slices.DeleteFunc(people, func(h dutyHolder) bool { return h.Admin || !active[h.ID] })
	clear(active)
	for _, h := range people {
		active[h.ID] = true
	}
	out.add("colleagues", len(people) > 0, true, 2, "")
	duties, err := dutiesCoverageOf(ctx, tx, scope, people)
	if err != nil {
		return err
	}
	for _, d := range duties {
		if d.Enabled && d.Gap() {
			out.add("duty", false, d.Level == rbac.DutyBlocking, 2, d.Key)
		}
	}
	if !slices.Contains(plan.Modules, "demand") || off["demand"] {
		return nil
	}
	// Le persone di prova sono membri effettivi. Nessun permesso viene aggiunto.
	var who, sponsor dutyHolder
	for _, h := range people {
		if (in.Requester == "" || in.Requester == h.ID) && h.ID != in.Sponsor && (slices.Contains(h.Perms, "element.write") || slices.Contains(h.Perms, "portal.submit")) {
			who = h
			break
		}
	}
	for _, h := range people {
		if h.ID != who.ID && (in.Sponsor == "" || in.Sponsor == h.ID) {
			sponsor = h
			break
		}
	}
	var unit, label string
	err = tx.QueryRow(ctx, "select id::text,name from org_units where not archived and ($1='' or id::text=$1) order by name,id limit 1", in.Unit).Scan(&unit, &label)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	out.add("unit", unit != "", true, 2, label)
	out.add("requester", who.ID != "", true, 2, who.Name)
	out.add("sponsor", sponsor.ID != "", true, 2, sponsor.Name)
	if unit == "" || who.ID == "" || sponsor.ID == "" {
		return nil
	}
	return s.simulateDemand(ctx, tx, out, who, sponsor, unit, active)
}

// Le azioni del processo, notifiche e audit della richiesta di prova sono nella
// sottotransazione. Non si può confermare il lavoro di prova, nemmeno per errore.
func (s *Server) simulateDemand(ctx context.Context, parent pgx.Tx, out *launchReport, who, sponsor dutyHolder, unit string, active map[string]bool) (err error) {
	tx, err := parent.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if rollback := tx.Rollback(ctx); rollback != nil {
			err = rollback
		}
	}()
	actor := engine.Actor{Person: true, MemberID: who.ID}
	var m auth.Membership
	m.MemberID = who.ID
	if err = tx.QueryRow(ctx, "select account_id::text, member_type, tenant_id::text from members where id=$1 and status='active' and (access_until is null or access_until>now())", who.ID).Scan(&actor.AccountID, &m.MemberType, &m.TenantID); err != nil {
		return err
	}
	actor.Permissions, err = auth.MemberPermissions(ctx, tx, m)
	if err != nil {
		return err
	}
	if actor.Has(rbac.TenantAdmin) {
		return staleGuide()
	}

	estimate := int64(8000000)
	el, e := s.demand.Create(ctx, tx, actor, demand.NewRequest{Title: "Prova di avvio", Description: "Verifica della configurazione", SponsorID: sponsor.ID, Data: demand.Data{RequestingUnitID: &unit, EstimateHighCents: &estimate}})
	if e != nil {
		out.add("create", false, true, 3, "")
		return nil
	}
	out.add("create", true, true, 3, "")
	available, e := s.eng.Available(ctx, tx, actor, el)
	if e != nil {
		return e
	}
	submitted := false
	var reason []string
	for _, tr := range available {
		if !tr.Forward || tr.Override {
			continue
		}
		if len(tr.Blocked) > 0 || len(tr.Missing) > 0 {
			reason = append(reason, tr.Blocked...)
			reason = append(reason, tr.Missing...)
			continue
		}
		next, e := s.eng.Transition(ctx, tx, actor, el.ID, tr.To, "Prova di avvio", engine.TransitionOpts{})
		if e != nil {
			break
		}
		el = next
		submitted = true
		reason = nil
		break
	}
	out.add("send", submitted, true, 3, strings.Join(reason, ", "))
	if !submitted || el.ProcessVersionID == nil {
		return nil
	}
	var flow engine.Workflow
	if err = tx.QueryRow(ctx, "select definition from process_versions where id=$1", *el.ProcessVersionID).Scan(&flow); err != nil {
		return err
	}
	var stages []string
	for _, tr := range flow.Transitions {
		if tr.Approval != "" && !slices.Contains(stages, tr.To) {
			stages = append(stages, tr.To)
		}
	}
	if len(stages) == 0 {
		out.add("stage", false, false, 3, "")
		return nil
	}
	for _, stage := range stages {
		for _, amount := range []int64{40000, 80000, 300000} {
			route, e := s.approvals.Preview(ctx, tx, actor, el, stage, amount*100)
			if e != nil {
				return e
			}
			if route == nil {
				out.add("route", false, true, 3, stage)
			} else {
				var targets []string
				for _, entry := range route.Entries {
					targets = append(targets, entry.Label)
				}
				out.add("route", !route.Gap && route.CoveredBy(active), true, 3, stage+" · "+strings.Join(targets, ", "))
			}
			out.Checks[len(out.Checks)-1].Amount = amount
		}
	}
	return nil
}
