package finance

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/modules/finance/internal/evplan"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
	"regia/internal/platform/telemetry"
)

// Earned value (docs/development/demand.md): opzionale per progetto (ext_project).
//   - BAC: il budget di baseline indicato, altrimenti il budget approvato corrente.
//   - PV: BAC × la quota di lavoro pianificata alla data, dalle date degli impatti e dalle
//     loro stime in giorni (in mancanza, la durata); senza impatti datati, la finestra
//     della richiesta.
//   - EV: BAC × percentuale di completamento, secondo il metodo: dichiarata
//     (percent_complete), impatti conclusi a peso uguale (milestones, 0/100), impatti
//     pesati con la stima, quelli in corso al 50% (work_packages, 50/50).
//   - AC: il consuntivo dagli aggregati fino al mese della data.
// Una fotografia per mese (ev_snapshots), aggiornata ogni giorno dal job in-process e su
// richiesta; i mesi passati restano come sono.

var pmRoles = []string{"pmo", "project_manager"}

// Snapshot è la fotografia mensile dell'earned value di un progetto: valore pianificato (PV), maturato (EV) e costo reale (AC) con gli indici
// CPI e SPI e le stime a finire, in centesimi. Manual è vero se la percentuale di completamento è stata indicata a mano.
type Snapshot struct {
	PeriodEnd  string    `json:"period_end"`
	BACCents   int64     `json:"bac_cents"`
	PVCents    int64     `json:"pv_cents"`
	EVCents    int64     `json:"ev_cents"`
	ACCents    int64     `json:"ac_cents"`
	Percent    float64   `json:"percent_complete"`
	CPI        *float64  `json:"cpi"`
	SPI        *float64  `json:"spi"`
	EACCents   *int64    `json:"eac_cents"` // BAC / CPI
	VACCents   *int64    `json:"vac_cents"` // BAC − EAC
	Manual     bool      `json:"manual"`
	ComputedAt time.Time `json:"computed_at"`
}

// CurvePoint è un punto della curva del valore pianificato nel tempo.
type CurvePoint struct {
	Date    string `json:"date"`
	PVCents int64  `json:"pv_cents"`
}

// Project è un progetto con earned value: il metodo, il budget di baseline (BAC), le ultime fotografie e la curva pianificata.
// CanEdit dice se chi guarda può modificarlo.
type Project struct {
	ElementID        string       `json:"element_id"`
	Key              string       `json:"key"`
	Title            string       `json:"title"`
	Enabled          bool         `json:"ev_enabled"`
	Method           *string      `json:"ev_method"`
	PercentComplete  float64      `json:"percent_complete"`
	BaselineBudgetID *string      `json:"baseline_budget_id"`
	BACCents         int64        `json:"bac_cents"`
	PlanStart        *string      `json:"plan_start"`
	PlanEnd          *string      `json:"plan_end"`
	Latest           *Snapshot    `json:"latest"`
	Snapshots        []Snapshot   `json:"snapshots,omitempty"`
	Curve            []CurvePoint `json:"curve,omitempty"`
	CanEdit          bool         `json:"can_edit"`
	Message          string       `json:"message,omitempty"`
}

func actualTo(ctx context.Context, tx pgx.Tx, elementID string, d time.Time) (int64, error) {
	return allocsql.New(tx).EvActualTo(ctx, allocsql.EvActualToParams{ElementID: elementID, Period: monthStart(d)})
}

// computeSnapshot scrive la fotografia del mese di asOf (alla data asOf). pct = nil usa il metodo.
func computeSnapshot(ctx context.Context, tx pgx.Tx, elementID string, asOf time.Time, pct *float64) error {
	p, err := evplan.Load(ctx, tx, elementID)
	if err != nil {
		return err
	}
	if !p.Enabled {
		return engine.InvalidCode("validation.finance.ev_disabled", "ev_enabled", "l'earned value non è attivo per questo progetto")
	}
	percent := p.Complete()
	if pct != nil {
		percent = *pct
	}
	ac, err := actualTo(ctx, tx, elementID, asOf)
	if err != nil {
		return err
	}
	pv := int64(math.Round(float64(p.BAC) * p.Planned(asOf)))
	ev := int64(math.Round(float64(p.BAC) * percent / 100))
	return allocsql.New(tx).SaveEvSnapshot(ctx, allocsql.SaveEvSnapshotParams{ElementID: elementID, PeriodEnd: monthEnd(asOf), BacCents: p.BAC,
		PvCents: pv, EvCents: ev, AcCents: ac, PercentComplete: percent, Manual: pct != nil})
}

func (s *Service) canEditProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) (bool, error) {
	if actor.Has("finance.write") {
		return true, nil
	}
	return engine.HasRole(ctx, tx, elementID, actor.MemberID, pmRoles)
}

// Project restituisce impostazioni, fotografie e curva S di un progetto.
func (s *Service) Project(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Project, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	p, err := evplan.Load(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	out := &Project{ElementID: el.ID, Key: el.Key, Title: el.Title, Enabled: p.Enabled, Method: p.Method, PercentComplete: p.Percent,
		BaselineBudgetID: p.Baseline, BACCents: p.BAC, PlanStart: dateStr(p.Start), PlanEnd: dateStr(p.End)}
	if out.CanEdit, err = s.canEditProject(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	if out.Snapshots, err = snapshots(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if n := len(out.Snapshots); n > 0 {
		out.Latest = &out.Snapshots[n-1]
	}
	switch {
	case p.BAC == 0:
		out.Message = "manca un budget approvato: il BAC è zero"
	case p.Start == nil:
		out.Message = "mancano le date pianificate: il PV è zero"
	}
	if p.Start != nil && p.End != nil {
		// Un punto per fine mese, più l'inizio e la fine del piano (al massimo 10 anni).
		add := func(d time.Time) {
			out.Curve = append(out.Curve, CurvePoint{Date: d.Format(time.DateOnly), PVCents: int64(math.Round(float64(p.BAC) * p.Planned(d)))})
		}
		add(p.Start.AddDate(0, 0, -1))
		for m := monthEnd(*p.Start); m.Before(*p.End) && len(out.Curve) < 121; m = monthEnd(m.AddDate(0, 0, 1)) {
			add(m)
		}
		add(*p.End)
	}
	return out, nil
}

func snapshots(ctx context.Context, tx pgx.Tx, elementID string) ([]Snapshot, error) {
	rows, err := allocsql.New(tx).EvSnapshots(ctx, elementID)
	if err != nil {
		return nil, err
	}
	out := make([]Snapshot, 0, len(rows))
	for _, r := range rows {
		s := Snapshot{PeriodEnd: r.PeriodEnd.Format(time.DateOnly), BACCents: r.BacCents, PVCents: r.PvCents, EVCents: r.EvCents,
			ACCents: r.AcCents, Percent: r.PercentComplete, CPI: r.Cpi, SPI: r.Spi, Manual: r.Manual, ComputedAt: r.ComputedAt}
		if s.CPI != nil && *s.CPI > 0 {
			eac := int64(math.Round(float64(s.BACCents) / *s.CPI))
			vac := s.BACCents - eac
			s.EACCents, s.VACCents = &eac, &vac
		}
		out = append(out, s)
	}
	return out, nil
}

// ProjectInput attiva o configura l'earned value di un progetto.
type ProjectInput struct {
	Enabled          *bool    `json:"ev_enabled"`
	Method           *string  `json:"ev_method"` // percent_complete | milestones | work_packages
	PercentComplete  *float64 `json:"percent_complete"`
	BaselineBudgetID *string  `json:"baseline_budget_id"` // "" = budget approvato corrente
}

// setEvMethod imposta il metodo di calcolo sul piano se è tra quelli ammessi.
func setEvMethod(p *evplan.Plan, method string, ptr *string) error {
	switch method {
	case "percent_complete", "milestones", "work_packages":
		p.Method = ptr
		return nil
	}
	return engine.InvalidValue("ev_method", "metodo non ammesso (percent_complete, milestones, work_packages)")
}

// setEvBaseline imposta la baseline del piano: vuota vale «budget approvato corrente», altrimenti deve essere una versione approvata del progetto.
func setEvBaseline(ctx context.Context, tx pgx.Tx, p *evplan.Plan, elementID string, baselineID *string) error {
	p.Baseline = nil
	if *baselineID != "" {
		ok, err := allocsql.New(tx).EvBaselineValid(ctx, allocsql.EvBaselineValidParams{BudgetID: *baselineID, ElementID: elementID})
		if err != nil {
			return err
		}
		if !ok {
			return engine.InvalidCode("validation.finance.ev_baseline_invalid", "baseline_budget_id", "la baseline deve essere una versione approvata del budget del progetto")
		}
		p.Baseline = baselineID
	}
	return nil
}

// SaveProject imposta l'earned value di un progetto; solo chi può modificarlo (canEditProject), altrimenti ErrForbidden.
func (s *Service) SaveProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ProjectInput) (*Project, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canEditProject(ctx, tx, actor, el.ID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	p, err := evplan.Load(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	if in.Enabled != nil {
		p.Enabled = *in.Enabled
	}
	if in.Method != nil {
		if err := setEvMethod(p, *in.Method, in.Method); err != nil {
			return nil, err
		}
	}
	if p.Enabled && p.Method == nil {
		m := "percent_complete"
		p.Method = &m
	}
	if in.PercentComplete != nil {
		if *in.PercentComplete < 0 || *in.PercentComplete > 100 {
			return nil, engine.OutOfRange("percent_complete", 0, 100, "percentuale tra 0 e 100")
		}
		p.Percent = math.Round(*in.PercentComplete*100) / 100
	}
	if in.BaselineBudgetID != nil {
		if err := setEvBaseline(ctx, tx, p, el.ID, in.BaselineBudgetID); err != nil {
			return nil, err
		}
	}
	if err := allocsql.New(tx).SaveEvSettings(ctx, allocsql.SaveEvSettingsParams{ElementID: el.ID, EvEnabled: p.Enabled, EvMethod: p.Method,
		BaselineBudgetID: p.Baseline, PercentComplete: p.Percent, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "project.ev", EntityType: "element", EntityID: el.ID, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Enabled    bool    `json:"ev_enabled"`
		Method     *string `json:"ev_method"`
		Percent    float64 `json:"percent_complete"`
		BaselineID *string `json:"baseline_budget_id"`
	}{p.Enabled, p.Method, p.Percent, p.Baseline}); err != nil {
		return nil, err
	}
	if p.Enabled {
		if err := computeSnapshot(ctx, tx, el.ID, time.Now().UTC(), nil); err != nil {
			return nil, err
		}
	}
	return s.Project(ctx, tx, actor, el.ID)
}

// SnapshotInput: fotografia alla data (default oggi). Per un mese passato si può indicare
// la percentuale di completamento di allora (la fotografia è segnata come manuale).
type SnapshotInput struct {
	AsOf            string   `json:"as_of"`
	PercentComplete *float64 `json:"percent_complete"`
}

// TakeSnapshot scatta la fotografia dell'earned value alla data indicata (oggi se manca; non nel futuro). Per un mese già chiuso la fotografia
// è a fine mese. Con una percentuale (0–100) il completamento è manuale. Solo chi può modificare il progetto.
func (s *Service) TakeSnapshot(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in SnapshotInput) (*Project, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canEditProject(ctx, tx, actor, el.ID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	asOf := time.Now().UTC()
	if in.AsOf != "" {
		if asOf, err = parseDate("as_of", in.AsOf); err != nil {
			return nil, err
		}
		if asOf.After(time.Now().UTC()) {
			return nil, engine.InvalidCode("validation.finance.date_not_future", "as_of", "la data non può essere futura")
		}
		// Per un mese chiuso la fotografia è a fine mese.
		if monthEnd(asOf).Before(calendar.Day(time.Now().UTC())) {
			asOf = monthEnd(asOf)
		}
	}
	if in.PercentComplete != nil && (*in.PercentComplete < 0 || *in.PercentComplete > 100) {
		return nil, engine.OutOfRange("percent_complete", 0, 100, "percentuale tra 0 e 100")
	}
	if err := computeSnapshot(ctx, tx, el.ID, asOf, in.PercentComplete); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "project.ev_snapshot", EntityType: "element", EntityID: el.ID, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		PeriodEnd string `json:"period_end"`
		Manual    bool   `json:"manual"`
	}{monthEnd(asOf).Format(time.DateOnly), in.PercentComplete != nil}); err != nil {
		return nil, err
	}
	return s.Project(ctx, tx, actor, el.ID)
}

// Projects elenca i progetti con l'earned value attivo e l'ultima fotografia.
func (s *Service) Projects(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Project, error) {
	ids, err := allocsql.New(tx).EvEnabledProjects(ctx)
	if err != nil {
		return nil, err
	}
	out := []Project{}
	for _, id := range ids {
		p, err := s.Project(ctx, tx, actor, id)
		if errors.Is(err, engine.ErrNotFound) {
			continue // non visibile all'attore
		}
		if err != nil {
			return nil, err
		}
		p.Curve, p.Snapshots = nil, nil
		out = append(out, *p)
	}
	return out, nil
}

// RefreshSnapshots aggiorna la fotografia del mese corrente di tutti i progetti con
// l'earned value attivo, tenant per tenant (ognuno nella sua transazione, con la RLS).
// Le fotografie manuali del mese non si toccano.
func RefreshSnapshots(ctx context.Context, d *db.DB, now time.Time) (int, error) {
	list, err := allocsql.New(d.Owner).EvProjectsByTenant(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, tp := range list {
		err := d.InTenant(ctx, tp.Tenant, db.TenantOpts{}, func(tx pgx.Tx) error {
			for _, el := range tp.Elements {
				manual, err := allocsql.New(tx).EvSnapshotIsManual(ctx, allocsql.EvSnapshotIsManualParams{ElementID: el, PeriodEnd: monthEnd(now)})
				if err != nil {
					return err
				}
				if manual {
					continue
				}
				if err := computeSnapshot(ctx, tx, el, now, nil); err != nil {
					return err
				}
				n++
			}
			return nil
		})
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// RunDaily è il job giornaliero in-process: aggiorna le fotografie dell'earned value un
// minuto dopo l'avvio e poi ogni 24 ore, finché ctx non è chiuso.
func RunDaily(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	t := time.NewTimer(min(time.Minute, interval))
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			finish := telemetry.Job(ctx, "earned_value")
			n, err := RefreshSnapshots(ctx, d, time.Now().UTC())
			finish(n, err)
			if err != nil {
				log.Warn("earned value giornaliero", "errore", err)
			} else if n > 0 {
				log.Info("earned value aggiornato", "progetti", n)
			}
			logAlerts(ctx, d, log)
			t.Reset(interval)
		}
	}
}
