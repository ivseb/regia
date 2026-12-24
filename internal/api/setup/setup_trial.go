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
	Detail string `json:"detail,omitempty"`
	Amount int64  `json:"amount,omitempty"`
}

type launchReport struct {
	Checks []launchCase `json:"checks"`
	Ready  bool         `json:"ready"`
}

func (out *launchReport) add(key string, ok, required bool, detail string) {
	status := "ok"
	if !ok {
		status = "warning"
		if required {
			out.Ready = false
			status = "blocked"
		}
	}
	out.Checks = append(out.Checks, launchCase{Key: key, Status: status, Detail: detail})
}

// pilotInput indica con chi si fa la prova; ciò che manca lo sceglie il sistema.
type pilotInput struct {
	Requester string `json:"requester"`
	Sponsor   string `json:"sponsor"`
	Unit      string `json:"unit"`
}

// launchTest prova la configurazione sui moduli accesi con una richiesta finta, poi annullata, e restituisce i controlli
// con il loro esito. Nel registro resta solo l'esito aggregato; se non c'è niente che blocca, il passo «Prova» è fatto.
func (s *Server) launchTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in pilotInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	shared.TenantJSON(s.State, w, r, p, false, 200, func(tx pgx.Tx) (any, error) {
		out := &launchReport{Ready: true}
		if err := s.checkPilot(ctx, tx, in, out); err != nil {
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
		if err := setup.SetStepReviewed(ctx, tx, stepTrial, p.MemberID, out.Ready); err != nil {
			return nil, err
		}
		if err := setupAudit(ctx, tx, r, p, "setup.step.trial", trialPayload{Blocked: blocked, Warnings: warnings, Ready: out.Ready}); err != nil {
			return nil, err
		}
		return out, nil
	})
}

func (s *Server) checkPilot(ctx context.Context, tx pgx.Tx, in pilotInput, out *launchReport) error {
	off, err := shared.OffModules(ctx, tx)
	if err != nil {
		return err
	}
	s.addEnvironmentChecks(out)
	for _, check := range setup.PilotChecks() {
		if off[check.Module] {
			continue
		}
		ok, err := check.Run(ctx, tx)
		if err != nil {
			return err
		}
		out.add(check.Key, ok, check.Required, "")
	}
	people, active, err := pilotColleagues(ctx, tx, off, out)
	if err != nil {
		return err
	}
	if off["demand"] {
		return nil
	}
	return s.checkDemandTrial(ctx, tx, in, out, people, active)
}

// addEnvironmentChecks aggiunge le verifiche dell'installazione (accesso, posta, HTTPS, copie di sicurezza) che non toccano il database.
func (s *Server) addEnvironmentChecks(out *launchReport) {
	out.add("signin", s.OIDC != nil || !s.Auth.PasswordLoginDisabled(), true, "")
	out.add("smtp", s.Administration.InviteMail != nil, false, "")
	out.add("https", strings.HasPrefix(strings.ToLower(s.Administration.BaseURL), "https://"), false, "")
	var backups doctor.Report
	if s.BackupDir != "" {
		doctor.Backups(&backups, s.BackupDir, time.Now())
	}
	out.add("backups", backups.Count(doctor.OK) > 0, false, "")
}

// pilotColleagues verifica i colleghi attivi non amministratori e le azioni scoperte; restituisce chi può fare la prova e l'insieme dei suoi identificativi.
func pilotColleagues(ctx context.Context, tx pgx.Tx, off map[string]bool, out *launchReport) ([]responsibilitieshttp.DutyHolder, map[string]bool, error) {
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
	out.add("colleagues", len(people) > 0, true, "")
	duties, err := responsibilitieshttp.DutiesCoverageOf(ctx, tx, off, people)
	if err != nil {
		return nil, nil, err
	}
	for _, d := range duties {
		if d.Enabled && d.Gap() {
			out.add("duty", false, d.Level == rbac.DutyBlocking, d.Key)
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
	out.add("unit", unit != "", true, label)
	out.add("requester", who.ID != "", true, who.Name)
	out.add("sponsor", sponsor.ID != "", true, sponsor.Name)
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
		return engine.ErrForbidden // la prova con i permessi di chi amministra passerebbe sempre
	}

	estimate := int64(8000000)
	el, e := s.Demand.Create(ctx, tx, actor, demand.NewRequest{Title: "Prova di avvio", Description: "Verifica della configurazione", SponsorID: sponsor.ID, Data: demand.Data{RequestingUnitID: &unit, EstimateHighCents: &estimate}})
	if e != nil {
		out.add("create", false, true, "")
		return nil
	}
	out.add("create", true, true, "")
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
	out.add("send", submitted, true, strings.Join(reason, ", "))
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
		out.add("stage", false, false, "")
		return nil
	}
	for _, stage := range stages {
		for _, amount := range []int64{40000, 80000, 300000} {
			route, e := s.Approvals.Preview(ctx, tx, actor, el, stage, amount*100)
			if e != nil {
				return e
			}
			if route == nil {
				out.add("route", false, true, stage)
			} else {
				var targets []string
				for _, entry := range route.Entries {
					targets = append(targets, entry.Label)
				}
				out.add("route", !route.Gap && route.CoveredBy(active), true, stage+" · "+strings.Join(targets, ", "))
			}
			out.Checks[len(out.Checks)-1].Amount = amount
		}
	}
	return nil
}
