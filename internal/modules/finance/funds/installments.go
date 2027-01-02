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
	// CanRelease indica se c'è almeno un anno di competenza. Ogni rata segue il permesso del proprio anno.
	CanRelease bool `json:"can_release"`
}

// MoneyYear è un anno del progetto.
type MoneyYear struct {
	// CanRelease vale anche per le modifiche agli importi delle rate dell'anno.
	CanRelease    bool          `json:"can_release"`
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

// Installment è una rata: quanto arriva e in quale periodo si sblocca (da DueOn a EndsOn). Position parte da 1.
type Installment struct {
	Position    int        `json:"position"`
	DueOn       string     `json:"due_on"`
	EndsOn      string     `json:"ends_on"`
	AmountCents int64      `json:"amount_cents"`
	ReleasedAt  *time.Time `json:"released_at"`
	ReleasedBy  string     `json:"released_by"`

	due, end time.Time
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
	governs := finance.CanGovern(a)
	for _, r := range rows {
		canRelease := open && r.AssignedCents > 0 && (governs || (r.OwnerID != "" && r.OwnerID == a.MemberID))
		out.Years = append(out.Years, MoneyYear{YearID: r.YearID, Name: r.Name, AssignedCents: r.AssignedCents, PromisedCents: r.PromisedCents,
			CanRelease: canRelease, SpentCents: r.SpentCents, Installments: []Installment{}, start: r.StartDate, end: r.EndDate})
		out.ApprovedCents += r.AssignedCents + r.PromisedCents
		out.CanRelease = out.CanRelease || canRelease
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

// installments mette a ogni anno le sue rate: quelle scritte, o la divisione in parti uguali finché nessuno le cambia. Un anno
// senza periodi non ha rate: i suoi soldi sono disponibili da subito, se l'organizzazione non li sblocca a mano.
func (s *Service) installments(ctx context.Context, q *fundsql.Queries, projectID string, m *ProjectMoney) error {
	periods, err := periodsByYear(ctx, q)
	if err != nil {
		return err
	}
	if m.InInstallments = len(periods) > 0; !m.InInstallments {
		return nil
	}
	manual, err := q.ManualTranches(ctx)
	if err != nil {
		return err
	}
	rows, err := q.Installments(ctx, projectID)
	if err != nil {
		return err
	}
	loose, err := q.LooseTranches(ctx, projectID)
	if err != nil {
		return err
	}
	inParts := func(y *MoneyYear) bool { return y.AssignedCents != 0 && (manual || len(periods[y.YearID]) > 0) }
	for i := range m.Years {
		if y := &m.Years[i]; !inParts(y) {
			y.ReleasedCents = y.AssignedCents
			loose -= y.AssignedCents
		}
	}
	loose = max(loose, 0)
	for i := range m.Years {
		y := &m.Years[i]
		if !inParts(y) {
			continue
		}
		y.EarlierCents = min(loose, y.AssignedCents)
		loose -= y.EarlierCents
		own := periods[y.YearID]
		if len(own) == 0 {
			own = []ReleasePeriod{newPeriod(y.start, y.end)}
		}
		var written []Installment
		for _, r := range rows {
			if r.YearID == y.YearID {
				written = append(written, Installment{Position: int(r.Position), AmountCents: r.AmountCents, ReleasedAt: r.ReleasedAt, ReleasedBy: r.ReleasedBy, due: r.DueOn, end: r.EndsOn})
			}
		}
		if y.saved = len(written) > 0; y.saved {
			y.Installments = follow(written, own)
			y.addExtra()
		} else {
			y.Installments = equalParts(y.AssignedCents-y.EarlierCents, own)
		}
		for i := range y.Installments {
			r := &y.Installments[i]
			r.DueOn, r.EndsOn = r.due.Format(time.DateOnly), r.end.Format(time.DateOnly)
		}
		y.settle()
	}
	return nil
}

// follow mette le rate scritte nei periodi di adesso, che la finanza può aver cambiato: quelle già sbloccate restano com'erano,
// le altre prendono le date del loro periodo. Un periodo in più porta una rata da riempire; una rata rimasta senza periodo se ne va
// se è vuota, altrimenti tiene le sue date finché qualcuno non ne sposta i soldi.
func follow(written []Installment, periods []ReleasePeriod) []Installment {
	out := make([]Installment, 0, max(len(written), len(periods)))
	last := 0
	for _, r := range written {
		last = max(last, r.Position)
		if r.ReleasedAt == nil {
			if r.Position <= len(periods) {
				r.due, r.end = periods[r.Position-1].start, periods[r.Position-1].end
			} else if r.AmountCents == 0 {
				continue
			}
		}
		out = append(out, r)
	}
	for i := last; i < len(periods); i++ {
		out = append(out, Installment{Position: i + 1, due: periods[i].start, end: periods[i].end})
	}
	return out
}

// addExtra aggiunge una rata per i soldi approvati quando quelle dell'anno erano già state date tutte: senza, nessuno potrebbe
// sbloccarli. Va dal giorno dopo l'ultima rata alla fine dell'anno, e si scrive quando qualcuno la sblocca.
func (y *MoneyYear) addExtra() {
	y.settle()
	last := y.Installments[len(y.Installments)-1]
	if y.MissingCents <= 0 || slices.ContainsFunc(y.Installments, func(r Installment) bool { return r.ReleasedAt == nil }) {
		return
	}
	due := last.end.AddDate(0, 0, 1)
	if due.After(y.end) {
		due = y.end
	}
	y.Installments = append(y.Installments, Installment{Position: last.Position + 1, AmountCents: y.MissingCents, due: due, end: y.end})
	y.saved = false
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

// equalParts divide i soldi in rate uguali a euro interi, una per periodo; l'ultima prende il resto.
func equalParts(cents int64, periods []ReleasePeriod) []Installment {
	each := cents / int64(len(periods)) / 100 * 100
	out := make([]Installment, len(periods))
	for i, p := range periods {
		out[i] = Installment{Position: i + 1, AmountCents: each, due: p.start, end: p.end}
	}
	out[len(out)-1].AmountCents = cents - each*int64(len(periods)-1)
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
		if !finance.CanGovern(a) {
			return nil, nil, engine.ErrForbidden
		}
		if !p.Open {
			return nil, nil, engine.InvalidCode("validation.projects.tranche_closed", "amount_cents", "il progetto è chiuso o annullato: non si sbloccano altri soldi")
		}
		return nil, nil, engine.ErrNotFound
	}
	for i := range m.Years {
		y := &m.Years[i]
		if y.YearID != yearID {
			continue
		}
		if !y.CanRelease {
			return nil, nil, engine.ErrForbidden
		}
		if len(y.Installments) > 0 {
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
			DueOn: r.due, EndsOn: r.end, AmountCents: r.AmountCents}); err != nil {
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
