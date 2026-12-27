package finance

import (
	"context"
	"errors"
	"fmt"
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

// BudgetSettings sono le regole del budget gerarchico dell'organizzazione: granularità dei periodi, politica di fine periodo di partenza,
// soglia oltre cui un trasferimento va approvato da un organo (centesimi) e preavviso in giorni sulla chiusura.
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

// GetBudgetSettings legge le regole del budget; senza righe salvate valgono quelle di partenza (periodi annuali, residuo restituito,
// ripartizione libera, preavviso 30 giorni, approvazione congiunta).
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

// BudgetSettingsInput è la modifica delle regole del budget: un campo nil resta invariato; ClearThreshold toglie la soglia di approvazione.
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
	bodyKinds     = map[string]bool{"investment_committee": true, "steering": true, "architecture_board": true, "cab": true, "other": true, decidedByFinance: true}
)

// UpdateBudgetSettings salva le regole del budget; serve il permesso di scrittura sulla finanza. Restituisce le regole aggiornate.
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
			return st, engine.InvalidCode("validation.finance.threshold_not_positive", "transfer_threshold_cents", "la soglia deve essere positiva: per toglierla usa l'azione apposita")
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

// Period è un periodo del budget dentro un esercizio. Status è planning, open, closing o closed; DaysToClose è nil se è chiuso o già finito
// e RootID, il nodo radice, lo vede solo la finanza.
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
		return engine.InvalidCode("validation.finance.granularity_has_allocations", "granularity", "le aree hanno già dei soldi in questo esercizio: la suddivisione in periodi non si cambia più")
	}
	hasRootMoves, err := q.FiscalYearHasMovements(ctx, fyID)
	if err != nil {
		return err
	}
	if hasRootMoves {
		return engine.InvalidCode("validation.finance.granularity_ceiling_set", "granularity", "il budget dell'anno è già registrato: la suddivisione in periodi non si cambia più")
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
