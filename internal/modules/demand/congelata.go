package demand

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// La richiesta ferma dopo l'ingresso in portafoglio.
//
// Da quando la richiesta è in portafoglio (la fase vuol dire «approvata» o «in esecuzione», oppure è chiusa)
// quello che chiede è deciso: titolo, descrizione, campi, dati della domanda e aree toccate non si cambiano più,
// e il perimetro lo cambia una change request del progetto. Resta il budget, con le sue versioni, e ciò che non è
// contenuto: commenti, allegati, osservatori, ruoli. È una scelta dell'organizzazione (demand_settings), spenta di
// partenza; il modello «Dal demand al progetto» la accende. Chi amministra l'organizzazione passa d'ufficio.

// CodeFrozen è il codice dell'errore di una modifica rifiutata perché la richiesta è in portafoglio.
const CodeFrozen = "validation.demand.frozen"

// FreezeSetting legge la scelta dell'organizzazione: on = accesa; set = qualcuno l'ha già impostata.
func FreezeSetting(ctx context.Context, tx pgx.Tx) (on, set bool, err error) {
	var v *bool
	if err := tx.QueryRow(ctx, "select freeze_after_portfolio from demand_settings").Scan(&v); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, false, err
	}
	if v == nil {
		return false, false, nil
	}
	return *v, true, nil
}

func writeFreeze(ctx context.Context, tx pgx.Tx, memberID string, on bool) error {
	var by *string
	if memberID != "" {
		by = &memberID
	}
	_, err := tx.Exec(ctx, `insert into demand_settings (tenant_id, freeze_after_portfolio, updated_by, updated_at) values (app_tenant(), $1, $2, now())
		on conflict (tenant_id) do update set freeze_after_portfolio = excluded.freeze_after_portfolio, updated_by = excluded.updated_by, updated_at = now()`, on, by)
	return err
}

// SetFreeze accende o spegne la scelta. Chi configura i processi.
func SetFreeze(ctx context.Context, tx pgx.Tx, a engine.Actor, on bool) error {
	if err := engine.RequireConfigure(ctx, tx, a, engine.AreaProcesses, "", ""); err != nil {
		return err
	}
	if err := writeFreeze(ctx, tx, a.MemberID, on); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "demand.settings", EntityType: "demand_settings", EntityID: "",
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, Payload: map[string]any{"freeze_after_portfolio": on}})
}

// EnsureFreeze accende la scelta se nessuno l'ha mai impostata (un modello di avvio che la porta con sé): chi l'ha
// spenta dopo non se la ritrova accesa a ogni riapplicazione. Dice se l'ha accesa adesso.
func EnsureFreeze(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	_, set, err := FreezeSetting(ctx, tx)
	if err != nil || set {
		return false, err
	}
	return true, writeFreeze(ctx, tx, memberID, true)
}

type budgetOnlyKey struct{}

// BudgetOnly segna nel contesto che la modifica tocca solo i dati di budget della richiesta: quelli restano
// modificabili anche in portafoglio.
func BudgetOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, budgetOnlyKey{}, true)
}

// OnlyBudget dice se la modifica dei dati della domanda tocca solo il budget (il periodo di budget di competenza).
func (d Data) OnlyBudget() bool {
	rest := d
	rest.BudgetPeriodID, rest.Reason = nil, nil
	return d.BudgetPeriodID != nil && rest.empty()
}

func (d Data) empty() bool {
	return d.RequestingUnitID == nil && d.Driver == nil && d.IsMandatory == nil && d.RegulatoryDeadline == nil && d.DesiredDate == nil &&
		d.EstimateLowCents == nil && d.EstimateHighCents == nil && d.EstimateEffortDays == nil && d.Currency == nil && d.BudgetPeriodID == nil &&
		d.PeriodFrom == nil && d.PeriodTo == nil && d.Reason == nil && len(d.Clear) == 0
}

// Frozen dice se la richiesta è ferma: la scelta è accesa e la richiesta è in portafoglio.
func (s *Service) Frozen(ctx context.Context, tx pgx.Tx, el *engine.Element) (bool, error) {
	if el.TypeKey != TypeKey {
		return false, nil
	}
	on, _, err := FreezeSetting(ctx, tx)
	if err != nil || !on {
		return false, err
	}
	if el.StateCategory == "done" {
		return true, nil
	}
	m, _, err := s.eng.MeaningOfElement(ctx, tx, el.ID)
	if errors.Is(err, engine.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return m == engine.MeaningApprovata || m == engine.MeaningEsecuzione, nil
}

// contentLock è il controllo del contenuto fermo che il modulo registra sul motore (engine/contenuto_fermo.go).
func (s *Service) contentLock(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
	if ctx.Value(budgetOnlyKey{}) != nil {
		return nil
	}
	frozen, err := s.Frozen(ctx, tx, el)
	if err != nil || !frozen {
		return err
	}
	return engine.InvalidParams(CodeFrozen, "state", map[string]any{"key": el.Key},
		"la richiesta è in portafoglio: si cambia solo il budget. Per cambiare il perimetro serve una change request del progetto")
}
