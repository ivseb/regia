package finance

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Tutte le funzioni di questo file lavorano su tabelle riservate (rates, cost_entries):
// la transazione deve avere app.finance = 'on' (db.TenantOpts{Finance: true}).

// ---------------------------------------------------------------------
// Voci di costo
// ---------------------------------------------------------------------

// CostEntry è una voce di costo di un elemento, impegnato o consuntivo (Kind), con importo nella valuta della voce e nella valuta base
// (centesimi) al cambio del giorno. Per le voci nate dalle ore compaiono persona, ore e tariffa. BudgetOverrun c'è solo nella risposta alla creazione.
type CostEntry struct {
	ID           string `json:"id"`
	ElementID    string `json:"element_id"`
	ElementKey   string `json:"element_key"`
	ElementTitle string `json:"element_title"`
	// Restricted: la voce è di una richiesta riservata che chi guarda non vede: restano importi, data e categoria.
	Restricted      bool      `json:"restricted,omitempty"`
	CategoryID      string    `json:"cost_category_id"`
	Category        string    `json:"category"`
	Nature          string    `json:"nature"`
	OrgUnit         *string   `json:"org_unit"`
	Source          string    `json:"source"`
	SourceRef       *string   `json:"source_ref"`
	EntryDate       string    `json:"entry_date"`
	Kind            string    `json:"kind"` // committed | actual
	AmountCents     int64     `json:"amount_cents"`
	Currency        string    `json:"currency"`
	AmountBaseCents int64     `json:"amount_base_cents"`
	FxRate          float64   `json:"fx_rate"`
	Capitalizable   bool      `json:"capitalizable"`
	Description     string    `json:"description"`
	Supplier        *string   `json:"supplier"`
	Member          *string   `json:"member"`       // persona delle ore (solo voci da work_log)
	Hours           *float64  `json:"hours"`        // ore della voce da work_log
	HourlyCents     *int64    `json:"hourly_cents"` // tariffa applicata
	ImportRunID     *string   `json:"import_run_id"`
	CreatedAt       time.Time `json:"created_at"`
	// BudgetOverrun: solo nella risposta alla creazione, se con questa voce speso e impegnato superano il budget approvato.
	BudgetOverrun *Overrun `json:"budget_overrun,omitempty"`
}

// CostFilter seleziona le voci; Element include impatti e figli.
type CostFilter struct {
	Element    string
	CategoryID string
	Kind       string
	Source     string
	From, To   string
	Text       string
	Cursor     string
	Limit      int
	id         string // una sola voce (uso interno)
}

// CostPage è una pagina di voci di costo; Next è il cursore della successiva. I totali valgono per l'intera selezione, non per la pagina.
type CostPage struct {
	Items     []CostEntry `json:"items"`
	Next      string      `json:"next,omitempty"`
	TotalBase int64       `json:"total_base_cents"` // somma della selezione (tutte le pagine)
	Count     int64       `json:"count"`
	Actual    int64       `json:"actual_base_cents"`
	Committed int64       `json:"committed_base_cents"`
}

// Costs elenca le voci di costo secondo il filtro, a pagine (limite 100 se manca o supera 200); serve il permesso di lettura sulla finanza.
func (s *Service) Costs(ctx context.Context, tx pgx.Tx, actor engine.Actor, f CostFilter) (*CostPage, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 100
	}
	var elementID string
	if f.Element != "" {
		el, err := s.eng.Get(ctx, tx, actor, f.Element)
		if err != nil {
			return nil, err
		}
		elementID = el.ID
	}
	var from, to *time.Time
	for _, p := range []struct {
		v   string
		dst **time.Time
		k   string
	}{{f.From, &from, "from"}, {f.To, &to, "to"}} {
		if p.v != "" {
			d, err := parseDate(p.k, p.v)
			if err != nil {
				return nil, err
			}
			*p.dst = &d
		}
	}
	var curDate *time.Time
	var curID *string
	if f.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(f.Cursor)
		parts := strings.SplitN(string(raw), "|", 2)
		if err != nil || len(parts) != 2 {
			return nil, engine.InvalidValue("cursor", "cursore non valido")
		}
		d, err := time.Parse(time.DateOnly, parts[0])
		if err != nil {
			return nil, engine.InvalidValue("cursor", "cursore non valido")
		}
		curDate, curID = &d, &parts[1]
	}
	q := allocsql.New(tx)
	filter := allocsql.CostTotalsParams{ElementID: sqlval.OptionalString(elementID), CategoryID: f.CategoryID, Kind: f.Kind, Source: f.Source,
		FromDate: from, ToDate: to, Search: f.Text, EntryID: f.id}
	page := &CostPage{}
	totals, err := q.CostTotals(ctx, filter)
	if err != nil {
		return nil, err
	}
	page.Count, page.TotalBase, page.Actual, page.Committed = totals.Total, totals.TotalBase, totals.Actual, totals.Committed
	rows, err := q.CostList(ctx, allocsql.CostListParams{ElementID: filter.ElementID, CategoryID: filter.CategoryID, Kind: filter.Kind,
		Source: filter.Source, FromDate: from, ToDate: to, Search: filter.Search, EntryID: filter.EntryID, CursorDate: curDate, CursorID: curID,
		RowLimit: int64(f.Limit + 1)})
	if err != nil {
		return nil, err
	}
	page.Items = make([]CostEntry, 0, len(rows))
	for _, r := range rows {
		c := CostEntry{ID: r.ID, ElementID: r.ElementID, ElementKey: r.ElementKey, ElementTitle: r.ElementTitle, Restricted: r.Restricted,
			CategoryID: r.CostCategoryID, Category: r.Category, Nature: r.Nature, OrgUnit: r.OrgUnit, Source: r.Source, SourceRef: r.SourceRef,
			EntryDate: r.EntryDate.Format(time.DateOnly), Kind: r.Kind, AmountCents: r.AmountCents, Currency: r.Currency,
			AmountBaseCents: r.AmountBaseCents, FxRate: r.FxRate, Capitalizable: r.Capitalizable, Description: r.Description,
			Supplier: r.Supplier, Member: r.Member, HourlyCents: r.HourlyCents, ImportRunID: r.ImportRunID, CreatedAt: r.CreatedAt}
		if r.Minutes != nil {
			h := hoursOfMinutes(*r.Minutes)
			c.Hours = &h
		}
		page.Items = append(page.Items, c)
	}
	if len(page.Items) > f.Limit {
		last := page.Items[f.Limit-1]
		page.Items = page.Items[:f.Limit]
		page.Next = base64.RawURLEncoding.EncodeToString([]byte(last.EntryDate + "|" + last.ID))
	}
	return page, nil
}

// CostInput è una voce inserita a mano (fattura, ordine, costo ricorrente, altro).
type CostInput struct {
	Element       string  `json:"element"`
	CategoryID    string  `json:"cost_category_id"`
	OrgUnitID     *string `json:"org_unit_id"`
	Source        string  `json:"source"` // manual (default) | invoice | purchase_order | recurring
	SourceRef     *string `json:"source_ref"`
	EntryDate     string  `json:"entry_date"`
	Kind          string  `json:"kind"` // actual (default) | committed
	AmountCents   int64   `json:"amount_cents"`
	Currency      string  `json:"currency"`
	Capitalizable bool    `json:"capitalizable"`
	Description   string  `json:"description"`
	Supplier      *string `json:"supplier"`
}

// CreateCost registra una voce di costo su un elemento; servono lettura e scrittura sulla finanza. Converte nella valuta base al cambio
// del giorno (senza cambio è un errore) e rifiuta date in un periodo chiuso. Un riferimento esterno già usato è un duplicato.
// La risposta segnala lo sforamento del budget approvato.
func (s *Service) CreateCost(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CostInput) (*CostEntry, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	el, err := s.eng.Get(ctx, tx, actor, in.Element)
	if err != nil {
		return nil, err
	}
	if err := normalizeCostInput(&in); err != nil {
		return nil, err
	}
	if err := exists(ctx, tx, "cost_categories", in.CategoryID, "cost_category_id"); err != nil {
		return nil, err
	}
	d, err := parseDate("entry_date", in.EntryDate)
	if err != nil {
		return nil, err
	}
	// Un periodo chiuso non riceve più costi: si riapre il periodo o si usa una data successiva.
	if closed, err := closedPeriodOn(ctx, tx, d); err != nil {
		return nil, err
	} else if closed != "" {
		return nil, periodClosedErr(closed)
	}
	base, err := BaseCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	cur, err := normCurrency(in.Currency, base)
	if err != nil {
		return nil, err
	}
	amountBase, rate, err := convert(ctx, tx, in.AmountCents, cur, base, d)
	if errors.Is(err, ErrNoRate) {
		return nil, engine.InvalidParams("validation.finance.exchange_rate_missing", "currency", map[string]any{"detail": err.Error()}, "%v: inserisci il cambio", err)
	}
	if err != nil {
		return nil, err
	}
	id := db.NewID()
	if err := allocsql.New(tx).AddCostEntry(ctx, allocsql.AddCostEntryParams{ID: id, ElementID: el.ID, CostCategoryID: in.CategoryID,
		OrgUnitID: presentOrNil(in.OrgUnitID), Source: in.Source, SourceRef: presentOrNil(in.SourceRef), EntryDate: d, Kind: in.Kind,
		AmountCents: in.AmountCents, Currency: cur, AmountBaseCents: amountBase, FxRate: rate, Capitalizable: in.Capitalizable,
		Description: strings.TrimSpace(in.Description), Supplier: presentOrNil(in.Supplier), CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		if isUnique(err) {
			return nil, engine.Duplicate("source_ref", "esiste già una voce con questo riferimento")
		}
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "cost.create", EntityType: "cost_entry", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, costAudit{ElementID: el.ID, Source: in.Source, Kind: in.Kind,
		AmountCents: in.AmountCents, Currency: cur, AmountBaseCents: amountBase}); err != nil {
		return nil, err
	}
	c, err := s.cost(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if c.BudgetOverrun, err = s.noteOverrun(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	return c, nil
}

// normalizeCostInput imposta origine e tipo predefiniti e rifiuta valori non ammessi o un importo nullo.
func normalizeCostInput(in *CostInput) error {
	if in.Source == "" {
		in.Source = "manual"
	}
	switch in.Source {
	case "manual", "invoice", "purchase_order", "recurring":
	default:
		return engine.InvalidValue("source", "origine non ammessa (manual, invoice, purchase_order, recurring)")
	}
	if in.Kind == "" {
		in.Kind = "actual"
	}
	if in.Kind != "actual" && in.Kind != "committed" {
		return engine.InvalidValue("kind", "tipo non ammesso (actual, committed)")
	}
	if in.AmountCents == 0 {
		return engine.Required("amount_cents", "serve un importo")
	}
	return nil
}

func (s *Service) cost(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*CostEntry, error) {
	page, err := s.Costs(ctx, tx, actor, CostFilter{id: id, Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(page.Items) == 0 {
		return nil, engine.ErrNotFound
	}
	return &page.Items[0], nil
}

// DeleteCost elimina una voce inserita a mano o importata (quelle da ore si tolgono
// eliminando le ore).
func (s *Service) DeleteCost(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	del, err := allocsql.New(tx).DeleteManualCost(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "cost.delete", EntityType: "cost_entry", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, costDeleteAudit{ElementID: del.ElementID, Source: del.Source, AmountBaseCents: del.AmountBaseCents})
}
