package finance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Budget è una versione del budget di un elemento (richiesta, progetto, programma,
// portafoglio) per un esercizio.
type Budget struct {
	ID           string `json:"id"`
	ElementID    string `json:"element_id"`
	ElementKey   string `json:"element_key"`
	ElementTitle string `json:"element_title"`
	// Restricted: il budget è di una richiesta riservata che chi guarda non vede: restano importi e stato, non di chi è.
	Restricted   bool    `json:"restricted,omitempty"`
	FiscalYearID string  `json:"fiscal_year_id"`
	FiscalYear   string  `json:"fiscal_year"`
	Kind         string  `json:"kind"` // requested | revised | forecast
	Version      int     `json:"version"`
	Status       string  `json:"status"` // draft | submitted | approved | superseded | released (il lavoro è stato annullato)
	Note         string  `json:"note"`
	DecisionNote *string `json:"decision_note"`
	BasedOnID    *string `json:"based_on_id"`
	TotalCents   int64   `json:"total_cents"`
	// LaterYears: i nomi degli esercizi dopo, dal primo; solo leggendo un budget con le sue voci che ne ha.
	LaterYears      []string   `json:"later_years,omitempty"`
	LaterCents      int64      `json:"later_cents"`     // negli esercizi dopo: si approva insieme, ma resta promesso
	EffectiveCents  int64      `json:"effective_cents"` // con i trasferimenti approvati, senza ciò che è tornato all'area
	ReturnedCents   int64      `json:"returned_cents"`  // tornato all'area alla fine del lavoro
	ApprovalID      *string    `json:"approval_request_id"`
	ApprovalStatus  *string    `json:"approval_status"`
	ApprovedBy      *string    `json:"approved_by"`
	ApprovedAt      *time.Time `json:"approved_at"`
	SubmittedAt     *time.Time `json:"submitted_at"`
	CreatedAt       time.Time  `json:"created_at"`
	Lines           []Line     `json:"lines,omitempty"`
	CanEdit         bool       `json:"can_edit"`
	PendingTransfer bool       `json:"pending_transfers"`
	// AllocationID: lo stanziamento (budget gerarchico) da cui il budget attinge; l'approvazione lo impegna.
	AllocationID *string `json:"allocation_id"`
	// Payer: il fondo o l'area che paga, anche per chi firma senza vedere i soldi delle aree; solo leggendo un budget con le sue voci.
	Payer string `json:"payer,omitempty"`
	// AllocationAuto: il collegamento è stato proposto dall'unità richiedente, non scelto a mano.
	AllocationAuto bool `json:"allocation_auto"`
	// LastOutcome: come si è chiusa l'ultima richiesta di una bozza: rejected | deferred | withdrawn (vuoto per una bozza nuova).
	LastOutcome *string `json:"last_outcome"`
	// PresentedCents: il totale presentato, se l'approvazione lo ha ridotto; il totale del budget è quello approvato.
	PresentedCents *int64 `json:"presented_cents"`
	// ApprovedTargetCents: l'importo che chi chiude la catena ha indicato prima di decidere (approved_amount.go); vale solo con la richiesta in attesa.
	ApprovedTargetCents *int64 `json:"approved_target_cents"`
	// ReductionReason: perché chi chiude la catena approva meno del presentato; resta scritto anche dopo la decisione.
	ReductionReason *string `json:"reduction_reason"`
	// Waiting: la campagna che tiene ferma l'approvazione di questa bozza.
	Waiting *Waiting `json:"waiting,omitempty"`
}

// Line è una riga del budget: categoria, centro di costo, fonte, periodo (mese) e importo
// nella valuta base. EffectiveCents tiene conto dei trasferimenti approvati.
type Line struct {
	ID              string  `json:"id"`
	CategoryID      string  `json:"cost_category_id"`
	Category        string  `json:"category"`
	Nature          string  `json:"nature"`
	OrgUnitID       *string `json:"org_unit_id"`
	OrgUnit         *string `json:"org_unit"`
	FundingSourceID *string `json:"funding_source_id"`
	FundingSource   *string `json:"funding_source"`
	Period          *string `json:"period"`
	AmountCents     int64   `json:"amount_cents"`
	EffectiveCents  int64   `json:"effective_cents"`
	PendingOutCents int64   `json:"pending_out_cents"`
	Note            *string `json:"note"`
	// Later: quanto costa la voce negli esercizi dopo.
	Later []LaterAmount `json:"later"`
}

// budgetFromRow porta in Budget una riga della query ListBudgets o GetBudget (hanno le stesse colonne).
func budgetFromRow(r budgetsql.GetBudgetRow) Budget {
	return Budget{ID: r.ID, ElementID: r.ElementID, ElementKey: r.ElementKey, ElementTitle: r.ElementTitle, Restricted: r.Restricted,
		FiscalYearID: r.FiscalYearID, FiscalYear: r.FiscalYear, Kind: r.Kind, Version: int(r.Version), Status: r.Status, Note: r.Note,
		DecisionNote: r.DecisionNote, BasedOnID: r.BasedOnID, TotalCents: r.TotalCents, LaterCents: r.LaterCents, EffectiveCents: r.EffectiveCents, ReturnedCents: r.ReturnedCents,
		ApprovalID: r.ApprovalRequestID, ApprovalStatus: r.ApprovalStatus, ApprovedBy: r.ApprovedBy, ApprovedAt: r.ApprovedAt,
		SubmittedAt: r.SubmittedAt, CreatedAt: r.CreatedAt, PendingTransfer: r.PendingTransfer, AllocationID: r.AllocationID,
		AllocationAuto: r.AllocationAuto, LastOutcome: r.LastOutcome, PresentedCents: r.PresentedCents, ApprovedTargetCents: r.ApprovedTargetCents,
		ReductionReason: r.ReductionReason}
}

// BudgetFilter: esercizio, elemento (chiave o id), solo le versioni correnti.
type BudgetFilter struct {
	FiscalYearID string
	ElementID    string
	CurrentOnly  bool
}

// Budgets elenca le versioni del budget (le più recenti prima). Non contiene dati
// riservati, ma è una vista di dettaglio: l'API la espone a chi ha finance.read.
func (s *Service) Budgets(ctx context.Context, tx pgx.Tx, f BudgetFilter) ([]Budget, error) {
	rows, err := budgetsql.New(tx).ListBudgets(ctx, budgetsql.ListBudgetsParams{Masked: true, FiscalYearID: f.FiscalYearID, ElementID: f.ElementID, CurrentOnly: f.CurrentOnly})
	out := make([]Budget, len(rows))
	for i, r := range rows {
		out[i] = budgetFromRow(budgetsql.GetBudgetRow(r))
	}
	return out, err
}

// Budget restituisce una versione con le sue righe.
func (s *Service) Budget(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Budget, error) {
	row, err := budgetsql.New(tx).GetBudget(ctx, budgetsql.GetBudgetParams{Masked: false, BudgetID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	b := new(Budget)
	*b = budgetFromRow(row)
	el, err := s.eng.Get(ctx, tx, actor, b.ElementID)
	if err != nil {
		return nil, err
	}
	if b.Lines, err = lines(ctx, tx, b.ID); err != nil {
		return nil, err
	}
	if b.Payer, err = budgetsql.New(tx).BudgetPayer(ctx, b.ID); err != nil {
		return nil, err
	}
	if b.LaterCents > 0 {
		if b.LaterYears, err = allocsql.New(tx).LaterYearNames(ctx, b.FiscalYearID); err != nil {
			return nil, err
		}
	}
	if b.Status == "draft" {
		if b.CanEdit, err = s.canWriteBudget(ctx, tx, actor, el); err != nil {
			return nil, err
		}
		b.Waiting, err = s.held(ctx, tx, b)
	}
	return b, err
}

func lines(ctx context.Context, tx pgx.Tx, budgetID string) ([]Line, error) {
	rows, err := budgetsql.New(tx).BudgetLines(ctx, budgetID)
	out := make([]Line, len(rows))
	for i, r := range rows {
		out[i] = Line{ID: r.ID, CategoryID: r.CostCategoryID, Category: r.Category, Nature: r.Nature, OrgUnitID: r.OrgUnitID, OrgUnit: r.OrgUnit,
			FundingSourceID: r.FundingSourceID, FundingSource: r.FundingSource, Period: dateStr(r.Period), AmountCents: r.AmountCents,
			EffectiveCents: r.EffectiveCents, PendingOutCents: r.PendingOutCents, Note: r.Note, Later: []LaterAmount{}}
	}
	if err != nil {
		return nil, err
	}
	return out, loadLater(ctx, tx, budgetID, out)
}

// LineInput è una riga da salvare in una versione in bozza.
type LineInput struct {
	CategoryID      string  `json:"cost_category_id"`
	OrgUnitID       *string `json:"org_unit_id"`
	FundingSourceID *string `json:"funding_source_id"`
	Period          *string `json:"period"` // AAAA-MM (o AAAA-MM-GG): mese dell'esercizio; vuoto = intero esercizio
	AmountCents     int64   `json:"amount_cents"`
	Note            *string `json:"note"`
	// Later: gli importi negli esercizi dopo; quelli a zero non si salvano.
	Later []LaterAmount `json:"later"`
}

// BudgetInput crea una nuova versione in bozza.
type BudgetInput struct {
	Element      string      `json:"element"` // chiave (DEM-12) o id
	FiscalYearID string      `json:"fiscal_year_id"`
	Kind         string      `json:"kind"` // requested (default) | revised | forecast
	Note         string      `json:"note"`
	Lines        []LineInput `json:"lines"` // per revised e forecast, vuoto = copia della versione corrente
	// AllocationID: stanziamento da cui attinge (nodo di questo elemento in un periodo dell'esercizio).
	// Una revisione o una previsione senza indicazione eredita quello della versione di partenza.
	AllocationID *string `json:"allocation_id"`
}

// CreateBudget crea una versione in bozza:
//   - requested: la proposta, finché non c'è una versione approvata;
//   - revised: la revisione della versione approvata (se non si danno righe, le copia con i
//     trasferimenti già applicati);
//   - forecast: la previsione a finire (si pubblica senza approvazione).
func (s *Service) CreateBudget(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BudgetInput) (*Budget, error) {
	el, err := s.eng.Get(ctx, tx, actor, in.Element)
	if err != nil {
		return nil, err
	}
	if err := s.requireBudgetWrite(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	return s.CreateFor(ctx, tx, actor, el, in)
}

// CreateFor è CreateBudget per chi non scrive i budget ma ne fa nascere uno, come il business che chiede più soldi: il diritto
// di chiederlo lo ha già controllato chi chiama.
func (s *Service) CreateFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, in BudgetInput) (*Budget, error) {
	q := budgetsql.New(tx)
	fy, err := q.FiscalYearBasics(ctx, in.FiscalYearID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.NotFound("fiscal_year_id", "fiscal_year", "esercizio inesistente")
		}
		return nil, err
	}
	fyStart, fyEnd := fy.StartDate, fy.EndDate
	if fy.Status == "closed" {
		return nil, engine.InvalidCode("validation.finance.fiscal_year_closed", "fiscal_year_id", "l'esercizio è chiuso")
	}
	if in.Kind == "" {
		in.Kind = "requested"
	}
	forecast := in.Kind == "forecast"
	current, err := q.CurrentBudgetIDs(ctx, budgetsql.CurrentBudgetIDsParams{ElementID: el.ID, FiscalYearID: in.FiscalYearID})
	if err != nil {
		return nil, err
	}
	approvedID, forecastID := current.ApprovedID, current.ForecastID
	open, err := q.OpenVersionExists(ctx, budgetsql.OpenVersionExistsParams{ElementID: el.ID, FiscalYearID: in.FiscalYearID, Forecast: forecast})
	if err != nil {
		return nil, err
	}
	if open {
		return nil, engine.InvalidParams("validation.finance.version_open", "kind", nil,
			"c'è già un'altra versione del budget di quest'anno, in preparazione o alla firma: va conclusa o eliminata prima di farne una nuova")
	}
	basedOn, err := draftBasedOn(in.Kind, approvedID, forecastID)
	if err != nil {
		return nil, err
	}
	version, err := q.NextBudgetVersion(ctx, budgetsql.NextBudgetVersionParams{ElementID: el.ID, FiscalYearID: in.FiscalYearID})
	if err != nil {
		return nil, err
	}
	id := db.NewID()
	allocID, auto, err := s.draftAllocation(ctx, tx, q, in, el.ID, basedOn, approvedID)
	if err != nil {
		return nil, err
	}
	if err := q.InsertBudgetDraft(ctx, budgetsql.InsertBudgetDraftParams{ID: id, ElementID: el.ID, FiscalYearID: in.FiscalYearID, Kind: in.Kind,
		Version: version, Note: strings.TrimSpace(in.Note), BasedOnID: basedOn, CreatedBy: sqlval.OptionalString(actor.MemberID), AllocationID: allocID, AllocationAuto: auto}); err != nil {
		return nil, err
	}
	if len(in.Lines) == 0 && basedOn != nil {
		// Copia con i trasferimenti approvati già applicati.
		if err := q.CopyBudgetLines(ctx, budgetsql.CopyBudgetLinesParams{NewBudgetID: id, SourceBudgetID: *basedOn}); err != nil {
			return nil, err
		}
	} else if err := s.writeLines(ctx, tx, id, fyStart, fyEnd, in.Lines); err != nil {
		return nil, err
	}
	b, err := s.Budget(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	return b, audTyped(ctx, tx, actor, "budget.create", "budget", id, struct {
		ElementID    string  `json:"element_id"`
		FiscalYearID string  `json:"fiscal_year_id"`
		Kind         string  `json:"kind"`
		Version      int32   `json:"version"`
		BasedOn      *string `json:"based_on"`
		TotalCents   int64   `json:"total_cents"`
	}{el.ID, in.FiscalYearID, in.Kind, version, basedOn, b.TotalCents})
}

// draftAllocation sceglie il nodo di stanziamento della nuova bozza: quello indicato, quello della versione di partenza
// o, per il primo budget, quello proposto dall'unità richiedente (auto).
func (s *Service) draftAllocation(ctx context.Context, tx pgx.Tx, q *budgetsql.Queries, in BudgetInput, elementID string, basedOn, approvedID *string) (*string, bool, error) {
	var allocID *string
	auto := false
	if in.AllocationID != nil && *in.AllocationID != "" {
		if err := s.checkAllocationLink(ctx, tx, *in.AllocationID, elementID, in.FiscalYearID); err != nil {
			return nil, false, err
		}
		allocID = in.AllocationID
	} else if basedOn != nil {
		inherited, err := q.BudgetAllocationID(ctx, *basedOn)
		if err != nil {
			return nil, false, err
		}
		allocID = inherited
	}
	if allocID == nil && in.Kind == "requested" && approvedID == nil && in.AllocationID == nil {
		// Un solo budget: senza scelta a mano il nodo si propone dall'unità richiedente (se ce n'è uno adatto).
		if p, err := s.proposeAllocation(ctx, tx, elementID, in.FiscalYearID, linesCost(in.Lines)); err != nil {
			return nil, false, err
		} else if p.AllocationID != "" {
			proposed := p.AllocationID
			allocID, auto = &proposed, true
		}
	}
	return allocID, auto, nil
}

// draftBasedOn dice da quale versione parte una bozza del tipo indicato, o rifiuta il tipo se non è ammesso in questo stato.
func draftBasedOn(kind string, approvedID, forecastID *string) (*string, error) {
	var basedOn *string
	switch kind {
	case "requested":
		if approvedID != nil {
			return nil, engine.InvalidCode("validation.finance.budget_already_approved", "kind", "il budget è già approvato: crea una revisione")
		}
	case "revised":
		if approvedID == nil {
			return nil, engine.InvalidCode("validation.finance.budget_no_approved", "kind", "non c'è un budget approvato da rivedere")
		}
		basedOn = approvedID
	case "forecast":
		basedOn = forecastID
		if basedOn == nil {
			basedOn = approvedID
		}
	default:
		return nil, engine.InvalidValue("kind", "tipo non ammesso (requested, revised, forecast)")
	}
	return basedOn, nil
}

func (s *Service) writeLines(ctx context.Context, tx pgx.Tx, budgetID string, fyStart, fyEnd time.Time, in []LineInput) error {
	if len(in) > 500 {
		return engine.InvalidCode("validation.finance.budget_too_many_lines", "lines", "al massimo 500 righe per versione")
	}
	base, err := BaseCurrency(ctx, tx)
	if err != nil {
		return err
	}
	q := budgetsql.New(tx)
	for i, l := range in {
		field := fmt.Sprintf("lines[%d]", i)
		if l.AmountCents < 0 {
			return engine.InvalidCode("validation.not_negative", field, "l'importo non può essere negativo")
		}
		active, err := q.CostCategoryActive(ctx, l.CategoryID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return engine.NotFound(field, "", "categoria di costo inesistente")
			}
			return err
		}
		if !active {
			return engine.InvalidCode("validation.finance.cost_category_inactive", field, "categoria di costo non più attiva")
		}
		var period *time.Time
		if l.Period != nil && *l.Period != "" {
			v := *l.Period
			if len(v) == 7 {
				v += "-01"
			}
			p, err := parseDate(field, v)
			if err != nil {
				return err
			}
			p = monthStart(p)
			if p.Before(monthStart(fyStart)) || p.After(fyEnd) {
				return engine.InvalidCode("validation.finance.period_outside_year", field, "il periodo è fuori dall'esercizio")
			}
			period = &p
		}
		id := db.NewID()
		if err := q.InsertBudgetLine(ctx, budgetsql.InsertBudgetLineParams{ID: id, BudgetID: budgetID, CostCategoryID: l.CategoryID, OrgUnitID: blankNil(l.OrgUnitID),
			FundingSourceID: blankNil(l.FundingSourceID), Period: period, AmountCents: l.AmountCents, Currency: base, Note: blankNil(l.Note)}); err != nil {
			if strings.Contains(err.Error(), "23503") {
				return engine.NotFound(field, "", "centro di costo o fonte di finanziamento inesistente")
			}
			return err
		}
		if err := saveLater(ctx, q, id, field, l.Later); err != nil {
			return err
		}
	}
	return nil
}

// draft blocca una versione in bozza per modificarla.
func (s *Service) draft(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Budget, time.Time, time.Time, error) {
	locked, err := budgetsql.New(tx).DraftForUpdate(ctx, id)
	status, fyStart, fyEnd := locked.Status, locked.StartDate, locked.EndDate
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fyStart, fyEnd, engine.ErrNotFound
	}
	if err != nil {
		return nil, fyStart, fyEnd, err
	}
	b, err := s.Budget(ctx, tx, actor, id)
	if err != nil {
		return nil, fyStart, fyEnd, err
	}
	if status == "draft" && !b.CanEdit {
		return nil, fyStart, fyEnd, engine.ErrForbidden
	}
	if status != "draft" {
		return nil, fyStart, fyEnd, engine.InvalidCode("validation.finance.budget_only_draft_editable", "status", "si modificano solo le versioni in bozza: le approvate si rivedono con una nuova versione")
	}
	return b, fyStart, fyEnd, nil
}

// SaveLines sostituisce le righe (e la nota) di una versione in bozza.
func (s *Service) SaveLines(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, note *string, in []LineInput) (*Budget, error) {
	b, fyStart, fyEnd, err := s.draft(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	q := budgetsql.New(tx)
	if err := q.DeleteBudgetLines(ctx, b.ID); err != nil {
		return nil, err
	}
	if err := s.writeLines(ctx, tx, b.ID, fyStart, fyEnd, in); err != nil {
		return nil, err
	}
	if note != nil {
		if err := q.SetBudgetNote(ctx, budgetsql.SetBudgetNoteParams{ID: b.ID, Note: strings.TrimSpace(*note)}); err != nil {
			return nil, err
		}
	}
	out, err := s.Budget(ctx, tx, actor, b.ID)
	if err != nil {
		return nil, err
	}
	return out, audTyped(ctx, tx, actor, "budget.lines", "budget", b.ID, struct {
		Lines      int   `json:"lines"`
		TotalCents int64 `json:"total_cents"`
	}{len(in), out.TotalCents})
}

// DeleteDraft elimina una versione in bozza.
func (s *Service) DeleteDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	b, _, _, err := s.draft(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	if err := budgetsql.New(tx).DeleteBudget(ctx, b.ID); err != nil {
		return err
	}
	return audTyped(ctx, tx, actor, "budget.delete", "budget", b.ID, struct {
		ElementID string `json:"element_id"`
		Version   int    `json:"version"`
	}{b.ElementID, b.Version})
}

// MoneyText formatta centesimi per i messaggi degli altri moduli, come money.
func MoneyText(c int64) string { return money(c) }

// money formatta centesimi per i messaggi (1.234,56); senza decimali quando sono zero (1.234).
func money(c int64) string {
	neg := c < 0
	if neg {
		c = -c
	}
	units := fmt.Sprint(c / 100)
	var b strings.Builder
	for i, r := range units {
		if i > 0 && (len(units)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	out := b.String()
	if c%100 != 0 {
		out = fmt.Sprintf("%s,%02d", out, c%100)
	}
	if neg {
		return "-" + out
	}
	return out
}

func blankNil(p *string) *string {
	if p == nil || *p == "" {
		return nil
	}
	return p
}
