package asks

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/asks/internal/asksql"
	"regia/internal/platform/sqlval"
)

// View è una domanda di soldi come la legge chi segue il lavoro: quanto, perché, a che punto è e chi deve firmare.
type View struct {
	ID        string `json:"id"`
	Origin    string `json:"origin"`
	SourceID  string `json:"source_id"`
	ProjectID string `json:"project_id"`
	// DeltaCents: quanto si chiede in più, o in meno con il segno.
	DeltaCents int64     `json:"delta_cents"`
	ExtraDays  int       `json:"extra_days"`
	Reason     string    `json:"reason"`
	Status     string    `json:"status"`
	AskedBy    string    `json:"asked_by"`
	AskedAt    time.Time `json:"asked_at"`
	// WaitingOn: chi deve firmare adesso.
	WaitingOn []string `json:"waiting_on"`
	// Blocked: perché la nuova versione del budget non è partita.
	Blocked *Blocked `json:"blocked"`
	// GrantedCents: quanto è stato approvato; può essere meno di quanto chiesto.
	GrantedCents *int64     `json:"granted_cents"`
	DecisionNote string     `json:"decision_note"`
	DecidedAt    *time.Time `json:"decided_at"`
	// CanAnswer: chi guarda gestisce i budget, e la domanda aspetta lui.
	CanAnswer bool `json:"can_answer"`
}

// Of elenca le domande di un progetto o di una richiesta: quelle aperte e quelle decise nell'ultimo mese, dalla più recente. Chi
// chiama ha già controllato che l'elemento si possa leggere.
func (s *Service) Of(ctx context.Context, tx pgx.Tx, a engine.Actor, elementID string) ([]View, error) {
	rows, err := asksql.New(tx).AsksOfWork(ctx, elementID)
	if err != nil {
		return nil, err
	}
	out := make([]View, len(rows))
	for i, r := range rows {
		why, err := readBlocked(r.BlockedCode, r.BlockedParams)
		if err != nil {
			return nil, err
		}
		out[i] = View{ID: r.ID, Origin: r.Origin, SourceID: r.SourceID, ProjectID: r.ProjectID, DeltaCents: r.DeltaCents, ExtraDays: int(r.ExtraDays), Reason: r.Reason,
			Status: r.Status, AskedBy: r.AskedByName, AskedAt: r.AskedAt, WaitingOn: []string{}, Blocked: why, GrantedCents: r.GrantedCents,
			DecisionNote: r.DecisionNote, DecidedAt: r.DecidedAt, CanAnswer: r.Status == StatusToSend && finance.CanGovern(a)}
		if r.ApprovalRequestID != nil {
			if out[i].WaitingOn, err = s.ap.SignersNow(ctx, tx, *r.ApprovalRequestID); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// Signed è la domanda vista da chi firma la versione del budget che ne è nata.
type Signed struct {
	Origin       string `json:"origin"`
	SourceID     string `json:"-"`
	DeltaCents   int64  `json:"delta_cents"`
	ExtraDays    int    `json:"extra_days"`
	Reason       string `json:"reason"`
	AskedBy      string `json:"asked_by"`
	ProjectKey   string `json:"project_key"`
	ProjectTitle string `json:"project_title"`
}

// OfApproval è la domanda da cui nasce il budget di una richiesta di approvazione; nil se non nasce da una domanda.
func (s *Service) OfApproval(ctx context.Context, tx pgx.Tx, requestID string) (*Signed, error) {
	r, err := asksql.New(tx).AskOfRequest(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &Signed{Origin: r.Origin, SourceID: r.SourceID, DeltaCents: r.DeltaCents, ExtraDays: int(r.ExtraDays), Reason: r.Reason, AskedBy: r.AskedByName,
		ProjectKey: r.ProjectKey, ProjectTitle: r.ProjectTitle}, err
}

// Waiting è una domanda ferma, per «Da fare» di chi gestisce i budget.
type Waiting struct {
	ID, ElementID, ElementKey, ElementTitle, AskedBy, Reason string
	DeltaCents                                               int64
	AskedAt                                                  time.Time
	Blocked                                                  *Blocked
}

// ToSend elenca le domande da riprendere, se chi guarda gestisce i budget.
func ToSend(ctx context.Context, tx pgx.Tx, a engine.Actor) ([]Waiting, error) {
	if !finance.CanGovern(a) {
		return nil, nil
	}
	rows, err := asksql.New(tx).AsksToSend(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Waiting, len(rows))
	for i, r := range rows {
		why, err := readBlocked(r.BlockedCode, r.BlockedParams)
		if err != nil {
			return nil, err
		}
		out[i] = Waiting{ID: r.ID, ElementID: r.ElementID, ElementKey: sqlval.Deref(r.Ref), ElementTitle: r.Title, AskedBy: r.AskedByName, Reason: r.Reason,
			DeltaCents: r.DeltaCents, AskedAt: r.AskedAt, Blocked: why}
	}
	return out, nil
}
