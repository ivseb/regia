package indicators

import (
	"context"
	_ "embed"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/reportsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Pacchetto di partenza

type starterEntry struct {
	Key         string      `json:"key"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Area        string      `json:"area"`
	Numerator   MeasureRef  `json:"numerator"`
	Denominator *MeasureRef `json:"denominator"`
	Aggregate   string      `json:"aggregate"`
	Unit        string      `json:"unit"`
	Period      string      `json:"period"`
	Target      *float64    `json:"target"`
	Direction   string      `json:"direction"`
	Warn        *float64    `json:"warn"`
	Alert       *float64    `json:"alert"`
	Breakdown   *Breakdown  `json:"breakdown"`
	Source      string      `json:"source"`
}

// StarterKeys sono le chiavi del pacchetto di partenza.
func StarterKeys() []string {
	var es []starterEntry
	_ = json.Unmarshal(starterIndicators, &es)
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Key
	}
	return out
}

// InstallStarter aggiunge gli indicatori del pacchetto che mancano (per chiave): idempotente. Restituisce le
// chiavi aggiunte. Non calcola: lo fa il chiamante o il job.
func InstallStarter(ctx context.Context, tx pgx.Tx, createdBy string) ([]string, error) {
	var es []starterEntry
	if err := json.Unmarshal(starterIndicators, &es); err != nil {
		return nil, err
	}
	var added []string
	q := reportsql.New(tx)
	for _, e := range es {
		num, den, br := indicatorJSON(e.Numerator, e.Denominator, e.Breakdown)
		n, err := q.InstallStarterIndicator(ctx, reportsql.InstallStarterIndicatorParams{ID: db.NewID(), Key: e.Key, Name: e.Name,
			Description: e.Description, Area: e.Area, Numerator: num, Denominator: den, Aggregate: e.Aggregate, Unit: e.Unit,
			Period: e.Period, Target: e.Target, Direction: e.Direction, Warn: e.Warn, Alert: e.Alert, Breakdown: br, Source: e.Source,
			CreatedBy: sqlval.OptionalString(createdBy)})
		if err != nil {
			return nil, err
		}
		if n > 0 {
			added = append(added, e.Key)
		}
	}
	return added, nil
}

// ProvisionIndicators è il provisioner del pacchetto di partenza per le organizzazioni nuove.
func ProvisionIndicators(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	_, err := InstallStarter(ctx, tx, adminMemberID)
	return err
}

// AddStarter è «Aggiungi il pacchetto di partenza»: aggiunge i mancanti, li calcola e lo scrive nel registro.
func (s *Service) AddStarter(ctx context.Context, tx pgx.Tx, actor engine.Actor) (added []string, err error) {
	if !CanConfigureIndicators(actor) {
		return nil, engine.ErrForbidden
	}
	added, err = InstallStarter(ctx, tx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	for _, k := range added {
		if err := s.ComputeByKey(ctx, tx, k); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "report.indicator.starter", EntityType: "indicator",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, core.StarterAudit{Added: len(added)}); err != nil {
		return nil, err
	}
	return added, nil
}
