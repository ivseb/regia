package portfolio

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/portfolio/internal/portfoliosql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Scenario è una linea di taglio della graduatoria con un nome (migrazione 0059): quante richieste
// stanno sopra la linea e con quale budget. Si confronta con un altro nella cabina di portafoglio.
type Simulation struct {
	Request   string            `json:"request"`
	Offset    int               `json:"offset"`
	Overload  float64           `json:"overload"`
	Before    float64           `json:"before"`
	Outside   float64           `json:"outside"`
	Affected  int               `json:"affected"`
	Conflicts int               `json:"conflicts"`
	Dates     map[string]string `json:"dates"`
}

// Scenario è uno scenario di taglio salvato: la linea Cut (quante richieste stanno sopra), il budget in
// centesimi se indicato e le chiavi delle richieste coinvolte.
type Scenario struct {
	Simulation  *Simulation `json:"simulation,omitempty"`
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Cut         int         `json:"cut"`
	BudgetCents *int64      `json:"budget_cents"`
	ItemKeys    []string    `json:"item_keys"`
	CreatedBy   *string     `json:"created_by"`
	CreatedAt   time.Time   `json:"created_at"`
}

// ScenarioInput è lo scenario da salvare.
type ScenarioInput struct {
	Simulation  *Simulation `json:"simulation,omitempty"`
	Name        string      `json:"name"`
	Cut         int         `json:"cut"`
	BudgetCents *int64      `json:"budget_cents"`
	ItemKeys    []string    `json:"item_keys"`
}

const maxScenarios = 20

// Scenarios elenca gli scenari salvati, i più recenti per ultimi.
func (s *Service) Scenarios(ctx context.Context, tx pgx.Tx) ([]Scenario, error) {
	rows, err := portfoliosql.New(tx).ListScenarios(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Scenario, len(rows))
	for i, r := range rows {
		out[i] = Scenario{ID: r.ID, Name: r.Name, Cut: int(r.Cut), BudgetCents: r.BudgetCents, ItemKeys: r.ItemKeys, CreatedBy: r.DisplayName, CreatedAt: r.CreatedAt}
		if r.Simulation != nil {
			out[i].Simulation = new(Simulation)
			if err := json.Unmarshal(r.Simulation, out[i].Simulation); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// validateScenarioInput controlla nome, linea di taglio, budget e parametri della simulazione di uno scenario.
func validateScenarioInput(in *ScenarioInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return engine.InvalidCode("validation.portfolio.scenario_name_required", "name", "serve un nome per lo scenario")
	}
	if utf8.RuneCountInString(in.Name) > 80 {
		return engine.TooLong("name", 80, "nome troppo lungo (massimo 80 caratteri)")
	}
	if in.Cut < 0 || in.Cut > rankLimit {
		return engine.OutOfRange("cut", 0, rankLimit, "linea di taglio fuori dalla graduatoria")
	}
	if in.BudgetCents != nil && *in.BudgetCents < 0 {
		return engine.InvalidCode("validation.not_negative", "budget_cents", "il budget non può essere negativo")
	}
	if v := in.Simulation; v != nil {
		if len(v.Request) > 80 || v.Offset < -52 || v.Offset > 52 || len(v.Dates) > rankLimit || v.Outside < 0 || v.Before < 0 || v.Overload < 0 {
			return engine.Invalid("simulation", "parametri dello scenario non validi")
		}
		for key, day := range v.Dates {
			if _, err := time.Parse(time.DateOnly, day); err != nil || len(key) > 80 {
				return engine.Invalid("simulation", "data prevista non valida")
			}
		}
	}
	if in.ItemKeys == nil {
		in.ItemKeys = []string{}
	}
	return nil
}

// SaveScenario salva uno scenario (permesso portfolio.admin). Un nome già usato lo sostituisce.
func (s *Service) SaveScenario(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ScenarioInput) (*Scenario, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	if err := validateScenarioInput(&in); err != nil {
		return nil, err
	}
	q := portfoliosql.New(tx)
	count, err := q.ScenarioCount(ctx, in.Name)
	if err != nil {
		return nil, err
	}
	if !count.Named && count.Total >= maxScenarios {
		// I parametri del messaggio sono la mappa che chiede engine.InvalidParams: le chiavi servono ai cataloghi i18n.
		return nil, engine.InvalidParams("validation.portfolio.scenario_limit", "name", map[string]any{"max": maxScenarios}, "al massimo %d scenari: eliminane uno", maxScenarios)
	}
	var simulation []byte
	if in.Simulation != nil {
		if simulation, err = json.Marshal(in.Simulation); err != nil {
			return nil, err
		}
	}
	// in.Cut è già stato limitato a 0..rankLimit: la conversione a 32 bit non può girare.
	kept, err := q.SaveScenario(ctx, portfoliosql.SaveScenarioParams{ID: db.NewID(), Name: in.Name, Cut: int32(in.Cut), BudgetCents: in.BudgetCents,
		ItemKeys: in.ItemKeys, CreatedBy: sqlval.OptionalString(actor.MemberID), Simulation: simulation})
	if err != nil {
		return nil, err
	}
	ev := audit.Event{Action: "portfolio.scenario.save", EntityType: "portfolio_scenario", EntityID: kept,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}
	if err := audit.AppendPayload(ctx, tx, ev, scenarioSavedPayload{Name: in.Name, Cut: in.Cut, BudgetCents: in.BudgetCents}); err != nil {
		return nil, err
	}
	list, err := s.Scenarios(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == kept {
			return &list[i], nil
		}
	}
	return nil, errors.New("scenario non trovato dopo il salvataggio")
}

// DeleteScenario elimina uno scenario (permesso portfolio.admin).
func (s *Service) DeleteScenario(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	n, err := portfoliosql.New(tx).DeleteScenario(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	return audit.Append(ctx, tx, audit.Event{Action: "portfolio.scenario.delete", EntityType: "portfolio_scenario", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}
