package finance

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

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
	// Di una fattura: l'ordine che salda. Di un ordine: quanto è fatturato, quanto resta e se è chiuso.
	OrderID           *string `json:"order_id"`
	OrderRef          *string `json:"order_ref"`
	OrderSupplier     *string `json:"order_supplier"`
	OrderClosed       bool    `json:"order_closed"`
	InvoicedBaseCents int64   `json:"invoiced_base_cents"`
	OpenBaseCents     int64   `json:"open_base_cents"` // il peso della voce nei totali
	// BudgetOverrun: solo nella risposta alla scrittura, se con questa voce speso e impegnato superano il budget approvato.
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
	View       string   // open_orders = ordini con qualcosa da fatturare | no_order = spese senza ordine | vuoto = tutte
	OrderIDs   []string // solo le fatture di questi ordini
	id         string   // una sola voce (uso interno)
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
	filter, curDate, curID, err := s.costFilter(ctx, tx, actor, f)
	if err != nil {
		return nil, err
	}
	from, to := filter.FromDate, filter.ToDate
	q := allocsql.New(tx)
	page := &CostPage{}
	totals, err := q.CostTotals(ctx, filter)
	if err != nil {
		return nil, err
	}
	page.Count, page.TotalBase, page.Actual, page.Committed = totals.Total, totals.TotalBase, totals.Actual, totals.Committed
	rows, err := q.CostList(ctx, allocsql.CostListParams{ElementID: filter.ElementID, CategoryID: filter.CategoryID, Kind: filter.Kind,
		Source: filter.Source, FromDate: from, ToDate: to, Search: filter.Search, EntryID: filter.EntryID, CursorDate: curDate, CursorID: curID, View: filter.View, OrderIds: filter.OrderIds,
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
			Supplier: r.Supplier, Member: r.Member, HourlyCents: r.HourlyCents, ImportRunID: r.ImportRunID, CreatedAt: r.CreatedAt,
			OrderID: r.OrderID, OrderRef: r.OrderRef, OrderSupplier: r.OrderSupplier, OrderClosed: r.OrderClosed,
			InvoicedBaseCents: r.InvoicedBaseCents, OpenBaseCents: r.OpenBaseCents}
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

// costFilter controlla il filtro delle voci e lo traduce per le query, con il cursore della pagina.
func (s *Service) costFilter(ctx context.Context, tx pgx.Tx, actor engine.Actor, f CostFilter) (p allocsql.CostTotalsParams, curDate *time.Time, curID *string, err error) {
	var elementID string
	if f.Element != "" {
		el, err := s.eng.Get(ctx, tx, actor, f.Element)
		if err != nil {
			return p, nil, nil, err
		}
		elementID = el.ID
	}
	var from, to *time.Time
	for _, d := range []struct {
		v   string
		dst **time.Time
		k   string
	}{{f.From, &from, "from"}, {f.To, &to, "to"}} {
		if d.v != "" {
			day, err := parseDate(d.k, d.v)
			if err != nil {
				return p, nil, nil, err
			}
			*d.dst = &day
		}
	}
	if f.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(f.Cursor)
		parts := strings.SplitN(string(raw), "|", 2)
		if err != nil || len(parts) != 2 {
			return p, nil, nil, engine.InvalidValue("cursor", "cursore non valido")
		}
		d, err := time.Parse(time.DateOnly, parts[0])
		if err != nil {
			return p, nil, nil, engine.InvalidValue("cursor", "cursore non valido")
		}
		curDate, curID = &d, &parts[1]
	}
	if f.View != "" && f.View != "open_orders" && f.View != "no_order" {
		return p, nil, nil, engine.InvalidValue("view", "vista non ammessa (open_orders, no_order)")
	}
	for _, id := range f.OrderIDs {
		if err := new(pgtype.UUID).Scan(id); err != nil {
			return p, nil, nil, engine.InvalidValue("orders", "ordine non valido")
		}
	}
	p = allocsql.CostTotalsParams{ElementID: sqlval.OptionalString(elementID), CategoryID: f.CategoryID, Kind: f.Kind, Source: f.Source,
		FromDate: from, ToDate: to, Search: f.Text, EntryID: f.id, View: f.View, OrderIds: f.OrderIDs}
	return p, curDate, curID, nil
}

// CostInput è una voce inserita a mano (fattura, ordine, costo ricorrente, altro).
type CostInput struct {
	Element       string  `json:"element"`
	CategoryID    string  `json:"cost_category_id"`
	OrgUnitID     *string `json:"org_unit_id"`
	Source        string  `json:"source"` // manual (default) | invoice | purchase_order | recurring
	SourceRef     *string `json:"source_ref"`
	EntryDate     string  `json:"entry_date"`
	Kind          string  `json:"kind"` // actual | committed; vuoto = committed per un ordine, actual per il resto
	AmountCents   int64   `json:"amount_cents"`
	Currency      string  `json:"currency"`
	Capitalizable bool    `json:"capitalizable"`
	Description   string  `json:"description"`
	Supplier      *string `json:"supplier"`
	// OrderID: l'ordine che questa fattura salda; da lui arrivano lavoro, categoria e fornitore se mancano.
	OrderID *string `json:"order_id"`
}

// costValues sono i valori di una voce controllati e convertiti, pronti da scrivere.
type costValues struct {
	elementID, currency, fxRate string
	date                        time.Time
	amountBase                  int64
	orderID                     *string
	keepsOrder                  bool // la fattura era già di quest'ordine: si corregge anche se nel frattempo è chiuso
}

// prepareCost controlla una voce da scrivere (nuova o modificata) e la completa: una fattura che salda un ordine prende da
// lui ciò che manca (lavoro, categoria, reparto, fornitore), così chi la registra scrive solo importo, data e numero.
func (s *Service) prepareCost(ctx context.Context, tx pgx.Tx, actor engine.Actor, in *CostInput, oldOrder *string) (*costValues, error) {
	if err := normalizeCostInput(in); err != nil {
		return nil, err
	}
	v := &costValues{orderID: presentOrNil(in.OrderID)}
	v.keepsOrder = v.orderID != nil && oldOrder != nil && *v.orderID == *oldOrder
	if v.orderID != nil {
		if err := drawOrder(ctx, tx, in, v); err != nil {
			return nil, err
		}
	}
	if v.elementID == "" {
		el, err := s.eng.Get(ctx, tx, actor, in.Element)
		if err != nil {
			return nil, err
		}
		v.elementID = el.ID
	}
	if err := exists(ctx, tx, "cost_categories", in.CategoryID, "cost_category_id"); err != nil {
		return nil, err
	}
	var err error
	if v.date, err = parseDate("entry_date", in.EntryDate); err != nil {
		return nil, err
	}
	// Un periodo chiuso non riceve più costi: si riapre il periodo o si usa una data successiva.
	if closed, err := closedPeriodOn(ctx, tx, v.date); err != nil {
		return nil, err
	} else if closed != "" {
		return nil, periodClosedErr(closed)
	}
	base, err := BaseCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	if v.currency, err = NormCurrency(in.Currency, base); err != nil {
		return nil, err
	}
	v.amountBase, v.fxRate, err = convert(ctx, tx, in.AmountCents, v.currency, base, v.date)
	if errors.Is(err, ErrNoRate) {
		return nil, engine.InvalidParams("validation.finance.exchange_rate_missing", "currency", map[string]any{"detail": err.Error()}, "manca il cambio (%v): inseriscilo", err)
	}
	return v, err
}

// drawOrder legge (e blocca) l'ordine che la fattura salda e ne copia ciò che la fattura non dice. Il lavoro è sempre
// quello dell'ordine: una fattura non può pagare un progetto con l'ordine di un altro.
func drawOrder(ctx context.Context, tx pgx.Tx, in *CostInput, v *costValues) error {
	if in.Kind != "actual" {
		return engine.InvalidCode("validation.finance.order_only_invoices", "order_id", "solo una fattura o una spesa può scalare un ordine")
	}
	o, err := allocsql.New(tx).OrderForInvoice(ctx, *v.orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.InvalidCode("validation.finance.order_not_found", "order_id", "l'ordine non c'è più")
	}
	if err != nil {
		return err
	}
	if o.OrderClosed && !v.keepsOrder {
		return engine.InvalidCode("validation.finance.order_closed", "order_id", "l'ordine è chiuso: riaprilo prima di registrare altre fatture")
	}
	v.elementID = o.ElementID
	if in.CategoryID == "" {
		in.CategoryID = o.CostCategoryID
	}
	if presentOrNil(in.OrgUnitID) == nil {
		in.OrgUnitID = o.OrgUnitID
	}
	if presentOrNil(in.Supplier) == nil {
		in.Supplier = o.Supplier
	}
	in.Capitalizable = in.Capitalizable || o.Capitalizable
	return nil
}

// CreateCost registra una voce di costo su un elemento; servono lettura e scrittura sulla finanza. Converte nella valuta base al cambio
// del giorno (senza cambio è un errore) e rifiuta date in un periodo chiuso. Un numero di documento già usato dallo stesso fornitore è
// un duplicato. La risposta segnala lo sforamento del budget approvato.
func (s *Service) CreateCost(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CostInput) (*CostEntry, error) {
	if err := requireReadWrite(actor); err != nil {
		return nil, err
	}
	v, err := s.prepareCost(ctx, tx, actor, &in, nil)
	if err != nil {
		return nil, err
	}
	id := db.NewID()
	if err := allocsql.New(tx).AddCostEntry(ctx, allocsql.AddCostEntryParams{ID: id, ElementID: v.elementID, CostCategoryID: in.CategoryID,
		OrgUnitID: presentOrNil(in.OrgUnitID), Source: in.Source, SourceRef: presentOrNil(in.SourceRef), EntryDate: v.date, Kind: in.Kind,
		AmountCents: in.AmountCents, Currency: v.currency, AmountBaseCents: v.amountBase, FxRate: v.fxRate, Capitalizable: in.Capitalizable,
		Description: strings.TrimSpace(in.Description), Supplier: presentOrNil(in.Supplier), CreatedBy: sqlval.OptionalString(actor.MemberID),
		OrderID: v.orderID}); err != nil {
		return nil, costWriteErr(err)
	}
	return s.costWritten(ctx, tx, actor, "cost.create", id, in, v)
}

// editableCost blocca la voce prima di controllarne la data. Anche chiudere o riaprire un ordine modifica i conti del periodo.
func editableCost(ctx context.Context, tx pgx.Tx, id string, orderOnly bool) (allocsql.CostForUpdateRow, error) {
	old, err := allocsql.New(tx).CostForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && orderOnly && old.Kind != "committed") {
		return old, engine.ErrNotFound
	}
	if err != nil {
		return old, err
	}
	if old.FromHours {
		return old, engine.InvalidCode("validation.finance.cost_from_hours", "id", "il costo viene dalle ore: si cambia dalle ore")
	}
	if closed, err := closedPeriodOn(ctx, tx, old.EntryDate); err != nil {
		return old, err
	} else if closed != "" {
		return old, periodClosedErr(closed)
	}
	return old, nil
}

// UpdateCost corregge una voce registrata a mano o importata: tutti i suoi valori, tranne se è una fattura o un ordine.
// Un ordine con delle fatture non cambia lavoro, e una voce di un periodo chiuso non si tocca.
func (s *Service) UpdateCost(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CostInput) (*CostEntry, error) {
	if err := requireReadWrite(actor); err != nil {
		return nil, err
	}
	q := allocsql.New(tx)
	old, err := editableCost(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	in.Source, in.Kind = "", old.Kind
	v, err := s.prepareCost(ctx, tx, actor, &in, old.OrderID)
	if err != nil {
		return nil, err
	}
	in.Source = old.Source
	if old.Kind == "committed" && v.elementID != old.ElementID {
		// Una nota di credito può azzerare la somma senza togliere il legame con il lavoro.
		linked, err := q.OrderHasInvoices(ctx, old.ID)
		if err != nil {
			return nil, err
		}
		if linked {
			return nil, engine.InvalidCode("validation.finance.order_has_invoices", "element", "l'ordine ha già delle fatture: il lavoro non si cambia")
		}
	}
	if err := q.UpdateCostEntry(ctx, allocsql.UpdateCostEntryParams{ID: old.ID, ElementID: v.elementID, CostCategoryID: in.CategoryID,
		OrgUnitID: presentOrNil(in.OrgUnitID), SourceRef: presentOrNil(in.SourceRef), EntryDate: v.date, AmountCents: in.AmountCents,
		Currency: v.currency, AmountBaseCents: v.amountBase, FxRate: v.fxRate, Capitalizable: in.Capitalizable,
		Description: strings.TrimSpace(in.Description), Supplier: presentOrNil(in.Supplier), OrderID: v.orderID}); err != nil {
		return nil, costWriteErr(err)
	}
	return s.costWritten(ctx, tx, actor, "cost.update", id, in, v)
}

// SetOrderClosed chiude un ordine (il fornitore non fatturerà altro: ciò che resta torna libero) o lo riapre.
func (s *Service) SetOrderClosed(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, closed bool) (*CostEntry, error) {
	if err := requireReadWrite(actor); err != nil {
		return nil, err
	}
	if _, err := editableCost(ctx, tx, id, true); err != nil {
		return nil, err
	}
	n, err := allocsql.New(tx).SetOrderClosed(ctx, allocsql.SetOrderClosedParams{ID: id, Closed: closed})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, engine.ErrNotFound
	}
	action := "cost.order_close"
	if !closed {
		action = "cost.order_reopen"
	}
	if err := s.audTyped(ctx, tx, actor, action, "cost_entry", id, nil); err != nil {
		return nil, err
	}
	return s.cost(ctx, tx, actor, id)
}

func requireReadWrite(actor engine.Actor) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	return requireRead(actor)
}

// costWriteErr traduce il numero di documento già usato dallo stesso fornitore.
func costWriteErr(err error) error {
	if isUnique(err) {
		return engine.Duplicate("source_ref", "esiste già una voce di questo fornitore con questo numero")
	}
	return err
}

// costWritten registra la scrittura nel registro e rilegge la voce, con l'eventuale sforamento del budget.
func (s *Service) costWritten(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, id string, in CostInput, v *costValues) (*CostEntry, error) {
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "cost_entry", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, costAudit{ElementID: v.elementID, Source: in.Source, Kind: in.Kind,
		AmountCents: in.AmountCents, Currency: v.currency, AmountBaseCents: v.amountBase}); err != nil {
		return nil, err
	}
	c, err := s.cost(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if c.BudgetOverrun, err = s.noteOverrun(ctx, tx, actor, v.elementID); err != nil {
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
		if in.Source == "purchase_order" {
			in.Kind = "committed" // un ordine è un impegno, non ancora una spesa
		}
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
// eliminando le ore). In un periodo chiuso non si tocca: i suoi conti sono fatti, come per chi la registra o la corregge.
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
	if period, err := closedPeriodOn(ctx, tx, del.EntryDate); err != nil {
		return err
	} else if period != "" {
		return engine.InvalidParam("validation.finance.cost_delete_period_closed", "id", "period", period,
			"la voce cade nel periodo %s, già chiuso: riapri il periodo prima di eliminarla", period)
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "cost.delete", EntityType: "cost_entry", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, costDeleteAudit{ElementID: del.ElementID, Source: del.Source, AmountBaseCents: del.AmountBaseCents})
}
