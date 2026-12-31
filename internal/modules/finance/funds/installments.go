package funds

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/funds/internal/fundsql"
	"regia/internal/platform/sqlval"
)

// ProjectMoney sono i soldi di un progetto: chi li ha dati, quanti per ogni anno e, se la finanza ha deciso dei periodi di
// sblocco, le rate con cui arrivano.
type ProjectMoney struct {
	// CanSee: chi guarda vede gli importi del progetto; senza, il resto è vuoto.
	CanSee        bool     `json:"can_see"`
	Payers        []string `json:"payers"`
	ApprovedCents int64    `json:"approved_cents"` // comprende i soldi promessi
	AskedCents    int64    `json:"asked_cents"`
	// LeftOut: che cosa resta fuori se è stato dato meno di quanto chiesto; DecidedBy: l'organo che decide sul fondo.
	LeftOut   string `json:"left_out"`
	DecidedBy string `json:"decided_by"`
	// InInstallments: i soldi arrivano a rate; altrimenti il progetto li ha tutti subito.
	InInstallments bool        `json:"in_installments"`
	Years          []MoneyYear `json:"years"`
	CanRelease     bool        `json:"can_release"`
}

// MoneyYear è un anno del progetto.
type MoneyYear struct {
	YearID        string        `json:"year_id"`
	Name          string        `json:"name"`
	AssignedCents int64         `json:"assigned_cents"`
	PromisedCents int64         `json:"promised_cents"`
	ReleasedCents int64         `json:"released_cents"`
	SpentCents    int64         `json:"spent_cents"`
	EarlierCents  int64         `json:"earlier_cents"` // sbloccati prima che ci fossero le rate
	MissingCents  int64         `json:"missing_cents"` // quanto manca alle rate per coprire l'assegnato; negativo = troppo
	Installments  []Installment `json:"installments"`

	start, end time.Time
	saved      bool // le rate sono scritte; altrimenti sono la divisione in parti uguali
}

// Installment è una rata: quanto arriva e da quando. Position parte da 1.
type Installment struct {
	Position    int        `json:"position"`
	DueOn       string     `json:"due_on"`
	AmountCents int64      `json:"amount_cents"`
	ReleasedAt  *time.Time `json:"released_at"`
	ReleasedBy  string     `json:"released_by"`

	due time.Time
}

// Money legge i soldi del progetto. Chi chiama ha già controllato che chi guarda possa vederli, o usa Follows.
func (s *Service) Money(ctx context.Context, tx pgx.Tx, a engine.Actor, projectID string, open bool) (*ProjectMoney, error) {
	q := fundsql.New(tx)
	head, err := q.ProjectMoney(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := &ProjectMoney{CanSee: true, Payers: head.Payers, AskedCents: head.AskedCents, LeftOut: head.LeftOut, DecidedBy: head.DecidedBy, Years: []MoneyYear{}}
	rows, err := q.ProjectYears(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out.Years = append(out.Years, MoneyYear{YearID: r.YearID, Name: r.Name, AssignedCents: r.AssignedCents, PromisedCents: r.PromisedCents,
			SpentCents: r.SpentCents, Installments: []Installment{}, start: r.StartDate, end: r.EndDate})
		out.ApprovedCents += r.AssignedCents + r.PromisedCents
	}
	if out.CanRelease = open && finance.CanGovern(a); open && !out.CanRelease {
		if out.CanRelease, err = q.OwnsFund(ctx, fundsql.OwnsFundParams{Ids: head.Funds, MemberID: a.MemberID}); err != nil {
			return nil, err
		}
	}
	return out, s.installments(ctx, q, projectID, out)
}

// Follows dice se chi guarda segue un fondo che paga il progetto: ne vede i soldi anche se non segue la finanza.
func (s *Service) Follows(ctx context.Context, tx pgx.Tx, a engine.Actor, projectID string) (bool, error) {
	q := fundsql.New(tx)
	head, err := q.ProjectMoney(ctx, projectID)
	if err != nil {
		return false, err
	}
	return q.OwnsFund(ctx, fundsql.OwnsFundParams{Ids: head.Funds, MemberID: a.MemberID})
}

// installments mette a ogni anno le sue rate: quelle scritte, o la divisione in parti uguali finché nessuno le cambia.
func (s *Service) installments(ctx context.Context, q *fundsql.Queries, projectID string, m *ProjectMoney) error {
	ds, err := dates(ctx, q)
	if err != nil {
		return err
	}
	m.InInstallments = len(ds) > 0
	if !m.InInstallments {
		return nil
	}
	rows, err := q.Installments(ctx, projectID)
	if err != nil {
		return err
	}
	loose, err := q.LooseTranches(ctx, projectID)
	if err != nil {
		return err
	}
	for i := range m.Years {
		y := &m.Years[i]
		if y.AssignedCents == 0 {
			continue
		}
		y.EarlierCents = min(loose, y.AssignedCents)
		loose -= y.EarlierCents
		for _, r := range rows {
			if r.YearID == y.YearID {
				y.saved = true
				y.Installments = append(y.Installments, Installment{Position: int(r.Position), DueOn: r.DueOn.Format(time.DateOnly), AmountCents: r.AmountCents,
					ReleasedAt: r.ReleasedAt, ReleasedBy: r.ReleasedBy, due: r.DueOn})
			}
		}
		if !y.saved {
			y.Installments = equalParts(y.AssignedCents-y.EarlierCents, dueDates(ds, y.start, y.end))
		}
		y.settle()
	}
	return nil
}

// settle rifà i conti dell'anno sulle sue rate.
func (y *MoneyYear) settle() {
	y.ReleasedCents, y.MissingCents = y.EarlierCents, y.AssignedCents-y.EarlierCents
	for _, r := range y.Installments {
		y.MissingCents -= r.AmountCents
		if r.ReleasedAt != nil {
			y.ReleasedCents += r.AmountCents
		}
	}
}

// next è la prossima rata da sbloccare: la prima non ancora data che ha dei soldi. Nil se non ce ne sono.
func (y *MoneyYear) next() *Installment {
	for i := range y.Installments {
		if r := &y.Installments[i]; r.ReleasedAt == nil && r.AmountCents > 0 {
			return r
		}
	}
	return nil
}

// dueDates sono i giorni di sblocco che cadono nell'esercizio, in ordine; se nessuno ci cade, il suo primo giorno.
func dueDates(ds []ReleaseDate, start, end time.Time) []time.Time {
	var out []time.Time
	for year := start.Year(); year <= end.Year(); year++ {
		for _, d := range ds {
			if day := time.Date(year, time.Month(d.Month), d.Day, 0, 0, 0, 0, time.UTC); !day.Before(start) && !day.After(end) {
				out = append(out, day)
			}
		}
	}
	if len(out) == 0 {
		out = append(out, start)
	}
	slices.SortFunc(out, time.Time.Compare)
	return out
}

// equalParts divide i soldi in rate uguali a euro interi; l'ultima prende il resto.
func equalParts(cents int64, due []time.Time) []Installment {
	each := cents / int64(len(due)) / 100 * 100
	out := make([]Installment, len(due))
	for i, d := range due {
		out[i] = Installment{Position: i + 1, DueOn: d.Format(time.DateOnly), AmountCents: each, due: d}
	}
	out[len(out)-1].AmountCents = cents - each*int64(len(due)-1)
	return out
}

// InstallmentInput è il nuovo importo di una rata.
type InstallmentInput struct {
	Position    int   `json:"position"`
	AmountCents int64 `json:"amount_cents"`
}

// Project è il progetto su cui si lavora, già letto da chi chiama. Open: non è chiuso né annullato.
type Project struct {
	ID, Title string
	Open      bool
}

// year trova l'anno da cambiare e controlla chi lo cambia.
func (s *Service) year(ctx context.Context, tx pgx.Tx, a engine.Actor, p Project, yearID string) (*ProjectMoney, *MoneyYear, error) {
	if err := fundsql.New(tx).LockProjectMoney(ctx, p.ID); err != nil {
		return nil, nil, err
	}
	m, err := s.Money(ctx, tx, a, p.ID, p.Open)
	if err != nil {
		return nil, nil, err
	}
	if !m.CanRelease {
		if !p.Open && finance.CanGovern(a) {
			return nil, nil, engine.InvalidCode("validation.projects.tranche_closed", "amount_cents", "il progetto è chiuso o annullato: non si sbloccano altri soldi")
		}
		return nil, nil, engine.ErrForbidden
	}
	for i := range m.Years {
		if y := &m.Years[i]; y.YearID == yearID && len(y.Installments) > 0 {
			return m, y, nil
		}
	}
	return nil, nil, engine.ErrNotFound
}

// SaveInstallments cambia gli importi delle rate non ancora sbloccate. Si può salvare anche se non coprono tutto l'anno: finché
// non lo coprono non se ne sblocca nessuna.
func (s *Service) SaveInstallments(ctx context.Context, tx pgx.Tx, a engine.Actor, p Project, yearID string, in []InstallmentInput) (*ProjectMoney, error) {
	m, y, err := s.year(ctx, tx, a, p, yearID)
	if err != nil {
		return nil, err
	}
	for _, x := range in {
		if x.AmountCents < 0 {
			return nil, engine.InvalidCode("validation.not_negative", "amount_cents", "l'importo non può essere negativo")
		}
		i := slices.IndexFunc(y.Installments, func(r Installment) bool { return r.Position == x.Position })
		if i < 0 {
			return nil, engine.NotFound("position", "", "rata inesistente")
		}
		if y.Installments[i].ReleasedAt != nil && y.Installments[i].AmountCents != x.AmountCents {
			return nil, engine.InvalidCode("validation.finance.installment_released", "amount_cents", "una rata già sbloccata non cambia")
		}
		y.Installments[i].AmountCents = x.AmountCents
	}
	y.settle()
	if err := write(ctx, fundsql.New(tx), p.ID, y); err != nil {
		return nil, err
	}
	return m, logged(ctx, tx, a, "projects.installments", "project", p.ID, struct {
		Year         string             `json:"year"`
		Installments []InstallmentInput `json:"installments"`
	}{y.Name, in})
}

// write salva le rate non ancora date; quelle già date non si toccano.
func write(ctx context.Context, q *fundsql.Queries, projectID string, y *MoneyYear) error {
	if err := q.DropPlanned(ctx, fundsql.DropPlannedParams{ProjectID: projectID, FiscalYearID: y.YearID}); err != nil {
		return err
	}
	for _, r := range y.Installments {
		if r.ReleasedAt != nil {
			continue
		}
		if err := q.AddInstallment(ctx, fundsql.AddInstallmentParams{ProjectID: projectID, FiscalYearID: y.YearID, Position: int16(r.Position),
			DueOn: r.due, AmountCents: r.AmountCents}); err != nil {
			return err
		}
	}
	y.saved = true
	return nil
}

// Release sblocca la prossima rata dell'anno: da qui il progetto può usare quei soldi. position dice quale rata vedeva chi ha
// premuto, così due persone insieme non ne sbloccano due.
func (s *Service) Release(ctx context.Context, tx pgx.Tx, a engine.Actor, p Project, yearID string, position int) (*ProjectMoney, error) {
	_, y, err := s.year(ctx, tx, a, p, yearID)
	if err != nil {
		return nil, err
	}
	if y.MissingCents != 0 {
		m := finance.MoneyText(y.AssignedCents)
		return nil, engine.InvalidParam("validation.finance.installments_uneven", "amount_cents", "assigned", m,
			"le rate insieme devono fare %s: correggile prima di sbloccare", m)
	}
	r := y.next()
	if r == nil || r.Position != position {
		return nil, engine.InvalidCode("validation.finance.installment_not_next", "position", "le rate si sbloccano una dopo l'altra: ricarica la pagina")
	}
	q := fundsql.New(tx)
	if !y.saved {
		if err := write(ctx, q, p.ID, y); err != nil {
			return nil, err
		}
	}
	tranche, err := q.AddTranche(ctx, fundsql.AddTrancheParams{ProjectID: p.ID, AmountCents: r.AmountCents, CreatedBy: sqlval.OptionalString(a.MemberID)})
	if err != nil {
		return nil, err
	}
	if err := q.MarkReleased(ctx, fundsql.MarkReleasedParams{ProjectID: p.ID, FiscalYearID: y.YearID, Position: int16(r.Position), TrancheID: tranche}); err != nil {
		return nil, err
	}
	if err := logged(ctx, tx, a, "projects.installment.release", "project", p.ID, struct {
		Year        string `json:"year"`
		Position    int    `json:"position"`
		AmountCents int64  `json:"amount_cents"`
	}{y.Name, r.Position, r.AmountCents}); err != nil {
		return nil, err
	}
	who, err := q.WhoFollows(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindBudget, ElementID: p.ID, ActorID: a.MemberID, Members: who},
		promiseNotice{Event: notify.InstallmentReleasedEvent, Year: y.Name, AmountCents: r.AmountCents}); err != nil {
		return nil, err
	}
	return s.Money(ctx, tx, a, p.ID, p.Open)
}
