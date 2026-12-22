package config

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/controlsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ConfigOwnerInput è un nuovo incarico di gestore: una persona, un gruppo o un'unità.
type ConfigOwnerInput struct {
	Area         string `json:"area"`
	Kind         string `json:"kind"`
	Key          string `json:"key"`
	GroupID      string `json:"group_id"`
	MemberID     string `json:"member_id"`
	HolderUnitID string `json:"holder_unit_id"`
	Note         string `json:"note"`
}

// validate controlla area, tipo, chiave e titolare, senza guardare il database.
func (in ConfigOwnerInput) validate() error {
	kinds, ok := AreaKinds[in.Area]
	if !ok {
		return core.InvalidCode("validation.config_owners.area", "area", "area non valida")
	}
	if in.Kind != "" && !slices.Contains(kinds, in.Kind) {
		return core.InvalidCode("validation.config_owners.kind", "kind", "questa area non ammette quel tipo di oggetto")
	}
	if (in.Kind == "") != (in.Key == "") {
		return core.InvalidCode("validation.config_owners.key", "key", "indica il tipo e la chiave dell'oggetto, oppure nessuno dei due per tutta l'area")
	}
	n := 0
	for _, id := range []string{in.GroupID, in.MemberID, in.HolderUnitID} {
		if id != "" {
			n++
		}
	}
	if n != 1 {
		return core.InvalidCode("validation.config_owners.owner", "group_id", "scegli un gruppo, una persona o un'unità")
	}
	if n := strings.TrimSpace(in.Note); len(n) > 500 {
		return core.TooLong("note", 500, "la nota è lunga al massimo 500 caratteri")
	}
	return nil
}

// configHolder controlla che il titolare esista e possa tenere l'incarico.
func configHolder(ctx context.Context, tx pgx.Tx, in ConfigOwnerInput) error {
	q := controlsql.New(tx)
	var ok bool
	var err error
	switch {
	case in.GroupID != "":
		if !IsUUID(in.GroupID) {
			return core.NotFound("group_id", "group", "gruppo inesistente")
		}
		if ok, err = q.ConfigGroupExists(ctx, in.GroupID); err != nil {
			return err
		}
		if !ok {
			return core.NotFound("group_id", "group", "gruppo inesistente")
		}
	case in.HolderUnitID != "":
		if !IsUUID(in.HolderUnitID) {
			return core.NotFound("holder_unit_id", "unit", "unità inesistente")
		}
		if ok, err = q.ConfigUnitCanHold(ctx, in.HolderUnitID); err != nil {
			return err
		}
		if !ok {
			return core.NotFound("holder_unit_id", "unit", "unità inesistente")
		}
	default:
		if !IsUUID(in.MemberID) {
			return core.NotFound("member_id", "member", "persona inesistente")
		}
		if ok, err = q.ConfigMemberCanHold(ctx, in.MemberID); err != nil {
			return err
		}
		if !ok {
			return core.NotFound("member_id", "member", "persona inesistente o non attiva")
		}
	}
	return nil
}

// configRole: il ruolo «Gestore …» dell'area (o dell'oggetto, se kind non è vuoto).
func configRole(ctx context.Context, tx pgx.Tx, area, kind string) (string, error) {
	return controlsql.New(tx).ConfigRoleOf(ctx, controlsql.ConfigRoleOfParams{Area: area, Kind: kind})
}

// AddConfigOwner dà a una persona, a un gruppo o a un'unità l'incarico di gestore di un'area o di un oggetto di
// configurazione. Solo chi amministra l'organizzazione.
func AddConfigOwner(ctx context.Context, tx pgx.Tx, actor core.Actor, in ConfigOwnerInput) (*ConfigOwner, error) {
	if !actor.Has(PermTenantAdminKey) {
		return nil, core.ErrForbidden
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	if in.Kind != "" {
		objs, err := ConfigObjects(ctx, tx, in.Area)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(objs, func(o ConfigObject) bool { return o.Kind == in.Kind && o.Key == in.Key }) {
			return nil, core.NotFound("key", "", "oggetto inesistente")
		}
	}
	if err := configHolder(ctx, tx, in); err != nil {
		return nil, err
	}
	roleID, err := configRole(ctx, tx, in.Area, in.Kind)
	if err != nil {
		return nil, err
	}
	dup, err := controlsql.New(tx).ConfigAssignmentExists(ctx, controlsql.ConfigAssignmentExistsParams{
		Area: in.Area, Kind: in.Kind, Key: in.Key, MemberID: in.MemberID, GroupID: in.GroupID, HolderUnitID: in.HolderUnitID})
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, core.Duplicate("owner", "è già responsabile di questa area o di questo oggetto")
	}
	id := db.NewID()
	q := controlsql.New(tx)
	if err := q.InsertConfigAssignment(ctx, controlsql.InsertConfigAssignmentParams{
		ID: id, RoleID: roleID, MemberID: in.MemberID, GroupID: in.GroupID, HolderUnitID: in.HolderUnitID,
		Kind: in.Kind, Key: in.Key, Reason: strings.TrimSpace(in.Note), GrantedBy: actor.MemberID}); err != nil {
		return nil, err
	}
	payload := ConfigOwnerAudit{Assignment: id, Area: in.Area, Kind: in.Kind, Key: in.Key,
		Member: sqlval.OptionalString(in.MemberID), Group: sqlval.OptionalString(in.GroupID), HolderUnit: sqlval.OptionalString(in.HolderUnitID)}
	if err := recordConfigOwner(ctx, tx, actor, "role.assign", roleID, payload); err != nil {
		return nil, err
	}
	row, err := q.ConfigOwnerByID(ctx, id)
	if err != nil {
		return nil, err
	}
	o := configOwnerFromRow(controlsql.ListConfigOwnersRow(row))
	o.ObjectName = ConfigObjectName(ctx, tx, o.Kind, o.Key)
	return &o, nil
}

// RemoveConfigOwner toglie l'incarico di gestore: resta nella storia, revocato. Solo chi amministra l'organizzazione.
func RemoveConfigOwner(ctx context.Context, tx pgx.Tx, actor core.Actor, id string) error {
	if !actor.Has(PermTenantAdminKey) {
		return core.ErrForbidden
	}
	if !IsUUID(id) {
		return core.ErrNotFound
	}
	q := controlsql.New(tx)
	row, err := q.ConfigAssignmentForRemoval(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return core.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := q.RevokeConfigAssignment(ctx, controlsql.RevokeConfigAssignmentParams{ID: id, RevokedBy: actor.MemberID}); err != nil {
		return err
	}
	return recordConfigOwner(ctx, tx, actor, "role.unassign", row.RoleID, ConfigOwnerAudit{
		Assignment: id, Area: sqlval.Deref(row.Area), Kind: sqlval.Deref(row.Kind), Key: sqlval.Deref(row.Key),
		Member: row.MemberID, Group: row.GroupID, HolderUnit: row.HolderUnitID})
}

func recordConfigOwner(ctx context.Context, tx pgx.Tx, actor core.Actor, action, roleID string, payload ConfigOwnerAudit) error {
	payload.ByAdminReason = ByAdminReasonOf(ctx)
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "role", EntityID: roleID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}
