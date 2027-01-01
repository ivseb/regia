// Package asks porta a una firma i soldi chiesti in più, o in meno, per un lavoro già approvato.
//
// Li chiede il business quando il progetto torna alla richiesta, o chi guida il progetto con una variazione: nessuno dei due
// scrive i budget. Regia prepara per loro una nuova versione, quella in vigore più la differenza, e la manda alla sua catena di
// firme. Finché non è firmata il progetto continua con i soldi di prima. Se la versione non può partire (manca chi firma, il
// fondo non ha abbastanza soldi, ce n'è già una in corso) la domanda resta da inviare con il motivo, e la riprende chi gestisce
// i budget. Chi ha fatto la domanda sa com'è finita attraverso la sua Source.
package asks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/engine/visibility"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/asks/internal/asksql"
	"regia/internal/modules/finance/internal/workmoney"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

const (
	// OriginBusiness: la domanda nasce dalla decisione del business su un progetto tornato alla richiesta.
	OriginBusiness = "business"
	// OriginChange: la domanda nasce da una variazione del progetto.
	OriginChange = "change"

	// StatusToSend: la versione del budget non è partita, o è tornata indietro; la riprende chi gestisce i budget.
	StatusToSend = "to_send"
	// StatusSubmitted: la versione aspetta la firma.
	StatusSubmitted = "submitted"
	// StatusApproved: i soldi ci sono.
	StatusApproved = "approved"
	// StatusRejected: restano i soldi di prima.
	StatusRejected = "rejected"
	// StatusWithdrawn: la domanda è stata ritirata, o il lavoro annullato.
	StatusWithdrawn = "withdrawn"
)

// Source è chi ha fatto la domanda e aspetta di sapere com'è andata.
type Source interface {
	// Sent: la versione aspetta la firma in questa richiesta di approvazione.
	Sent(ctx context.Context, tx pgx.Tx, actor engine.Actor, sourceID, requestID string) error
	// Back: la versione è tornata da inviare, con il motivo.
	Back(ctx context.Context, tx pgx.Tx, actor engine.Actor, sourceID string, why Blocked) error
	// Closed: com'è finita (StatusApproved, StatusRejected o StatusWithdrawn).
	Closed(ctx context.Context, tx pgx.Tx, actor engine.Actor, sourceID, status, note string) error
}

// Blocked è il motivo per cui la versione non è partita: il codice dell'errore e i suoi parametri.
type Blocked struct {
	Code string `json:"code"`
	// Params: i valori del messaggio, diversi per ogni errore; detail è il testo di riserva.
	Params map[string]string `json:"params,omitempty"`
	// Err: l'errore da cui nasce, per chi invia a mano e deve leggerlo subito.
	Err error `json:"-"`
}

// Service prepara le versioni e ne segue l'esito.
type Service struct {
	eng     *engine.Service
	ap      *approval.Service
	fin     *finance.Service
	sources map[string]Source
}

// Register crea il servizio e lo collega alla finanza, che gli dice che cosa succede alle versioni, e ai passaggi di fase: un
// lavoro annullato non chiede più soldi.
func Register(eng *engine.Service, ap *approval.Service, fin *finance.Service) *Service {
	s := &Service{eng: eng, ap: ap, fin: fin, sources: map[string]Source{}}
	fin.Asks = follower{s}
	eng.OnTransition(s.workClosed)
	eng.OnCorrected(s.workClosed)
	return s
}

// For registra chi fa le domande di una certa origine.
func (s *Service) For(origin string, src Source) { s.sources[origin] = src }

// Input è la domanda: quanti soldi in più (o in meno, con il segno) e perché.
type Input struct {
	Origin    string
	SourceID  string
	ProjectID string
	// RequestID: la richiesta da cui viene la domanda; vuoto se la fa il progetto.
	RequestID  string
	DeltaCents int64
	ExtraDays  int
	Reason     string
}

// Answer dice subito com'è andata.
type Answer struct {
	// None: il progetto non ha nessun budget da rivedere, e la domanda non è nata.
	None   bool   `json:"-"`
	Status string `json:"status"`
	// Blocked: perché la versione non è partita.
	Blocked *Blocked `json:"blocked"`
}

// InForce è quanto ha il progetto in tutto, anni dopo compresi; falso se non ha un budget approvato.
func (s *Service) InForce(ctx context.Context, tx pgx.Tx, projectID string) (cents int64, found bool, err error) {
	err = visibility.WithFullView(ctx, tx, func() error {
		row, err := asksql.New(tx).InForce(ctx, projectID)
		cents, found = row.Cents, row.Found
		return err
	})
	return cents, found, err
}

// Ask fa nascere la domanda e prova a mandare la nuova versione del budget alla firma, a nome di chi chiede. Non fallisce se la
// versione non può partire: la domanda resta da inviare. Il diritto di chiedere lo ha già controllato chi chiama.
//
// Chi chiede può non vedere il progetto, o la richiesta che ne tiene i soldi: la domanda li riguarda lo stesso.
func (s *Service) Ask(ctx context.Context, tx pgx.Tx, a engine.Actor, in Input) (out *Answer, err error) {
	err = visibility.WithFullView(ctx, tx, func() error {
		out, err = s.ask(ctx, tx, a, in)
		return err
	})
	return out, err
}

func (s *Service) ask(ctx context.Context, tx pgx.Tx, a engine.Actor, in Input) (*Answer, error) {
	q := asksql.New(tx)
	if open, err := q.OpenAskOfSource(ctx, in.SourceID); err == nil {
		return s.again(ctx, tx, a, open, in)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if found, err := q.HasBudget(ctx, in.ProjectID); err != nil || !found {
		return &Answer{None: true}, err
	}
	owner := in.ProjectID
	if in.RequestID != "" {
		carries, err := q.CarriesRequest(ctx, asksql.CarriesRequestParams{ProjectID: in.ProjectID, RequestID: in.RequestID})
		if err != nil {
			return nil, err
		}
		if carries {
			owner = in.RequestID
		}
	}
	id, err := q.AddAsk(ctx, asksql.AddAskParams{Origin: in.Origin, SourceID: in.SourceID, ElementID: owner, ProjectID: in.ProjectID, DeltaCents: in.DeltaCents,
		ExtraDays: int32(in.ExtraDays), Reason: in.Reason, AskedBy: sqlval.OptionalString(a.MemberID)})
	if err != nil {
		return nil, err
	}
	if err := record(ctx, tx, a, "budget.ask", id, askRecord{Origin: in.Origin, ElementID: owner, ProjectID: in.ProjectID, DeltaCents: in.DeltaCents, Reason: in.Reason}); err != nil {
		return nil, err
	}
	return s.send(ctx, tx, a, id, true)
}

// again riprova una domanda già nata. Se la versione non c'è ancora la differenza è quella di adesso: il budget in vigore può
// essere cambiato nel frattempo.
func (s *Service) again(ctx context.Context, tx pgx.Tx, a engine.Actor, row asksql.BudgetAsk, in Input) (*Answer, error) {
	if row.Status == StatusSubmitted {
		return &Answer{Status: row.Status}, nil
	}
	if row.BudgetID == nil {
		if err := asksql.New(tx).SetAskDelta(ctx, asksql.SetAskDeltaParams{ID: row.ID, DeltaCents: in.DeltaCents, Reason: in.Reason}); err != nil {
			return nil, err
		}
	}
	return s.send(ctx, tx, a, row.ID, true)
}

// Withdraw ritira la domanda ancora aperta di questa origine: chi doveva firmare non la trova più e la versione preparata
// sparisce. Falso se non c'era una domanda aperta.
func (s *Service) Withdraw(ctx context.Context, tx pgx.Tx, a engine.Actor, sourceID, reason string) (found bool, err error) {
	err = visibility.WithFullView(ctx, tx, func() error {
		row, err := asksql.New(tx).OpenAskOfSource(ctx, sourceID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		return s.withdraw(ctx, tx, a, row, reason)
	})
	return found, err
}

func (s *Service) withdraw(ctx context.Context, tx pgx.Tx, a engine.Actor, row asksql.BudgetAsk, reason string) error {
	// Prima la domanda e poi la versione: così la finanza, ritirandola, non trova più nessuno che la aspetta.
	if err := s.close(ctx, tx, a, row, StatusWithdrawn, nil, reason); err != nil {
		return err
	}
	return s.dropVersion(ctx, tx, a, row, reason)
}

// dropVersion ritira dalla firma la versione nata da una domanda che non vale più, ed elimina la bozza.
func (s *Service) dropVersion(ctx context.Context, tx pgx.Tx, a engine.Actor, row asksql.BudgetAsk, reason string) error {
	if row.BudgetID == nil {
		return nil
	}
	q := asksql.New(tx)
	b, err := q.BudgetTotal(ctx, *row.BudgetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if b.Status == "submitted" && b.ApprovalRequestID != nil {
		if err := s.ap.WithdrawWithElement(ctx, tx, a, *b.ApprovalRequestID, reason); err != nil {
			return err
		}
	}
	return q.DropDraft(ctx, *row.BudgetID)
}

// close chiude la domanda e la registra.
func (s *Service) close(ctx context.Context, tx pgx.Tx, a engine.Actor, row asksql.BudgetAsk, status string, granted *int64, note string) error {
	if err := asksql.New(tx).CloseAsk(ctx, asksql.CloseAskParams{ID: row.ID, Status: status, GrantedCents: granted, Note: note,
		DecidedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return err
	}
	done := askRecord{Origin: row.Origin, ElementID: row.ElementID, ProjectID: row.ProjectID, DeltaCents: row.DeltaCents, Status: status, GrantedCents: granted, Reason: note}
	// Una variazione del progetto ha già la sua storia, e il suo importo lo legge solo chi vede il budget.
	for _, id := range slices.Compact([]string{row.ProjectID, row.ElementID}) {
		if row.Origin == OriginChange {
			break
		}
		if err := engine.AddActivity(ctx, tx, id, a.MemberID, "project", "money_ask", done, nil); err != nil {
			return err
		}
	}
	return record(ctx, tx, a, "budget.ask.closed", row.ID, done)
}

// finish chiude la domanda con l'esito, lo dice a chi l'ha fatta e avvisa chi aspettava i soldi.
func (s *Service) finish(ctx context.Context, tx pgx.Tx, a engine.Actor, row asksql.BudgetAsk, status string, granted *int64, note string) error {
	if err := s.close(ctx, tx, a, row, status, granted, note); err != nil {
		return err
	}
	if src := s.sources[row.Origin]; src != nil {
		if err := src.Closed(ctx, tx, a, row.SourceID, status, note); err != nil {
			return err
		}
	}
	n := moneyNotice{Event: notify.MoneyRefusedEvent, AmountCents: row.DeltaCents, AskedCents: row.DeltaCents, Note: note}
	switch {
	case status == StatusWithdrawn:
		return nil
	case status == StatusApproved:
		n.Event = notify.MoneyGrantedEvent
		if granted != nil {
			n.AmountCents = *granted
		}
	}
	var also []string
	if row.AskedBy != nil {
		also = append(also, *row.AskedBy)
	}
	return workmoney.Tell(ctx, tx, a, row.ElementID, also, n)
}

// workClosed ritira le domande di un lavoro annullato, e quelle non ancora partite di un lavoro finito.
func (s *Service) workClosed(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	return visibility.WithFullView(ctx, tx, func() error { return s.withdrawClosed(ctx, tx, ev) })
}

func (s *Service) withdrawClosed(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	q := asksql.New(tx)
	category, err := q.Category(ctx, ev.Element.ID)
	if err != nil || (category != "cancelled" && category != "done") {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	rows, err := q.OpenAsksOfWork(ctx, ev.Element.ID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if category == "done" && row.Status == StatusSubmitted {
			continue // un budget approvato dopo la fine copre ciò che è già speso
		}
		reason := "Il lavoro è stato chiuso"
		if err := s.withdraw(ctx, tx, ev.Actor, row, reason); err != nil {
			return err
		}
		if src := s.sources[row.Origin]; src != nil {
			if err := src.Closed(ctx, tx, ev.Actor, row.SourceID, StatusWithdrawn, reason); err != nil {
				return err
			}
		}
	}
	return nil
}

type askRecord struct {
	Origin       string `json:"origin"`
	ElementID    string `json:"element_id"`
	ProjectID    string `json:"project_id,omitempty"`
	DeltaCents   int64  `json:"delta_cents"`
	Status       string `json:"status,omitempty"`
	GrantedCents *int64 `json:"granted_cents,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

type moneyNotice struct {
	Event       string `json:"event"`
	AmountCents int64  `json:"amount_cents"`
	AskedCents  int64  `json:"asked_cents"`
	Note        string `json:"note,omitempty"`
}

func record(ctx context.Context, tx pgx.Tx, a engine.Actor, action, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "budget_ask", EntityID: id, ActorAccountID: a.AccountID,
		ActorMemberID: a.MemberID, IP: a.IP}, payload)
}

// blockedBy trasforma un errore di validazione nel motivo da mostrare; gli altri errori restano tali.
func blockedBy(err error) (*Blocked, error) {
	var ve *engine.ValidationError
	if !errors.As(err, &ve) {
		return nil, err
	}
	b := &Blocked{Code: ve.Code, Params: map[string]string{"detail": ve.Msg}, Err: ve}
	if b.Code == "" {
		b.Code = "validation"
	}
	for k, v := range ve.Params {
		b.Params[k] = fmt.Sprint(v)
	}
	return b, nil
}

func readBlocked(code *string, params []byte) (*Blocked, error) {
	if code == nil {
		return nil, nil
	}
	b := &Blocked{Code: *code}
	if len(params) == 0 {
		return b, nil
	}
	return b, json.Unmarshal(params, &b.Params)
}
