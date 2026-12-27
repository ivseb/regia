package finance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Trasferimenti
// ---------------------------------------------------------------------

// Transfer è il trasferimento di budget tra due righe di budget approvate in un esercizio; Status è pending, approved o rejected.
// FromRestricted e ToRestricted nascondono il lato che è di una richiesta riservata.
type Transfer struct {
	ID          string `json:"id"`
	FromLineID  string `json:"from_line_id"`
	ToLineID    string `json:"to_line_id"`
	FromElement string `json:"from_element"`
	ToElement   string `json:"to_element"`
	// FromRestricted e ToRestricted: quel lato è di una richiesta riservata che chi guarda non vede.
	FromRestricted bool       `json:"from_restricted,omitempty"`
	ToRestricted   bool       `json:"to_restricted,omitempty"`
	FromCategory   string     `json:"from_category"`
	ToCategory     string     `json:"to_category"`
	FiscalYear     string     `json:"fiscal_year"`
	AmountCents    int64      `json:"amount_cents"`
	Reason         string     `json:"reason"`
	Status         string     `json:"status"` // pending | approved | rejected
	ApprovalID     *string    `json:"approval_request_id"`
	CreatedBy      *string    `json:"created_by"`
	CreatedAt      time.Time  `json:"created_at"`
	DecidedBy      *string    `json:"decided_by"`
	DecidedAt      *time.Time `json:"decided_at"`
	DecisionNote   *string    `json:"decision_note"`
}

// Transfers elenca i trasferimenti di budget di un esercizio.
func (s *Service) Transfers(ctx context.Context, tx pgx.Tx, fyID string) ([]Transfer, error) {
	rows, err := budgetsql.New(tx).ListBudgetTransfers(ctx, fyID)
	out := make([]Transfer, len(rows))
	for i, r := range rows {
		out[i] = Transfer{ID: r.ID, FromLineID: r.FromLineID, ToLineID: r.ToLineID, FromElement: r.FromElement, ToElement: r.ToElement,
			FromRestricted: r.FromRestricted, ToRestricted: r.ToRestricted, FromCategory: r.FromCategory, ToCategory: r.ToCategory,
			FiscalYear: r.FiscalYear, AmountCents: r.AmountCents, Reason: r.Reason, Status: r.Status, ApprovalID: r.ApprovalRequestID,
			CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, DecidedBy: r.DecidedBy, DecidedAt: r.DecidedAt, DecisionNote: r.DecisionNote}
	}
	return out, err
}

// TransferInput è la richiesta di trasferire AmountCents (centesimi) tra due righe di budget, con la motivazione.
type TransferInput struct {
	FromLineID  string `json:"from_line_id"`
	ToLineID    string `json:"to_line_id"`
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
}

// lineInfo: la riga deve stare in una versione approvata corrente (non una previsione).
type lineInfo struct {
	budgetID, area, elementID, fyID, status, kind string
	available                                     int64 // effettivo meno i trasferimenti in uscita in attesa
}

func lineOf(ctx context.Context, tx pgx.Tx, id string) (*lineInfo, error) {
	row, err := budgetsql.New(tx).LockTransferLine(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &lineInfo{budgetID: row.ID, area: sqlval.Deref(row.AllocationID), elementID: row.ElementID, fyID: row.FiscalYearID, status: row.Status, kind: row.Kind, available: row.Available}, err
}

// CreateTransfer sposta budget da una riga a un'altra (anche di un altro progetto) dello
// stesso esercizio, con motivazione. Secondo la politica "@budget_transfer" il
// trasferimento è applicato subito o va in approvazione (PMO oltre i 10 k€ di default).
func (s *Service) CreateTransfer(ctx context.Context, tx pgx.Tx, actor engine.Actor, in TransferInput) (*Transfer, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" {
		return nil, engine.Required("reason", "serve una motivazione")
	}
	if in.AmountCents <= 0 {
		return nil, engine.InvalidCode("validation.finance.amount_not_positive", "amount_cents", "l'importo deve essere positivo")
	}
	if in.FromLineID == in.ToLineID {
		return nil, engine.InvalidCode("validation.finance.transfer_line_same", "to_line_id", "la riga di destinazione deve essere diversa da quella di partenza")
	}
	from, to, err := transferLines(ctx, tx, in)
	if err != nil {
		return nil, err
	}
	if err := s.areaPays(ctx, tx, from, to, in.AmountCents); err != nil {
		return nil, err
	}
	el, err := s.eng.Get(ctx, tx, actor, from.elementID)
	if err != nil {
		return nil, err
	}
	if _, err := s.eng.Get(ctx, tx, actor, to.elementID); err != nil {
		return nil, err
	}
	id := db.NewID()
	q := budgetsql.New(tx)
	if err := q.InsertBudgetTransfer(ctx, budgetsql.InsertBudgetTransferParams{ID: id, FromLineID: in.FromLineID, ToLineID: in.ToLineID,
		AmountCents: in.AmountCents, Reason: in.Reason, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	reqID, err := s.ap.OpenSubject(ctx, tx, actor, el, subjectTrans, PolicyTransfer, "Trasferimento di budget", in.AmountCents)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(in.Reason))
	payload := budgetTransferPayload{FromLineID: in.FromLineID, ToLineID: in.ToLineID, AmountCents: in.AmountCents,
		FromElementID: from.elementID, ToElementID: to.elementID, ReasonSHA256: hex.EncodeToString(sum[:])}
	if reqID != "" {
		payload.ApprovalRequestID = &reqID
		if err := q.SetBudgetTransferApproval(ctx, budgetsql.SetBudgetTransferApprovalParams{ID: id, ApprovalRequestID: &reqID}); err != nil {
			return nil, err
		}
	}
	if err := audTyped(ctx, tx, actor, "budget.transfer", "budget_transfer", id, payload); err != nil {
		return nil, err
	}
	if reqID == "" {
		if err := s.decideTransfer(ctx, tx, actor, id, "approved", ""); err != nil {
			return nil, err
		}
	}
	return s.transfer(ctx, tx, id)
}

// areaPays controlla che l'area che paga il lavoro di arrivo abbia i soldi, quando non è la stessa che paga quello di partenza.
func (s *Service) areaPays(ctx context.Context, tx pgx.Tx, from, to *lineInfo, amount int64) error {
	if to.area == "" || to.area == from.area {
		return nil
	}
	return s.commitCheckWith(ctx, tx, to.budgetID, to.area, amount)
}

// transferLines legge le due righe di un trasferimento e controlla che siano approvate, dello stesso esercizio e che la
// riga di partenza abbia la disponibilità richiesta.
func transferLines(ctx context.Context, tx pgx.Tx, in TransferInput) (*lineInfo, *lineInfo, error) {
	from, err := lineOf(ctx, tx, in.FromLineID)
	if err != nil {
		return nil, nil, err
	}
	to, err := lineOf(ctx, tx, in.ToLineID)
	if err != nil {
		return nil, nil, err
	}
	if from == nil || to == nil {
		return nil, nil, engine.NotFound("from_line_id", "", "riga di budget inesistente")
	}
	if from.status != "approved" || to.status != "approved" || from.kind == "forecast" || to.kind == "forecast" {
		return nil, nil, engine.InvalidCode("validation.finance.transfer_only_approved_lines", "from_line_id", "si trasferisce solo tra righe di budget approvati correnti")
	}
	if from.fyID != to.fyID {
		return nil, nil, engine.InvalidCode("validation.finance.transfer_lines_same_year", "to_line_id", "le righe devono essere dello stesso esercizio")
	}
	if in.AmountCents > from.available {
		return nil, nil, engine.InvalidParams("validation.finance.transfer_insufficient", "amount_cents", map[string]any{"available": money(from.available)}, "disponibilità insufficiente sulla riga di partenza (%s)", money(from.available))
	}
	return from, to, nil
}

func (s *Service) transfer(ctx context.Context, tx pgx.Tx, id string) (*Transfer, error) {
	all, err := s.Transfers(ctx, tx, "")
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

func (s *Service) decideTransfer(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, outcome, note string) error {
	status := "rejected"
	if outcome == "approved" || outcome == "approved_with_conditions" {
		status = "approved"
	}
	q := budgetsql.New(tx)
	if t, err := q.BudgetTransferLines(ctx, id); err == nil && status == "approved" {
		from, err := lineOf(ctx, tx, t.FromLine)
		if err != nil {
			return err
		}
		to, err := lineOf(ctx, tx, t.ToLine)
		if err != nil {
			return err
		}
		if err := s.areaPays(ctx, tx, from, to, t.AmountCents); err != nil { // da quando è stato chiesto l'area può averli dati ad altri
			return err
		}
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err := q.DecideBudgetTransfer(ctx, budgetsql.DecideBudgetTransferParams{ID: id, Status: status, DecidedBy: sqlval.OptionalString(actor.MemberID),
		DecisionNote: sqlval.OptionalString(note)}); err != nil {
		return err
	}
	if status == "approved" {
		if elementID, err := q.BudgetTransferElement(ctx, id); err == nil {
			if err := withFinance(ctx, tx, func() error { return s.settleWork(ctx, tx, actor, elementID) }); err != nil { // se chi riceve è già finito tiene solo ciò che gli serve
				return err
			}
			if err := s.changed(ctx, tx, actor, elementID); err != nil {
				return err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	return audTyped(ctx, tx, actor, "budget.transfer."+status, "budget_transfer", id, struct {
		Outcome string `json:"outcome"`
	}{outcome})
}

func (s *Service) closeTransfer(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, outcome, comment string) error {
	if outcome == "cancelled" {
		return s.withdrawTransfer(ctx, tx, actor, reqID, comment)
	}
	id, err := budgetsql.New(tx).PendingBudgetTransferByRequest(ctx, reqID)
	if errors.Is(err, pgx.ErrNoRows) {
		// Non è un trasferimento tra righe di budget: può esserlo tra stanziamenti.
		_, err := s.closeAllocTransfer(ctx, tx, actor, reqID, outcome, comment)
		return err
	}
	if err != nil {
		return err
	}
	return s.decideTransfer(ctx, tx, actor, id, outcome, comment)
}

// withdrawTransfer: chi l'ha chiesto ritira il trasferimento (tra righe di budget o tra stanziamenti)
// prima della decisione (approval.Service.Withdraw). Non è respinto: risulta ritirato e non conta.
func (s *Service) withdrawTransfer(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, reason string) error {
	var ids []string
	err := withFinance(ctx, tx, func() error {
		q := budgetsql.New(tx)
		var err error
		if ids, err = q.CancelBudgetTransfers(ctx, budgetsql.CancelBudgetTransfersParams{ApprovalRequestID: &reqID,
			DecidedBy: sqlval.OptionalString(actor.MemberID), DecisionNote: sqlval.OptionalString(reason)}); err != nil {
			return err
		}
		more, err := q.CancelAllocationTransfers(ctx, budgetsql.CancelAllocationTransfersParams{ApprovalRequestID: &reqID,
			DecidedBy: sqlval.OptionalString(actor.MemberID), DecisionNote: sqlval.OptionalString(reason)})
		ids = append(ids, more...)
		return err
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := audTyped(ctx, tx, actor, "budget.transfer.cancelled", "budget_transfer", id, struct {
			Reason            string `json:"reason"`
			ApprovalRequestID string `json:"approval_request_id"`
		}{reason, reqID}); err != nil {
			return err
		}
	}
	return nil
}

// PreviewTransfer dice, senza creare nulla, chi dovrà approvare il trasferimento; serve il permesso di scrittura sulla finanza e un importo positivo.
// ErrNotFound se la riga di partenza non esiste.
func (s *Service) PreviewTransfer(ctx context.Context, tx pgx.Tx, a engine.Actor, in TransferInput) (*approval.Route, error) {
	if e := requireWrite(a); e != nil {
		return nil, e
	}
	if in.AmountCents <= 0 || s.ap == nil {
		return nil, engine.Invalid("amount", "Importo non valido")
	}
	id, err := budgetsql.New(tx).TransferLineElement(ctx, in.FromLineID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	el, e := s.eng.Get(ctx, tx, a, id)
	if e != nil {
		return nil, e
	}
	return s.ap.Preview(ctx, tx, a, el, PolicyTransfer, in.AmountCents)
}
