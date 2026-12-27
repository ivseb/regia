package demand

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand/internal/requestsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Service è il modulo del demand: collega la richiesta di business al motore con i
// controlli del processo (stima, approvazione) e ne compone la scheda con View.
type Service struct {
	eng       *engine.Service
	approvals *approval.Service
}

// Register collega il modulo al motore: controlli del workflow e fatti per le approvazioni.
func Register(eng *engine.Service, ap *approval.Service) *Service {
	s := &Service{eng: eng, approvals: ap}
	eng.Guard("estimate", func(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
		high, err := requestsql.New(tx).EstimateHigh(ctx, el.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if high == nil {
			return engine.Required("estimate", "serve una stima di costo prima di questo passaggio")
		}
		return nil
	})
	eng.Guard("sponsor", func(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
		n, err := requestsql.New(tx).CountSponsors(ctx, &el.ID)
		if err != nil {
			return err
		}
		if n == 0 {
			return engine.Required("sponsor", "serve uno sponsor prima di chiedere l'approvazione")
		}
		return nil
	})
	eng.Facts(TypeKey, s.facts)
	eng.PreviewLoader(TypeKey, []string{"description", "estimate_min", "estimate_max", "amount", "person_days", "driver", "unit", "mandatory", "regulatory_deadline", "desired_date", FactPeriodStart, FactPeriodEnd, "currency", "score"}, loadDemandFacts)
	// In portafoglio si cambia solo il budget, se l'organizzazione ha scelto così (frozen.go).
	eng.ContentLock(TypeKey, s.contentLock)
	registerBudgetFacts(eng) // approved_budget, budget_status (budget_facts.go)
	registerQueryFields(eng) // scadenza:, desiderata: (query.go)
	// La data desiderata di go-live per le automazioni a tempo (at:desired_date:-30), al posto del
	// campo personalizzato che la ripeteva.
	eng.DescribeDate(TypeKey, "desired_date", "Data desiderata di go-live",
		requestsql.AutomationDates)
	eng.DescribeFacts(TypeKey,
		engine.FactInfo{Key: "estimate_min", Name: "Stima minima (euro)", Kind: "number", Example: "40000"},
		engine.FactInfo{Key: "estimate_max", Name: "Stima massima (euro)", Kind: "number", Example: "120000"},
		engine.FactInfo{Key: "amount", Name: "Importo per le soglie (stima massima)", Kind: "number", Example: "120000"},
		engine.FactInfo{Key: "person_days", Name: "Giornate stimate", Kind: "number", Example: "60"},
		engine.FactInfo{Key: "driver", Name: "Motivazione principale", Kind: "text", Values: driverValues()},
		engine.FactInfo{Key: "unit", Name: "Unità richiedente", Kind: "text"},
		engine.FactInfo{Key: "description", Name: "Descrizione del bisogno", Kind: "text"},
		engine.FactInfo{Key: "mandatory", Name: "Obbligo normativo", Kind: "bool"},
		engine.FactInfo{Key: "regulatory_deadline", Name: "Scadenza normativa", Kind: "date", Example: "2027-01-01"},
		engine.FactInfo{Key: "desired_date", Name: "Data desiderata di go-live", Kind: "date"},
		engine.FactInfo{Key: FactPeriodStart, Name: "Inizio previsto (stima di massima)", Kind: "date", Example: "2027-01-01"},
		engine.FactInfo{Key: FactPeriodEnd, Name: "Fine prevista (stima di massima)", Kind: "date", Example: "2027-09-30"},
		engine.FactInfo{Key: "currency", Name: "Valuta", Kind: "text", Values: []string{"EUR"}},
		engine.FactInfo{Key: "score", Name: "Punteggio della scorecard", Kind: "number"},
	)
	eng.InputFacts(TypeKey, "description", "estimate_min", "estimate_max", "person_days", "driver", "unit", "mandatory",
		"regulatory_deadline", "desired_date", FactPeriodStart, FactPeriodEnd, "currency")
	eng.Starter(starterProcess)
	// Blocchi per fase dei dati della domanda (engine/fields_blocks.go). Nel processo di partenza: dopo
	// l'invio il richiedente non modifica più (tranne quando la richiesta gli torna in Bozza) e
	// dall'Approvazione in poi stima, obbligo, scadenza normativa, driver e unità sono bloccati.
	eng.Lockable(TypeKey,
		engine.LockableData{Key: engine.RequesterLockKey, Name: "Modifiche del richiedente", Default: "Bozza", DefaultMeaning: engine.MeaningDraft, Requester: true},
		engine.LockableData{Key: "estimate_min", Name: "Stima minima", Default: LockUntil, DefaultMeaning: engine.MeaningPriority},
		engine.LockableData{Key: "estimate_max", Name: "Stima massima", Default: LockUntil, DefaultMeaning: engine.MeaningPriority},
		engine.LockableData{Key: "mandatory", Name: "Obbligo normativo", Default: LockUntil, DefaultMeaning: engine.MeaningPriority},
		engine.LockableData{Key: "regulatory_deadline", Name: "Scadenza normativa", Default: LockUntil, DefaultMeaning: engine.MeaningPriority},
		engine.LockableData{Key: "driver", Name: "Motivazione principale", Default: LockUntil, DefaultMeaning: engine.MeaningPriority},
		engine.LockableData{Key: "unit", Name: "Unità richiedente", Told: []string{rbac.FinanceWrite}, Default: LockUntil, DefaultMeaning: engine.MeaningPriority},
		engine.LockableData{Key: "person_days", Name: "Giornate stimate"},
		engine.LockableData{Key: "desired_date", Name: "Data desiderata di go-live"},
		engine.LockableData{Key: lockPeriod, Name: "Periodo previsto"},
		engine.LockableData{Key: "currency", Name: "Valuta"},
	)
	ap.Facts(TypeKey, func(ctx context.Context, tx pgx.Tx, el *engine.Element) (approval.Facts, error) {
		row, err := requestsql.New(tx).ApprovalFacts(ctx, el.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return approval.Facts{}, err
		}
		return approval.Facts{AmountCents: row.EstimateHighCents, Driver: sqlval.Deref(row.Driver)}, nil
	})
	return s
}

// LockUntil è la fase fino a cui i dati economici e normativi si modificano nel processo di partenza: la
// fase prima dell'Approvazione. Dopo, per cambiarli si riporta la richiesta qui con «Correggi la fase» e
// la richiesta ripassa dall'approvazione.
const LockUntil = "Prioritizzazione"

// driverNames sono le etichette italiane dei driver, usate anche nelle condizioni.
var driverNames = map[string]string{"strategic": "strategico", "regulatory": "normativo", "operational": "operativo",
	"efficiency": "efficienza", "risk": "rischio"}

// DriverName è la parola italiana del driver che le condizioni riconoscono accanto alla chiave («normativo» per
// «regulatory»): il costruttore delle condizioni la suggerisce, quindi il modulo del portale la deve conoscere.
func DriverName(key string) string { return driverNames[key] }

// facts espone i dati della domanda alle condizioni di processo (gate, regole,
// applicabilità). Gli importi sono in unità della valuta, non in centesimi.
func (s *Service) facts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	// La descrizione del bisogno: «description: presente» chiede che sia scritta (processo delle organizzazioni nuove).
	if d := strings.TrimSpace(el.BodyText); d != "" {
		f.Set("description", d)
	}
	return loadDemandFacts(ctx, tx, []string{el.ID}, map[string]engine.Facts{el.ID: f})
}
func loadDemandFacts(ctx context.Context, tx pgx.Tx, ids []string, byID map[string]engine.Facts) error {
	rows, err := requestsql.New(tx).ListFacts(ctx, ids)
	if err != nil {
		return err
	}
	for _, row := range rows {
		f := byID[row.ID]
		if d := strings.TrimSpace(row.BodyText); d != "" {
			f.Set("description", d)
		}
		if row.IsMandatory == nil {
			continue
		}
		euros := func(c *int64) any {
			if c == nil {
				return nil
			}
			return float64(*c) / 100
		}
		f.Set("estimate_min", euros(row.EstimateLowCents))
		f.Set("estimate_max", euros(row.EstimateHighCents))
		f.Set("amount", euros(row.EstimateHighCents))
		f.Set("person_days", row.EstimateEffortDays)
		if row.Driver != nil {
			f.Set("driver", *row.Driver, driverNames[*row.Driver])
		}
		f.Set("unit", row.RequestingUnit)
		f.Set("mandatory", *row.IsMandatory)
		f.Set("regulatory_deadline", row.RegulatoryDeadline)
		f.Set("desired_date", row.DesiredDate)
		f.Set(FactPeriodStart, row.StartAt)
		f.Set(FactPeriodEnd, row.DueAt)
		f.Set("currency", row.Currency)
		f.Set("score", row.Score)
	}
	return nil
}

// Data sono i dati della domanda (ext_demand) modificabili.
type Data struct {
	RequestingUnitID   *string  `json:"requesting_unit_id,omitempty"`
	Driver             *string  `json:"driver,omitempty"` // strategic | regulatory | operational | efficiency | risk
	IsMandatory        *bool    `json:"is_mandatory,omitempty"`
	RegulatoryDeadline *string  `json:"regulatory_deadline,omitempty"` // AAAA-MM-GG
	DesiredDate        *string  `json:"desired_date,omitempty"`
	EstimateLowCents   *int64   `json:"estimate_low_cents,omitempty"`
	EstimateHighCents  *int64   `json:"estimate_high_cents,omitempty"`
	EstimateEffortDays *float64 `json:"estimate_effort_days,omitempty"`
	Currency           *string  `json:"currency,omitempty"`
	// BudgetPeriodID è il periodo di budget di competenza; "" lo toglie.
	BudgetPeriodID *string `json:"budget_period_id,omitempty"`
	// PeriodFrom e PeriodTo: stima di massima nel tempo, da quale a quale trimestre (2027-Q1); si danno
	// insieme, "" su entrambi la toglie (period.go).
	PeriodFrom *string `json:"period_from,omitempty"`
	PeriodTo   *string `json:"period_to,omitempty"`
	// Reason: perché cambiano i dati. Obbligatoria quando cambia l'obbligo normativo, e quando cambia
	// la stima di una richiesta già approvata (data_edit.go).
	// Driver, scadenza normativa e data desiderata "" si svuotano.
	Reason *string `json:"reason,omitempty"`
	// Clear: le stime da svuotare, per nome (estimate_low_cents, estimate_high_cents, estimate_effort_days).
	// Un numero assente resta invariato. Il PATCH aggiunge qui le stime ricevute come null.
	Clear []string `json:"clear,omitempty"`
}

// clearable: le stime che si possono svuotare, con il dato bloccabile, il nome e i fatti del processo che le usano.
var clearable = map[string]struct {
	lock, name string
	facts      []string
}{
	"estimate_low_cents":   {"estimate_min", "Stima minima", []string{"estimate_min"}},
	"estimate_high_cents":  {"estimate_max", "Stima massima", []string{"estimate_max", "amount"}},
	"estimate_effort_days": {"person_days", "Giornate stimate", []string{"person_days"}},
}

// Il PATCH traduce null in Clear solo per le stime soggette ai controlli del processo.
func ClearableEstimates() []string { return slices.Sorted(maps.Keys(clearable)) }

func (d Data) clears(name string) bool { return slices.Contains(d.Clear, name) }

// NewRequest è una nuova business request.
type NewRequest struct {
	Title           string `json:"title"`
	Description     string `json:"description"`
	SponsorID       string `json:"sponsor_id"`
	BusinessOwnerID string `json:"business_owner_id"`
	// I campi personalizzati e i loro tipi sono definiti dall’organizzazione.
	Fields map[string]any `json:"fields"`
	// UnitID: l'unità responsabile della richiesta. Chi modifica solo per incarico su unità la sceglie tra
	// quelle che RequestUnits gli dà; vuota, è quella che chiede.
	UnitID string `json:"unit_id"`
	Data
}

var drivers = map[string]bool{"strategic": true, "regulatory": true, "operational": true, "efficiency": true, "risk": true}

func (d Data) validateClear() error {
	for _, name := range d.Clear {
		if _, ok := clearable[name]; !ok {
			return engine.InvalidValue("clear", "si svuotano solo le stime (estimate_low_cents, estimate_high_cents, estimate_effort_days)")
		}
	}
	if (d.EstimateLowCents != nil && d.clears("estimate_low_cents")) || (d.EstimateHighCents != nil && d.clears("estimate_high_cents")) ||
		(d.EstimateEffortDays != nil && d.clears("estimate_effort_days")) {
		return engine.InvalidValue("clear", "lo stesso dato non si scrive e si svuota insieme")
	}
	return nil
}

func (d Data) validateRange(ctx context.Context, low, high *int64) error {
	if d.EstimateLowCents != nil || d.clears("estimate_low_cents") {
		low = d.EstimateLowCents
	}
	if d.EstimateHighCents != nil || d.clears("estimate_high_cents") {
		high = d.EstimateHighCents
	}
	if low != nil && high != nil && *high < *low {
		const code = "validation.demand.estimate_range"
		return engine.InvalidCode(code, "estimate_high_cents", "%s", i18n.Tc(ctx, code))
	}
	return nil
}

func (d Data) validate(ctx context.Context) error {
	if d.Driver != nil && *d.Driver != "" && !drivers[*d.Driver] {
		return engine.InvalidValue("driver", "valore non ammesso (strategic, regulatory, operational, efficiency, risk)")
	}
	for name, v := range map[string]*string{"regulatory_deadline": d.RegulatoryDeadline, "desired_date": d.DesiredDate} {
		if v != nil && *v != "" { // "" svuota la data
			if _, err := time.Parse(time.DateOnly, *v); err != nil {
				return engine.DateInvalid(name, "data non valida, formato AAAA-MM-GG")
			}
		}
	}
	if err := d.validatePeriod(); err != nil {
		return err
	}
	if err := d.validateClear(); err != nil {
		return err
	}
	if d.EstimateLowCents != nil && *d.EstimateLowCents < 0 {
		return engine.InvalidCode("validation.not_negative", "estimate_low_cents", "non può essere negativa")
	}
	if err := d.validateRange(ctx, nil, nil); err != nil {
		return err
	}
	if d.Currency != nil && (len(*d.Currency) != 3 || strings.ToUpper(*d.Currency) != *d.Currency) {
		return engine.InvalidCode("validation.demand.currency_code", "currency", "codice ISO 4217 di tre lettere maiuscole")
	}
	return nil
}

// Create apre una business request in bozza. Il richiedente è chi la crea; il demand
// manager e il PMO sono i gruppi omonimi del tenant.
func (s *Service) Create(ctx context.Context, tx pgx.Tx, actor engine.Actor, in NewRequest) (*engine.Element, error) {
	if err := checkCreate(ctx, tx, actor, in.UnitID); err != nil {
		return nil, err
	}
	if err := in.Data.validate(ctx); err != nil {
		return nil, err
	}
	// Una domanda sola basta: chi dice soltanto il reparto che chiede (portale, Discovery) o soltanto quello che ne
	// risponde li indica entrambi, finché la richiesta non passa a un altro.
	if in.UnitID == "" {
		unit, err := engine.OwnerUnit(ctx, tx, sqlval.Deref(in.RequestingUnitID))
		if err != nil {
			return nil, err
		}
		in.UnitID = unit
	} else if in.RequestingUnitID == nil {
		in.RequestingUnitID = &in.UnitID
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{
		SpaceKey: SpaceKey, TypeKey: TypeKey, Title: in.Title, BodyText: in.Description, Fields: in.Fields, UnitID: in.UnitID, DeferStart: true,
	})
	if err != nil {
		return nil, err
	}
	if err := requestsql.New(tx).CreateData(ctx, el.ID); err != nil {
		return nil, err
	}
	if err := s.writeData(ctx, tx, el.ID, in.Data); err != nil {
		return nil, err
	}
	if err := s.writePeriod(ctx, tx, actor, el, in.Data); err != nil {
		return nil, err
	}
	set := func(role, member, group string) error {
		if member == "" && group == "" {
			return nil
		}
		return engine.SetStakeholder(ctx, tx, actor, el.ID, role, member, group, false)
	}
	if err := set("requester", actor.MemberID, ""); err != nil {
		return nil, err
	}
	if err := approval.CheckSponsor(ctx, tx, actor, el, "sponsor_id", in.SponsorID); err != nil {
		return nil, err
	}
	if err := set("sponsor", in.SponsorID, ""); err != nil {
		return nil, err
	}
	if err := set("business_owner", in.BusinessOwnerID, ""); err != nil {
		return nil, err
	}
	// Gruppi di presa in carico, fase iniziale e regole: li decide il processo.
	return s.eng.StartProcess(ctx, tx, actor, el)
}

// UpdateData modifica i dati della domanda: chi può scrivere l'elemento (anche chi l'ha aperta, finché non è presa in
// carico, e chi ce l'ha affidata), oppure un ruolo che modifica la domanda (di partenza demand manager e PMO).
func (s *Service) UpdateData(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string, d Data) error {
	el, err := s.eng.Get(ctx, tx, actor, elementID)
	if err != nil {
		return err
	}
	if el.TypeKey != TypeKey {
		return engine.ErrNotFound
	}
	allowed := engine.WritesOn(actor, el.UnitID, el.SharedWrite)
	if !allowed {
		if allowed, err = s.eng.WriteBySpace(ctx, tx, actor, el); err != nil {
			return err
		}
	}
	if !allowed {
		if allowed, err = engine.HasRoleWith(ctx, tx, el.ID, actor.MemberID, engine.CapEditsDemand); err != nil {
			return err
		}
	}
	if !allowed { // chi può correggere un dato bloccato non ha bisogno di altro
		if allowed, err = s.OnlyCorrections(ctx, tx, actor, el.ID, d); err != nil {
			return err
		}
	}
	if !allowed {
		return engine.ErrForbidden
	}
	if err := d.validate(ctx); err != nil {
		return err
	}
	// Dati bloccati dopo la fase (data_changes.go): li corregge chi può, con il motivo.
	changes, err := changesOf(ctx, tx, el, d)
	if err != nil {
		return err
	}
	corrected, err := s.passLocks(ctx, tx, actor, el, changes)
	if err != nil {
		return err
	}
	if len(corrected) > 0 && (d.Reason == nil || strings.TrimSpace(*d.Reason) == "") {
		d.Reason = new(engine.ByAdminReasonOf(ctx)) // un motivo solo vale anche per obbligo e stima
	}
	chk, err := s.checkChange(ctx, tx, el.ID, &d)
	if err != nil {
		return err
	}
	// Una stima che il processo chiede per una fase già raggiunta si cambia, non si toglie (engine/clear.go).
	for _, name := range d.Clear {
		// Chi amministra ha già motivato la correzione dello stesso dato: non si scrive due volte.
		if c := clearable[name]; chk.had[name] && !(corrected[c.lock] && engine.ActsAsAdmin(actor)) {
			if err := s.eng.CheckClear(ctx, tx, actor, el, c.lock, c.name, c.facts...); err != nil {
				return err
			}
		}
	}
	if err := s.writeData(ctx, tx, el.ID, d); err != nil {
		return err
	}
	if err := s.writePeriod(ctx, tx, actor, el, d); err != nil {
		return err
	}
	if err := recordData(ctx, tx, actor, el, d, changes, corrected); err != nil {
		return err
	}
	if err := s.recordOver(ctx, tx, actor, el, chk, d); err != nil {
		return err
	}
	return nil
}

// recordData scrive la modifica nella storia e nel registro, con i valori di prima. I dati corretti hanno già
// la loro voce: se non è cambiato altro, non se ne aggiunge una seconda.
func recordData(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, d Data, changes []dataChange, corrected map[string]bool) error {
	rest := slices.DeleteFunc(changes, func(c dataChange) bool { return corrected[c.Key] })
	if len(corrected) > 0 && len(rest) == 0 && d.BudgetPeriodID == nil {
		return nil
	}
	h := dataHistory{Data: d, Changes: rest}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "field", "demand", h, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "demand.update", EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, h)
}

// clearList non è mai nil: un array SQL nullo renderebbe nullo anche «= any(...)».
func clearList(c []string) []string {
	if c == nil {
		return []string{}
	}
	return c
}

func (s *Service) writeData(ctx context.Context, tx pgx.Tx, elementID string, d Data) error {
	err := requestsql.New(tx).UpdateData(ctx, requestsql.UpdateDataParams{
		ElementID: elementID, RequestingUnitID: d.RequestingUnitID, Driver: d.Driver, IsMandatory: d.IsMandatory,
		RegulatoryDeadline: d.RegulatoryDeadline, DesiredDate: d.DesiredDate,
		EstimateLowCents: d.EstimateLowCents, EstimateHighCents: d.EstimateHighCents,
		EstimateEffortDays: d.EstimateEffortDays, Currency: d.Currency,
		BudgetPeriodID: d.BudgetPeriodID, ClearFields: clearList(d.Clear),
	})
	if err != nil && strings.Contains(err.Error(), "ext_demand_budget_period_fk") {
		return engine.NotFound("budget_period_id", "period", "periodo di budget inesistente")
	}
	if err != nil && strings.Contains(err.Error(), "foreign key") {
		return engine.InvalidCode("validation.org_unit_not_found", "requesting_unit_id", "unità organizzativa inesistente")
	}
	return err
}

// View sono i dati della domanda da mostrare nel dettaglio.
type View struct {
	RequestingUnitID   *string    `json:"requesting_unit_id"`
	RequestingUnit     *string    `json:"requesting_unit"`
	Driver             *string    `json:"driver"`
	IsMandatory        bool       `json:"is_mandatory"`
	RegulatoryDeadline *time.Time `json:"regulatory_deadline"`
	DesiredDate        *time.Time `json:"desired_date"`
	EstimateLowCents   *int64     `json:"estimate_low_cents"`
	EstimateHighCents  *int64     `json:"estimate_high_cents"`
	EstimateEffortDays *float64   `json:"estimate_effort_days"`
	Currency           string     `json:"currency"`
	Score              *float64   `json:"score"`
	BudgetPeriodID     *string    `json:"budget_period_id"`
	BudgetPeriod       *string    `json:"budget_period"`
	// PeriodFrom e PeriodTo: la stima di massima nel tempo, per trimestre (2027-Q1). PeriodFromPlan: gli impatti
	// hanno già le loro date, quindi il periodo lo calcola il piano e qui si legge soltanto (period.go).
	PeriodFrom     *string `json:"period_from"`
	PeriodTo       *string `json:"period_to"`
	PeriodFromPlan bool    `json:"period_from_plan,omitempty"`
	// Locks: i dati bloccati nella fase della richiesta, per chiave del dato (estimate_max, driver…), con il
	// motivo e la fase in cui riportarla (engine/fields_blocks.go).
	Locks map[string]engine.FieldLock `json:"locks"`
	// Needed: le stime che non si possono svuotare perché il processo le chiede per una fase già raggiunta,
	// per chiave del dato (estimate_min, estimate_max, person_days): si cambiano, non si tolgono (engine/clear.go).
	Needed map[string]engine.ClearNeed `json:"needed"`
}

// View legge i dati propri della richiesta (unità richiedente, stime in centesimi,
// punteggio, periodo di budget) con i blocchi di fase. Restituisce nil, senza errore,
// se l'elemento non ha dati di richiesta; per una bozza personale non ancora
// nel motore i blocchi restano vuoti.
func (s *Service) View(ctx context.Context, tx pgx.Tx, elementID string) (*View, error) {
	row, err := requestsql.New(tx).ViewData(ctx, elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v := &View{
		RequestingUnitID: row.RequestingUnitID, RequestingUnit: row.RequestingUnit, Driver: row.Driver,
		IsMandatory: row.IsMandatory, RegulatoryDeadline: row.RegulatoryDeadline, DesiredDate: row.DesiredDate,
		EstimateLowCents: row.EstimateLowCents, EstimateHighCents: row.EstimateHighCents,
		EstimateEffortDays: row.EstimateEffortDays, Currency: row.Currency, Score: row.Score,
		BudgetPeriodID: row.BudgetPeriodID, BudgetPeriod: row.BudgetPeriod,
		Locks: map[string]engine.FieldLock{}, Needed: map[string]engine.ClearNeed{},
	}
	el, err := s.eng.Get(ctx, tx, engine.SystemReader, elementID)
	if errors.Is(err, engine.ErrNotFound) {
		return v, nil // bozza personale: nessun blocco
	}
	if err != nil {
		return nil, err
	}
	v.PeriodFrom, v.PeriodTo = periodOf(el)
	if v.PeriodFromPlan, err = plannedByImpacts(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	all, err := s.eng.ElementLocks(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	for k, l := range all {
		if !l.Field && !l.Requester {
			v.Locks[k] = l
		}
	}
	for name, c := range clearable {
		if (name == "estimate_low_cents" && v.EstimateLowCents == nil) || (name == "estimate_high_cents" && v.EstimateHighCents == nil) ||
			(name == "estimate_effort_days" && v.EstimateEffortDays == nil) {
			continue
		}
		n, err := s.eng.ClearNeedOf(ctx, tx, el, c.lock, c.name, c.facts...)
		if err != nil {
			return nil, err
		}
		if n != nil {
			v.Needed[c.lock] = *n
		}
	}
	return v, nil
}

// OrgUnit è un'unità organizzativa dell'albero gestionale (società, divisione, reparto, programma); i team non compaiono qui.
type OrgUnit struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Kind     string  `json:"kind"`
	Code     *string `json:"code"`
	ParentID *string `json:"parent_id"`
}

// CreateOrgUnit crea un'unità dell'albero gestionale; solo chi amministra l'organizzazione
// (tenant.admin). Il tipo manca = reparto; i tipi ammessi sono società, divisione, reparto
// e programma. Scrive il registro d'audit.
func CreateOrgUnit(ctx context.Context, tx pgx.Tx, actor engine.Actor, u OrgUnit) (OrgUnit, error) {
	if !actor.Has("tenant.admin") {
		return u, engine.ErrForbidden
	}
	u.Name = strings.TrimSpace(u.Name)
	if u.Name == "" {
		return u, engine.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	if u.Kind == "" {
		u.Kind = "department"
	}
	switch u.Kind {
	case "company", "division", "department", "program":
	default:
		return u, engine.InvalidValue("kind", "tipo non ammesso")
	}
	u.ID = db.NewID()
	if err := requestsql.New(tx).CreateOrgUnit(ctx, requestsql.CreateOrgUnitParams(u)); err != nil {
		return u, err
	}
	return u, audit.Append(ctx, tx, audit.Event{Action: "org_unit.create", EntityType: "org_unit", EntityID: u.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// SearchOrgUnits: come ListOrgUnits, con ricerca nel nome o nel codice (q già resa letterale per
// ilike), massimo di righe (0 = tutte) e restrizione a certi identificativi.
func SearchOrgUnits(ctx context.Context, tx pgx.Tx, q string, limit int, ids []string) ([]OrgUnit, error) {
	if ids == nil {
		ids = []string{} // NULL escluderebbe ogni riga
	}
	rows, err := requestsql.New(tx).SearchOrgUnits(ctx, requestsql.SearchOrgUnitsParams{
		Search: q, Ids: ids, MaxRows: int64(limit),
	})
	if err != nil {
		return nil, err
	}
	units := make([]OrgUnit, len(rows))
	for i, row := range rows {
		units[i] = OrgUnit(row)
	}
	return units, nil
}

// driverValues sono i nomi dei driver, per i valori suggeriti nell'editor dei processi.
func driverValues() []string {
	out := make([]string, 0, len(driverNames))
	for _, k := range []string{"strategic", "regulatory", "operational", "efficiency", "risk"} {
		if n, ok := driverNames[k]; ok {
			out = append(out, n)
		}
	}
	return out
}
