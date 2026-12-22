package finance

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Stanziamenti a cascata: periodi, nodi dell'albero, registro dei movimenti
// immutabile e numeri di ogni nodo. L'importo di un nodo non si scrive mai: è la somma dei
// suoi movimenti. La regola «la somma dei figli non supera il padre» è applicata qui, con il
// periodo bloccato (serializzazione per albero), e ripetuta dal database come rete di
// sicurezza (trigger a fine transazione).

// Tipi di movimento.
const (
	MoveInitial  = "initial"  // plafond della radice
	MoveAllocate = "allocate" // ripartizione a un figlio
	MoveTransfer = "transfer" // trasferimento tra nodi
	MoveReturn   = "return"   // restituzione al padre
	MoveCarry    = "carry"    // riporto al periodo successivo
	MoveLapse    = "lapse"    // decadenza
	MoveAdjust   = "adjust"   // rettifica
)

// ---------------------------------------------------------------------
// Impostazioni del tenant
// ---------------------------------------------------------------------

type BudgetSettings struct {
	PeriodGranularity      string `json:"period_granularity"` // year | semester | quarter | month
	EndPolicy              string `json:"end_policy"`         // return | carry | lapse
	TransferThresholdCents *int64 `json:"transfer_threshold_cents"`
	TransferBodyKind       string `json:"transfer_body_kind"`
	FreeAllocation         bool   `json:"free_allocation"`
	WarnDays               int    `json:"warn_days"`
	// ApprovalMode: «together» = chi approva il budget approva anche la richiesta, una volta sola;
	// «separate» = due approvazioni distinte (chain.go).
	ApprovalMode string `json:"approval_mode"`
}

func GetBudgetSettings(ctx context.Context, tx pgx.Tx) (BudgetSettings, error) {
	st := BudgetSettings{PeriodGranularity: "year", EndPolicy: "return", TransferBodyKind: "investment_committee", FreeAllocation: true, WarnDays: 30, ApprovalMode: ApprovalTogether}
	row, err := allocsql.New(tx).BudgetSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.PeriodGranularity, st.EndPolicy, st.TransferThresholdCents, st.TransferBodyKind = row.PeriodGranularity, row.EndPolicy, row.TransferThresholdCents, row.TransferBodyKind
	st.FreeAllocation, st.WarnDays, st.ApprovalMode = row.FreeAllocation, int(row.WarnDays), row.ApprovalMode
	return st, nil
}

type BudgetSettingsInput struct {
	PeriodGranularity      *string `json:"period_granularity"`
	EndPolicy              *string `json:"end_policy"`
	TransferThresholdCents *int64  `json:"transfer_threshold_cents"`
	ClearThreshold         bool    `json:"clear_threshold"`
	TransferBodyKind       *string `json:"transfer_body_kind"`
	FreeAllocation         *bool   `json:"free_allocation"`
	WarnDays               *int    `json:"warn_days"`
	ApprovalMode           *string `json:"approval_mode"`
}

var (
	granularities = map[string]bool{"year": true, "semester": true, "quarter": true, "month": true}
	endPolicies   = map[string]bool{"return": true, "carry": true, "lapse": true}
	bodyKinds     = map[string]bool{"investment_committee": true, "steering": true, "architecture_board": true, "cab": true, "other": true}
)

func (s *Service) UpdateBudgetSettings(ctx context.Context, tx pgx.Tx, a engine.Actor, in BudgetSettingsInput) (BudgetSettings, error) {
	if err := requireWrite(a); err != nil {
		return BudgetSettings{}, err
	}
	st, err := GetBudgetSettings(ctx, tx)
	if err != nil {
		return st, err
	}
	if in.PeriodGranularity != nil {
		if !granularities[*in.PeriodGranularity] {
			return st, engine.InvalidValue("period_granularity", "valore non ammesso (year, semester, quarter, month)")
		}
		st.PeriodGranularity = *in.PeriodGranularity
	}
	if in.EndPolicy != nil {
		if !endPolicies[*in.EndPolicy] {
			return st, engine.InvalidValue("end_policy", "valore non ammesso (return, carry, lapse)")
		}
		st.EndPolicy = *in.EndPolicy
	}
	if in.TransferThresholdCents != nil {
		if *in.TransferThresholdCents <= 0 {
			return st, engine.InvalidCode("validation.finance.threshold_not_positive", "transfer_threshold_cents", "la soglia deve essere positiva (per toglierla: clear_threshold)")
		}
		st.TransferThresholdCents = in.TransferThresholdCents
	}
	if in.ClearThreshold {
		st.TransferThresholdCents = nil
	}
	if in.TransferBodyKind != nil {
		if !bodyKinds[*in.TransferBodyKind] {
			return st, engine.InvalidValue("transfer_body_kind", "tipo di organo non ammesso")
		}
		st.TransferBodyKind = *in.TransferBodyKind
	}
	if in.FreeAllocation != nil {
		st.FreeAllocation = *in.FreeAllocation
	}
	if in.WarnDays != nil {
		if *in.WarnDays < 0 || *in.WarnDays > 365 {
			return st, engine.OutOfRange("warn_days", 0, 365, "da 0 a 365 giorni")
		}
		st.WarnDays = *in.WarnDays
	}
	if in.ApprovalMode != nil {
		if *in.ApprovalMode != ApprovalTogether && *in.ApprovalMode != ApprovalSeparate {
			return st, engine.InvalidValue("approval_mode", "valore non ammesso (together, separate)")
		}
		st.ApprovalMode = *in.ApprovalMode
	}
	if err := allocsql.New(tx).SaveBudgetSettings(ctx, allocsql.SaveBudgetSettingsParams{PeriodGranularity: st.PeriodGranularity, EndPolicy: st.EndPolicy,
		TransferThresholdCents: st.TransferThresholdCents, TransferBodyKind: st.TransferBodyKind, FreeAllocation: st.FreeAllocation,
		WarnDays: int32(st.WarnDays), ApprovalMode: st.ApprovalMode, UpdatedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return st, err
	}
	return st, allocAudit(ctx, tx, a, "budget.settings", "finance_settings", "", st)
}

// ---------------------------------------------------------------------
// Periodi
// ---------------------------------------------------------------------

type Period struct {
	ID           string     `json:"id"`
	FiscalYearID string     `json:"fiscal_year_id"`
	FiscalYear   string     `json:"fiscal_year"`
	Name         string     `json:"name"`
	Ordinal      int        `json:"ordinal"`
	Start        string     `json:"start_date"`
	End          string     `json:"end_date"`
	Status       string     `json:"status"` // planning | open | closing | closed
	ClosedAt     *time.Time `json:"closed_at"`
	DaysToClose  *int       `json:"days_to_close"` // null se il periodo è chiuso o già finito
	RootID       *string    `json:"root_id"`       // visibile solo alla finanza
	start, end   time.Time
}

// periodOf completa un periodo letto dal database con i campi derivati dalla data di oggi.
func periodOf(r allocsql.PeriodByIDRow, today time.Time) Period {
	p := Period{ID: r.ID, FiscalYearID: r.FiscalYearID, FiscalYear: r.FiscalYear, Name: r.Name, Ordinal: int(r.Ordinal), Status: r.Status,
		ClosedAt: r.ClosedAt, RootID: r.RootID, start: r.StartDate, end: r.EndDate}
	p.Start, p.End = p.start.Format(time.DateOnly), p.end.Format(time.DateOnly)
	if p.Status != "closed" && !p.end.Before(today) {
		d := int(p.end.Sub(today).Hours() / 24)
		p.DaysToClose = &d
	}
	return p
}

func today() time.Time {
	n := time.Now().UTC()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// Periods elenca i periodi di un esercizio (o di tutti), in ordine di data.
func (s *Service) Periods(ctx context.Context, tx pgx.Tx, fyID string) ([]Period, error) {
	rows, err := allocsql.New(tx).ListPeriods(ctx, fyID)
	if err != nil {
		return nil, err
	}
	out := make([]Period, 0, len(rows))
	for _, r := range rows {
		out = append(out, periodOf(allocsql.PeriodByIDRow(r), today()))
	}
	return out, nil
}

func (s *Service) period(ctx context.Context, tx pgx.Tx, id string) (*Period, error) {
	row, err := allocsql.New(tx).PeriodByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p := periodOf(row, today())
	return &p, nil
}

var monthNames = []string{"gen", "feb", "mar", "apr", "mag", "giu", "lug", "ago", "set", "ott", "nov", "dic"}

// splitFiscalYear divide l'esercizio nei periodi della granularità: l'ultimo termina con
// l'esercizio anche se è più corto.
func splitFiscalYear(name string, start, end time.Time, granShort string) []Period {
	step := map[string]int{"year": 0, "semester": 6, "quarter": 3, "month": 1}[granShort]
	var out []Period
	if step == 0 {
		return []Period{{Name: name, Ordinal: 1, start: start, end: end}}
	}
	label := map[string]string{"semester": "S", "quarter": "Q"}[granShort]
	from := start
	for i := 1; !from.After(end); i++ {
		to := from.AddDate(0, step, 0).AddDate(0, 0, -1)
		if to.After(end) {
			to = end
		}
		n := fmt.Sprintf("%s%d %s", label, i, name)
		if granShort == "month" {
			n = fmt.Sprintf("%s %d", monthNames[from.Month()-1], from.Year())
		}
		out = append(out, Period{Name: n, Ordinal: i, start: from, end: to})
		from = to.AddDate(0, 0, 1)
	}
	return out
}

// EnsurePeriods genera i periodi di un esercizio con la granularità indicata (quella del
// tenant se vuota). Se l'esercizio ha già periodi con la stessa suddivisione non fa nulla;
// se la suddivisione cambia li rigenera solo quando nessuno ha stanziamenti.
func (s *Service) EnsurePeriods(ctx context.Context, tx pgx.Tx, a engine.Actor, fyID, granShort string) ([]Period, error) {
	if err := requireWrite(a); err != nil {
		return nil, err
	}
	return s.ensurePeriods(ctx, tx, a, fyID, granShort)
}

func (s *Service) ensurePeriods(ctx context.Context, tx pgx.Tx, a engine.Actor, fyID, granShort string) ([]Period, error) {
	if granShort == "" {
		st, err := GetBudgetSettings(ctx, tx)
		if err != nil {
			return nil, err
		}
		granShort = st.PeriodGranularity
	}
	if !granularities[granShort] {
		return nil, engine.InvalidValue("granularity", "valore non ammesso (year, semester, quarter, month)")
	}
	q := allocsql.New(tx)
	fy, err := q.LockFiscalYear(ctx, fyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("fiscal_year_id", "fiscal_year", "esercizio inesistente")
	}
	if err != nil {
		return nil, err
	}
	name, start, end, status := fy.Name, fy.StartDate, fy.EndDate, fy.Status
	want := splitFiscalYear(name, start, end, granShort)
	have, err := s.Periods(ctx, tx, fyID)
	if err != nil {
		return nil, err
	}
	same := len(have) == len(want)
	for i := 0; same && i < len(have); i++ {
		same = have[i].start.Equal(want[i].start) && have[i].end.Equal(want[i].end)
	}
	if same {
		return have, nil
	}
	if len(have) > 0 {
		if err := clearPeriodsForRegeneration(ctx, q, fyID); err != nil {
			return nil, err
		}
	}
	if err := addFiscalYearPeriods(ctx, q, fyID, status, want); err != nil {
		return nil, err
	}
	if err := allocAudit(ctx, tx, a, "budget.periods", "fiscal_year", fyID, periodsAudit{Granularity: granShort, Periods: len(want)}); err != nil {
		return nil, err
	}
	return s.Periods(ctx, tx, fyID)
}

// clearPeriodsForRegeneration cancella i periodi esistenti solo se nessuno ha stanziamenti né
// movimenti di plafond, altrimenti la suddivisione non si può cambiare.
func clearPeriodsForRegeneration(ctx context.Context, q *allocsql.Queries, fyID string) error {
	used, err := q.FiscalYearHasAllocations(ctx, fyID)
	if err != nil {
		return err
	}
	if used {
		return engine.InvalidCode("validation.finance.granularity_has_allocations", "granularity", "l'esercizio ha già stanziamenti: la suddivisione in periodi non si cambia")
	}
	hasRootMoves, err := q.FiscalYearHasMovements(ctx, fyID)
	if err != nil {
		return err
	}
	if hasRootMoves {
		return engine.InvalidCode("validation.finance.granularity_ceiling_set", "granularity", "il plafond è già stato registrato: la suddivisione in periodi non si cambia")
	}
	if err := q.DeleteFiscalYearAllocations(ctx, fyID); err != nil {
		return err
	}
	return q.DeleteFiscalYearPeriods(ctx, fyID)
}

// addFiscalYearPeriods inserisce i periodi calcolati con lo stato che dipende da quello dell'esercizio e dalla data di oggi.
func addFiscalYearPeriods(ctx context.Context, q *allocsql.Queries, fyID, status string, want []Period) error {
	now := today()
	for _, p := range want {
		st := "planning"
		switch {
		case status == "closed":
			st = "closed"
		case status == "open" && !p.start.After(now):
			st = "open"
		}
		if err := q.AddBudgetPeriod(ctx, allocsql.AddBudgetPeriodParams{ID: db.NewID(), FiscalYearID: fyID, Name: p.Name, Ordinal: int32(p.Ordinal),
			StartDate: p.start, EndDate: p.end, Status: st}); err != nil {
			return err
		}
	}
	return nil
}

// OpenPeriod apre un periodo in pianificazione.
func (s *Service) OpenPeriod(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (*Period, error) {
	if err := requireWrite(a); err != nil {
		return nil, err
	}
	p, err := s.lockPeriod(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if p.Status != "planning" {
		return nil, engine.InvalidCode("validation.finance.period_not_planning", "status", "il periodo non è in pianificazione")
	}
	if err := allocsql.New(tx).OpenBudgetPeriod(ctx, id); err != nil {
		return nil, err
	}
	if err := allocAudit(ctx, tx, a, "budget.period.open", "budget_period", id, nil); err != nil {
		return nil, err
	}
	return s.period(ctx, tx, id)
}

// lockPeriod blocca il periodo (serializza chi scrive sullo stesso albero) e lo restituisce.
func (s *Service) lockPeriod(ctx context.Context, tx pgx.Tx, id string) (*Period, error) {
	if _, err := allocsql.New(tx).LockBudgetPeriod(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	return s.period(ctx, tx, id)
}

// ---------------------------------------------------------------------
// Nodi e numeri
// ---------------------------------------------------------------------

// Numbers sono i numeri di un nodo, calcolati sempre dalla stessa funzione (computeNumbers).
//
//   - stanziato: somma dei movimenti del nodo;
//   - ripartito: somma dello stanziato dei figli; riserva = stanziato - ripartito;
//   - impegnato: per un elemento, il maggiore tra budget approvato collegato, ordini aperti e speso;
//     per un'unità, la somma dei figli;
//   - speso: consuntivo da cost_rollups nei mesi del periodo (elemento e suoi figli); per
//     un'unità, la somma dei figli;
//   - residuo: stanziato - impegnato (negativo = sforamento);
//   - forecast a fine periodo: la previsione pubblicata, altrimenti lo speso proiettato
//     linearmente sul periodo, mai sotto l'impegnato; per un'unità, la somma dei figli.
type Numbers struct {
	AllocatedCents   int64 `json:"allocated_cents"`
	DistributedCents int64 `json:"distributed_cents"`
	ReserveCents     int64 `json:"reserve_cents"`
	CommittedCents   int64 `json:"committed_cents"`
	OrdersCents      int64 `json:"orders_cents"`
	SpentCents       int64 `json:"spent_cents"`
	ResidualCents    int64 `json:"residual_cents"`
	ForecastCents    int64 `json:"forecast_cents"`
	// PendingCents: budget inviati e non ancora decisi sul nodo (e sotto di lui), non ancora impegnati.
	PendingCents int64 `json:"pending_cents"`
	// own: impegnato proprio del nodo (budget collegati, ordini, speso), senza i figli
	ownBudget, ownOrders, ownSpent, ownForecast, ownPending int64
}

type Node struct {
	ID              string  `json:"id"`
	PeriodID        string  `json:"period_id"`
	ParentID        *string `json:"parent_id"`
	Kind            string  `json:"kind"` // root | unit | element
	OrgUnitID       *string `json:"org_unit_id"`
	ElementID       *string `json:"element_id"`
	Label           string  `json:"label"`
	UnitCode        *string `json:"unit_code"`
	ManagerName     *string `json:"manager_name"`
	Nature          *string `json:"nature"`
	FundingSourceID *string `json:"funding_source_id"`
	CostCategoryID  *string `json:"cost_category_id"`
	EndPolicy       *string `json:"end_policy"`
	Note            string  `json:"note"`
	Archived        bool    `json:"archived"`
	Depth           int     `json:"depth"`
	Children        int     `json:"children"`
	// Restricted: il nodo è di una richiesta riservata che chi guarda non vede: restano gli importi.
	Restricted bool `json:"restricted,omitempty"`
	Numbers
	// CanAllocate: l'attore può ripartire a un figlio; CanEdit: può cambiare l'importo del nodo.
	CanAllocate bool `json:"can_allocate"`
	CanEdit     bool `json:"can_edit"`
	// Budgets: budget di progetto che attingono dal nodo (solo per i nodi di un elemento).
	Budgets []NodeBudget `json:"budgets,omitempty"`
}

type NodeBudget struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Version    int    `json:"version"`
	Status     string `json:"status"`
	TotalCents int64  `json:"total_cents"`
	// ElementKey e ElementTitle: l'elemento del budget, per il link; CommittedCents: ciò che il budget impegna sul nodo
	// (il totale se è approvato e non è una previsione, altrimenti zero).
	ElementKey     string `json:"element_key"`
	ElementTitle   string `json:"element_title"`
	CommittedCents int64  `json:"committed_cents"`
	// Restricted: il budget è di una richiesta riservata che chi guarda non vede.
	Restricted bool `json:"restricted,omitempty"`
}

// loadNodes legge i nodi di un periodo visibili all'attore (la RLS filtra), con lo stanziato.
func (s *Service) loadNodes(ctx context.Context, tx pgx.Tx, periodID string) ([]*Node, error) {
	rows, err := allocsql.New(tx).LoadNodes(ctx, allocsql.LoadNodesParams{PeriodID: periodID, HiddenLabel: engine.ConfLabel(ctx)})
	if err != nil {
		return nil, err
	}
	out := make([]*Node, 0, len(rows))
	for _, r := range rows {
		n := &Node{ID: r.ID, PeriodID: r.PeriodID, ParentID: r.ParentID, Kind: r.Kind, OrgUnitID: r.OrgUnitID, ElementID: r.ElementID, Label: r.Label,
			Restricted: r.Restricted, UnitCode: r.UnitCode, ManagerName: r.ManagerName, Nature: r.Nature, FundingSourceID: r.FundingSourceID,
			CostCategoryID: r.CostCategoryID, EndPolicy: r.EndPolicy, Note: r.Note, Archived: r.Archived}
		n.AllocatedCents = r.AllocatedCents
		if n.Label == "" && n.Kind == "root" {
			n.Label = "Plafond"
		}
		out = append(out, n)
	}
	return out, nil
}

// forest ordina i nodi in visita (padre prima dei figli, figli per etichetta) e ne imposta
// profondità e numero di figli. I nodi il cui padre non è visibile sono radici della vista.
func forest(nodes []*Node) (ordered []*Node, children map[string][]*Node) {
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	children = map[string][]*Node{}
	var roots []*Node
	for _, n := range nodes {
		if n.ParentID != nil && byID[*n.ParentID] != nil {
			children[*n.ParentID] = append(children[*n.ParentID], n)
		} else {
			roots = append(roots, n)
		}
	}
	less := func(l []*Node) {
		sort.SliceStable(l, func(i, j int) bool {
			if l[i].Kind != l[j].Kind {
				return l[i].Kind == "unit" // le unità prima degli elementi
			}
			return strings.ToLower(l[i].Label) < strings.ToLower(l[j].Label)
		})
	}
	less(roots)
	var walk func(n *Node, d int)
	walk = func(n *Node, d int) {
		n.Depth = d
		ordered = append(ordered, n)
		kids := children[n.ID]
		less(kids)
		n.Children = len(kids)
		for _, c := range kids {
			walk(c, d+1)
		}
	}
	for _, r := range roots {
		walk(r, 0)
	}
	return ordered, children
}

// computeNumbers è l'unica funzione che calcola i numeri dei nodi di un periodo:
// la usano l'albero, l'anteprima della chiusura, i controlli di impegno e
// gli avvisi. I nodi devono arrivare da loadNodes.
func (s *Service) computeNumbers(ctx context.Context, tx pgx.Tx, p *Period, nodes []*Node) (map[string][]*Node, error) {
	ordered, children := forest(nodes)
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	q := allocsql.New(tx)
	// Budget di progetto collegati: approvati correnti e previsioni, nei mesi del periodo.
	linked, err := q.NodeLinkedBudgets(ctx, allocsql.NodeLinkedBudgetsParams{PeriodID: p.ID, PeriodStart: p.start, PeriodEnd: p.end})
	if err != nil {
		return nil, err
	}
	for _, r := range linked {
		if n := byID[sqlval.Deref(r.AllocationID)]; n != nil {
			n.ownBudget, n.ownForecast = r.ApprovedCents, r.ForecastCents
		}
	}
	// Budget inviati e non ancora decisi: il dato «in approvazione» del nodo.
	pending, err := q.NodePendingBudgets(ctx, allocsql.NodePendingBudgetsParams{PeriodID: p.ID, PeriodStart: p.start, PeriodEnd: p.end})
	if err != nil {
		return nil, err
	}
	for _, r := range pending {
		if n := byID[sqlval.Deref(r.AllocationID)]; n != nil {
			n.ownPending = r.PendingCents
		}
	}
	// Consuntivo e ordini: aggregati per mese, mai le singole voci.
	spent, err := q.NodeSpent(ctx, allocsql.NodeSpentParams{PeriodID: p.ID, PeriodStart: p.start, PeriodEnd: p.end})
	if err != nil {
		return nil, err
	}
	for _, r := range spent {
		if n := byID[r.ID]; n != nil {
			n.ownSpent, n.ownOrders = r.SpentCents, r.OrdersCents
		}
	}
	now := today()
	total := p.end.Sub(p.start).Hours()/24 + 1
	elapsed := now.Sub(p.start).Hours()/24 + 1
	var calc func(n *Node)
	calc = func(n *Node) {
		var kidsAlloc, kidsCommitted, kidsSpent, kidsForecast, kidsOrders, kidsPending int64
		for _, c := range children[n.ID] {
			calc(c)
			kidsPending += c.PendingCents
			kidsAlloc += c.AllocatedCents
			kidsCommitted += c.CommittedCents
			kidsSpent += c.SpentCents
			kidsForecast += c.ForecastCents
			kidsOrders += c.OrdersCents
		}
		n.PendingCents = n.ownPending + kidsPending
		n.DistributedCents = kidsAlloc
		n.ReserveCents = n.AllocatedCents - kidsAlloc
		if n.Kind == "element" {
			n.SpentCents, n.OrdersCents = n.ownSpent, n.ownOrders
			n.CommittedCents = max(n.ownBudget, n.ownOrders, n.ownSpent)
			proj := n.ownSpent
			if elapsed >= 1 && elapsed < total {
				proj = int64(float64(n.ownSpent) * total / elapsed)
			}
			fc := proj
			if n.ownForecast > 0 {
				fc = n.ownForecast
			}
			n.ForecastCents = max(fc, n.CommittedCents)
		} else {
			n.SpentCents, n.OrdersCents, n.CommittedCents, n.ForecastCents = kidsSpent, kidsOrders, kidsCommitted+n.ownBudget, kidsForecast+max(n.ownForecast, n.ownBudget)
		}
		n.ResidualCents = n.AllocatedCents - n.CommittedCents
	}
	for _, n := range ordered {
		if n.ParentID == nil || byID[*n.ParentID] == nil {
			calc(n)
		}
	}
	return children, nil
}

// permissions: le unità che l'attore gestisce (responsabile) e se la ripartizione libera è attiva.
type actorScope struct {
	finance bool
	free    bool
	managed map[string]bool
}

func (s *Service) scope(ctx context.Context, tx pgx.Tx, a engine.Actor) (*actorScope, error) {
	st, err := GetBudgetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	sc := &actorScope{finance: a.Has("finance.write"), free: st.FreeAllocation, managed: map[string]bool{}}
	if a.MemberID == "" {
		return sc, nil
	}
	ids, err := allocsql.New(tx).ManagedOrgUnits(ctx, a.MemberID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		sc.managed[id] = true
	}
	return sc, nil
}

// canAllocateUnder: l'attore può creare o cambiare i figli del nodo n.
func (sc *actorScope) canAllocateUnder(n *Node) bool {
	if sc.finance {
		return true
	}
	return sc.free && n.Kind == "unit" && n.OrgUnitID != nil && sc.managed[*n.OrgUnitID]
}

// Tree restituisce i nodi del periodo visibili all'attore, in ordine di visita, con i numeri
// e i permessi di scrittura.
func (s *Service) Tree(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string) ([]*Node, error) {
	p, err := s.period(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	nodes, err := s.loadNodes(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	if _, err := s.computeNumbers(ctx, tx, p, nodes); err != nil {
		return nil, err
	}
	ordered, _ := forest(nodes)
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	markNodePermissions(p, sc, ordered, byID)
	// Budget collegati ai nodi di un elemento.
	if err := s.attachBudgets(ctx, tx, p, ordered); err != nil {
		return nil, err
	}
	// I budget approvati senza area non stanno in nessun nodo ma pesano sul plafond: la radice li conta come impegnati,
	// così residuo dell'albero e residuo di «Finanza» sono lo stesso numero per chiunque veda l'albero (è un aggregato).
	{
		if un, err := s.unassignedInPeriod(ctx, tx, p.FiscalYearID, p.start, p.end); err != nil {
			return nil, err
		} else if un != 0 {
			for _, n := range ordered {
				if n.Kind == "root" {
					n.CommittedCents += un
					n.ForecastCents += un
					n.ResidualCents -= un
				}
			}
		}
	}
	for _, n := range ordered {
		if n.Restricted {
			n.ElementID = nil // di chi è il nodo non si dice
		}
	}
	if ordered == nil {
		ordered = []*Node{}
	}
	return ordered, nil
}

// markNodePermissions segna su ogni nodo se l'attore può ripartire sotto di esso e modificarlo; in un periodo non scrivibile non segna nulla.
func markNodePermissions(p *Period, sc *actorScope, ordered []*Node, byID map[string]*Node) {
	writable := p.Status == "planning" || p.Status == "open" || (p.Status == "closing" && sc.finance)
	for _, n := range ordered {
		if !writable {
			continue
		}
		n.CanAllocate = n.Kind != "element" && sc.canAllocateUnder(n)
		if n.Kind == "root" {
			n.CanEdit = sc.finance
		} else if n.ParentID != nil && byID[*n.ParentID] != nil {
			n.CanEdit = sc.canAllocateUnder(byID[*n.ParentID])
		} else {
			n.CanEdit = sc.finance
		}
	}
}

func (s *Service) attachBudgets(ctx context.Context, tx pgx.Tx, p *Period, nodes []*Node) error {
	rows, err := allocsql.New(tx).NodeBudgets(ctx, allocsql.NodeBudgetsParams{PeriodID: p.ID, PeriodStart: p.start, PeriodEnd: p.end})
	if err != nil {
		return err
	}
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	for _, r := range rows {
		nb := NodeBudget{ID: r.ID, Kind: r.Kind, Version: int(r.Version), Status: r.Status, TotalCents: r.TotalCents, ElementKey: r.ElementKey,
			ElementTitle: r.ElementTitle, Restricted: r.Restricted}
		if nb.Status == "approved" && nb.Kind != "forecast" {
			nb.CommittedCents = nb.TotalCents
		}
		if n := byID[sqlval.Deref(r.AllocationID)]; n != nil {
			n.Budgets = append(n.Budgets, nb)
		}
	}
	return nil
}

func (s *Service) node(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (*Node, error) {
	periodID, err := allocsql.New(tx).AllocationPeriodID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	tree, err := s.Tree(ctx, tx, a, periodID)
	if err != nil {
		return nil, err
	}
	for _, n := range tree {
		if n.ID == id {
			return n, nil
		}
	}
	return nil, engine.ErrNotFound
}

// Node restituisce un nodo con i suoi numeri.
func (s *Service) Node(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (*Node, error) {
	return s.node(ctx, tx, a, id)
}

// ---------------------------------------------------------------------
// Movimenti
// ---------------------------------------------------------------------

type Movement struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	AmountCents  int64     `json:"amount_cents"`
	CounterpartI *string   `json:"counterpart_id"`
	Counterpart  *string   `json:"counterpart"`
	BatchID      string    `json:"batch_id"`
	ClosureID    *string   `json:"closure_id"`
	TransferID   *string   `json:"transfer_id"`
	ApprovalID   *string   `json:"approval_request_id"`
	Reason       string    `json:"reason"`
	By           *string   `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
	// BalanceCents: stanziato del nodo dopo il movimento.
	BalanceCents int64 `json:"balance_cents"`
}

// Movements è la storia di un nodo, dal più vecchio, con il saldo progressivo.
func (s *Service) Movements(ctx context.Context, tx pgx.Tx, id string) ([]Movement, error) {
	q := allocsql.New(tx)
	ok, err := q.AllocationExists(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrNotFound
	}
	rows, err := q.MovementList(ctx, allocsql.MovementListParams{AllocationID: id, HiddenLabel: engine.ConfLabel(ctx)})
	if err != nil {
		return nil, err
	}
	out := make([]Movement, 0, len(rows))
	for _, r := range rows {
		out = append(out, Movement{ID: r.ID, Kind: r.Kind, AmountCents: r.AmountCents, CounterpartI: r.CounterpartID, Counterpart: r.Counterpart,
			BatchID: r.BatchID, ClosureID: r.ClosureID, TransferID: r.TransferID, ApprovalID: r.ApprovalRequestID, Reason: r.Reason,
			By: r.CreatedBy, CreatedAt: r.CreatedAt, BalanceCents: r.BalanceCents})
	}
	return out, nil
}

type move struct {
	alloc, counterpart, closure, transfer, approval string
	kind                                            string
	amount                                          int64
	batch, reason                                   string
}

func (s *Service) addMove(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string, m move) error {
	if m.amount == 0 {
		return nil
	}
	return allocsql.New(tx).AddMovement(ctx, allocsql.AddMovementParams{ID: db.NewID(), PeriodID: periodID, AllocationID: m.alloc, Kind: m.kind,
		AmountCents: m.amount, CounterpartID: sqlval.OptionalString(m.counterpart), BatchID: m.batch, ClosureID: sqlval.OptionalString(m.closure),
		TransferID: sqlval.OptionalString(m.transfer), ApprovalRequestID: sqlval.OptionalString(m.approval), Reason: strings.TrimSpace(m.reason),
		CreatedBy: sqlval.OptionalString(a.MemberID)})
}

// verify controlla la regola dell'albero sui nodi toccati: importo non negativo, figli entro
// il nodo, nodo entro il padre. Gira dopo le scritture, con il periodo bloccato.
func (s *Service) verify(ctx context.Context, tx pgx.Tx, ids ...string) error {
	// Il controllo guarda l'intero albero, anche i nodi che chi scrive non vede (il padre del
	// suo nodo, per esempio): è un controllo di integrità, non una lettura per l'utente.
	return withFinance(ctx, tx, func() error { return s.verifyAll(ctx, tx, ids...) })
}

func (s *Service) verifyAll(ctx context.Context, tx pgx.Tx, ids ...string) error {
	// I parametri dei messaggi tradotti restano mappe: ogni messaggio ha chiavi sue.
	seen := map[string]bool{}
	q := allocsql.New(tx)
	hidden := engine.ConfLabel(ctx)
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		node, err := q.VerifyNode(ctx, allocsql.VerifyNodeParams{ID: id, HiddenLabel: hidden})
		if err != nil {
			return err
		}
		label, amount, kids := node.Label, node.AmountCents, node.ChildrenCents
		if amount < 0 {
			return engine.InvalidParams("validation.finance.allocation_negative", "amount_cents", map[string]any{"label": label}, "lo stanziamento di «%s» non può diventare negativo", label)
		}
		if kids > amount {
			return engine.InvalidParams("validation.finance.children_exceed", "amount_cents", map[string]any{"label": label, "children": money(kids), "amount": money(amount)}, "«%s»: i figli (%s) supererebbero lo stanziamento (%s)", label, money(kids), money(amount))
		}
		if node.ParentID != nil {
			parent, err := q.VerifyParent(ctx, allocsql.VerifyParentParams{ID: *node.ParentID, HiddenLabel: hidden})
			if err != nil {
				return err
			}
			parentLabel, parentAmount, parentKids := parent.Label, parent.AmountCents, parent.ChildrenCents
			if parentKids > parentAmount {
				return engine.InvalidParams("validation.finance.reserve_exceeded", "amount_cents", map[string]any{"excess": money(parentKids - parentAmount), "label": parentLabel, "allocated": money(parentAmount), "split": money(parentKids)}, "supera di %s la riserva di «%s» (stanziato %s, già ripartito %s)",
					money(parentKids-parentAmount), parentLabel, money(parentAmount), money(parentKids))
			}
		}
	}
	return nil
}

// writablePeriod blocca il periodo e verifica che si possa scrivere: in pianificazione o
// aperto per chi ha i permessi; in chiusura solo per la finanza.
func (s *Service) writablePeriod(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string) (*Period, error) {
	p, err := s.lockPeriod(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	switch p.Status {
	case "planning", "open":
	case "closing":
		if !a.Has("finance.write") {
			return nil, engine.InvalidCode("validation.finance.period_closing_finance_only", "period_id", "il periodo è in chiusura: gli stanziamenti li modifica solo la finanza")
		}
	default:
		return nil, engine.InvalidCode("validation.finance.period_closed", "period_id", "il periodo è chiuso")
	}
	return p, nil
}

// ---------------------------------------------------------------------
// Operazioni sui nodi
// ---------------------------------------------------------------------

// RootInput crea la radice (plafond) di un periodo.
type RootInput struct {
	PeriodID    string `json:"period_id"`
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
}

// EnsureRoot crea la radice del periodo se manca e, se indicato, ne imposta il plafond.
func (s *Service) EnsureRoot(ctx context.Context, tx pgx.Tx, a engine.Actor, in RootInput) (*Node, error) {
	if err := requireWrite(a); err != nil {
		return nil, err
	}
	if in.AmountCents < 0 {
		return nil, engine.InvalidCode("validation.not_negative", "amount_cents", "l'importo non può essere negativo")
	}
	p, err := s.writablePeriod(ctx, tx, a, in.PeriodID)
	if err != nil {
		return nil, err
	}
	q := allocsql.New(tx)
	id, err := q.RootAllocation(ctx, p.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		id = db.NewID()
		if err := q.AddRootAllocation(ctx, allocsql.AddRootAllocationParams{ID: id, PeriodID: p.ID, Name: "Plafond " + p.Name, CreatedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
			return nil, err
		}
		if err := allocAudit(ctx, tx, a, "budget.root.create", "budget_allocation", id, periodIDAudit{PeriodID: p.ID}); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if in.AmountCents > 0 || in.Reason != "" {
		if _, err := s.setAmount(ctx, tx, a, id, in.AmountCents, in.Reason); err != nil {
			return nil, err
		}
	}
	return s.node(ctx, tx, a, id)
}

// NodeInput crea un nodo con il suo stanziamento iniziale.
type NodeInput struct {
	PeriodID        string  `json:"period_id"`
	ParentID        string  `json:"parent_id"`
	OrgUnitID       *string `json:"org_unit_id"`
	ElementID       *string `json:"element_id"`
	Nature          *string `json:"nature"` // capex | opex
	FundingSourceID *string `json:"funding_source_id"`
	CostCategoryID  *string `json:"cost_category_id"`
	AmountCents     int64   `json:"amount_cents"`
	Note            string  `json:"note"`
	Reason          string  `json:"reason"`
}

func (s *Service) allocated(ctx context.Context, tx pgx.Tx, id string) (int64, error) {
	return allocsql.New(tx).AllocatedSum(ctx, id)
}

// parentFor carica il padre e verifica che l'attore possa ripartire sotto di lui.
func (s *Service) parentFor(ctx context.Context, tx pgx.Tx, a engine.Actor, sc *actorScope, id, periodID string) (*Node, error) {
	nodes, err := s.loadNodes(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n.ID == id {
			if n.Kind == "element" {
				return nil, engine.InvalidCode("validation.finance.item_not_allocatable", "parent_id", "un elemento non si ripartisce ulteriormente")
			}
			if !sc.canAllocateUnder(n) {
				return nil, engine.ErrForbidden
			}
			return n, nil
		}
	}
	if !sc.finance {
		return nil, engine.ErrForbidden // il padre c'è ma chi scrive non lo vede: non gli compete
	}
	return nil, engine.NotFound("parent_id", "", "nodo padre inesistente in questo periodo")
}

// CreateNode crea un nodo sotto un padre e ci mette lo stanziamento iniziale (ripartizione dal padre).
func (s *Service) CreateNode(ctx context.Context, tx pgx.Tx, a engine.Actor, in NodeInput) (*Node, error) {
	if in.AmountCents < 0 {
		return nil, engine.InvalidCode("validation.not_negative", "amount_cents", "l'importo non può essere negativo")
	}
	if (in.OrgUnitID == nil || *in.OrgUnitID == "") == (in.ElementID == nil || *in.ElementID == "") {
		return nil, engine.Required("org_unit_id", "indica un'unità oppure un elemento")
	}
	if in.Nature != nil && *in.Nature != "" && *in.Nature != "capex" && *in.Nature != "opex" {
		return nil, engine.InvalidValue("nature", "natura non ammessa (capex, opex)")
	}
	if _, err := s.writablePeriod(ctx, tx, a, in.PeriodID); err != nil {
		return nil, err
	}
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	parent, err := s.parentFor(ctx, tx, a, sc, in.ParentID, in.PeriodID)
	if err != nil {
		return nil, err
	}
	id, err := s.insertNode(ctx, tx, a, parent, in)
	if err != nil {
		return nil, err
	}
	batch := db.NewID()
	if err := s.addMove(ctx, tx, a, in.PeriodID, move{alloc: id, counterpart: parent.ID, kind: MoveAllocate, amount: in.AmountCents, batch: batch, reason: in.Reason}); err != nil {
		return nil, err
	}
	if err := s.verify(ctx, tx, id, parent.ID); err != nil {
		return nil, err
	}
	if err := allocAudit(ctx, tx, a, "budget.node.create", "budget_allocation", id, nodeCreateAudit{PeriodID: in.PeriodID, ParentID: parent.ID,
		OrgUnitID: in.OrgUnitID, ElementID: in.ElementID, AmountCents: in.AmountCents}); err != nil {
		return nil, err
	}
	return s.node(ctx, tx, a, id)
}

// insertNode scrive il nodo (senza movimenti) controllando che il destinatario sia coerente
// con l'organizzazione: un'unità si ripartisce sotto la radice o sotto una sua unità superiore.
func (s *Service) insertNode(ctx context.Context, tx pgx.Tx, a engine.Actor, parent *Node, in NodeInput) (string, error) {
	kind := "unit"
	var unit, el *string
	q := allocsql.New(tx)
	if in.ElementID != nil && *in.ElementID != "" {
		kind = "element"
		el = in.ElementID
		ok, err := q.ElementAllocatable(ctx, *in.ElementID)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", engine.NotFound("element_id", "element", "elemento inesistente")
		}
	} else {
		unit = in.OrgUnitID
		archived, err := q.OrgUnitArchived(ctx, *in.OrgUnitID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", engine.NotFound("org_unit_id", "unit", "unità inesistente")
			}
			return "", err
		}
		if archived {
			return "", engine.InvalidCode("validation.finance.unit_archived", "org_unit_id", "l'unità è archiviata")
		}
		if parent.Kind == "unit" {
			below, err := q.OrgUnitBelow(ctx, allocsql.OrgUnitBelowParams{ParentUnit: *parent.OrgUnitID, Unit: *in.OrgUnitID})
			if err != nil {
				return "", err
			}
			if !below {
				return "", engine.InvalidParams("validation.finance.unit_not_under", "org_unit_id", map[string]any{"label": parent.Label}, "l'unità non sta sotto «%s» nell'organizzazione", parent.Label)
			}
		}
	}
	id := db.NewID()
	err := q.AddAllocation(ctx, allocsql.AddAllocationParams{ID: id, PeriodID: in.PeriodID, ParentID: &parent.ID, Kind: kind, OrgUnitID: unit, ElementID: el,
		Nature: presentOrNil(in.Nature), FundingSourceID: presentOrNil(in.FundingSourceID), CostCategoryID: presentOrNil(in.CostCategoryID),
		Note: strings.TrimSpace(in.Note), CreatedBy: sqlval.OptionalString(a.MemberID)})
	if err != nil {
		if isUnique(err) {
			return "", engine.Duplicate("org_unit_id", "esiste già un nodo per questo destinatario, natura e fonte nel periodo")
		}
		if strings.Contains(err.Error(), "23503") {
			return "", engine.NotFound("funding_source_id", "", "fonte o categoria inesistente")
		}
		return "", err
	}
	return id, nil
}

// SetAmount cambia lo stanziamento di un nodo con un movimento di rettifica (o iniziale per la
// radice) di pari differenza. Chi non è finanza lo fa solo sui figli di un'unità che gestisce.
func (s *Service) SetAmount(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, amount int64, reason string) (*Node, error) {
	if _, err := s.setAmount(ctx, tx, a, id, amount, reason); err != nil {
		return nil, err
	}
	return s.node(ctx, tx, a, id)
}

func (s *Service) setAmount(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, amount int64, reason string) (int64, error) {
	if amount < 0 {
		return 0, engine.InvalidCode("validation.not_negative", "amount_cents", "l'importo non può essere negativo")
	}
	head, err := allocsql.New(tx).AllocationHead(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, engine.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	periodID, kind, parentID := head.PeriodID, head.Kind, head.ParentID
	p, err := s.writablePeriod(ctx, tx, a, periodID)
	if err != nil {
		return 0, err
	}
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return 0, err
	}
	var parent *Node
	if kind == "root" {
		if !sc.finance {
			return 0, engine.ErrForbidden
		}
	} else {
		if parent, err = s.parentFor(ctx, tx, a, sc, *parentID, periodID); err != nil {
			return 0, err
		}
	}
	cur, err := s.allocated(ctx, tx, id)
	if err != nil {
		return 0, err
	}
	delta := amount - cur
	if delta == 0 {
		return 0, nil
	}
	if delta < 0 && kind == "element" {
		// Non si ritira ciò che è già impegnato.
		if err := s.checkCommittedFloor(ctx, tx, p, periodID, id, amount); err != nil {
			return 0, err
		}
	}
	mk, cp, err := s.amountMoveKind(ctx, tx, kind, id, parent, cur, delta)
	if err != nil {
		return 0, err
	}
	if err := s.addMove(ctx, tx, a, periodID, move{alloc: id, counterpart: cp, kind: mk, amount: delta, batch: db.NewID(), reason: reason}); err != nil {
		return 0, err
	}
	toCheck := []string{id}
	if parentID != nil {
		toCheck = append(toCheck, *parentID)
	}
	if err := s.verify(ctx, tx, toCheck...); err != nil {
		return 0, err
	}
	if kind == "root" {
		if err := s.syncEnvelope(ctx, tx, p.FiscalYearID); err != nil {
			return 0, err
		}
	}
	return delta, allocAudit(ctx, tx, a, "budget.node.amount", "budget_allocation", id, nodeAmountAudit{FromCents: cur, ToCents: amount, Kind: mk})
}

// amountMoveKind sceglie il tipo di movimento (iniziale, assegnazione o rettifica) e la controparte per il cambio di importo di un nodo.
func (s *Service) amountMoveKind(ctx context.Context, tx pgx.Tx, kind, id string, parent *Node, cur, delta int64) (string, string, error) {
	mk, cp := MoveAdjust, ""
	if kind == "root" {
		n, err := allocsql.New(tx).AllocationMovementCount(ctx, id)
		if err != nil {
			return "", "", err
		}
		if n == 0 {
			mk = MoveInitial
		}
	} else {
		cp = parent.ID
		if cur == 0 && delta > 0 {
			mk = MoveAllocate
		}
	}
	return mk, cp, nil
}

// checkCommittedFloor impedisce di portare lo stanziamento di un elemento sotto ciò che è già impegnato.
func (s *Service) checkCommittedFloor(ctx context.Context, tx pgx.Tx, p *Period, periodID, id string, amount int64) error {
	nodes, err := s.loadNodes(ctx, tx, periodID)
	if err != nil {
		return err
	}
	if _, err := s.computeNumbers(ctx, tx, p, nodes); err != nil {
		return err
	}
	for _, n := range nodes {
		if n.ID == id && amount < n.CommittedCents {
			return engine.InvalidParams("validation.finance.committed_floor", "amount_cents", map[string]any{"amount": money(n.CommittedCents)}, "sono già impegnati %s: lo stanziamento non può scendere sotto", money(n.CommittedCents))
		}
	}
	return nil
}

// syncEnvelope tiene il vecchio plafond dell'esercizio (envelope_cents, usato dalla
// graduatoria) uguale alla somma delle radici dei suoi periodi.
func (s *Service) syncEnvelope(ctx context.Context, tx pgx.Tx, fyID string) error {
	return allocsql.New(tx).SyncEnvelope(ctx, fyID)
}

// NodePatch cambia i dati di un nodo che non sono importi.
type NodePatch struct {
	EndPolicy      *string `json:"end_policy"` // "" = come il tenant
	Note           *string `json:"note"`
	Archived       *bool   `json:"archived"`
	CostCategoryID *string `json:"cost_category_id"`
}

func (s *Service) PatchNode(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, in NodePatch) (*Node, error) {
	q := allocsql.New(tx)
	parent, err := q.AllocationParent(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	periodID, parentID := parent.PeriodID, parent.ParentID
	if _, err := s.writablePeriod(ctx, tx, a, periodID); err != nil {
		return nil, err
	}
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	if !sc.finance {
		if parentID == nil {
			return nil, engine.ErrForbidden
		}
		if _, err := s.parentFor(ctx, tx, a, sc, *parentID, periodID); err != nil {
			return nil, err
		}
		if in.EndPolicy != nil {
			return nil, engine.ErrForbidden // la politica di fine periodo la decide la finanza
		}
	}
	if in.EndPolicy != nil && *in.EndPolicy != "" && !endPolicies[*in.EndPolicy] {
		return nil, engine.InvalidValue("end_policy", "valore non ammesso (return, carry, lapse)")
	}
	if in.Archived != nil && *in.Archived {
		if err := s.checkArchivable(ctx, tx, a, q, id); err != nil {
			return nil, err
		}
	}
	patch, fields := nodePatchParams(id, in)
	if fields > 0 {
		if err := q.PatchAllocation(ctx, patch); err != nil {
			if strings.Contains(err.Error(), "23503") {
				return nil, engine.NotFound("cost_category_id", "", "categoria inesistente")
			}
			return nil, err
		}
		if err := allocAudit(ctx, tx, a, "budget.node.update", "budget_allocation", id, nodeFieldsAudit{Fields: fields}); err != nil {
			return nil, err
		}
	}
	return s.node(ctx, tx, a, id)
}

// checkArchivable rifiuta l'archiviazione di un nodo che è radice, ha ancora importi, figli o budget collegati.
func (s *Service) checkArchivable(ctx context.Context, tx pgx.Tx, a engine.Actor, q *allocsql.Queries, id string) error {
	n, err := s.node(ctx, tx, a, id)
	if err != nil {
		return err
	}
	usage, err := q.AllocationUsage(ctx, id)
	if err != nil {
		return err
	}
	kids, budgets := usage.Children, usage.Budgets
	switch {
	case n.Kind == "root":
		return engine.InvalidCode("validation.finance.root_not_archivable", "archived", "la radice non si archivia")
	case n.AllocatedCents != 0:
		return engine.InvalidParams("validation.finance.node_has_allocated", "archived", map[string]any{"amount": money(n.AllocatedCents)}, "il nodo ha ancora %s stanziati: azzera lo stanziamento prima di archiviarlo", money(n.AllocatedCents))
	case kids > 0:
		return engine.InvalidParams("validation.finance.node_has_children", "archived", map[string]any{"n": kids}, "archivia prima i nodi sotto (%d)", kids)
	case budgets > 0:
		return engine.InvalidCode("validation.finance.node_has_budgets", "archived", "ci sono budget di progetto che attingono dal nodo")
	}
	return nil
}

// nodePatchParams traduce i campi presenti nella richiesta nei parametri di modifica e conta quanti sono.
func nodePatchParams(id string, in NodePatch) (allocsql.PatchAllocationParams, int) {
	patch := allocsql.PatchAllocationParams{ID: id}
	fields := 0
	if in.EndPolicy != nil {
		patch.SetEndPolicy, patch.EndPolicy = true, presentOrNil(in.EndPolicy)
		fields++
	}
	if in.Note != nil {
		patch.SetNote, patch.Note = true, strings.TrimSpace(*in.Note)
		fields++
	}
	if in.Archived != nil {
		patch.SetArchived, patch.Archived = true, *in.Archived
		fields++
	}
	if in.CostCategoryID != nil {
		patch.SetCostCategory, patch.CostCategoryID = true, presentOrNil(in.CostCategoryID)
		fields++
	}
	return patch, fields
}

// ---------------------------------------------------------------------
// Collegamento con i budget di progetto
// ---------------------------------------------------------------------

// withFinance esegue fn con la visibilità della finanza: serve a chi decide un'approvazione
// (sponsor, organo) e non vede gli stanziamenti ma deve poterli impegnare o spostare.
// L'azione è già autorizzata dall'approvazione; il valore precedente viene ripristinato.
func withFinance(ctx context.Context, tx pgx.Tx, fn func() error) error {
	q := allocsql.New(tx)
	prev, err := q.FinanceVisibility(ctx)
	if err != nil {
		return err
	}
	if err := q.SetFinanceVisibility(ctx, "on"); err != nil {
		return err
	}
	err = fn()
	if e2 := q.SetFinanceVisibility(ctx, prev); e2 != nil && err == nil {
		err = e2
	}
	return err
}

// commitCheck verifica che il budget (nel totale indicato) stia nello stanziamento da cui
// attinge, insieme agli altri budget approvati sullo stesso nodo. Chiamata all'invio e
// all'approvazione, con il periodo bloccato.
func (s *Service) commitCheck(ctx context.Context, tx pgx.Tx, budgetID, allocID string) error {
	return withFinance(ctx, tx, func() error {
		q := allocsql.New(tx)
		head, err := q.AllocationForCommit(ctx, allocsql.AllocationForCommitParams{AllocationID: allocID, HiddenLabel: engine.ConfLabel(ctx)})
		if err != nil {
			return engine.NotFound("allocation_id", "", "stanziamento inesistente")
		}
		periodID, ps, pe, label := head.ID, head.StartDate, head.EndDate, head.Label
		if _, err := s.lockPeriod(ctx, tx, periodID); err != nil {
			return err
		}
		allocated, err := s.allocated(ctx, tx, allocID)
		if err != nil {
			return err
		}
		// Un nodo di unità ripartisce parte dei soldi ai figli: ai budget diretti resta la riserva.
		distributed, err := s.distributed(ctx, tx, allocID)
		if err != nil {
			return err
		}
		allocated -= distributed
		sums, err := q.CommitTotals(ctx, allocsql.CommitTotalsParams{AllocationID: &allocID, BudgetID: budgetID, PeriodStart: ps, PeriodEnd: pe})
		if err != nil {
			return err
		}
		others, mine := sums.Others, sums.Mine
		forecast, err := q.BudgetIsForecast(ctx, budgetID)
		if err != nil {
			return err
		}
		if forecast {
			return nil // la previsione non impegna
		}
		if others+mine > allocated {
			return engine.InvalidParams("validation.finance.budget_exceeds_allocation", "allocation_id", map[string]any{"budget": money(mine), "label": label, "available": money(max(allocated-others, 0)), "allocated": money(allocated)}, "il budget (%s) supera lo stanziamento di «%s»: disponibili %s su %s",
				money(mine), label, money(max(allocated-others, 0)), money(allocated))
		}
		return nil
	})
}

// distributed: quanto del nodo è già ripartito ai suoi figli.
func (s *Service) distributed(ctx context.Context, tx pgx.Tx, id string) (int64, error) {
	return allocsql.New(tx).DistributedSum(ctx, id)
}

// allocationProposal: il nodo che un budget nuovo propone, o il perché non ce n'è.
type allocationProposal struct {
	AllocationID string
	Label        string
	Reason       string // no_unit | no_node
}

// proposeAllocation cerca il nodo da cui un budget di richiesta attingerebbe: il nodo dell'unità richiedente nell'esercizio
// (primo periodo non chiuso) o, se non c'è, quello della prima unità sopra di lei che ne ha uno. La lettura è completa
// (la finanza decide il collegamento); non sposta nulla e non controlla se il budget ci sta (lo fa l'invio).
func (s *Service) proposeAllocation(ctx context.Context, tx pgx.Tx, elementID, fyID string) (*allocationProposal, error) {
	p := &allocationProposal{}
	err := withFinance(ctx, tx, func() error {
		q := allocsql.New(tx)
		unit, err := q.RequestingUnit(ctx, elementID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if unit == nil {
			p.Reason = "no_unit"
			return nil
		}
		node, err := q.ProposedAllocation(ctx, allocsql.ProposedAllocationParams{Unit: *unit, FiscalYear: fyID})
		if errors.Is(err, pgx.ErrNoRows) {
			p.Reason = "no_node"
			return nil
		}
		p.AllocationID, p.Label = node.ID, node.Name
		return err
	})
	return p, err
}

// SetBudgetAllocation collega un budget di progetto a uno stanziamento (o lo scollega).
func (s *Service) SetBudgetAllocation(ctx context.Context, tx pgx.Tx, a engine.Actor, budgetID string, allocID *string) error {
	if err := requireWrite(a); err != nil {
		return err
	}
	q := allocsql.New(tx)
	link, err := q.BudgetForLink(ctx, budgetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	elementID, fyID, status := link.ElementID, link.FiscalYearID, link.Status
	if status == "superseded" {
		return engine.InvalidCode("validation.finance.version_superseded", "status", "la versione è stata sostituita")
	}
	if allocID == nil || *allocID == "" {
		if err := q.UnlinkBudgetAllocation(ctx, budgetID); err != nil {
			return err
		}
		return allocAudit(ctx, tx, a, "budget.allocation.unlink", "budget", budgetID, nil)
	}
	if err := s.checkAllocationLink(ctx, tx, *allocID, elementID, fyID); err != nil {
		return err
	}
	if status == "approved" {
		if err := s.commitCheck(ctx, tx, budgetID, *allocID); err != nil {
			return err
		}
	}
	if err := q.LinkBudgetAllocation(ctx, allocsql.LinkBudgetAllocationParams{AllocationID: allocID, BudgetID: budgetID}); err != nil {
		return err
	}
	return allocAudit(ctx, tx, a, "budget.allocation.link", "budget", budgetID, allocationLinkAudit{AllocationID: *allocID})
}

// checkAllocationLink: il nodo è dell'elemento del budget e di un periodo dello stesso esercizio.
func (s *Service) checkAllocationLink(ctx context.Context, tx pgx.Tx, allocID, elementID, fyID string) error {
	ok, err := allocsql.New(tx).AllocationLinkAllowed(ctx, allocsql.AllocationLinkAllowedParams{AllocationID: allocID, FiscalYearID: fyID, ElementID: elementID})
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.finance.allocation_wrong_node", "allocation_id", "lo stanziamento deve essere il nodo dell'elemento del budget o di un'unità, in un periodo dello stesso esercizio")
	}
	return nil
}

// ElementAllocation: un nodo dell'elemento a cui collegare un budget, con il percorso nell'albero e quanto ne resta.
type ElementAllocation struct {
	ID          string `json:"id"`
	PeriodID    string `json:"period_id"`
	Period      string `json:"period"`
	Allocated   int64  `json:"allocated_cents"`
	FiscalYear  string `json:"fiscal_year"`
	FiscalYearI string `json:"fiscal_year_id"`
	// PeriodStatus, StartDate e EndDate: il periodo, per sapere quali righe del budget cadono nel nodo.
	PeriodStatus string `json:"period_status"`
	StartDate    string `json:"start_date"`
	EndDate      string `json:"end_date"`
	// Path: i nodi sopra, dalla radice, che chi chiama vede (la RLS taglia gli altri).
	Path []string `json:"path"`
	// Others: impegnato dagli altri budget approvati sul nodo; Available = stanziato - altri (può essere negativo).
	Others    int64 `json:"others_cents"`
	Available int64 `json:"available_cents"`
	// Pending: budget di altri elementi sul nodo inviati e non ancora decisi (non previsioni): non impegnano, ma se
	// venissero approvati prima ridurrebbero il disponibile.
	Pending int64 `json:"pending_cents"`
	// Mine: il totale del budget indicato nel periodo del nodo (0 senza budget); Linked: il budget è già collegato qui.
	Mine   int64 `json:"mine_cents"`
	Linked bool  `json:"linked"`
	// Kind: «element» (il nodo del progetto) o «unit» (il nodo di un'unità, proposto dall'unità richiedente); Label è il nome
	// dell'unità. Distributed: quanto del nodo è già ripartito ai figli (non resta ai budget diretti).
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	Distributed int64  `json:"distributed_cents"`
	// Proposed: è il nodo che il sistema propone (l'unità richiedente, o la prima sopra di lei con un nodo).
	Proposed bool `json:"proposed"`
}

// ElementAllocationsResult: le opzioni di collegamento di un elemento; LinkedHidden dice che il budget è collegato
// a un nodo che chi chiama non vede.
type ElementAllocationsResult struct {
	Items        []ElementAllocation `json:"items"`
	LinkedID     *string             `json:"linked_id"`
	LinkedHidden bool                `json:"linked_hidden"`
	// AutoReason: perché non c'è un nodo proposto: no_unit (la richiesta non ha un'unità richiedente), no_node (né
	// l'unità né quelle sopra hanno un nodo nell'esercizio), no_room (il nodo proposto non ha abbastanza residuo).
	AutoReason string `json:"auto_reason"`
	// Auto: il nodo collegato è stato proposto dall'unità richiedente.
	Auto bool `json:"auto"`
}

// ElementAllocationQuery: Element è l'id o la chiave (SPAZIO-N); FiscalYear restringe ai periodi dell'esercizio;
// BudgetID è il budget da collegare (per «il suo» totale, il nodo attuale e l'esclusione dei suoi impegni).
type ElementAllocationQuery struct {
	Element, FiscalYear, BudgetID string
}

// ElementAllocations elenca i nodi di un elemento che chi chiama vede (la RLS filtra), non archiviati e in periodi
// non chiusi (salvo quello già collegato), con percorso, disponibile e quanto ne userebbe il budget.
func (s *Service) ElementAllocations(ctx context.Context, tx pgx.Tx, q ElementAllocationQuery) (*ElementAllocationsResult, error) {
	var elementID string
	sq := allocsql.New(tx)
	if q.Element != "" {
		id, err := sq.ElementByRef(ctx, q.Element)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		elementID = id
	}
	res := &ElementAllocationsResult{Items: []ElementAllocation{}}
	var linked *string
	if q.BudgetID != "" {
		link, err := sq.BudgetAllocationLink(ctx, q.BudgetID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, engine.ErrNotFound
			}
			return nil, err
		}
		linked, elementID, q.FiscalYear = link.AllocationID, link.ElementID, link.FiscalYearID
		res.LinkedID = linked
	}
	if elementID == "" {
		return res, nil
	}
	rows, err := sq.ElementAllocationOptions(ctx, allocsql.ElementAllocationOptionsParams{ElementID: elementID, FiscalYear: q.FiscalYear,
		BudgetID: q.BudgetID, LinkedID: sqlval.Deref(linked)})
	if err != nil {
		return nil, err
	}
	res.Items = allocationOptionItems(rows)
	for i := range res.Items {
		path, err := s.nodePath(ctx, tx, res.Items[i].ID)
		if err != nil {
			return nil, err
		}
		res.Items[i].Path = path
	}
	// Perché non c'è un nodo proposto (solo per un budget non ancora collegato).
	if res.LinkedID == nil {
		reason, err := noProposalReason(ctx, sq, elementID, q.BudgetID, res.Items)
		if err != nil {
			return nil, err
		}
		res.AutoReason = reason
	}
	if q.BudgetID != "" {
		auto, err := sq.BudgetAllocationAuto(ctx, q.BudgetID)
		if err != nil {
			return nil, err
		}
		res.Auto = auto
	}
	if linked != nil {
		res.LinkedHidden = true
		for _, o := range res.Items {
			if o.ID == *linked {
				res.LinkedHidden = false
			}
		}
	}
	return res, nil
}

// allocationOptionItems trasforma le righe in opzioni e segna come proposto il nodo dell'unità più vicina alla richiesta.
func allocationOptionItems(rows []allocsql.ElementAllocationOptionsRow) []ElementAllocation {
	items := []ElementAllocation{}
	bestDepth := -1
	for _, r := range rows {
		o := ElementAllocation{ID: r.ID, PeriodID: r.PeriodID, Period: r.Period, Allocated: r.AllocatedCents, FiscalYear: r.FiscalYear,
			FiscalYearI: r.FiscalYearID, PeriodStatus: r.PeriodStatus, StartDate: r.StartDate.Format(time.DateOnly), EndDate: r.EndDate.Format(time.DateOnly),
			Others: r.OthersCents, Pending: r.PendingCents, Mine: r.MineCents, Linked: r.Linked, Kind: r.Kind, Label: r.Label, Distributed: r.DistributedCents}
		depth := int(r.Depth)
		o.Available = o.Allocated - o.Distributed - o.Others
		// Il nodo proposto: quello dell'unità più vicina alla richiesta (a parità, il primo periodo non chiuso).
		if o.Kind == "unit" && o.PeriodStatus != "closed" && (bestDepth < 0 || depth < bestDepth) {
			bestDepth = depth
			for i := range items {
				items[i].Proposed = false
			}
			o.Proposed = true
		}
		items = append(items, o)
	}
	return items
}

// noProposalReason dice perché nessun nodo è proposto per un budget non ancora collegato (vuoto se ce n'è uno con spazio).
func noProposalReason(ctx context.Context, sq *allocsql.Queries, elementID, budgetID string, items []ElementAllocation) (string, error) {
	var proposed *ElementAllocation
	for i := range items {
		if items[i].Proposed {
			proposed = &items[i]
		}
	}
	unit, err := sq.RequestingUnit(ctx, elementID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	switch {
	case unit == nil:
		return "no_unit", nil
	case proposed == nil:
		return "no_node", nil
	case budgetID != "" && proposed.Mine > proposed.Available:
		return "no_room", nil
	}
	return "", nil
}

// nodePath: i nomi degli antenati del nodo, dalla radice; ci si ferma al primo che la RLS nasconde.
func (s *Service) nodePath(ctx context.Context, tx pgx.Tx, id string) ([]string, error) {
	out, err := allocsql.New(tx).NodePath(ctx, allocsql.NodePathParams{ID: id, HiddenLabel: engine.ConfLabel(ctx)})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// YearOfPeriod: i numeri del plafond dell'esercizio del periodo e i budget approvati senza area; per chi scrive o legge la finanza.
func (s *Service) YearOfPeriod(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string) (*YearTotals, error) {
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	if !sc.finance && !CanRead(a) {
		return nil, nil
	}
	p, err := s.period(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	return s.YearTotalsOf(ctx, tx, p.FiscalYearID)
}
