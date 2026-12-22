package setup

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	responsibilitieshttp "regia/internal/api/responsibilities"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/setup"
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

// launchTest esegue la prova del piano di avvio con dati di prova, poi annullati, e restituisce i controlli con il loro esito e se l'organizzazione è pronta.
// revision deve essere la revisione corrente del piano, altrimenti la richiesta è respinta; l'esito aggregato è registrato nel registro di audit.
func (s *Server) launchTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in pilotInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	shared.TenantJSON(s.State, w, r, p, false, 200, func(tx pgx.Tx) (any, error) {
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
		if err = setupAudit(ctx, tx, r, p, "setup.step.trial", trialPayload{Revision: d.Revision, Blocked: blocked, Warnings: warnings, Ready: out.Ready}); err != nil {
			return nil, err
		}
		return out, nil
	})
}

func (s *Server) checkPilot(ctx context.Context, tx pgx.Tx, plan launchPlan, in pilotInput, out *launchReport) error {
	off, err := shared.OffModules(ctx, tx)
	if err != nil {
		return err
	}
	scope := map[string]bool{}
	for _, m := range shared.ModuleDefs {
		scope[m.Key] = !slices.Contains(plan.Modules, m.Key) || off[m.Key]
	}
	s.addEnvironmentChecks(plan, off, out)
	checks := setup.PilotChecks(plan.Access == "scim")
	for _, check := range checks {
		if scope[check.Module] {
			continue
		}
		ok, err := check.Run(ctx, tx)
		if err != nil {
			return err
		}
		out.add(check.Key, ok, check.Required, check.Step, "")
	}
	people, active, err := pilotColleagues(ctx, tx, scope, out)
	if err != nil {
		return err
	}
	if !slices.Contains(plan.Modules, "demand") || off["demand"] {
		return nil
	}
	return s.checkDemandTrial(ctx, tx, in, out, people, active)
}

// addEnvironmentChecks aggiunge le verifiche dell'ambiente (moduli, accesso, posta, HTTPS, copie di sicurezza) che non toccano il database.
func (s *Server) addEnvironmentChecks(plan launchPlan, off map[string]bool, out *launchReport) {
	for _, k := range plan.Modules {
		out.add("module", !off[k], true, 1, k)
	}
	access := plan.Access
	if access == "oidc" || access == "mixed" {
		out.add("sso", s.OIDC != nil, true, 2, "")
	}
	if access == "local" || access == "mixed" {
		out.add("password", !s.Auth.PasswordLoginDisabled(), true, 2, "")
	}
	out.add("smtp", s.Administration.InviteMail != nil, false, 2, "")
	out.add("https", strings.HasPrefix(strings.ToLower(s.Administration.BaseURL), "https://"), false, -1, "")
	var backups doctor.Report
	if s.BackupDir != "" {
		doctor.Backups(&backups, s.BackupDir, time.Now())
	}
	out.add("backups", backups.Count(doctor.OK) > 0, false, -1, "")
}

// pilotColleagues verifica i colleghi attivi non amministratori e le azioni scoperte; restituisce chi può fare la prova e l'insieme dei suoi identificativi.
func pilotColleagues(ctx context.Context, tx pgx.Tx, scope map[string]bool, out *launchReport) ([]responsibilitieshttp.DutyHolder, map[string]bool, error) {
	people, err := responsibilitieshttp.LoadDutyHolders(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	ids, err := setup.ActiveStaffIDs(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	active := map[string]bool{}
	for _, id := range ids {
		active[id] = true
	}
	people = slices.DeleteFunc(people, func(h responsibilitieshttp.DutyHolder) bool { return h.Admin || !active[h.ID] })
	clear(active)
	for _, h := range people {
		active[h.ID] = true
	}
	out.add("colleagues", len(people) > 0, true, 2, "")
	duties, err := responsibilitieshttp.DutiesCoverageOf(ctx, tx, scope, people)
	if err != nil {
		return nil, nil, err
	}
	for _, d := range duties {
		if d.Enabled && d.Gap() {
			out.add("duty", false, d.Level == rbac.DutyBlocking, 2, d.Key)
		}
	}
	return people, active, nil
}

// checkDemandTrial sceglie richiedente, sponsor e unità della richiesta di prova e, se ci sono tutti, la simula.
func (s *Server) checkDemandTrial(ctx context.Context, tx pgx.Tx, in pilotInput, out *launchReport, people []responsibilitieshttp.DutyHolder, active map[string]bool) error {
	// Le persone di prova sono membri effettivi. Nessun permesso viene aggiunto.
	var who, sponsor responsibilitieshttp.DutyHolder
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
	unit, label, err := setup.FirstOrgUnit(ctx, tx, in.Unit)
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
func (s *Server) simulateDemand(ctx context.Context, parent pgx.Tx, out *launchReport, who, sponsor responsibilitieshttp.DutyHolder, unit string, active map[string]bool) (err error) {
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
	if actor.AccountID, m.MemberType, m.TenantID, err = setup.ActiveMemberLogin(ctx, tx, who.ID); err != nil {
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
	el, e := s.Demand.Create(ctx, tx, actor, demand.NewRequest{Title: "Prova di avvio", Description: "Verifica della configurazione", SponsorID: sponsor.ID, Data: demand.Data{RequestingUnitID: &unit, EstimateHighCents: &estimate}})
	if e != nil {
		out.add("create", false, true, 3, "")
		return nil
	}
	out.add("create", true, true, 3, "")
	available, e := s.Engine.Available(ctx, tx, actor, el)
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
		next, e := s.Engine.Transition(ctx, tx, actor, el.ID, tr.To, "Prova di avvio", engine.TransitionOpts{})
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
	return s.previewTrialApprovals(ctx, tx, actor, el, active, out)
}

func (s *Server) previewTrialApprovals(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, active map[string]bool, out *launchReport) error {
	flow, err := setup.ProcessVersionDefinition(ctx, tx, *el.ProcessVersionID)
	if err != nil {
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
			route, e := s.Approvals.Preview(ctx, tx, actor, el, stage, amount*100)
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
