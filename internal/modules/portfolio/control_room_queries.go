package portfolio

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/portfolio/internal/portfoliosql"
)

// Plafond è il plafond dell'esercizio con cui si confrontano le richieste (vedi PlafondOf).
type Plafond struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	EnvelopeCents  int64  `json:"envelope_cents"`
	AllocatedCents int64  `json:"allocated_cents"`
	ResidualCents  int64  `json:"residual_cents"`
	Linked         bool   `json:"linked"` // l'esercizio alimenta già la graduatoria
	Basis          string `json:"basis"`  // envelope | residual
}

// PlafondOf legge il plafond dell'esercizio collegato alla graduatoria o, in mancanza, di quello in corso, altrimenti
// del prossimo; nil se nessuno di questi ha un plafond.
func PlafondOf(ctx context.Context, tx pgx.Tx) (*Plafond, error) {
	r, err := portfoliosql.New(tx).PlafondOf(ctx)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if r.EnvelopeCents == nil {
		return nil, nil
	}
	pl := Plafond{ID: r.ID, Name: r.Name, EnvelopeCents: *r.EnvelopeCents, AllocatedCents: r.AllocatedCents, Linked: r.Linked, Basis: r.Basis}
	pl.ResidualCents = pl.EnvelopeCents - pl.AllocatedCents // anche negativo: è lo stesso numero di «Finanza»
	return &pl, nil
}

// MeetingReview è l'esito di una revisione di una richiesta (tipo, fase, esito, polarità), come la mostra la
// scheda per la seduta del portafoglio.
type MeetingReview struct {
	Type     string  `json:"type"`
	Stage    string  `json:"stage"`
	Outcome  *string `json:"outcome"`
	Polarity *string `json:"polarity"`
}

// MeetingRequirements conta i requisiti di una richiesta e quanti sono già verificati, per la scheda della
// seduta.
type MeetingRequirements struct {
	Total    int `json:"total"`
	Verified int `json:"verified"`
}

// RequestUnitSponsor sono l'unità richiedente e gli sponsor (persone, gruppi o unità) di una richiesta.
type RequestUnitSponsor struct{ ID, Unit, Sponsor string }

// RequestUnitSponsors legge unità richiedente e sponsor delle richieste indicate.
func RequestUnitSponsors(ctx context.Context, tx pgx.Tx, ids []string) ([]RequestUnitSponsor, error) {
	rows, err := portfoliosql.New(tx).RequestUnitSponsors(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]RequestUnitSponsor, len(rows))
	for i, r := range rows {
		out[i] = RequestUnitSponsor(r)
	}
	return out, nil
}

// RequestDependencies dà, per ogni richiesta indicata, le richieste da cui dipende (relazione «depends_on», anche
// attraverso gli impatti), senza elementi riservati che chi legge non vede e senza auto-dipendenze.
func RequestDependencies(ctx context.Context, tx pgx.Tx, ids []string) (map[string][]string, error) {
	rows, err := portfoliosql.New(tx).RequestDependencies(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, r := range rows {
		if r.Source != r.Target {
			out[r.Source] = append(out[r.Source], r.Target)
		}
	}
	return out, nil
}

// PlannedReleaseDates dà, per ogni richiesta indicata, la prima data di rilascio pianificata.
func PlannedReleaseDates(ctx context.Context, tx pgx.Tx, ids []string) (map[string]string, error) {
	rows, err := portfoliosql.New(tx).PlannedReleaseDates(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range rows {
		out[r.RequestID] = r.Day
	}
	return out, nil
}

// FirstProductionDays dà, per ogni richiesta indicata, il primo giorno in produzione.
func FirstProductionDays(ctx context.Context, tx pgx.Tx, ids []string) (map[string]string, error) {
	rows, err := portfoliosql.New(tx).FirstProductionDays(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range rows {
		out[r.RequestID] = r.Day
	}
	return out, nil
}

// MeetingReviewsOf dà le valutazioni non annullate né superate delle richieste indicate, per richiesta.
func MeetingReviewsOf(ctx context.Context, tx pgx.Tx, ids []string) (map[string][]MeetingReview, error) {
	rows, err := portfoliosql.New(tx).MeetingReviews(ctx, ids)
	if err != nil {
		return nil, err
	}
	rev := map[string][]MeetingReview{}
	for _, r := range rows {
		rev[r.RequestID] = append(rev[r.RequestID], MeetingReview{Type: r.Type, Stage: r.Stage, Outcome: r.OutcomeLabel, Polarity: r.OutcomePolarity})
	}
	return rev, nil
}

// MeetingRequirementsOf conta, per richiesta, i requisiti applicabili e quelli verificati.
func MeetingRequirementsOf(ctx context.Context, tx pgx.Tx, ids []string) (map[string]MeetingRequirements, error) {
	rows, err := portfoliosql.New(tx).MeetingRequirements(ctx, ids)
	if err != nil {
		return nil, err
	}
	req := map[string]MeetingRequirements{}
	for _, r := range rows {
		req[r.RequestID] = MeetingRequirements{Total: int(r.Total), Verified: int(r.Verified)}
	}
	return req, nil
}

// PageRefByTitle dà il riferimento della pagina con quel titolo nello spazio, se c'è; pgx.ErrNoRows altrimenti.
func PageRefByTitle(ctx context.Context, tx pgx.Tx, spaceKey, title, pageType string) (string, error) {
	return portfoliosql.New(tx).PageRefByTitle(ctx, portfoliosql.PageRefByTitleParams{SpaceKey: spaceKey, Title: title, PageType: pageType})
}

// UnitName è il nome dell'unità organizzativa con quell'identificativo; pgx.ErrNoRows se non esiste.
func UnitName(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	return portfoliosql.New(tx).UnitName(ctx, id)
}

// AllocationOf dà l'identificativo dello stanziamento non archiviato dell'unità nel periodo; pgx.ErrNoRows se non c'è.
func AllocationOf(ctx context.Context, tx pgx.Tx, periodID, unitID string) (string, error) {
	return portfoliosql.New(tx).AllocationOf(ctx, portfoliosql.AllocationOfParams{PeriodID: periodID, UnitID: unitID})
}

// AreaPeriod è un periodo in cui la finanza ha assegnato un budget ad almeno un'area.
type AreaPeriod struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	FiscalYear string `json:"fiscal_year"`
}

// AreaPeriods elenca i periodi con un budget assegnato alle aree e quello da proporre per primo (vuoto se non ce ne sono).
func AreaPeriods(ctx context.Context, tx pgx.Tx) (periods []AreaPeriod, first string, err error) {
	rows, err := portfoliosql.New(tx).AreaPeriods(ctx)
	if err != nil {
		return nil, "", err
	}
	periods = make([]AreaPeriod, len(rows))
	for i, r := range rows {
		periods[i] = AreaPeriod{ID: r.ID, Name: r.Name, FiscalYear: r.FiscalYear}
		if r.Preference == 1 {
			first = r.ID
		}
	}
	return periods, first, nil
}
