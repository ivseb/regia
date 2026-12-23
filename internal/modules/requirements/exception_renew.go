package requirements

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/db"
	"regia/internal/platform/modules"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
	"regia/internal/platform/telemetry"
)

// ---------------------------------------------------------------------------
// Rinnovo

// RenewInput chiede il rinnovo di una deroga approvata (o scaduta da poco).
type RenewInput struct {
	Reason       string  `json:"reason"`
	ExpiresOn    string  `json:"expires_on"`
	Compensating *string `json:"compensating"`
	RiskLevel    *string `json:"risk_level"`
	Submit       *bool   `json:"submit"`
}

// RenewException rinnova una deroga: ne crea una nuova (renewal_of, rinnovi + 1) sulle stesse celle, con la sua
// motivazione e la sua scadenza, e ne chiede l'approvazione secondo la classe. La vecchia resta in vigore finché la
// nuova non è decisa; approvata, passa a «rinnovata». Si rinnova dentro il preavviso o a scadenza passata da non più
// di 30 giorni, fino al numero di rinnovi che la classe ammette.
func (s *Service) RenewException(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in RenewInput) (*ExceptionView, error) {
	old, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if old.TypeKey != ExceptionType {
		return nil, engine.ErrNotFound
	}
	x, err := loadException(ctx, tx, old.ID, true)
	if err != nil {
		return nil, err
	}
	if x.Stage != "approved" && x.Stage != "expired" {
		return nil, engine.InvalidCode("validation.waivers.renew_stage", "stage", "si rinnova una deroga in vigore o scaduta da poco")
	}
	req, err := s.requireRenewer(ctx, tx, actor, old, x)
	if err != nil {
		return nil, err
	}
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	class, err := s.checkRenewable(ctx, tx, st, x, old.ID)
	if err != nil {
		return nil, err
	}
	q := reqsql.New(tx)
	ei := ExceptionInput{Reason: in.Reason, RiskLevel: x.RiskLevel, ExpiresOn: in.ExpiresOn, Compensating: x.Compensating, Submit: in.Submit}
	if in.RiskLevel != nil {
		ei.RiskLevel = *in.RiskLevel
	}
	if in.Compensating != nil {
		ei.Compensating = *in.Compensating
	}
	maxDays := classMaxDays(st, class)
	exp, lvl, err := s.validateException(st, &ei, maxDays)
	if err != nil {
		return nil, err
	}
	// Le celle della deroga che non sono già verificate.
	impacts, err := q.RenewableCells(ctx, reqsql.RenewableCellsParams{RequirementID: x.RequirementID, ImpactIds: x.ImpactIds})
	if err != nil {
		return nil, err
	}
	if len(impacts) == 0 {
		return nil, engine.InvalidCode("validation.requirements.waiver_no_cells", "impacts", "nessuna cella del requisito da coprire con una deroga")
	}
	ex, err := s.createException(ctx, tx, actor, req, impacts, ei, exp, lvl, class, old.ID, int(x.RenewalCount)+1)
	if err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, old.ID, actor.MemberID, "exception", "renewed_by",
		exceptionRenewedActivity{Exception: ex.Key, ExpiresOn: exp.Format(time.DateOnly)}, nil); err != nil {
		return nil, err
	}
	return s.submitNew(ctx, tx, actor, ex, ei.Submit)
}

// requireRenewer risolve il requisito della deroga e chiede che chi rinnova ne sia responsabile, abbia chiesto la deroga o possa scrivere.
func (s *Service) requireRenewer(ctx context.Context, tx pgx.Tx, actor engine.Actor, old *engine.Element, x *exceptionRow) (*engine.Element, error) {
	req, err := s.resolve(ctx, tx, actor, x.RequirementKey)
	if err != nil {
		return nil, err
	}
	owner, err := engine.HasRole(ctx, tx, req.ID, actor.MemberID, []string{RoleOwner})
	if err != nil {
		return nil, err
	}
	requester, err := engine.HasRole(ctx, tx, old.ID, actor.MemberID, []string{RoleRequester})
	if err != nil {
		return nil, err
	}
	if !owner && !requester && !actor.Has(rbac.ElementWrite) {
		return nil, engine.ErrForbidden
	}
	return req, nil
}

// checkRenewable controlla classe, numero di rinnovi, finestra di rinnovo e rinnovi in corso, e restituisce la classe che vale.
func (s *Service) checkRenewable(ctx context.Context, tx pgx.Tx, st *Settings, x *exceptionRow, oldID string) (*deadlines.Class, error) {
	class, err := deadlines.ClassByID(ctx, tx, sqlval.Deref(x.WaiverClassID))
	if err != nil {
		return nil, err
	}
	if class == nil {
		// Una deroga di prima delle classi, o nessuna classe la riguardava: se adesso ce n'è una, vale dal rinnovo.
		if class, err = s.assignClass(ctx, tx, st, x.RiskLevel, int(x.RenewalCount)+1); err != nil {
			return nil, err
		}
	}
	notice := st.ExpiryNoticeDays
	var maxR *int
	if class != nil {
		notice, maxR = class.NoticeDays, &class.MaxRenewals
	}
	if maxR != nil && int(x.RenewalCount) >= *maxR {
		return nil, engine.InvalidParams("validation.waivers.max_renewals", "renewal", map[string]any{"max": *maxR, "used": x.RenewalCount},
			"questa classe ammette %d rinnovi: %d già usati", *maxR, x.RenewalCount)
	}
	left := int(x.ExpiresOn.Sub(s.today()).Hours() / 24)
	if !deadlines.CanRenew(left, notice, int(x.RenewalCount), maxR) {
		return nil, engine.InvalidParams("validation.waivers.renew_window", "stage", map[string]any{"notice": notice, "grace": deadlines.RenewGrace},
			"si rinnova negli ultimi %d giorni di validità o fino a %d giorni dopo la scadenza", notice, deadlines.RenewGrace)
	}
	pending, err := reqsql.New(tx).RenewalPending(ctx, oldID)
	if err != nil {
		return nil, err
	}
	if pending {
		return nil, engine.InvalidCode("validation.waivers.renew_pending", "stage", "c'è già un rinnovo in corso per questa deroga")
	}
	return class, nil
}

// ---------------------------------------------------------------------------
// Scadenze

// ExpiryReport conta gli avvisi e le scadenze di un giro del job.
type ExpiryReport struct {
	Notices int `json:"notices"`
	Expired int `json:"expired"`
}

// RunExpiry esegue il job delle scadenze a intervalli finché ctx non è chiuso.
func (s *Service) RunExpiry(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = time.Hour
	}
	run := func() {
		finish := telemetry.Job(ctx, "requirement_expiry")
		rep, err := s.CheckExpiry(ctx, d)
		finish(rep.Notices+rep.Expired, err)
		if err != nil {
			log.Warn("scadenze delle deroghe", "errore", err)
		} else if rep.Notices+rep.Expired > 0 {
			log.Info("scadenze delle deroghe", "preavvisi", rep.Notices, "scadute", rep.Expired)
		}
	}
	run()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

// CheckExpiry controlla le deroghe in vigore di tutti i tenant.
func (s *Service) CheckExpiry(ctx context.Context, d *db.DB) (ExpiryReport, error) {
	// Solo l'elenco dei tenant passa dal ruolo di piattaforma; il resto gira sotto RLS.
	tenants, err := reqsql.New(d.Owner).TenantsWithApprovedExceptions(ctx)
	if err != nil {
		return ExpiryReport{}, err
	}
	var total ExpiryReport
	var errs []error
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			rep, err := s.CheckExpiryTenant(ctx, tx)
			total.Notices += rep.Notices
			total.Expired += rep.Expired
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// CheckExpiryTenant: le deroghe scadute (scadenza passata) tornano aperte con un passaggio
// di sistema; quelle vicine alla scadenza ricevono un preavviso, una volta sola.
func (s *Service) CheckExpiryTenant(ctx context.Context, tx pgx.Tx) (ExpiryReport, error) {
	if off, err := modules.AllOff(ctx, tx, modules.Demand, modules.Projects); err != nil || off {
		return ExpiryReport{}, err
	}
	var rep ExpiryReport
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return rep, err
	}
	today := s.today()
	q := reqsql.New(tx)
	list, err := q.ExpiringExceptions(ctx, reqsql.ExpiringExceptionsParams{Today: today, NoticeDays: int32(st.ExpiryNoticeDays)})
	if err != nil {
		return rep, err
	}
	sys := engine.Actor{Permissions: []string{"element.read"}}
	for _, row := range list {
		x := exceptionRow(row)
		if x.ExpiresOn.Before(today) {
			el, err := s.eng.Get(ctx, tx, reader(""), x.ID)
			if err != nil {
				return rep, err
			}
			phase, err := s.phaseFor(ctx, tx, el, ActionException, "expired")
			if err != nil {
				return rep, err
			}
			if phase == "" {
				return rep, fmt.Errorf("deroga %s: il processo non ha una fase per lo stadio expired", x.Key)
			}
			if _, err := s.eng.Transition(ctx, tx, sys, x.ID, phase, "Scaduta il "+x.ExpiresOn.Format(time.DateOnly), engine.TransitionOpts{System: true}); err != nil {
				return rep, err
			}
			rep.Expired++
			continue
		}
		if err := q.MarkExceptionNoticeSent(ctx, x.ID); err != nil {
			return rep, err
		}
		days := int(x.ExpiresOn.Sub(today).Hours() / 24)
		if err := s.notifyException(ctx, tx, sys, &x, exceptionExpiringNotice{Event: "exception_expiring", Exception: x.Key,
			Requirement: x.RequirementKey, ExpiresOn: x.ExpiresOn.Format(time.DateOnly), Days: days}, false); err != nil {
			return rep, err
		}
		rep.Notices++
	}
	return rep, nil
}
