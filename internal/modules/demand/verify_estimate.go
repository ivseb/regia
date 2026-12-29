package demand

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/requestsql"
	"regia/internal/platform/audit"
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
	// A budget deciso, o dove la stima non si cambia più, chiederne la verifica non serve.
	if approved, err := ApprovedAmount(ctx, tx, el.ID); err != nil || approved != nil {
		return out, err
	}
	locked, err := s.eng.LockedData(ctx, tx, el, "estimate_max")
	if err != nil {
		return out, err
	}
	out.Expected = len(roles) > 0 && row.HasEstimate && len(locked) == 0
	if out.Verified = row.Verified; out.Verified {
		out.By = sqlval.Deref(row.VerifiedBy)
		out.At = row.VerifiedAt.Time.Format(time.DateOnly)
	}
	if !out.Expected {
		return out, nil
	}
	if out.Who, _, err = verifiers(ctx, tx, el.ID, roles); err != nil {
		return out, err
	}
	if el.StateCategory != "done" && el.StateCategory != "cancelled" {
		if out.CanVerify, err = engine.HasRole(ctx, tx, el.ID, actor.MemberID, roles); err != nil {
			return out, err
		}
		out.CanVerify = out.CanVerify || engine.ActsAsAdmin(actor)
	}
	return out, nil
}

// VerifyEstimate conferma gli importi di adesso, o toglie la conferma. low e high sono quelli che la persona ha letto: se nel
// frattempo sono cambiati, vanno riletti.
func (s *Service) VerifyEstimate(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, on bool, low, high *int64) error {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	if el.TypeKey != TypeKey {
		return engine.ErrNotFound
	}
	if el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return engine.ErrForbidden
	}
	if err := passVerify(ctx, tx, actor, el.ID); err != nil {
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
	same := func(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	if on && !(same(row.EstimateLowCents, low) && same(row.EstimateHighCents, high)) {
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
	if !on {
		action = "demand.estimate_unverify"
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, estimateRead{Low: row.EstimateLowCents, High: row.EstimateHighCents})
}

// passVerify lascia passare chi ha il ruolo; chi amministra passa d'ufficio, con il motivo.
func passVerify(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) error {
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
	return engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "demand.estimate_verify", ElementID: elementID, InPlaceOf: who, Members: members, NeedReason: true})
}

// estimateRead sono gli importi confermati, per il registro.
type estimateRead struct {
	Low  *int64 `json:"low_cents"`
	High *int64 `json:"high_cents"`
}
