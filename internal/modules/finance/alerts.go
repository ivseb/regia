package finance

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// Avvisi di fine periodo: a N giorni dalla chiusura (impostazione warn_days,
// 30 di default) ogni responsabile di un'unità con residuo non impegnato riceve una notifica
// per quel nodo. Una sola volta per periodo e nodo.

// periodClosingNotice è il contenuto della notifica di fine periodo.
type periodClosingNotice struct {
	Event         string `json:"event"`
	PeriodID      string `json:"period_id"`
	Period        string `json:"period"`
	NodeID        string `json:"node_id"`
	Node          string `json:"node"`
	ResidualCents int64  `json:"residual_cents"`
	Days          int    `json:"days"`
}

// BudgetAlerts scrive gli avvisi del tenant della transazione (aperta con Finance: la lettura
// dei nodi e dei numeri non dipende da chi la apre). Restituisce le notifiche create.
func (s *Service) BudgetAlerts(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	if ok, err := db.TryTenantJob(ctx, tx, "budget_alerts"); err != nil || !ok {
		return 0, err
	}
	st, err := GetBudgetSettings(ctx, tx)
	if err != nil {
		return 0, err
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	periods, err := s.Periods(ctx, tx, "")
	if err != nil {
		return 0, err
	}
	sent := 0
	for i := range periods {
		p := &periods[i]
		if p.Status != "open" && p.Status != "closing" {
			continue
		}
		days := int(p.end.Sub(day).Hours() / 24)
		if days < 0 || days > st.WarnDays {
			continue
		}
		nodes, err := s.loadNodes(ctx, tx, p.ID)
		if err != nil {
			return sent, err
		}
		if _, err := s.computeNumbers(ctx, tx, p, nodes); err != nil {
			return sent, err
		}
		for _, n := range nodes {
			if n.Kind != "unit" || n.OrgUnitID == nil || n.ResidualCents <= 0 || n.Archived {
				continue
			}
			who, err := budgetsql.New(tx).AlertRecipients(ctx, budgetsql.AlertRecipientsParams{OrgUnitID: *n.OrgUnitID, NodeID: n.ID})
			if err != nil {
				return sent, err
			}
			if len(who) == 0 {
				continue
			}
			got, err := notify.EmitDirectPayload(ctx, tx, notify.KindBudget, who, periodClosingNotice{Event: "period_closing", PeriodID: p.ID, Period: p.Name,
				NodeID: n.ID, Node: n.Label, ResidualCents: n.ResidualCents, Days: days})
			if err != nil {
				return sent, err
			}
			sent += len(got)
		}
	}
	return sent, nil
}

// RunBudgetAlerts scrive gli avvisi di tutti i tenant che hanno periodi aperti.
func RunBudgetAlerts(ctx context.Context, d *db.DB, now time.Time) (int, error) {
	tenants, err := budgetsql.New(d.Owner).TenantsWithOpenPeriods(ctx)
	if err != nil {
		return 0, err
	}
	s := New(nil, nil)
	n := 0
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{Finance: true}, func(tx pgx.Tx) error {
			k, err := s.BudgetAlerts(ctx, tx, now)
			n += k
			return err
		})
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

func logAlerts(ctx context.Context, d *db.DB, log *slog.Logger) {
	finish := telemetry.Job(ctx, "budget_alerts")
	n, err := RunBudgetAlerts(ctx, d, time.Now().UTC())
	finish(n, err)
	if err != nil {
		log.Warn("avvisi di fine periodo del budget", "errore", err)
	} else if n > 0 {
		log.Info("avvisi di fine periodo del budget", "notifiche", n)
	}
}
