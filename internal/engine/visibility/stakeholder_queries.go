package visibility

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/elementsql"
)

// ConfidentialHolderOK: su un elemento riservato il nuovo titolare deve già vedere la richiesta.
func ConfidentialHolderOK(ctx context.Context, tx pgx.Tx, elementID, memberID, groupID string) error {
	q := elementsql.New(tx)
	root, err := q.ConfidentialRoot(ctx, elementID)
	if err != nil {
		return err
	}
	if root == nil {
		return nil
	}
	var ok bool
	if memberID != "" {
		ok, err = q.ConfCanSee(ctx, elementsql.ConfCanSeeParams{RootID: *root, MemberID: memberID})
	} else {
		ok, err = q.GroupSeesConfidentialRoot(ctx, elementsql.GroupSeesConfidentialRootParams{RootID: *root, GroupID: groupID})
	}
	if err != nil {
		return err
	}
	if !ok {
		return core.InvalidCode("validation.stakeholder_confidential", "member_id",
			"la richiesta ha l'accesso ristretto e chi hai scelto non la vede: aggiungilo prima in «Chi la vede»")
	}
	return nil
}

// RoleLosers elenca chi ha il ruolo e lo perderebbe sostituendolo con la persona o il gruppo indicati.
func RoleLosers(ctx context.Context, tx pgx.Tx, elementID, role, memberID, groupID string) ([]string, error) {
	return elementsql.New(tx).RoleLosers(ctx, elementsql.RoleLosersParams{ElementID: elementID, Role: role, MemberID: memberID, GroupID: groupID})
}

// IsTeamLeadOf: l'attore è il responsabile (manager_id) del team dell'elemento: work package o impatto.
func IsTeamLeadOf(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) (bool, error) {
	if !config.IsUUID(actor.MemberID) {
		return false, nil
	}
	return elementsql.New(tx).IsTeamLeadOf(ctx, elementsql.IsTeamLeadOfParams{MemberID: actor.MemberID, ElementID: el.ID})
}

// IsBodyPerson: l'attore presiede o fa parte di un organo (non archiviato) di quel tipo.
func IsBodyPerson(ctx context.Context, tx pgx.Tx, actor core.Actor, kind string) (bool, error) {
	if !config.IsUUID(actor.MemberID) {
		return false, nil
	}
	return elementsql.New(tx).IsBodyPerson(ctx, elementsql.IsBodyPersonParams{Kind: kind, MemberID: actor.MemberID})
}

// StakeholderRoleChoice è un ruolo dell'organizzazione, per chiave e nome.
type StakeholderRoleChoice struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ProjectRoleKey è un ruolo delle impostazioni dei progetti, con l'obbligo di coprirlo.
type ProjectRoleKey struct {
	Key      string
	Required bool
}

// ProjectRoles legge i ruoli delle impostazioni dei progetti, nell'ordine scelto.
func ProjectRoles(ctx context.Context, tx pgx.Tx) ([]ProjectRoleKey, error) {
	rows, err := elementsql.New(tx).ListProjectRoles(ctx)
	if err != nil {
		return nil, err
	}
	var out []ProjectRoleKey
	for _, r := range rows {
		out = append(out, ProjectRoleKey{Key: r.Key, Required: r.Required})
	}
	return out, nil
}

// ApprovalPolicyRoles elenca i ruoli citati dalle politiche di approvazione attive del tipo.
func ApprovalPolicyRoles(ctx context.Context, tx pgx.Tx, typeID string) ([]string, error) {
	return elementsql.New(tx).ListApprovalPolicyRoles(ctx, typeID)
}

// StakeholderRoleChoices elenca i ruoli dell'organizzazione per nome.
func StakeholderRoleChoices(ctx context.Context, tx pgx.Tx) ([]StakeholderRoleChoice, error) {
	roles, err := ObjectRoles(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := make([]StakeholderRoleChoice, len(roles))
	for i, r := range roles {
		out[i] = StakeholderRoleChoice(r)
	}
	return out, nil
}

// IsCustomType dice se il tipo di elemento è stato creato dall'organizzazione (non di sistema).
func IsCustomType(ctx context.Context, tx pgx.Tx, typeID string) (bool, error) {
	return elementsql.New(tx).IsCustomType(ctx, typeID)
}

// IsConfidential dice se l'elemento ha l'accesso ristretto.
func IsConfidential(ctx context.Context, tx pgx.Tx, elementID string) (bool, error) {
	return elementsql.New(tx).IsConfidential(ctx, elementID)
}

// GroupExists dice se esiste il gruppo con quell'identificativo.
func GroupExists(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	return elementsql.New(tx).GroupExistsByID(ctx, id)
}
