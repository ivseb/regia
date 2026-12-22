package finance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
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
// Esercizi
// ---------------------------------------------------------------------

type FiscalYear struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Start         string `json:"start_date"`
	End           string `json:"end_date"`
	Status        string `json:"status"`
	EnvelopeCents *int64 `json:"envelope_cents"`
	// AllocatedCents: somma dei budget approvati correnti; RequestedCents: quelli in lavorazione.
	AllocatedCents int64  `json:"allocated_cents"`
	RequestedCents int64  `json:"requested_cents"`
	ResidualCents  *int64 `json:"residual_cents"`
	Budgets        int    `json:"budgets"`
}

func (s *Service) FiscalYears(ctx context.Context, tx pgx.Tx) ([]FiscalYear, error) {
	rows, err := structuresql.New(tx).FiscalYears(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]FiscalYear, 0, len(rows))
	for _, r := range rows {
		f := FiscalYear{ID: r.ID, Name: r.Name, Start: r.StartDate.Format(time.DateOnly), End: r.EndDate.Format(time.DateOnly), Status: r.Status,
			EnvelopeCents: r.EnvelopeCents, AllocatedCents: r.Allocated, RequestedCents: r.Requested, Budgets: int(r.Budgets)}
		if f.EnvelopeCents != nil {
			v := *f.EnvelopeCents - f.AllocatedCents
			f.ResidualCents = &v
		}
		out = append(out, f)
	}
	return out, nil
}

type FiscalYearInput struct {
	Name          *string `json:"name"`
	Start         *string `json:"start_date"`
	End           *string `json:"end_date"`
	Status        *string `json:"status"` // planning | open | closed
	EnvelopeCents *int64  `json:"envelope_cents"`
	ClearEnvelope bool    `json:"clear_envelope"`
}

// SaveFiscalYear crea (id vuoto) o modifica un esercizio. Gli esercizi non si sovrappongono.
func (s *Service) SaveFiscalYear(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in FiscalYearInput) (*FiscalYear, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	var cur fiscalYearState
	q := structuresql.New(tx)
	if id != "" {
		row, err := q.LockFiscalYear(ctx, id)
		cur.name, cur.start, cur.end, cur.status, cur.env = row.Name, row.StartDate, row.EndDate, row.Status, row.EnvelopeCents
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
	} else {
		cur.status = "open"
		if in.Name == nil || in.Start == nil || in.End == nil {
			return nil, engine.Required("name", "servono nome, inizio e fine dell'esercizio")
		}
	}
	if err := cur.apply(in); err != nil {
		return nil, err
	}
	var err error
	overlap, err := q.FiscalYearOverlaps(ctx, structuresql.FiscalYearOverlapsParams{ID: id, StartDate: cur.start, EndDate: cur.end})
	if err != nil {
		return nil, err
	}
	if overlap {
		return nil, engine.InvalidCode("validation.finance.year_overlap", "start_date", "l'esercizio si sovrappone a un altro")
	}
	action := "fiscal_year.update"
	if id == "" {
		id, action = db.NewID(), "fiscal_year.create"
		err = q.InsertFiscalYear(ctx, structuresql.InsertFiscalYearParams{ID: id, Name: cur.name, StartDate: cur.start, EndDate: cur.end,
			Status: cur.status, EnvelopeCents: cur.env})
	} else {
		err = q.UpdateFiscalYear(ctx, structuresql.UpdateFiscalYearParams{ID: id, Name: cur.name, StartDate: cur.start, EndDate: cur.end,
			Status: cur.status, EnvelopeCents: cur.env})
	}
	if err != nil {
		if isUnique(err) {
			return nil, engine.Duplicate("name", "esiste già un esercizio con questo nome")
		}
		return nil, err
	}
	if err := s.audTyped(ctx, tx, actor, action, "fiscal_year", id, fiscalYearAudit{Start: cur.start.Format(time.DateOnly),
		End: cur.end.Format(time.DateOnly), Status: cur.status, EnvelopeCents: cur.env}); err != nil {
		return nil, err
	}
	if err := s.syncFiscalYearEnvelope(ctx, tx, actor, id, action, in, cur); err != nil {
		return nil, err
	}
	fys, err := s.FiscalYears(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range fys {
		if fys[i].ID == id {
			return &fys[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

// fiscalYearState è lo stato di un esercizio mentre lo si modifica: i valori attuali su cui si applicano i campi presenti nella richiesta.
type fiscalYearState struct {
	name, status string
	start, end   time.Time
	env          *int64
}

// apply riporta sullo stato i campi presenti nella richiesta, controllando nome, date, stato e plafond.
func (cur *fiscalYearState) apply(in FiscalYearInput) error {
	var err error
	if in.Name != nil {
		cur.name = strings.TrimSpace(*in.Name)
		if cur.name == "" {
			return engine.Required("name", "serve un nome")
		}
	}
	if in.Start != nil {
		if cur.start, err = parseDate("start_date", *in.Start); err != nil {
			return err
		}
	}
	if in.End != nil {
		if cur.end, err = parseDate("end_date", *in.End); err != nil {
			return err
		}
	}
	if !cur.end.After(cur.start) {
		return engine.InvalidCode("validation.finance.end_before_start", "end_date", "la fine deve seguire l'inizio")
	}
	if in.Status != nil {
		switch *in.Status {
		case "planning", "open", "closed":
			cur.status = *in.Status
		default:
			return engine.InvalidValue("status", "stato non ammesso (planning, open, closed)")
		}
	}
	if in.EnvelopeCents != nil {
		if *in.EnvelopeCents < 0 {
			return engine.InvalidCode("validation.not_negative", "envelope_cents", "il plafond non può essere negativo")
		}
		cur.env = in.EnvelopeCents
	}
	if in.ClearEnvelope {
		cur.env = nil
	}
	return nil
}

// syncFiscalYearEnvelope tiene allineata la radice dell'albero degli stanziamenti al plafond dell'esercizio e collega e sincronizza il portafoglio.
func (s *Service) syncFiscalYearEnvelope(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, action string, in FiscalYearInput, cur fiscalYearState) error {
	if cur.env != nil && cur.status != "closed" && (action == "fiscal_year.create" || in.EnvelopeCents != nil) {
		// Il plafond è la radice dell'albero degli stanziamenti.
		if err := s.rootFromEnvelope(ctx, tx, actor, id, *cur.env); err != nil {
			return err
		}
	}
	if err := s.autoLinkPortfolio(ctx, tx, actor, id, cur.env); err != nil {
		return err
	}
	if err := s.syncPortfolio(ctx, tx, actor, id); err != nil {
		return err
	}
	return nil
}

// ---------------------------------------------------------------------
// Categorie e fonti di finanziamento
// ---------------------------------------------------------------------

type Category struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Code     *string `json:"code"`
	ParentID *string `json:"parent_id"`
	Nature   string  `json:"nature"`   // capex | opex
	Sourcing string  `json:"sourcing"` // internal | external
	Active   bool    `json:"active"`
}

func (s *Service) Categories(ctx context.Context, tx pgx.Tx) ([]Category, error) {
	rows, err := structuresql.New(tx).Categories(ctx)
	if err != nil {
		return []Category{}, err
	}
	out := make([]Category, 0, len(rows))
	for _, r := range rows {
		out = append(out, Category(r))
	}
	return out, nil
}

type CategoryInput struct {
	Name     *string `json:"name"`
	Code     *string `json:"code"`
	ParentID *string `json:"parent_id"`
	Nature   *string `json:"nature"`
	Sourcing *string `json:"sourcing"`
	Active   *bool   `json:"active"`
}

// applyCategoryInput riporta sulla categoria i campi presenti nella richiesta, controllando nome, genitore, natura e provenienza.
func applyCategoryInput(ctx context.Context, tx pgx.Tx, id string, c *Category, in CategoryInput) error {
	if in.Name != nil {
		c.Name = strings.TrimSpace(*in.Name)
	}
	if c.Name == "" {
		return engine.Required("name", "serve un nome")
	}
	if in.Code != nil {
		v := strings.TrimSpace(*in.Code)
		c.Code = &v
		if v == "" {
			c.Code = nil
		}
	}
	if in.ParentID != nil {
		c.ParentID = in.ParentID
		if *in.ParentID == "" || *in.ParentID == id {
			c.ParentID = nil
		} else if err := exists(ctx, tx, "cost_categories", *in.ParentID, "parent_id"); err != nil {
			return err
		}
	}
	if in.Nature != nil {
		if *in.Nature != "capex" && *in.Nature != "opex" {
			return engine.InvalidValue("nature", "natura non ammessa (capex, opex)")
		}
		c.Nature = *in.Nature
	}
	if in.Sourcing != nil {
		if *in.Sourcing != "internal" && *in.Sourcing != "external" {
			return engine.InvalidValue("sourcing", "valore non ammesso (internal, external)")
		}
		c.Sourcing = *in.Sourcing
	}
	if in.Active != nil {
		c.Active = *in.Active
	}
	return nil
}

func (s *Service) SaveCategory(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CategoryInput) (*Category, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	c := Category{Nature: "opex", Sourcing: "internal", Active: true}
	if id != "" {
		row, err := structuresql.New(tx).GetCategory(ctx, id)
		c = Category(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
	}
	if err := applyCategoryInput(ctx, tx, id, &c, in); err != nil {
		return nil, err
	}
	action := "cost_category.update"
	var err error
	if id == "" {
		c.ID, action = db.NewID(), "cost_category.create"
		err = structuresql.New(tx).InsertCategory(ctx, structuresql.InsertCategoryParams(c))
	} else {
		err = structuresql.New(tx).UpdateCategory(ctx, structuresql.UpdateCategoryParams(c))
	}
	if err != nil {
		if isUnique(err) {
			return nil, engine.Duplicate("name", "esiste già una categoria con questo nome o codice")
		}
		return nil, err
	}
	return &c, s.audTyped(ctx, tx, actor, action, "cost_category", c.ID, categoryAudit{Nature: c.Nature, Sourcing: c.Sourcing, Active: c.Active})
}

type FundingSource struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Code   *string `json:"code"`
	Active bool    `json:"active"`
}

func (s *Service) FundingSources(ctx context.Context, tx pgx.Tx) ([]FundingSource, error) {
	rows, err := structuresql.New(tx).FundingSources(ctx)
	if err != nil {
		return []FundingSource{}, err
	}
	out := make([]FundingSource, 0, len(rows))
	for _, r := range rows {
		out = append(out, FundingSource(r))
	}
	return out, nil
}

func (s *Service) CreateFundingSource(ctx context.Context, tx pgx.Tx, actor engine.Actor, name, code string) (*FundingSource, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	f := FundingSource{ID: db.NewID(), Name: strings.TrimSpace(name), Active: true}
	if f.Name == "" {
		return nil, engine.Required("name", "serve un nome")
	}
	if c := strings.TrimSpace(code); c != "" {
		f.Code = &c
	}
	if err := structuresql.New(tx).InsertFundingSource(ctx, structuresql.InsertFundingSourceParams{ID: f.ID, Name: f.Name, Code: f.Code}); err != nil {
		if isUnique(err) {
			return nil, engine.Duplicate("name", "esiste già una fonte con questo nome")
		}
		return nil, err
	}
	return &f, s.audTyped(ctx, tx, actor, "funding_source.create", "funding_source", f.ID, nil)
}

// FundingSourcePatch: i dati che cambiano di una fonte (nil = resta com'è; code "" lo toglie).
type FundingSourcePatch struct {
	Name   *string `json:"name"`
	Code   *string `json:"code"`
	Active *bool   `json:"active"`
}

// UpdateFundingSource rinomina, ricodifica, disattiva o riattiva una fonte di finanziamento. Una fonte disattivata resta sulle righe di budget che la usano e non si propone
// più per le nuove; non si elimina, così i budget già scritti restano leggibili.
func (s *Service) UpdateFundingSource(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in FundingSourcePatch) (*FundingSource, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	row, err := structuresql.New(tx).GetFundingSource(ctx, id)
	f := FundingSource(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	before := f
	if in.Name != nil {
		if f.Name = strings.TrimSpace(*in.Name); f.Name == "" {
			return nil, engine.Required("name", "serve un nome")
		}
	}
	if in.Code != nil {
		f.Code = nil
		if c := strings.TrimSpace(*in.Code); c != "" {
			f.Code = &c
		}
	}
	if in.Active != nil {
		f.Active = *in.Active
	}
	if err := structuresql.New(tx).UpdateFundingSource(ctx, structuresql.UpdateFundingSourceParams{ID: f.ID, Name: f.Name, Code: f.Code, Active: f.Active}); err != nil {
		if isUnique(err) {
			return nil, engine.Duplicate("name", "esiste già una fonte con questo nome")
		}
		return nil, err
	}
	payload := fundingSourceAudit{Name: f.Name, Active: f.Active}
	if before.Name != f.Name {
		payload.PreviousName = before.Name
	}
	return &f, s.audTyped(ctx, tx, actor, "funding_source.update", "funding_source", f.ID, payload)
}

// ---------------------------------------------------------------------
// Cambi
// ---------------------------------------------------------------------

type ExchangeRate struct {
	Currency   string  `json:"currency"`
	ValidOn    string  `json:"valid_on"`
	RateToBase float64 `json:"rate_to_base"` // 1 unità della valuta = rate_to_base unità della valuta base
}

func (s *Service) ExchangeRates(ctx context.Context, tx pgx.Tx, currency string) ([]ExchangeRate, error) {
	rows, err := structuresql.New(tx).ExchangeRates(ctx, currency)
	if err != nil {
		return []ExchangeRate{}, err
	}
	out := make([]ExchangeRate, 0, len(rows))
	for _, r := range rows {
		out = append(out, ExchangeRate{Currency: r.Currency, ValidOn: r.ValidOn.Format(time.DateOnly), RateToBase: r.RateToBase})
	}
	return out, nil
}

// SetExchangeRate inserisce o corregge il cambio di una valuta per un giorno. Le voci già
// registrate non cambiano: conservano l'importo convertito e il cambio usato.
func (s *Service) SetExchangeRate(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ExchangeRate) (*ExchangeRate, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	base, err := BaseCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	cur, err := normCurrency(in.Currency, "")
	if err != nil || cur == "" {
		return nil, engine.InvalidValue("currency", "valuta non valida (codice ISO a tre lettere)")
	}
	if cur == base {
		return nil, engine.InvalidCode("validation.finance.base_currency_no_rate", "currency", "la valuta base non ha un cambio")
	}
	d, err := parseDate("valid_on", in.ValidOn)
	if err != nil {
		return nil, err
	}
	if in.RateToBase <= 0 {
		return nil, engine.InvalidCode("validation.finance.rate_not_positive", "rate_to_base", "il cambio deve essere positivo")
	}
	if err := structuresql.New(tx).SaveExchangeRate(ctx, structuresql.SaveExchangeRateParams{Currency: cur, ValidOn: d, RateToBase: in.RateToBase}); err != nil {
		return nil, err
	}
	out := ExchangeRate{Currency: cur, ValidOn: d.Format(time.DateOnly), RateToBase: in.RateToBase}
	return &out, s.audTyped(ctx, tx, actor, "exchange_rate.set", "exchange_rate", "", exchangeRateAudit{Currency: cur, ValidOn: out.ValidOn, RateToBase: in.RateToBase})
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
	i64 := func(v int64) *int64 { return &v }
	role := func(r string) policyStep { return policyStep{Approvers: []policyApprover{{Role: r}}} }
	committee := policyStep{Approvers: []policyApprover{{Body: "investment_committee"}}}
	policies := []struct {
		name, stage string
		rules       []policyRule
	}{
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
	for _, p := range policies {
		ok, err := q.PolicyExists(ctx, p.stage)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		rules, _ := json.Marshal(policyRules{Rules: p.rules})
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
		return engine.InvalidParams("validation.finance.envelope_multi_period", "envelope_cents", map[string]any{"sum": money(sum)}, "l'esercizio ha più periodi: modifica il plafond di ogni periodo (la somma è %s)", money(sum))
	}
	w := make([]float64, len(periods))
	for i := range w {
		w[i] = 1
	}
	for i, v := range splitProportional(env, w) {
		if _, err := s.EnsureRoot(ctx, tx, a, RootInput{PeriodID: periods[i].ID, AmountCents: v, Reason: "Plafond dell'esercizio"}); err != nil {
			return err
		}
	}
	return nil
}
