package finance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/db"
)

// ---------------------------------------------------------------------
// Esercizi
// ---------------------------------------------------------------------

// FiscalYear è un esercizio fiscale con il plafond e i totali dei budget (centesimi): AllocatedCents sono i budget approvati,
// RequestedCents quelli in lavorazione, ResidualCents il plafond meno gli approvati (nil senza plafond).
type FiscalYear struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Start         string `json:"start_date"`
	End           string `json:"end_date"`
	Status        string `json:"status"`
	EnvelopeCents *int64 `json:"envelope_cents"`
	// AllocatedCents: somma dei budget approvati correnti; RequestedCents: quelli in lavorazione.
	AllocatedCents int64  `json:"allocated_cents"`
	RequestedCents int64  `json:"requested_cents"`
	ResidualCents  *int64 `json:"residual_cents"`
	Budgets        int    `json:"budgets"`
}

// FiscalYears elenca gli esercizi con i totali calcolati.
func (s *Service) FiscalYears(ctx context.Context, tx pgx.Tx) ([]FiscalYear, error) {
	rows, err := structuresql.New(tx).FiscalYears(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]FiscalYear, 0, len(rows))
	for _, r := range rows {
		f := FiscalYear{ID: r.ID, Name: r.Name, Start: r.StartDate.Format(time.DateOnly), End: r.EndDate.Format(time.DateOnly), Status: r.Status,
			EnvelopeCents: r.EnvelopeCents, AllocatedCents: r.Allocated, RequestedCents: r.Requested, Budgets: int(r.Budgets)}
		if f.EnvelopeCents != nil {
			v := *f.EnvelopeCents - f.AllocatedCents
			f.ResidualCents = &v
		}
		out = append(out, f)
	}
	return out, nil
}

// FiscalYearInput è la creazione o la modifica di un esercizio: un campo nil resta invariato; ClearEnvelope toglie il plafond.
type FiscalYearInput struct {
	Name          *string `json:"name"`
	Start         *string `json:"start_date"`
	End           *string `json:"end_date"`
	Status        *string `json:"status"` // planning | open | closed
	EnvelopeCents *int64  `json:"envelope_cents"`
	ClearEnvelope bool    `json:"clear_envelope"`
}

// SaveFiscalYear crea (id vuoto) o modifica un esercizio. Gli esercizi non si sovrappongono.
func (s *Service) SaveFiscalYear(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in FiscalYearInput) (*FiscalYear, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	var cur fiscalYearState
	q := structuresql.New(tx)
	if id != "" {
		row, err := q.LockFiscalYear(ctx, id)
		cur.name, cur.start, cur.end, cur.status, cur.env = row.Name, row.StartDate, row.EndDate, row.Status, row.EnvelopeCents
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
	} else {
		cur.status = "open"
		if in.Name == nil || in.Start == nil || in.End == nil {
			return nil, engine.Required("name", "servono nome, inizio e fine dell'esercizio")
		}
	}
	if err := cur.apply(in); err != nil {
		return nil, err
	}
	var err error
	overlap, err := q.FiscalYearOverlaps(ctx, structuresql.FiscalYearOverlapsParams{ID: id, StartDate: cur.start, EndDate: cur.end})
	if err != nil {
		return nil, err
	}
	if overlap {
		return nil, engine.InvalidCode("validation.finance.year_overlap", "start_date", "l'esercizio si sovrappone a un altro")
	}
	action := "fiscal_year.update"
	if id == "" {
		id, action = db.NewID(), "fiscal_year.create"
		err = q.InsertFiscalYear(ctx, structuresql.InsertFiscalYearParams{ID: id, Name: cur.name, StartDate: cur.start, EndDate: cur.end,
			Status: cur.status, EnvelopeCents: cur.env})
		if err == nil {
			err = q.CopyReleasePeriods(ctx, id)
		}
	} else {
		err = q.UpdateFiscalYear(ctx, structuresql.UpdateFiscalYearParams{ID: id, Name: cur.name, StartDate: cur.start, EndDate: cur.end,
			Status: cur.status, EnvelopeCents: cur.env})
	}
	if err != nil {
		if isUnique(err) {
			return nil, engine.Duplicate("name", "esiste già un esercizio con questo nome")
		}
		return nil, err
	}
	if err := s.audTyped(ctx, tx, actor, action, "fiscal_year", id, fiscalYearAudit{Start: cur.start.Format(time.DateOnly),
		End: cur.end.Format(time.DateOnly), Status: cur.status, EnvelopeCents: cur.env}); err != nil {
		return nil, err
	}
	if err := s.syncFiscalYearEnvelope(ctx, tx, actor, id, action, in, cur); err != nil {
		return nil, err
	}
	fys, err := s.FiscalYears(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range fys {
		if fys[i].ID == id {
			return &fys[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

// fiscalYearState è lo stato di un esercizio mentre lo si modifica: i valori attuali su cui si applicano i campi presenti nella richiesta.
type fiscalYearState struct {
	name, status string
	start, end   time.Time
	env          *int64
}

// apply riporta sullo stato i campi presenti nella richiesta, controllando nome, date, stato e plafond.
func (cur *fiscalYearState) apply(in FiscalYearInput) error {
	var err error
	if in.Name != nil {
		cur.name = strings.TrimSpace(*in.Name)
		if cur.name == "" {
			return engine.Required("name", "serve un nome")
		}
	}
	if in.Start != nil {
		if cur.start, err = parseDate("start_date", *in.Start); err != nil {
			return err
		}
	}
	if in.End != nil {
		if cur.end, err = parseDate("end_date", *in.End); err != nil {
			return err
		}
	}
	if !cur.end.After(cur.start) {
		return engine.InvalidCode("validation.finance.end_before_start", "end_date", "la fine deve seguire l'inizio")
	}
	if in.Status != nil {
		switch *in.Status {
		case "planning", "open", "closed":
			cur.status = *in.Status
		default:
			return engine.InvalidValue("status", "stato non ammesso (planning, open, closed)")
		}
	}
	if in.EnvelopeCents != nil {
		if *in.EnvelopeCents < 0 {
			return engine.InvalidCode("validation.not_negative", "envelope_cents", "il budget dell'anno non può essere negativo")
		}
		cur.env = in.EnvelopeCents
	}
	if in.ClearEnvelope {
		cur.env = nil
	}
	return nil
}

// syncFiscalYearEnvelope tiene allineata la radice dell'albero degli stanziamenti al plafond dell'esercizio e collega e sincronizza il portafoglio.
func (s *Service) syncFiscalYearEnvelope(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, action string, in FiscalYearInput, cur fiscalYearState) error {
	if cur.env != nil && cur.status != "closed" && (action == "fiscal_year.create" || in.EnvelopeCents != nil) {
		// Il plafond è la radice dell'albero degli stanziamenti.
		if err := s.rootFromEnvelope(ctx, tx, actor, id, *cur.env); err != nil {
			return err
		}
	}
	if err := s.autoLinkPortfolio(ctx, tx, actor, id, cur.env); err != nil {
		return err
	}
	if err := s.syncPortfolio(ctx, tx, actor, id); err != nil {
		return err
	}
	return nil
}
