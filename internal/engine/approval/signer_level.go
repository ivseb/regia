package approval

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Chi ha il ruolo per questo oggetto.
//
// Un passo che chiede un ruolo si risolve in quest'ordine, fermandosi al primo livello con almeno una
// persona attiva (role_signer_level, migrazione 0565):
//
//  1. gli incarichi con il ruolo sull'oggetto;
//  2. quelli sull'unità responsabile dell'oggetto e, risalendo l'albero, sulle unità sopra (team,
//     reparto, direzione): sopra l'unità responsabile contano solo gli incarichi che comprendono le
//     sotto-unità;
//  3. quelli sull'organizzazione;
//  4. nessuno: la richiesta non si apre e dice che manca il ruolo (roleMissing).
//
// Il livello trovato si fotografa sul passo all'apertura: una riorganizzazione successiva non cambia
// chi doveva firmare, finché chi amministra non chiede di ricalcolarlo (RecomputeSigners). Le
// sostituzioni e la separazione dei compiti si applicano dopo: se al livello trovato nessuno può firmare
// (per esempio l'unico Security è chi ha chiesto l'approvazione) il passo sale al livello sopra
// (signer_climb.go).

// signerLevel è il livello fotografato sul passo: Level è element, unit, unit_sub o org; UnitID l'unità
// per unit e unit_sub.
type signerLevel struct {
	Level  string
	UnitID string
}

// findSignerLevel dice a quale livello si trova chi ha il ruolo per l'oggetto; found è falso se nessuno
// lo ha.
func findSignerLevel(ctx context.Context, tx pgx.Tx, elementID, roleKey string) (signerLevel, bool, error) {
	var lv signerLevel
	var unit *string
	err := tx.QueryRow(ctx, `select level, unit_id::text from role_signer_level($1::uuid, $2)`,
		sqlval.Nullable(elementID), roleKey).Scan(&lv.Level, &unit)
	if errors.Is(err, pgx.ErrNoRows) {
		return lv, false, nil
	}
	if err != nil {
		return lv, false, err
	}
	lv.UnitID = sqlval.Deref(unit)
	return lv, true, nil
}

// RecomputeSigners ricalcola il livello di un passo di ruolo ancora aperto, dopo una riorganizzazione:
// chi amministra l'iter lo chiede con una motivazione, che resta nel registro con il livello di prima
// e quello di dopo. Se il ruolo non ha più nessuno il livello non cambia.
func (s *Service) RecomputeSigners(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID, reason string) error {
	if !engine.IsUUID(stepID) {
		return engine.ErrNotFound
	}
	st, err := loadStepAdmin(ctx, tx, stepID)
	if err != nil {
		return err
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return err
	}
	if !CanAdministerIn(scope, actor, st.policyID, st.stage, st.subject, st.typeKey) {
		return engine.ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return engine.InvalidCode("validation.approval.recompute_reason", "reason", "scrivi perché ricalcoli chi firma: resta nel registro")
	}
	if st.reqStatus != "pending" || st.decision != "pending" || st.roleKey == nil {
		return engine.InvalidCode("validation.approval.recompute_closed", "id", "il passo è già deciso o non chiede un ruolo: non c'è nulla da ricalcolare")
	}
	var before signerLevel
	var beforeUnit *string
	if err := tx.QueryRow(ctx, `select coalesce(approver_level, 'element'), approver_level_unit_id::text from approval_steps where id = $1`,
		stepID).Scan(&before.Level, &beforeUnit); err != nil {
		return err
	}
	before.UnitID = sqlval.Deref(beforeUnit)
	after, found, err := findSignerLevel(ctx, tx, st.elementID, *st.roleKey)
	if err != nil {
		return err
	}
	if !found {
		return engine.InvalidCode("validation.approval.recompute_nobody", "id", "nessuno ha più il ruolo: assegnalo prima di ricalcolare")
	}
	if _, err := tx.Exec(ctx, `update approval_steps set approver_level = $2, approver_level_unit_id = $3,
		approver_level_from = null, approver_level_from_unit_id = null where id = $1`,
		stepID, after.Level, sqlval.Nullable(after.UnitID)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "select approval_refresh_assignees($1)", st.requestID); err != nil {
		return err
	}
	if err := climbBlockedSteps(ctx, tx, actor, st.requestID); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "approval.step.recompute_signers", EntityType: "approval_step", EntityID: stepID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"request_id": st.requestID, "element_id": sqlval.Nullable(st.elementID), "reason": reason,
			"before": map[string]any{"level": before.Level, "unit_id": sqlval.Nullable(before.UnitID)},
			"after":  map[string]any{"level": after.Level, "unit_id": sqlval.Nullable(after.UnitID)}}})
}
