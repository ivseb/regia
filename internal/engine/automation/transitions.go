package automation

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/processsql"
	"regia/internal/engine/notify"
	"regia/internal/engine/visibility"
	"regia/internal/platform/sqlval"
)

// TransitionOpts: System = la richiesta viene dal motore (es. esito di un'approvazione),
// non da una persona; solo così si eseguono le transizioni marcate "system".
type TransitionOpts struct {
	System bool
	// Rule: la richiesta viene dall'azione «cambia fase» di una regola (automation_actions.go).
	// Vale come una persona (niente passaggi di sistema; condizioni, gate, campi obbligatori e
	// motivazione come sempre) ma con l'autorità della versione pubblicata del processo: non
	// servono i ruoli del passaggio né i permessi di chi ha causato l'evento.
	Rule bool
	// Override: chi amministra l'organizzazione scavalca d'ufficio i controlli non superati (cancelli,
	// campi obbligatori della fase, blocchi dei moduli) con la motivazione (ufficio.go). Senza, anche
	// l'amministratore riceve l'errore del cancello: scavalcarlo è una scelta esplicita.
	Override bool
}

// SetStakeholder assegna un ruolo a un membro o a un gruppo (sostituisce i titolari del ruolo
// se replace = true, utile per ruoli unici come lo sponsor).
func SetStakeholder(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID, roleKey, memberID, groupID string, replace bool) error {
	q := processsql.New(tx)
	role, err := q.ObjectRoleByKey(ctx, roleKey)
	if err != nil {
		return core.InvalidCode("validation.role_not_found", roleKey, "ruolo inesistente")
	}
	roleID, roleName := role.ID, role.Name
	// Chi aveva già il ruolo non riceve di nuovo la notifica (replace cancella e reinserisce).
	had, err := q.HasRoleAssignment(ctx, processsql.HasRoleAssignmentParams{
		ElementID: elementID, RoleID: roleID, MemberID: memberID, GroupID: groupID})
	if err != nil {
		return err
	}
	if replace {
		if err := q.DeleteRoleAssignments(ctx, processsql.DeleteRoleAssignmentsParams{ElementID: elementID, RoleID: roleID}); err != nil {
			return err
		}
	}
	if memberID != "" {
		ok, err := q.ActiveMemberExists(ctx, memberID)
		if err != nil {
			return err
		}
		if !ok {
			return core.InvalidCode("validation.member_not_found", roleKey, "membro inesistente")
		}
	}
	err = q.InsertManualRoleAssignment(ctx, processsql.InsertManualRoleAssignmentParams{ElementID: elementID, RoleID: roleID,
		MemberID: sqlval.OptionalString(memberID), GroupID: sqlval.OptionalString(groupID), GrantedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return err
	}
	if !had {
		kind := notify.KindRole
		if roleKey == "team_lead" {
			kind = notify.KindReferent // nomina a referente del team su un impatto
		}
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: kind, ElementID: elementID, ActorID: actor.MemberID,
			Members: []string{memberID}, Groups: []string{groupID},
			Payload: map[string]any{"role": roleKey, "role_name": roleName, "group": groupID != ""}}); err != nil {
			return err
		}
	}
	return config.AddActivity(ctx, tx, elementID, actor.MemberID, "stakeholder", roleKey, visibility.WithReason(ctx, map[string]any{"member_id": memberID, "group_id": groupID}), nil)
}
