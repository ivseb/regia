package portfolio

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/portfolio/internal/portfoliosql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// La scorecard di partenza non è nel codice: è il pacchetto starter/scorecard_portfolio.json,
// pubblicato come versione 1 alla creazione del tenant e poi modificabile (nuove versioni).
//
//go:embed starter/scorecard_portfolio.json
var starterScorecard []byte

// Bundle è il formato di scambio di una scorecard (regia.scorecard/v1).
type Bundle struct {
	Format     string     `json:"format"`
	Key        string     `json:"key"`
	Type       string     `json:"type"`
	Notes      string     `json:"notes"`
	Definition Definition `json:"definition"`
}

// Provision configura il modulo in un tenant: scorecard di partenza e impostazioni della
// graduatoria. È idempotente e va eseguito dopo quello del demand (serve il tipo).
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	var b Bundle
	if err := json.Unmarshal(starterScorecard, &b); err != nil {
		return err
	}
	if b.Format != "regia.scorecard/v1" {
		return fmt.Errorf("scorecard di partenza: formato %q", b.Format)
	}
	if ps := b.Definition.validate(); len(ps) > 0 {
		return fmt.Errorf("scorecard di partenza non valida: %v", ps)
	}
	q := portfoliosql.New(tx)
	exists, err := q.ScorecardExists(ctx, b.Key)
	if err != nil {
		return err
	}
	if !exists {
		typeID, err := q.ElementTypeID(ctx, b.Type)
		if err != nil {
			return fmt.Errorf("scorecard di partenza: manca il tipo %q (provisioning del demand)", b.Type)
		}
		criteria, _ := json.Marshal(b.Definition.Criteria)
		if err := q.InsertStarterScorecard(ctx, portfoliosql.InsertStarterScorecardParams{ID: db.NewID(), Key: b.Key, TypeID: typeID,
			Name: b.Definition.Name, Description: b.Definition.Description, Method: b.Definition.Method, ScorerRoles: b.Definition.ScorerRoles,
			Criteria: criteria, Notes: b.Notes, CreatedBy: sqlval.OptionalString(adminMemberID)}); err != nil {
			return err
		}
	}
	return q.InsertPortfolioSettings(ctx)
}
