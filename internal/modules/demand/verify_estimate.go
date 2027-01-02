package demand

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/requestsql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// La stima verificata: chi conosce il lavoro ha letto gli importi e li conferma. Se dopo cambiano, va riletta. Non ferma
// nessun passaggio, a meno che il processo lo chieda (fatto estimate_verified).

// FactEstimateVerified dice, nelle condizioni dei processi, se la stima di adesso è confermata.
const FactEstimateVerified = "estimate_verified"

// EstimateCheck è a che punto è la verifica della stima di una richiesta.
type EstimateCheck struct {
	// Expected: l'organizzazione ha un ruolo che verifica le stime e qui c'è una stima. Senza, la verifica non si nomina.
	Expected bool   `json:"expected"`
	Verified bool   `json:"verified"`
	By       string `json:"by,omitempty"`
	At       string `json:"at,omitempty"`
	// Who: chi ha sulla richiesta un ruolo che verifica le stime.
	Who       string `json:"who,omitempty"`
	CanVerify bool   `json:"can_verify"`
	// Mine: la verifica tocca proprio a chi guarda, che ha il ruolo; chi amministra può farla ma non gli si chiede.
	Mine bool `json:"mine"`
	// CanObject: la campagna ha deciso meno di quanto chiesto e chi guarda, che conosce il lavoro, può ancora dire che non
	// basta: il budget non è firmato. Vale anche dove la stima non si cambia più, perché chi firma lo deve leggere.
	CanObject bool `json:"can_object,omitempty"`
	// Locked: in questa fase la stima non si cambia.
	Locked bool `json:"locked,omitempty"`
	// Proposal: chi verifica non è d'accordo e propone un'altra stima.
	Proposal *EstimateProposal `json:"proposal,omitempty"`
	// Amount è la stima massima (o la minima, se c'è solo quella).
	Amount *int64 `json:"-"`
}

// Waiting dice se la stima aspetta ancora qualcuno: chi la verifica, o chi decide su quella proposta. Se chi decide ha già
// risposto che la tiene, non si chiede più.
func (c EstimateCheck) Waiting() bool {
	return c.Expected && !c.Verified && (c.Proposal == nil || c.Proposal.Open())
}

// verifiers sono le persone e i gruppi che sulla richiesta hanno un ruolo che verifica le stime.
func verifiers(ctx context.Context, tx pgx.Tx, elementID string, roles []string) (names string, members []string, err error) {
	rows, err := requestsql.New(tx).VerifiersOf(ctx, requestsql.VerifiersOfParams{ElementID: elementID, Roles: roles})
	list := []string{}
	for _, r := range rows {
		if r.Name != "" {
			list = append(list, r.Name)
		}
		if r.MemberID != nil {
			members = append(members, *r.MemberID)
		}
	}
	return strings.Join(list, ", "), members, err
}

// EstimateCheckOf legge la verifica della stima della richiesta.
func (s *Service) EstimateCheckOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (EstimateCheck, error) {
	out := EstimateCheck{}
	q := requestsql.New(tx)
	row, err := q.EstimateCheck(ctx, el.ID)
	if err != nil {
		return out, err
	}
	roles, err := engine.RolesWith(ctx, tx, engine.CapVerifiesEstimate)
	if err != nil {
		return out, err
	}
	budget, err := BudgetStateOf(ctx, tx, el.ID)
	if err != nil || budget.Approved || len(roles) == 0 || !row.HasEstimate {
		return out, err
	}
	approved, err := ApprovedAmount(ctx, tx, el.ID)
	if err != nil {
		return out, err
	}
	locked, err := s.eng.LockedData(ctx, tx, el, "estimate_max")
	if err != nil {
		return out, err
	}
	if out.Amount = row.EstimateHighCents; out.Amount == nil {
		out.Amount = row.EstimateLowCents
	}
	// A richiesta approvata o ferma (sospesa, rimandata, respinta), o dove la stima non si cambia più, chiederne la verifica
	// non serve.
	stopped, err := s.stopped(ctx, tx, el)
	if err != nil {
		return out, err
	}
	out.Locked = len(locked) > 0
	out.Expected = approved == nil && !out.Locked && !stopped
	if out.Verified = row.Verified; out.Verified {
		out.By = sqlval.Deref(row.VerifiedBy)
		out.At = row.VerifiedAt.Time.Format(time.DateOnly)
	}
	if out.Who, _, err = verifiers(ctx, tx, el.ID, roles); err != nil {
		return out, err
	}
	if el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return out, nil
	}
	if out.Proposal, err = s.proposalOf(ctx, tx, actor, el); err != nil {
		return out, err
	}
	holds, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, roles)
	if err != nil {
		return out, err
	}
	may := holds || engine.ActsAsAdmin(actor)
	out.CanVerify = may && out.Expected
	out.Mine = holds && out.Expected && !out.Verified && out.Proposal == nil
	if may && !out.Proposal.Open() {
		out.CanObject, err = gotLess(ctx, tx, el.ID)
	}
	return out, err
}

// stopped dice se sulla richiesta adesso non si lavora: è finita, o sta in una fase fuori dal percorso.
func (s *Service) stopped(ctx context.Context, tx pgx.Tx, el *engine.Element) (bool, error) {
	if el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return true, nil
	}
	flow, err := s.eng.FlowOf(ctx, tx, el)
	if err != nil {
		return false, err
	}
	return engine.PathIndex(flow.States, el.State) < 0, nil
}

// VerifyEstimate conferma gli importi di adesso, o toglie la conferma. low e high sono quelli che la persona ha letto: se nel
// frattempo sono cambiati, vanno riletti.
func (s *Service) VerifyEstimate(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, on bool, low, high *int64) error {
	el, err := s.openRequest(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	if err := passVerify(ctx, tx, actor, el.ID, "demand.estimate_verify"); err != nil {
		return err
	}
	q := requestsql.New(tx)
	row, err := q.EstimateCheck(ctx, el.ID)
	if err != nil {
		return err
	}
	if on && !row.HasEstimate {
		const code = "validation.demand.verify_empty"
		return engine.InvalidCode(code, "estimate", "%s", i18n.Tc(ctx, code))
	}
	if on && !(sameCents(row.EstimateLowCents, low) && sameCents(row.EstimateHighCents, high)) {
		return engine.ErrConflict
	}
	by := ""
	if on {
		by = actor.MemberID
	}
	if err := q.VerifyEstimate(ctx, requestsql.VerifyEstimateParams{ElementID: el.ID, VerifiedBy: sqlval.OptionalString(by)}); err != nil {
		return err
	}
	action := "demand.estimate_verify"
	if on { // chi conferma non ha più niente da proporre
		if err := q.DropEstimateProposal(ctx, el.ID); err != nil {
			return err
		}
	} else {
		action = "demand.estimate_unverify"
	}
	return auditEstimate(ctx, tx, actor, el, action, row.EstimateLowCents, row.EstimateHighCents)
}

// passVerify lascia passare chi ha il ruolo; chi amministra passa d'ufficio, con il motivo.
func passVerify(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, action string) error {
	roles, err := engine.RolesWith(ctx, tx, engine.CapVerifiesEstimate)
	if err != nil {
		return err
	}
	if len(roles) > 0 {
		if ok, err := engine.HasRole(ctx, tx, elementID, actor.MemberID, roles); ok || err != nil {
			return err
		}
	}
	if !engine.ActsAsAdmin(actor) {
		return engine.ErrForbidden
	}
	who, members, err := verifiers(ctx, tx, elementID, roles)
	if err != nil {
		return err
	}
	return engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: action, ElementID: elementID, InPlaceOf: who, Members: members, NeedReason: true})
}

// estimateRead sono gli importi confermati, per il registro.
type estimateRead struct {
	Low  *int64 `json:"low_cents"`
	High *int64 `json:"high_cents"`
}
