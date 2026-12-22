package posture

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// Subscription dice se chi guarda riceve il report ogni mese, e con quali filtri.
type Subscription struct {
	On    bool   `json:"on"`
	Query string `json:"query"`
}

// reportNotice è l'avviso del report del mese: Query riapre la pagina con gli stessi filtri.
type reportNotice struct {
	Event string `json:"event"`
	Query string `json:"query"`
}

func subscriber(actor engine.Actor) (string, error) {
	if actor.MemberID == "" || !canReadAll(actor) {
		return "", engine.ErrForbidden
	}
	return actor.MemberID, nil
}

// MonthlyReport dice se chi guarda riceve il report ogni mese.
func (s *Service) MonthlyReport(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Subscription, error) {
	who, err := subscriber(actor)
	if err != nil {
		return nil, err
	}
	query, err := posturesql.New(tx).Subscription(ctx, who)
	if errors.Is(err, pgx.ErrNoRows) {
		return &Subscription{}, nil
	}
	return &Subscription{On: true, Query: query}, err
}

// SetMonthlyReport accende o spegne l'avviso mensile. Il primo arriva il mese prossimo: quello di oggi è già a schermo.
func (s *Service) SetMonthlyReport(ctx context.Context, tx pgx.Tx, actor engine.Actor, in Subscription) error {
	who, err := subscriber(actor)
	if err != nil {
		return err
	}
	q := posturesql.New(tx)
	if !in.On {
		return q.Unsubscribe(ctx, who)
	}
	v, err := url.ParseQuery(in.Query)
	if err != nil || len(in.Query) > 1000 {
		return engine.InvalidValue("query", "filtri non validi")
	}
	return q.Subscribe(ctx, posturesql.SubscribeParams{MemberID: who, Query: v.Encode(), Month: monthOf(s.NowUTC())})
}

func monthOf(t time.Time) time.Time {
	t = t.In(location())
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// SendMonthlyReports avvisa chi aspetta il report del mese, in tutte le organizzazioni.
func (s *Service) SendMonthlyReports(ctx context.Context, d *db.DB) (sent int, err error) {
	month := monthOf(s.NowUTC())
	tenants, err := posturesql.New(d.Owner).SubscribedTenants(ctx, month)
	if err != nil {
		return 0, err
	}
	var errs []error
	for _, t := range tenants {
		n := 0
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			due, err := posturesql.New(tx).TakeMonthlyReports(ctx, month)
			if err != nil {
				return err
			}
			for _, r := range due {
				if _, err := notify.EmitDirectPayload(ctx, tx, notify.KindVulnerability, []string{r.MemberID}, reportNotice{Event: "security_report", Query: r.Query}); err != nil {
					return err
				}
				n++
			}
			return nil
		})
		if err != nil {
			errs = append(errs, err)
			continue
		}
		sent += n
	}
	return sent, errors.Join(errs...)
}

// RunMonthlyReports controlla a intervalli se è cominciato un mese nuovo, finché ctx non è chiuso.
func (s *Service) RunMonthlyReports(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = time.Hour
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		finish := telemetry.Job(ctx, "security_reports")
		n, err := s.SendMonthlyReports(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("avviso mensile del report della sicurezza", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
