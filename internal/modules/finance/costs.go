package finance

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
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

type CostPage struct {
	Items     []CostEntry `json:"items"`
	Next      string      `json:"next,omitempty"`
	TotalBase int64       `json:"total_base_cents"` // somma della selezione (tutte le pagine)
	Count     int64       `json:"count"`
	Actual    int64       `json:"actual_base_cents"`
	Committed int64       `json:"committed_base_cents"`
}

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

// ---------------------------------------------------------------------
// Tariffe
// ---------------------------------------------------------------------

type Rate struct {
	ID          string  `json:"id"`
	MemberID    *string `json:"member_id"`
	Member      *string `json:"member"`
	RoleKey     *string `json:"role_key"`
	HourlyCents int64   `json:"hourly_cents"`
	Currency    string  `json:"currency"`
	ValidFrom   string  `json:"valid_from"`
	ValidTo     *string `json:"valid_to"`
	Note        string  `json:"note"`
	Uses        int64   `json:"uses"` // voci di costo calcolate con questa tariffa
}

func (s *Service) Rates(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Rate, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	rows, err := allocsql.New(tx).ListRates(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Rate, 0, len(rows))
	for _, r := range rows {
		out = append(out, Rate{ID: r.ID, MemberID: r.MemberID, Member: r.Member, RoleKey: r.RoleKey, HourlyCents: r.HourlyCents,
			Currency: r.Currency, ValidFrom: r.ValidFrom.Format(time.DateOnly), ValidTo: dateStr(r.ValidTo), Note: r.Note, Uses: r.Uses})
	}
	return out, nil
}

type RateInput struct {
	MemberID    *string `json:"member_id"`
	RoleKey     *string `json:"role_key"`
	HourlyCents int64   `json:"hourly_cents"`
	Currency    string  `json:"currency"`
	ValidFrom   string  `json:"valid_from"`
	ValidTo     *string `json:"valid_to"`
	Note        string  `json:"note"`
}

func normRole(r *string) *string {
	if r == nil {
		return nil
	}
	v := strings.ToLower(strings.TrimSpace(*r))
	if v == "" {
		return nil
	}
	return &v
}

// SaveRate crea (id vuoto) o modifica una tariffa per persona o per ruolo. Le validità
// della stessa persona (o dello stesso ruolo) non si sovrappongono. Dopo la modifica le
// ore interessate si ricalcolano.
func (s *Service) SaveRate(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in RateInput) (*Rate, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	in.RoleKey = normRole(in.RoleKey)
	if in.MemberID != nil && *in.MemberID == "" {
		in.MemberID = nil
	}
	if (in.MemberID == nil) == (in.RoleKey == nil) {
		return nil, engine.Required("member_id", "indica una persona oppure un ruolo")
	}
	if in.HourlyCents <= 0 {
		return nil, engine.InvalidCode("validation.finance.hourly_not_positive", "hourly_cents", "la tariffa oraria deve essere positiva")
	}
	base, err := BaseCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	cur, err := normCurrency(in.Currency, base)
	if err != nil {
		return nil, err
	}
	from, to, err := rateValidity(in)
	if err != nil {
		return nil, err
	}
	q := allocsql.New(tx)
	if err := checkRateSubject(ctx, tx, q, id, in, from, to); err != nil {
		return nil, err
	}
	action := "rate.update"
	var prevMember, prevRole *string
	note := strings.TrimSpace(in.Note)
	if id == "" {
		id, action = db.NewID(), "rate.create"
		err = q.AddRate(ctx, allocsql.AddRateParams{ID: id, MemberID: in.MemberID, RoleKey: in.RoleKey, HourlyCents: in.HourlyCents, Currency: cur,
			ValidFrom: from, ValidTo: to, Note: note, CreatedBy: sqlval.OptionalString(actor.MemberID)})
	} else {
		var prev allocsql.UpdateRateRow
		prev, err = q.UpdateRate(ctx, allocsql.UpdateRateParams{ID: id, MemberID: in.MemberID, RoleKey: in.RoleKey, HourlyCents: in.HourlyCents,
			Currency: cur, ValidFrom: from, ValidTo: to, Note: note})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		prevMember, prevRole = prev.MemberID, prev.RoleKey
	}
	if err != nil {
		return nil, err
	}
	// Nell'audit niente importi delle tariffe per persona: solo identificativi e validità.
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "rate", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, rateAudit{MemberID: in.MemberID, RoleKey: in.RoleKey,
		ValidFrom: from.Format(time.DateOnly), ValidTo: dateStr(to)}); err != nil {
		return nil, err
	}
	if _, err := s.recompute(ctx, tx, actor, workLogScope{memberIDs: compact(in.MemberID, prevMember), roles: compact(in.RoleKey, prevRole)}); err != nil {
		return nil, err
	}
	all, err := s.Rates(ctx, tx, actor)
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

// checkRateSubject controlla che la persona della tariffa esista e che la validità non si sovrapponga a un'altra tariffa dello stesso soggetto.
func checkRateSubject(ctx context.Context, tx pgx.Tx, q *allocsql.Queries, id string, in RateInput, from time.Time, to *time.Time) error {
	if in.MemberID != nil {
		ok, err := allocsql.New(tx).MemberExists(ctx, *in.MemberID)
		if err != nil {
			return err
		}
		if !ok {
			return engine.NotFound("member_id", "member", "persona inesistente")
		}
	}
	overlap, err := q.RateOverlaps(ctx, allocsql.RateOverlapsParams{ID: id, MemberID: in.MemberID, RoleKey: in.RoleKey, ValidTo: to, ValidFrom: from})
	if err != nil {
		return err
	}
	if overlap {
		return engine.InvalidCode("validation.finance.rate_overlap", "valid_from", "la validità si sovrappone a un'altra tariffa dello stesso soggetto: chiudi prima quella")
	}
	return nil
}

// rateValidity legge l'inizio e l'eventuale fine di validità di una tariffa e controlla che non siano invertite.
func rateValidity(in RateInput) (time.Time, *time.Time, error) {
	from, err := parseDate("valid_from", in.ValidFrom)
	if err != nil {
		return from, nil, err
	}
	var to *time.Time
	if in.ValidTo != nil && *in.ValidTo != "" {
		t, err := parseDate("valid_to", *in.ValidTo)
		if err != nil {
			return from, nil, err
		}
		if t.Before(from) {
			return from, nil, engine.InvalidCode("validation.finance.valid_range_inverted", "valid_to", "la fine della validità precede l'inizio")
		}
		to = &t
	}
	return from, to, nil
}

func compact(vs ...*string) []string {
	var out []string
	for _, v := range vs {
		if v != nil && *v != "" {
			out = append(out, *v)
		}
	}
	return out
}

// DeleteRate elimina una tariffa e ricalcola le ore che la usavano (con un'altra tariffa
// valida, oppure senza costo).
func (s *Service) DeleteRate(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	q := allocsql.New(tx)
	holder, err := q.RateHolder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	member, role := holder.MemberID, holder.RoleKey
	if err := q.DeleteRateCosts(ctx, &id); err != nil {
		return err
	}
	if err := q.DeleteRate(ctx, id); err != nil {
		if strings.Contains(err.Error(), "23503") {
			return engine.InvalidCode("validation.finance.rate_in_use", "id", "la tariffa è usata da voci non calcolate dalle ore")
		}
		return err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "rate.delete", EntityType: "rate", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, rateDeleteAudit{MemberID: member, RoleKey: role}); err != nil {
		return err
	}
	_, err = s.recompute(ctx, tx, actor, workLogScope{memberIDs: compact(member), roles: compact(role)})
	return err
}

// ---------------------------------------------------------------------
// Ore registrate e costi calcolati
// ---------------------------------------------------------------------

type WorkLog struct {
	ID         string `json:"id"`
	ElementID  string `json:"element_id"`
	ElementKey string `json:"element_key"`
	// Restricted: le ore sono su una richiesta riservata che chi guarda non vede.
	Restricted    bool     `json:"restricted,omitempty"`
	MemberID      string   `json:"member_id"`
	Member        string   `json:"member"`
	WorkDate      string   `json:"work_date"`
	Hours         float64  `json:"hours"`
	RoleKey       *string  `json:"role_key"`
	Capitalizable bool     `json:"capitalizable"`
	Text          *string  `json:"text"`
	CostCents     *int64   `json:"cost_base_cents"` // nil = nessuna tariffa valida
	RateKind      *string  `json:"rate_kind"`       // member | role
	HourlyCents   *int64   `json:"hourly_cents"`
	RateCurrency  *string  `json:"rate_currency"`
	FxRate        *float64 `json:"fx_rate"`
}

type WorkLogFilter struct {
	Element  string
	MemberID string
	From, To string
}

func (s *Service) WorkLogs(ctx context.Context, tx pgx.Tx, actor engine.Actor, f WorkLogFilter) ([]WorkLog, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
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
	if f.From != "" {
		d, err := parseDate("from", f.From)
		if err != nil {
			return nil, err
		}
		from = &d
	}
	if f.To != "" {
		d, err := parseDate("to", f.To)
		if err != nil {
			return nil, err
		}
		to = &d
	}
	rows, err := allocsql.New(tx).ListWorkLogs(ctx, allocsql.ListWorkLogsParams{ElementID: sqlval.OptionalString(elementID), MemberID: f.MemberID,
		FromDate: from, ToDate: to})
	if err != nil {
		return nil, err
	}
	out := make([]WorkLog, 0, len(rows))
	for _, r := range rows {
		out = append(out, WorkLog{ID: r.ID, ElementID: r.ElementID, ElementKey: r.ElementKey, Restricted: r.Restricted, MemberID: r.MemberID,
			Member: r.Member, WorkDate: r.WorkDate.Format(time.DateOnly), Hours: hoursOfMinutes(r.Minutes), RoleKey: r.RoleKey,
			Capitalizable: r.Capitalizable, Text: r.Text, CostCents: r.AmountBaseCents, RateKind: r.RateKind, HourlyCents: r.HourlyCents,
			RateCurrency: r.Currency, FxRate: r.FxRate})
	}
	return out, nil
}

// WorkLogInput: ore inserite a mano (il time tracking arriverà con il work management).
type WorkLogInput struct {
	Element       string  `json:"element"`
	MemberID      string  `json:"member_id"`
	WorkDate      string  `json:"work_date"`
	Hours         float64 `json:"hours"`
	RoleKey       *string `json:"role_key"`
	Capitalizable bool    `json:"capitalizable"`
	Text          *string `json:"text"`
}

func (s *Service) CreateWorkLog(ctx context.Context, tx pgx.Tx, actor engine.Actor, in WorkLogInput) (*WorkLog, error) {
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
	d, err := parseDate("work_date", in.WorkDate)
	if err != nil {
		return nil, err
	}
	minutes := int(math.Round(in.Hours * 60))
	if minutes <= 0 || minutes > 24*60 {
		return nil, engine.OutOfRange("hours", 0, 24, "ore tra 0 e 24")
	}
	if in.MemberID == "" {
		in.MemberID = actor.MemberID
	}
	q := allocsql.New(tx)
	ok, err := q.MemberExists(ctx, in.MemberID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.NotFound("member_id", "member", "persona inesistente")
	}
	id := db.NewID()
	if err := q.AddWorkLog(ctx, allocsql.AddWorkLogParams{ID: id, ElementID: el.ID, MemberID: in.MemberID, WorkDate: d, Minutes: int32(minutes),
		RoleKey: normRole(in.RoleKey), Capitalizable: in.Capitalizable, Text: presentOrNil(in.Text), CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "work_log.create", EntityType: "work_log", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, workLogAudit{ElementID: el.ID, MemberID: in.MemberID, Minutes: minutes}); err != nil {
		return nil, err
	}
	if _, err := s.recompute(ctx, tx, actor, workLogScope{ids: []string{id}}); err != nil {
		return nil, err
	}
	logs, err := s.WorkLogs(ctx, tx, actor, WorkLogFilter{Element: el.ID, From: in.WorkDate, To: in.WorkDate})
	if err != nil {
		return nil, err
	}
	for i := range logs {
		if logs[i].ID == id {
			return &logs[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

func (s *Service) DeleteWorkLog(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	elementID, err := allocsql.New(tx).DeleteWorkLog(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "work_log.delete", EntityType: "work_log", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, workLogDeleteAudit{ElementID: elementID})
}

// workLogScope seleziona le ore da ricalcolare; vuoto = tutte.
type workLogScope struct {
	ids       []string
	memberIDs []string
	roles     []string
	all       bool
}

// Recompute ricalcola i costi di tutte le ore (dopo modifiche ai cambi o alle impostazioni).
func (s *Service) Recompute(ctx context.Context, tx pgx.Tx, actor engine.Actor) (RecomputeResult, error) {
	if err := requireWrite(actor); err != nil {
		return RecomputeResult{}, err
	}
	res, err := s.recompute(ctx, tx, actor, workLogScope{all: true})
	if err != nil {
		return res, err
	}
	return res, audit.AppendPayload(ctx, tx, audit.Event{Action: "work_log.recompute", EntityType: "work_log", ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, recomputeAudit(res))
}

type RecomputeResult struct {
	Costed      int64 `json:"costed"`       // ore con un costo
	WithoutRate int64 `json:"without_rate"` // ore senza tariffa valida (o senza cambio)
}

// recompute calcola le voci di costo delle ore, in un'unica istruzione per tutte:
// tariffa della persona valida alla data se c'è, altrimenti quella del ruolo con cui si è
// lavorato; importo = minuti × tariffa / 60, convertito con il cambio del giorno. Le ore
// senza tariffa (o senza cambio) restano senza costo e la voce eventuale si toglie.
func (s *Service) recompute(ctx context.Context, tx pgx.Tx, actor engine.Actor, sc workLogScope) (RecomputeResult, error) {
	var res RecomputeResult
	if !sc.all && len(sc.ids) == 0 && len(sc.memberIDs) == 0 && len(sc.roles) == 0 {
		return res, nil
	}
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return res, err
	}
	if st.LaborCategoryID == nil {
		return res, engine.Required("labor_category_id", "manca la categoria dei costi delle ore nelle impostazioni")
	}
	q := allocsql.New(tx)
	touched, err := q.UpsertWorkLogCosts(ctx, allocsql.UpsertWorkLogCostsParams{Ids: sc.ids, MemberIds: sc.memberIDs, Roles: sc.roles, AllLogs: sc.all,
		BaseCurrency: st.BaseCurrency, LaborCategoryID: *st.LaborCategoryID, ActorID: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return res, fmt.Errorf("calcolo dei costi delle ore: %w", err)
	}
	// Ore che non hanno più una tariffa (o un cambio): la voce si toglie.
	if err := q.DeleteUncostedWorkLogs(ctx, allocsql.DeleteUncostedWorkLogsParams{Ids: sc.ids, MemberIds: sc.memberIDs, Roles: sc.roles,
		AllLogs: sc.all, BaseCurrency: st.BaseCurrency}); err != nil {
		return res, err
	}
	counts, err := q.WorkLogCostCounts(ctx, allocsql.WorkLogCostCountsParams{Ids: sc.ids, MemberIds: sc.memberIDs, Roles: sc.roles, AllLogs: sc.all})
	if err != nil {
		return res, err
	}
	res.Costed, res.WithoutRate = counts.Costed, counts.WithoutRate
	// Le ore diventano costo: lo sforamento del budget si segnala, una volta per elemento toccato.
	done := map[string]bool{}
	for _, id := range touched {
		if done[id] {
			continue
		}
		done[id] = true
		if _, err := s.noteOverrun(ctx, tx, actor, id); err != nil {
			return res, err
		}
	}
	return res, nil
}

// closedPeriodOn: il nome del periodo di budget chiuso in cui cade la data, o "" se non ce n'è.
func closedPeriodOn(ctx context.Context, tx pgx.Tx, d time.Time) (string, error) {
	name, err := allocsql.New(tx).ClosedPeriodOn(ctx, d)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return name, err
}

func periodClosedErr(period string) error {
	return engine.InvalidParams("validation.finance.cost_period_closed", "entry_date", map[string]any{"period": period},
		"la data cade nel periodo %s, già chiuso: riapri il periodo o usa una data successiva", period)
}
