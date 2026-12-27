package finance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/finance/internal/shares"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Impostazioni del modulo
// ---------------------------------------------------------------------

// Settings sono le impostazioni del tenant (finance_settings).
type Settings struct {
	BaseCurrency string `json:"base_currency"`
	// LaborCategoryID: categoria dei costi calcolati dalle ore (default: personale interno).
	LaborCategoryID *string `json:"labor_category_id"`
	// PortfolioFiscalYearID: esercizio che alimenta il budget disponibile della graduatoria.
	PortfolioFiscalYearID *string `json:"portfolio_fiscal_year_id"`
	// PortfolioBasis: envelope = plafond dell'esercizio; residual = plafond meno i budget approvati.
	PortfolioBasis  string `json:"portfolio_basis"`
	AlertThresholds []int  `json:"alert_thresholds"`
}

// GetSettings legge le impostazioni della finanza; senza righe salvate valgono quelle di partenza (base «residual», soglie di allerta all'80% e al 100%).
func GetSettings(ctx context.Context, tx pgx.Tx) (Settings, error) {
	st := Settings{PortfolioBasis: "residual", AlertThresholds: []int{80, 100}}
	var err error
	if st.BaseCurrency, err = BaseCurrency(ctx, tx); err != nil {
		return st, err
	}
	row, err := structuresql.New(tx).GetSettings(ctx)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		err = nil
	case err == nil:
		st.LaborCategoryID, st.PortfolioFiscalYearID = row.LaborCategoryID, row.PortfolioFiscalYearID
		st.PortfolioBasis, st.AlertThresholds = row.PortfolioBasis, intsFromInt32(row.AlertThresholds)
	}
	return st, err
}

// SettingsInput cambia le impostazioni; i campi assenti restano come sono.
type SettingsInput struct {
	LaborCategoryID       *string `json:"labor_category_id"`
	PortfolioFiscalYearID *string `json:"portfolio_fiscal_year_id"`
	ClearPortfolio        bool    `json:"clear_portfolio"`
	PortfolioBasis        *string `json:"portfolio_basis"`
	AlertThresholds       *[]int  `json:"alert_thresholds"`
}

// UpdateSettings modifica le impostazioni della finanza; serve il permesso di scrittura sulla finanza. Il «prima» completo va nel registro d'audit.
func (s *Service) UpdateSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SettingsInput) (Settings, error) {
	if err := requireWrite(actor); err != nil {
		return Settings{}, err
	}
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return st, err
	}
	prev := st // il «prima» completo va nell'audit (docs/development/restore-version.md)
	if in.LaborCategoryID != nil {
		if err := exists(ctx, tx, "cost_categories", *in.LaborCategoryID, "labor_category_id"); err != nil {
			return st, err
		}
		st.LaborCategoryID = in.LaborCategoryID
	}
	if in.PortfolioFiscalYearID != nil {
		if err := exists(ctx, tx, "fiscal_years", *in.PortfolioFiscalYearID, "portfolio_fiscal_year_id"); err != nil {
			return st, err
		}
		st.PortfolioFiscalYearID = in.PortfolioFiscalYearID
	}
	if in.ClearPortfolio {
		st.PortfolioFiscalYearID = nil
	}
	if in.PortfolioBasis != nil {
		if *in.PortfolioBasis != "envelope" && *in.PortfolioBasis != "residual" {
			return st, engine.InvalidValue("portfolio_basis", "valore non ammesso (envelope, residual)")
		}
		st.PortfolioBasis = *in.PortfolioBasis
	}
	if in.AlertThresholds != nil {
		for _, t := range *in.AlertThresholds {
			if t < 1 || t > 200 {
				return st, engine.OutOfRange("alert_thresholds", 1, 200, "soglie tra 1 e 200%%")
			}
		}
		st.AlertThresholds = *in.AlertThresholds
	}
	if err := structuresql.New(tx).SaveSettings(ctx, structuresql.SaveSettingsParams{LaborCategoryID: st.LaborCategoryID,
		PortfolioFiscalYearID: st.PortfolioFiscalYearID, PortfolioBasis: st.PortfolioBasis, AlertThresholds: int32sFromInts(st.AlertThresholds),
		UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return st, err
	}
	if err := s.audTyped(ctx, tx, actor, "finance.settings", "finance_settings", "", settingsAudit{LaborCategoryID: st.LaborCategoryID,
		PortfolioFiscalYearID: st.PortfolioFiscalYearID, PortfolioBasis: st.PortfolioBasis, AlertThresholds: st.AlertThresholds, Before: prev}); err != nil {
		return st, err
	}
	if st.PortfolioFiscalYearID != nil {
		if err := s.syncPortfolio(ctx, tx, actor, *st.PortfolioFiscalYearID); err != nil {
			return st, err
		}
	}
	return st, nil
}

// exists verifica che l'id esista nella tabella del tenant (solo le tabelle del modulo elencate qui).
func exists(ctx context.Context, tx pgx.Tx, table, id, field string) error {
	var ok bool
	var err error
	switch q := structuresql.New(tx); table {
	case "cost_categories":
		ok, err = q.CostCategoryExists(ctx, id)
	case "fiscal_years":
		ok, err = q.FiscalYearExists(ctx, id)
	default:
		err = fmt.Errorf("tabella %q non prevista", table)
	}
	if err != nil {
		return err
	}
	if !ok {
		return engine.NotFound(field, "", "valore inesistente")
	}
	return nil
}

// autoLinkPortfolio collega da solo la graduatoria all'esercizio in corso quando ha un plafond, ma solo se
// nessun esercizio la alimenta già e nessuno ha impostato un budget a mano: non scavalca una scelta.
func (s *Service) autoLinkPortfolio(ctx context.Context, tx pgx.Tx, actor engine.Actor, fyID string, envelope *int64) error {
	if envelope == nil {
		return nil
	}
	eligible, err := structuresql.New(tx).PortfolioEligible(ctx, fyID)
	if err != nil {
		return err
	}
	if eligible == nil || !*eligible {
		return nil
	}
	_, err = s.UpdateSettings(ctx, tx, actor, SettingsInput{PortfolioFiscalYearID: &fyID})
	return err
}

// syncPortfolio aggiorna il budget disponibile della graduatoria se l'esercizio la alimenta.
func (s *Service) syncPortfolio(ctx context.Context, tx pgx.Tx, actor engine.Actor, fyID string) error {
	st, err := GetSettings(ctx, tx)
	if err != nil || st.PortfolioFiscalYearID == nil || *st.PortfolioFiscalYearID != fyID {
		return err
	}
	q := structuresql.New(tx)
	row, err := q.PortfolioEnvelope(ctx, fyID)
	if err != nil {
		return err
	}
	envelope, allocated := row.EnvelopeCents, row.Allocated
	var budget *int64
	if envelope != nil {
		v := *envelope
		if st.PortfolioBasis == "residual" {
			v = max(v-allocated, 0)
		}
		budget = &v
	}
	if err := q.SavePortfolioBudget(ctx, structuresql.SavePortfolioBudgetParams{BudgetCents: budget, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	return s.audTyped(ctx, tx, actor, "finance.portfolio_sync", "fiscal_year", fyID, portfolioSyncAudit{BudgetCents: budget, Basis: st.PortfolioBasis})
}

// ---------------------------------------------------------------------
// Configurazione iniziale
// ---------------------------------------------------------------------

// Categorie di partenza (demand.md §9), tutte modificabili: personale interno, consulenze,
// licenze, infrastruttura e cloud, hardware, formazione, sviluppo capitalizzabile.
var starterCategories = []struct{ code, name, nature, sourcing string }{
	{"PERS", "Personale interno", "opex", "internal"},
	{"SVIL", "Sviluppo capitalizzabile", "capex", "internal"},
	{"CONS", "Consulenze esterne", "opex", "external"},
	{"LIC", "Licenze software", "opex", "external"},
	{"CLOUD", "Infrastruttura e cloud", "opex", "external"},
	{"HW", "Hardware", "capex", "external"},
	{"FORM", "Formazione", "opex", "external"},
}

// Provision configura il modulo in un tenant: categorie e fonte di partenza, impostazioni
// e politiche di approvazione di budget e trasferimenti. È idempotente.
//
// Soglie di default (configurabili in approval_policies):
//   - budget: fino a 50 k€ lo sponsor; fino a 250 k€ sponsor e PMO; oltre anche il comitato
//     investimenti (le stesse della demand, demand.md §16);
//   - trasferimenti: fino a 10 k€ basta chi ha finance.write; oltre decide il PMO.
func Provision(ctx context.Context, tx pgx.Tx, _ string) error {
	return provision(ctx, tx, true)
}

// ProvisionBase è Provision senza le firme di PMO e comitato investimenti: sul budget decide lo sponsor.
func ProvisionBase(ctx context.Context, tx pgx.Tx, _ string) error {
	return provision(ctx, tx, false)
}

// ProvisionStructure aggiunge a un'organizzazione già pronta le firme di PMO e comitato investimenti, dove le politiche
// del budget sono ancora quelle di partenza.
func ProvisionStructure(ctx context.Context, tx pgx.Tx, _ string) error {
	for _, p := range starterPolicies() {
		rules, err := json.Marshal(policyRules{Rules: p.rules})
		if err != nil {
			return err
		}
		if _, err := approval.ApplyStarterPolicy(ctx, tx, p.stage, rules, budgetSponsor); err != nil {
			return err
		}
	}
	return nil
}

var budgetSponsor = approval.Approver{Role: "sponsor"}

type starterPolicy struct {
	name, stage string
	rules       []policyRule
}

func starterPolicies() []starterPolicy {
	i64 := func(v int64) *int64 { return &v }
	role := func(r string) policyStep { return policyStep{Approvers: []policyApprover{{Role: r}}} }
	committee := policyStep{Approvers: []policyApprover{{Body: "investment_committee"}}}
	return []starterPolicy{
		{"Approvazione del budget", PolicyBudget, []policyRule{
			{When: policyWhen{AmountLTE: i64(5_000_000)}, Steps: []policyStep{role("sponsor")}},
			{When: policyWhen{AmountLTE: i64(25_000_000)}, Steps: []policyStep{role("sponsor"), role("pmo")}},
			{Steps: []policyStep{role("sponsor"), role("pmo"), committee}},
		}},
		{"Trasferimenti di budget", PolicyTransfer, []policyRule{
			{When: policyWhen{AmountLTE: i64(1_000_000)}, Steps: []policyStep{}},
			{Steps: []policyStep{role("pmo")}},
		}},
	}
}

func provision(ctx context.Context, tx pgx.Tx, offices bool) error {
	q := structuresql.New(tx)
	for _, c := range starterCategories {
		if err := q.ProvisionCategory(ctx, structuresql.ProvisionCategoryParams{ID: db.NewID(), Name: c.name, Code: &c.code,
			Nature: c.nature, Sourcing: c.sourcing}); err != nil {
			return err
		}
	}
	if err := q.ProvisionFundingSource(ctx, db.NewID()); err != nil {
		return err
	}
	if err := q.ProvisionSettings(ctx); err != nil {
		return err
	}
	for _, p := range starterPolicies() {
		ok, err := q.PolicyExists(ctx, p.stage)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		rules, err := json.Marshal(policyRules{Rules: p.rules})
		if err == nil && !offices {
			rules, err = approval.SimpleStarterPolicy(rules, budgetSponsor)
		}
		if err != nil {
			return err
		}
		if err := q.InsertPolicy(ctx, structuresql.InsertPolicyParams{ID: db.NewID(), Name: p.name, Stage: p.stage, Rules: rules}); err != nil {
			return err
		}
	}
	return nil
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// rootFromEnvelope porta il plafond dell'esercizio nelle radici dei suoi periodi: con un solo
// periodo la radice vale il plafond; con più periodi, la prima volta il plafond si divide in
// parti uguali, poi ogni periodo si modifica da sé (la somma delle radici resta il plafond).
func (s *Service) rootFromEnvelope(ctx context.Context, tx pgx.Tx, a engine.Actor, fyID string, env int64) error {
	periods, err := s.ensurePeriods(ctx, tx, a, fyID, "")
	if err != nil {
		if periods, err = s.Periods(ctx, tx, fyID); err != nil {
			return err
		}
	}
	if len(periods) == 0 {
		return nil
	}
	if len(periods) == 1 {
		_, err := s.EnsureRoot(ctx, tx, a, RootInput{PeriodID: periods[0].ID, AmountCents: env, Reason: "Plafond dell'esercizio"})
		return err
	}
	var sum int64
	var anyRoot bool
	for _, p := range periods {
		if p.RootID != nil {
			anyRoot = true
			v, err := s.allocated(ctx, tx, *p.RootID)
			if err != nil {
				return err
			}
			sum += v
		}
	}
	if anyRoot && sum != 0 {
		if sum == env {
			return nil
		}
		return engine.InvalidParams("validation.finance.envelope_multi_period", "envelope_cents", map[string]any{"sum": money(sum)}, "l'esercizio ha più periodi: cambia il budget di ogni periodo (insieme fanno %s)", money(sum))
	}
	w := make([]float64, len(periods))
	for i := range w {
		w[i] = 1
	}
	for i, v := range shares.Split(env, w) {
		if _, err := s.EnsureRoot(ctx, tx, a, RootInput{PeriodID: periods[i].ID, AmountCents: v, Reason: "Plafond dell'esercizio"}); err != nil {
			return err
		}
	}
	return nil
}
