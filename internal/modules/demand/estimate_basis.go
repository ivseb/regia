package demand

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/requestsql"
	"regia/internal/platform/sqlval"
)

// Se qualcuno che conosce il lavoro ha confermato la stima. Vuoto: l'organizzazione non ha un ruolo che la verifica, o una
// stima non c'è; allora della verifica non si parla.
const (
	EstimateVerified   = "verified"
	EstimateUnverified = "unverified"
	// EstimateChanged: qualcuno l'aveva confermata, poi gli importi sono cambiati.
	EstimateChanged = "changed"
)

// EstimateBasis è la stima accanto a cui si legge un importo: da quanto a quanto, e chi l'ha confermata.
type EstimateBasis struct {
	LowCents   *int64 `json:"estimate_low_cents"`
	HighCents  *int64 `json:"estimate_high_cents"`
	Check      string `json:"estimate_check,omitempty"`
	VerifiedBy string `json:"verified_by,omitempty"`

	verifier string // la persona, per avvisarla
}

// verifiesEstimates dice se nell'organizzazione qualcuno ha il compito di verificare le stime.
func verifiesEstimates(ctx context.Context, tx pgx.Tx) (bool, error) {
	roles, err := engine.RolesWith(ctx, tx, engine.CapVerifiesEstimate)
	return len(roles) > 0, err
}

// check scrive a che punto è la verifica; verifier è chi l'ha fatta, anche se dopo gli importi sono cambiati.
func (b *EstimateBasis) check(expected, verified bool, verifier, by string) {
	switch {
	case b.Floor() == nil:
	case verified:
		b.Check, b.VerifiedBy, b.verifier = EstimateVerified, by, verifier
	case verifier != "":
		b.Check = EstimateChanged
	case expected:
		b.Check = EstimateUnverified
	}
}

// Floor è il minimo che il lavoro dovrebbe costare. Chi ha scritto una cifra sola ha scritto anche il minimo.
func (b EstimateBasis) Floor() *int64 {
	if b.LowCents != nil {
		return b.LowCents
	}
	return b.HighCents
}

// Below dice se un importo sta sotto il minimo stimato. Zero no: vuol dire «non ora».
func (b EstimateBasis) Below(cents int64) bool {
	floor := b.Floor()
	return cents > 0 && floor != nil && cents < *floor
}

// gotLess dice se la campagna chiusa ha dato alla richiesta meno di quanto chiedeva.
func gotLess(ctx context.Context, tx pgx.Tx, elementID string) (bool, error) {
	d, err := OutcomeFor(ctx, tx, elementID)
	return d != nil && d.Inside && d.AmountCents < d.AskedCents, err
}

// SigningBasis è ciò che chi firma un budget deve sapere della stima su cui si regge.
type SigningBasis struct {
	EstimateBasis
	BelowMin bool
	// Proposal: chi conosce il lavoro non è d'accordo con la stima o dice che i soldi non bastano.
	Proposal *EstimateProposal
}

// BasisFor legge la stima dietro a un budget di quell'importo; nil se non c'è. Con più richieste confluite nello stesso
// progetto la stima di una sola non direbbe niente del totale.
func BasisFor(ctx context.Context, tx pgx.Tx, elementID string, cents int64) (*SigningBasis, error) {
	q := requestsql.New(tx)
	rows, err := q.EstimatesOfWork(ctx, elementID)
	if err != nil || len(rows) != 1 {
		return nil, err
	}
	expected, err := verifiesEstimates(ctx, tx)
	if err != nil {
		return nil, err
	}
	r := rows[0]
	out := &SigningBasis{EstimateBasis: EstimateBasis{LowCents: r.EstimateLowCents, HighCents: r.EstimateHighCents}}
	if out.Floor() == nil {
		return nil, nil
	}
	out.check(expected, r.Verified, r.VerifierID, r.VerifiedBy)
	out.BelowMin = out.Below(cents)
	p, err := q.EstimateProposalOf(ctx, r.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	out.Proposal = &EstimateProposal{Low: p.LowCents, High: p.HighCents, Reason: p.Reason, By: p.ByName, Declined: sqlval.Deref(p.DeclinedReason),
		DeclinedBy: sqlval.Deref(p.DeclinedName), Same: sameCents(p.LowCents, p.BaseLowCents) && sameCents(&p.HighCents, p.BaseHighCents)}
	return out, nil
}
