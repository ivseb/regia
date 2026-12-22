package finance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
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
	Restricted      bool       `json:"restricted,omitempty"`
	FiscalYearID    string     `json:"fiscal_year_id"`
	FiscalYear      string     `json:"fiscal_year"`
	Kind            string     `json:"kind"` // requested | revised | forecast
	Version         int        `json:"version"`
	Status          string     `json:"status"` // draft | submitted | approved | superseded
	Note            string     `json:"note"`
	DecisionNote    *string    `json:"decision_note"`
	BasedOnID       *string    `json:"based_on_id"`
	TotalCents      int64      `json:"total_cents"`
	EffectiveCents  int64      `json:"effective_cents"` // con i trasferimenti approvati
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
	// AllocationAuto: il collegamento è stato proposto dall'unità richiedente, non scelto a mano.
	AllocationAuto bool `json:"allocation_auto"`
	// LastOutcome: come si è chiusa l'ultima richiesta di una bozza: rejected | deferred | withdrawn (vuoto per una bozza nuova).
	LastOutcome *string `json:"last_outcome"`
	// PresentedCents: il totale presentato, se l'approvazione lo ha ridotto; il totale del budget è quello approvato.
	PresentedCents *int64 `json:"presented_cents"`
	// ApprovedTargetCents: l'importo che chi chiude la catena ha indicato prima di decidere (approved_amount.go); vale solo con la richiesta in attesa.
	ApprovedTargetCents *int64 `json:"approved_target_cents"`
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
}

// budgetFromRow porta in Budget una riga della query ListBudgets o GetBudget (hanno le stesse colonne).
func budgetFromRow(r budgetsql.GetBudgetRow) Budget {
	return Budget{ID: r.ID, ElementID: r.ElementID, ElementKey: r.ElementKey, ElementTitle: r.ElementTitle, Restricted: r.Restricted,
		FiscalYearID: r.FiscalYearID, FiscalYear: r.FiscalYear, Kind: r.Kind, Version: int(r.Version), Status: r.Status, Note: r.Note,
		DecisionNote: r.DecisionNote, BasedOnID: r.BasedOnID, TotalCents: r.TotalCents, EffectiveCents: r.EffectiveCents,
		ApprovalID: r.ApprovalRequestID, ApprovalStatus: r.ApprovalStatus, ApprovedBy: r.ApprovedBy, ApprovedAt: r.ApprovedAt,
		SubmittedAt: r.SubmittedAt, CreatedAt: r.CreatedAt, PendingTransfer: r.PendingTransfer, AllocationID: r.AllocationID,
		AllocationAuto: r.AllocationAuto, LastOutcome: r.LastOutcome, PresentedCents: r.PresentedCents, ApprovedTargetCents: r.ApprovedTargetCents}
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
	if ok, err := s.eng.CanRead(ctx, tx, actor, b.ElementID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrNotFound)
	}
	if b.Lines, err = lines(ctx, tx, b.ID); err != nil {
		return nil, err
	}
	b.CanEdit = b.Status == "draft" && actor.Has("finance.write")
	return b, nil
}

func firstErr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}

func lines(ctx context.Context, tx pgx.Tx, budgetID string) ([]Line, error) {
	rows, err := budgetsql.New(tx).BudgetLines(ctx, budgetID)
	out := make([]Line, len(rows))
	for i, r := range rows {
		out[i] = Line{ID: r.ID, CategoryID: r.CostCategoryID, Category: r.Category, Nature: r.Nature, OrgUnitID: r.OrgUnitID, OrgUnit: r.OrgUnit,
			FundingSourceID: r.FundingSourceID, FundingSource: r.FundingSource, Period: dateStr(r.Period), AmountCents: r.AmountCents,
			EffectiveCents: r.EffectiveCents, PendingOutCents: r.PendingOutCents, Note: r.Note}
	}
	return out, err
}

// LineInput è una riga da salvare in una versione in bozza.
type LineInput struct {
	CategoryID      string  `json:"cost_category_id"`
	OrgUnitID       *string `json:"org_unit_id"`
	FundingSourceID *string `json:"funding_source_id"`
	Period          *string `json:"period"` // AAAA-MM (o AAAA-MM-GG): mese dell'esercizio; vuoto = intero esercizio
	AmountCents     int64   `json:"amount_cents"`
	Note            *string `json:"note"`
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
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	el, err := s.eng.Get(ctx, tx, actor, in.Element)
	if err != nil {
		return nil, err
	}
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
		return nil, engine.Duplicate("kind", "c'è già una versione in lavorazione per questo esercizio: completala o eliminala")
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
		if p, err := s.proposeAllocation(ctx, tx, elementID, in.FiscalYearID); err != nil {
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
		if err := q.InsertBudgetLine(ctx, budgetsql.InsertBudgetLineParams{ID: db.NewID(), BudgetID: budgetID, CostCategoryID: l.CategoryID, OrgUnitID: blankNil(l.OrgUnitID),
			FundingSourceID: blankNil(l.FundingSourceID), Period: period, AmountCents: l.AmountCents, Currency: base, Note: blankNil(l.Note)}); err != nil {
			if strings.Contains(err.Error(), "23503") {
				return engine.NotFound(field, "", "centro di costo o fonte di finanziamento inesistente")
			}
			return err
		}
	}
	return nil
}

// draft blocca una versione in bozza per modificarla.
func (s *Service) draft(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Budget, time.Time, time.Time, error) {
	if err := requireWrite(actor); err != nil {
		return nil, time.Time{}, time.Time{}, err
	}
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

// Submit manda in approvazione una versione in bozza con il motore di approvazione
// (politica "@budget", soglie sul totale). Senza politica, o con una regola senza passi,
// la versione è approvata subito da chi la invia (che ha finance.write). La previsione a
// finire non si approva: si pubblica.
func (s *Service) Submit(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Budget, error) {
	b, _, _, err := s.draft(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if len(b.Lines) == 0 {
		return nil, engine.InvalidCode("validation.finance.budget_no_lines", "lines", "la versione non ha righe")
	}
	if b.Kind == "revised" && b.BasedOnID != nil {
		pending, err := budgetsql.New(tx).BudgetBasePendingTransfers(ctx, *b.BasedOnID)
		if err != nil {
			return nil, err
		}
		if pending {
			return nil, engine.InvalidCode("validation.finance.budget_pending_transfers", "status", "la versione approvata ha trasferimenti in attesa: decidili prima della revisione")
		}
	}
	q := budgetsql.New(tx)
	declined, err := q.AllocationDeclined(ctx, b.ID)
	if err != nil {
		return nil, err
	}
	if b.AllocationID == nil && b.Kind != "forecast" {
		if err := s.autoLinkProposedAllocation(ctx, tx, q, b, declined); err != nil {
			return nil, err
		}
	}
	if err := s.checkBudgetFits(ctx, tx, b); err != nil {
		return nil, err
	}
	if err := q.MarkBudgetSubmitting(ctx, b.ID); err != nil {
		return nil, err
	}
	if b.Kind != "forecast" {
		submitted, err := s.submitForApproval(ctx, tx, actor, q, b)
		if err != nil {
			return nil, err
		}
		if submitted {
			return s.Budget(ctx, tx, actor, b.ID)
		}
	}
	if err := s.approve(ctx, tx, actor, b.ID); err != nil {
		return nil, err
	}
	return s.Budget(ctx, tx, actor, b.ID)
}

// checkBudgetFits controlla all'invio che il budget stia nello stanziamento del nodo e nel plafond dell'esercizio (la previsione no).
func (s *Service) checkBudgetFits(ctx context.Context, tx pgx.Tx, b *Budget) error {
	if b.AllocationID != nil && b.Kind != "forecast" {
		// Meglio saperlo all'invio che all'approvazione: il budget deve stare nello stanziamento.
		// Vale anche per il nodo proposto dall'unità richiedente: un budget che non ci sta non parte, altrimenti
		// proseguirebbe senza nodo e verrebbe approvato fuori dai tetti. Chi lo invia
		// lo riduce, sceglie un altro nodo o chiede un trasferimento.
		if err := s.commitCheckWithLines(ctx, tx, b); err != nil {
			return err
		}
	}
	if b.Kind != "forecast" {
		// Il plafond dell'esercizio vale per tutti gli approvati, con o senza area.
		if err := s.ceilingCheck(ctx, tx, b.ID); err != nil {
			return err
		}
	}
	return nil
}

// submitForApproval apre la richiesta di approvazione di un budget; dice se è stata aperta (altrimenti, senza politica,
// il chiamante approva subito la versione).
func (s *Service) submitForApproval(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *budgetsql.Queries, b *Budget) (bool, error) {
	el, err := s.eng.Get(ctx, tx, actor, b.ElementID)
	if err != nil {
		return false, err
	}
	label := fmt.Sprintf("Budget %s · v%d", b.FiscalYear, b.Version)
	reqID, err := s.ap.OpenSubject(ctx, tx, actor, el, subjectBudget, PolicyBudget, label, b.TotalCents)
	if err != nil {
		return false, err
	}
	if reqID == "" {
		return false, nil
	}
	if err := q.MarkBudgetSubmitted(ctx, budgetsql.MarkBudgetSubmittedParams{ID: b.ID, ApprovalRequestID: &reqID}); err != nil {
		return false, err
	}
	err = audTyped(ctx, tx, actor, "budget.submit", "budget", b.ID, struct {
		ApprovalRequestID string `json:"approval_request_id"`
		TotalCents        int64  `json:"total_cents"`
	}{reqID, b.TotalCents})
	return err == nil, err
}

// autoLinkProposedAllocation collega a un budget senza nodo quello proposto dall'unità richiedente, oppure ferma l'invio
// se il nodo non si può scegliere da soli.
func (s *Service) autoLinkProposedAllocation(ctx context.Context, tx pgx.Tx, q *budgetsql.Queries, b *Budget, declined bool) error {
	// Senza nodo: se l'unità richiedente (o una sopra di lei) ne ha uno nell'esercizio, il budget deve attingere da un
	// nodo, altrimenti resterebbe fuori dai tetti. Il primo budget lo prende da solo; se il nodo è stato tolto a mano,
	// o è la revisione di un budget nato senza, l'invio si ferma e chi lo invia sceglie il nodo.
	p, err := s.proposeAllocation(ctx, tx, b.ElementID, b.FiscalYearID)
	if err != nil {
		return err
	}
	if p.AllocationID != "" {
		if declined || b.Kind != "requested" {
			return engine.InvalidParams("validation.finance.budget_needs_allocation", "allocation_id", map[string]any{"label": p.Label},
				"il budget non attinge da nessun nodo, ma «%s» ha uno stanziamento in questo esercizio: scegli il nodo prima di inviare", p.Label)
		}
		if err := q.AutoLinkAllocation(ctx, budgetsql.AutoLinkAllocationParams{ID: b.ID, AllocationID: &p.AllocationID}); err != nil {
			return err
		}
		b.AllocationID = &p.AllocationID
		b.AllocationAuto = true
	}
	return nil
}

// approve rende corrente la versione: la precedente approvata (dello stesso genere)
// diventa superseded. Poi aggiorna la graduatoria se l'esercizio la alimenta.
func (s *Service) approve(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	q := budgetsql.New(tx)
	subject, err := q.ApprovalSubject(ctx, id)
	if err != nil {
		return err
	}
	elementID, fyID, kind, total := subject.ElementID, subject.FiscalYearID, subject.Kind, subject.TotalCents
	if err := q.SupersedeBudgets(ctx, budgetsql.SupersedeBudgetsParams{ElementID: elementID, FiscalYearID: fyID, Kind: kind, ID: id}); err != nil {
		return err
	}
	// L'approvazione impegna lo stanziamento da cui il budget attinge.
	allocID, err := q.BudgetAllocationID(ctx, id)
	if err != nil {
		return err
	}
	if allocID != nil && kind != "forecast" {
		if err := s.commitCheck(ctx, tx, id, *allocID); err != nil {
			return err
		}
	}
	if kind != "forecast" {
		if err := s.ceilingCheck(ctx, tx, id); err != nil {
			return err
		}
	}
	if err := q.MarkBudgetApproved(ctx, budgetsql.MarkBudgetApprovedParams{ID: id, ApprovedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	if err := audTyped(ctx, tx, actor, "budget.approve", "budget", id, struct {
		ElementID  string `json:"element_id"`
		Kind       string `json:"kind"`
		TotalCents int64  `json:"total_cents"`
	}{elementID, kind, total}); err != nil {
		return err
	}
	if kind != "forecast" {
		if err := s.syncPortfolio(ctx, tx, actor, fyID); err != nil {
			return err
		}
	}
	return s.changed(ctx, tx, actor, elementID)
}

// closeBudget applica l'esito dell'approvazione: approvata → versione corrente;
// respinta o rinviata → torna in bozza con la motivazione.
func (s *Service) closeBudget(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, outcome, comment string) error {
	q := budgetsql.New(tx)
	id, err := q.SubmittedBudgetByRequest(ctx, reqID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // la versione è stata eliminata o già decisa
	}
	if err != nil {
		return err
	}
	switch outcome {
	case "approved", "approved_with_conditions":
		if err := s.applyApprovedTarget(ctx, tx, actor, id, reqID); err != nil {
			return err
		}
		if err := s.approve(ctx, tx, actor, id); err != nil {
			return err
		}
		return s.closeTogether(ctx, tx, actor, id) // una catena sola (chain.go)
	}
	if err := q.ReturnBudgetToDraft(ctx, budgetsql.ReturnBudgetToDraftParams{ID: id, DecisionNote: sqlval.OptionalString(comment)}); err != nil {
		return err
	}
	if outcome == "cancelled" { // ritirata da chi l'aveva inviata (approval.Service.Withdraw)
		return audTyped(ctx, tx, actor, "budget.withdrawn", "budget", id, struct {
			Reason            string `json:"reason"`
			ApprovalRequestID string `json:"approval_request_id"`
		}{comment, reqID})
	}
	return audTyped(ctx, tx, actor, "budget.returned", "budget", id, struct {
		Outcome           string `json:"outcome"`
		ApprovalRequestID string `json:"approval_request_id"`
	}{outcome, reqID})
}

// BudgetReview è un budget portato in decisione, con la versione precedente per il confronto:
// chi decide vede le righe senza avere il permesso della finanza.
type BudgetReview struct {
	Budget   *Budget `json:"budget"`
	Previous *Budget `json:"previous"`
	// Changes: per categoria, il totale prima e dopo (solo le categorie che cambiano).
	Changes []BudgetChange `json:"changes"`
	// CanSetAmount: chi guarda decide l'ultimo passo e può indicare un importo approvato più basso (approved_amount.go).
	CanSetAmount bool `json:"can_set_amount"`
}

// BudgetChange è la differenza di una categoria tra la versione precedente e quella in decisione.
type BudgetChange struct {
	Category    string `json:"category"`
	BeforeCents int64  `json:"before_cents"`
	AfterCents  int64  `json:"after_cents"`
}

// BudgetForApproval restituisce il budget della richiesta di approvazione indicata e la versione
// precedente. Chi chiama ha già verificato che l'attore possa vedere la richiesta (approval.StepRequest).
func (s *Service) BudgetForApproval(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) (*BudgetReview, error) {
	q := budgetsql.New(tx)
	id, err := q.BudgetByRequest(ctx, requestID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	b, err := s.Budget(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	out := &BudgetReview{Budget: b, Changes: []BudgetChange{}}
	prevID := ""
	if b.BasedOnID != nil {
		prevID = *b.BasedOnID
	} else if prevID, err = q.PreviousBudgetID(ctx, budgetsql.PreviousBudgetIDParams{ElementID: b.ElementID, FiscalYearID: b.FiscalYearID, BudgetID: b.ID,
		Kind: b.Kind, Version: int32(b.Version)}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	before := map[string]int64{}
	if prevID != "" {
		if out.Previous, err = s.Budget(ctx, tx, actor, prevID); err != nil {
			return nil, err
		}
		for _, l := range out.Previous.Lines {
			before[l.Category] += l.AmountCents
		}
	}
	after, order := map[string]int64{}, []string{}
	for _, l := range b.Lines {
		if _, seen := after[l.Category]; !seen {
			order = append(order, l.Category)
		}
		after[l.Category] += l.AmountCents
	}
	for c := range before {
		if _, seen := after[c]; !seen {
			order = append(order, c)
		}
	}
	if out.Previous != nil {
		for _, c := range order {
			if before[c] != after[c] {
				out.Changes = append(out.Changes, BudgetChange{Category: c, BeforeCents: before[c], AfterCents: after[c]})
			}
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------
// Trasferimenti
// ---------------------------------------------------------------------

type Transfer struct {
	ID          string `json:"id"`
	FromLineID  string `json:"from_line_id"`
	ToLineID    string `json:"to_line_id"`
	FromElement string `json:"from_element"`
	ToElement   string `json:"to_element"`
	// FromRestricted e ToRestricted: quel lato è di una richiesta riservata che chi guarda non vede.
	FromRestricted bool       `json:"from_restricted,omitempty"`
	ToRestricted   bool       `json:"to_restricted,omitempty"`
	FromCategory   string     `json:"from_category"`
	ToCategory     string     `json:"to_category"`
	FiscalYear     string     `json:"fiscal_year"`
	AmountCents    int64      `json:"amount_cents"`
	Reason         string     `json:"reason"`
	Status         string     `json:"status"` // pending | approved | rejected
	ApprovalID     *string    `json:"approval_request_id"`
	CreatedBy      *string    `json:"created_by"`
	CreatedAt      time.Time  `json:"created_at"`
	DecidedBy      *string    `json:"decided_by"`
	DecidedAt      *time.Time `json:"decided_at"`
	DecisionNote   *string    `json:"decision_note"`
}

func (s *Service) Transfers(ctx context.Context, tx pgx.Tx, fyID string) ([]Transfer, error) {
	rows, err := budgetsql.New(tx).ListBudgetTransfers(ctx, fyID)
	out := make([]Transfer, len(rows))
	for i, r := range rows {
		out[i] = Transfer{ID: r.ID, FromLineID: r.FromLineID, ToLineID: r.ToLineID, FromElement: r.FromElement, ToElement: r.ToElement,
			FromRestricted: r.FromRestricted, ToRestricted: r.ToRestricted, FromCategory: r.FromCategory, ToCategory: r.ToCategory,
			FiscalYear: r.FiscalYear, AmountCents: r.AmountCents, Reason: r.Reason, Status: r.Status, ApprovalID: r.ApprovalRequestID,
			CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, DecidedBy: r.DecidedBy, DecidedAt: r.DecidedAt, DecisionNote: r.DecisionNote}
	}
	return out, err
}

type TransferInput struct {
	FromLineID  string `json:"from_line_id"`
	ToLineID    string `json:"to_line_id"`
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
}

// lineInfo: la riga deve stare in una versione approvata corrente (non una previsione).
type lineInfo struct {
	elementID, fyID, status, kind string
	available                     int64 // effettivo meno i trasferimenti in uscita in attesa
}

func lineOf(ctx context.Context, tx pgx.Tx, id string) (*lineInfo, error) {
	row, err := budgetsql.New(tx).LockTransferLine(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &lineInfo{elementID: row.ElementID, fyID: row.FiscalYearID, status: row.Status, kind: row.Kind, available: row.Available}, err
}

// CreateTransfer sposta budget da una riga a un'altra (anche di un altro progetto) dello
// stesso esercizio, con motivazione. Secondo la politica "@budget_transfer" il
// trasferimento è applicato subito o va in approvazione (PMO oltre i 10 k€ di default).
func (s *Service) CreateTransfer(ctx context.Context, tx pgx.Tx, actor engine.Actor, in TransferInput) (*Transfer, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" {
		return nil, engine.Required("reason", "serve una motivazione")
	}
	if in.AmountCents <= 0 {
		return nil, engine.InvalidCode("validation.finance.amount_not_positive", "amount_cents", "l'importo deve essere positivo")
	}
	if in.FromLineID == in.ToLineID {
		return nil, engine.InvalidCode("validation.finance.transfer_line_same", "to_line_id", "la riga di destinazione deve essere diversa")
	}
	from, to, err := transferLines(ctx, tx, in)
	if err != nil {
		return nil, err
	}
	el, err := s.eng.Get(ctx, tx, actor, from.elementID)
	if err != nil {
		return nil, err
	}
	if _, err := s.eng.Get(ctx, tx, actor, to.elementID); err != nil {
		return nil, err
	}
	id := db.NewID()
	q := budgetsql.New(tx)
	if err := q.InsertBudgetTransfer(ctx, budgetsql.InsertBudgetTransferParams{ID: id, FromLineID: in.FromLineID, ToLineID: in.ToLineID,
		AmountCents: in.AmountCents, Reason: in.Reason, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	reqID, err := s.ap.OpenSubject(ctx, tx, actor, el, subjectTrans, PolicyTransfer, "Trasferimento di budget", in.AmountCents)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(in.Reason))
	payload := budgetTransferPayload{FromLineID: in.FromLineID, ToLineID: in.ToLineID, AmountCents: in.AmountCents,
		FromElementID: from.elementID, ToElementID: to.elementID, ReasonSHA256: hex.EncodeToString(sum[:])}
	if reqID != "" {
		payload.ApprovalRequestID = &reqID
		if err := q.SetBudgetTransferApproval(ctx, budgetsql.SetBudgetTransferApprovalParams{ID: id, ApprovalRequestID: &reqID}); err != nil {
			return nil, err
		}
	}
	if err := audTyped(ctx, tx, actor, "budget.transfer", "budget_transfer", id, payload); err != nil {
		return nil, err
	}
	if reqID == "" {
		if err := s.decideTransfer(ctx, tx, actor, id, "approved", ""); err != nil {
			return nil, err
		}
	}
	return s.transfer(ctx, tx, id)
}

// transferLines legge le due righe di un trasferimento e controlla che siano approvate, dello stesso esercizio e che la
// riga di partenza abbia la disponibilità richiesta.
func transferLines(ctx context.Context, tx pgx.Tx, in TransferInput) (*lineInfo, *lineInfo, error) {
	from, err := lineOf(ctx, tx, in.FromLineID)
	if err != nil {
		return nil, nil, err
	}
	to, err := lineOf(ctx, tx, in.ToLineID)
	if err != nil {
		return nil, nil, err
	}
	if from == nil || to == nil {
		return nil, nil, engine.NotFound("from_line_id", "", "riga di budget inesistente")
	}
	if from.status != "approved" || to.status != "approved" || from.kind == "forecast" || to.kind == "forecast" {
		return nil, nil, engine.InvalidCode("validation.finance.transfer_only_approved_lines", "from_line_id", "si trasferisce solo tra righe di budget approvati correnti")
	}
	if from.fyID != to.fyID {
		return nil, nil, engine.InvalidCode("validation.finance.transfer_lines_same_year", "to_line_id", "le righe devono essere dello stesso esercizio")
	}
	if in.AmountCents > from.available {
		return nil, nil, engine.InvalidParams("validation.finance.transfer_insufficient", "amount_cents", map[string]any{"available": money(from.available)}, "disponibilità insufficiente sulla riga di partenza (%s)", money(from.available))
	}
	return from, to, nil
}
func (s *Service) transfer(ctx context.Context, tx pgx.Tx, id string) (*Transfer, error) {
	all, err := s.Transfers(ctx, tx, "")
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			return &all[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

func (s *Service) decideTransfer(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, outcome, note string) error {
	status := "rejected"
	if outcome == "approved" || outcome == "approved_with_conditions" {
		status = "approved"
	}
	q := budgetsql.New(tx)
	if err := q.DecideBudgetTransfer(ctx, budgetsql.DecideBudgetTransferParams{ID: id, Status: status, DecidedBy: sqlval.OptionalString(actor.MemberID),
		DecisionNote: sqlval.OptionalString(note)}); err != nil {
		return err
	}
	if status == "approved" {
		if elementID, err := q.BudgetTransferElement(ctx, id); err == nil {
			if err := s.changed(ctx, tx, actor, elementID); err != nil {
				return err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	return audTyped(ctx, tx, actor, "budget.transfer."+status, "budget_transfer", id, struct {
		Outcome string `json:"outcome"`
	}{outcome})
}

func (s *Service) closeTransfer(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, outcome, comment string) error {
	if outcome == "cancelled" {
		return s.withdrawTransfer(ctx, tx, actor, reqID, comment)
	}
	id, err := budgetsql.New(tx).PendingBudgetTransferByRequest(ctx, reqID)
	if errors.Is(err, pgx.ErrNoRows) {
		// Non è un trasferimento tra righe di budget: può esserlo tra stanziamenti.
		_, err := s.closeAllocTransfer(ctx, tx, actor, reqID, outcome, comment)
		return err
	}
	if err != nil {
		return err
	}
	return s.decideTransfer(ctx, tx, actor, id, outcome, comment)
}

// withdrawTransfer: chi l'ha chiesto ritira il trasferimento (tra righe di budget o tra stanziamenti)
// prima della decisione (approval.Service.Withdraw). Non è respinto: risulta ritirato e non conta.
func (s *Service) withdrawTransfer(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, reason string) error {
	var ids []string
	err := withFinance(ctx, tx, func() error {
		q := budgetsql.New(tx)
		var err error
		if ids, err = q.CancelBudgetTransfers(ctx, budgetsql.CancelBudgetTransfersParams{ApprovalRequestID: &reqID,
			DecidedBy: sqlval.OptionalString(actor.MemberID), DecisionNote: sqlval.OptionalString(reason)}); err != nil {
			return err
		}
		more, err := q.CancelAllocationTransfers(ctx, budgetsql.CancelAllocationTransfersParams{ApprovalRequestID: &reqID,
			DecidedBy: sqlval.OptionalString(actor.MemberID), DecisionNote: sqlval.OptionalString(reason)})
		ids = append(ids, more...)
		return err
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := audTyped(ctx, tx, actor, "budget.transfer.cancelled", "budget_transfer", id, struct {
			Reason            string `json:"reason"`
			ApprovalRequestID string `json:"approval_request_id"`
		}{reason, reqID}); err != nil {
			return err
		}
	}
	return nil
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

// commitCheckWithLines è commitCheck per una versione già caricata.
func (s *Service) commitCheckWithLines(ctx context.Context, tx pgx.Tx, b *Budget) error {
	return s.commitCheck(ctx, tx, b.ID, *b.AllocationID)
}

func (s *Service) PreviewTransfer(ctx context.Context, tx pgx.Tx, a engine.Actor, in TransferInput) (*approval.Route, error) {
	if e := requireWrite(a); e != nil {
		return nil, e
	}
	if in.AmountCents <= 0 || s.ap == nil {
		return nil, engine.Invalid("amount", "Importo non valido")
	}
	id, err := budgetsql.New(tx).TransferLineElement(ctx, in.FromLineID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	el, e := s.eng.Get(ctx, tx, a, id)
	if e != nil {
		return nil, e
	}
	return s.ap.Preview(ctx, tx, a, el, PolicyTransfer, in.AmountCents)
}
