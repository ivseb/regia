package engine

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/audit"
	"regia/internal/platform/db"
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
		return InvalidCode("validation.config_owners.area", "area", "area non valida")
	}
	if in.Kind != "" && !slices.Contains(kinds, in.Kind) {
		return InvalidCode("validation.config_owners.kind", "kind", "questa area non ammette quel tipo di oggetto")
	}
	if (in.Kind == "") != (in.Key == "") {
		return InvalidCode("validation.config_owners.key", "key", "indica il tipo e la chiave dell'oggetto, oppure nessuno dei due per tutta l'area")
	}
	n := 0
	for _, id := range []string{in.GroupID, in.MemberID, in.HolderUnitID} {
		if id != "" {
			n++
		}
	}
	if n != 1 {
		return InvalidCode("validation.config_owners.owner", "group_id", "scegli un gruppo, una persona o un'unità")
	}
	if n := strings.TrimSpace(in.Note); len(n) > 500 {
		return TooLong("note", 500, "la nota è lunga al massimo 500 caratteri")
	}
	return nil
}

// configHolder controlla che il titolare esista e possa tenere l'incarico.
func configHolder(ctx context.Context, tx pgx.Tx, in ConfigOwnerInput) error {
	var ok bool
	switch {
	case in.GroupID != "":
		if !IsUUID(in.GroupID) {
			return NotFound("group_id", "group", "gruppo inesistente")
		}
		if err := tx.QueryRow(ctx, `select exists (select 1 from groups where id = $1::uuid)`, in.GroupID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return NotFound("group_id", "group", "gruppo inesistente")
		}
	case in.HolderUnitID != "":
		if !IsUUID(in.HolderUnitID) {
			return NotFound("holder_unit_id", "unit", "unità inesistente")
		}
		if err := tx.QueryRow(ctx, `select exists (select 1 from org_units where id = $1::uuid and not archived and kind <> 'supplier')`,
			in.HolderUnitID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return NotFound("holder_unit_id", "unit", "unità inesistente")
		}
	default:
		if !IsUUID(in.MemberID) {
			return NotFound("member_id", "member", "persona inesistente")
		}
		if err := tx.QueryRow(ctx, `select exists (select 1 from members where id = $1::uuid and status = 'active'
			and member_type not in ('requester', 'service', 'supplier'))`, in.MemberID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return NotFound("member_id", "member", "persona inesistente o non attiva")
		}
	}
	return nil
}

// configRole: il ruolo «Gestore …» dell'area (o dell'oggetto, se kind non è vuoto).
func configRole(ctx context.Context, tx pgx.Tx, area, kind string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `select id::text from roles where config_area = $1 and (scopes @> array['config']) = ($2 <> '')`, area, kind).Scan(&id)
	return id, err
}

// AddConfigOwner dà a una persona, a un gruppo o a un'unità l'incarico di gestore di un'area o di un oggetto di
// configurazione. Solo chi amministra l'organizzazione.
func AddConfigOwner(ctx context.Context, tx pgx.Tx, actor Actor, in ConfigOwnerInput) (*ConfigOwner, error) {
	if !actor.Has(permTenantAdminKey) {
		return nil, ErrForbidden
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
			return nil, NotFound("key", "", "oggetto inesistente")
		}
	}
	if err := configHolder(ctx, tx, in); err != nil {
		return nil, err
	}
	roleID, err := configRole(ctx, tx, in.Area, in.Kind)
	if err != nil {
		return nil, err
	}
	var dup bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from config_assignments c where c.area = $1 and c.kind = $2 and c.key = $3
		and c.member_id is not distinct from nullif($4, '')::uuid and c.group_id is not distinct from nullif($5, '')::uuid
		and c.holder_unit_id is not distinct from nullif($6, '')::uuid)`,
		in.Area, in.Kind, in.Key, in.MemberID, in.GroupID, in.HolderUnitID).Scan(&dup); err != nil {
		return nil, err
	}
	if dup {
		return nil, Duplicate("owner", "è già responsabile di questa area o di questo oggetto")
	}
	id := db.NewID()
	if _, err := tx.Exec(ctx, `insert into role_assignments (tenant_id, id, role_id, member_id, group_id, holder_unit_id,
		config_kind, config_key, origin, reason, granted_by)
		values (app_tenant(), $1, $2, nullif($3, '')::uuid, nullif($4, '')::uuid, nullif($5, '')::uuid,
		nullif($6, ''), nullif($7, ''), 'manual', nullif($8, ''), nullif($9, '')::uuid)`,
		id, roleID, in.MemberID, in.GroupID, in.HolderUnitID, in.Kind, in.Key, strings.TrimSpace(in.Note), actor.MemberID); err != nil {
		return nil, err
	}
	payload := map[string]any{"assignment": id, "area": in.Area, "kind": in.Kind, "key": in.Key,
		"member": nullStr(in.MemberID), "group": nullStr(in.GroupID), "holder_unit": nullStr(in.HolderUnitID)}
	if err := recordConfigOwner(ctx, tx, actor, "role.assign", roleID, payload); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, selectConfigOwner+` where o.id = $1::uuid`, id)
	if err != nil {
		return nil, err
	}
	o, err := pgx.CollectOneRow(rows, scanConfigOwner)
	if err != nil {
		return nil, err
	}
	o.ObjectName = ConfigObjectName(ctx, tx, o.Kind, o.Key)
	return &o, nil
}

// RemoveConfigOwner toglie l'incarico di gestore: resta nella storia, revocato. Solo chi amministra l'organizzazione.
func RemoveConfigOwner(ctx context.Context, tx pgx.Tx, actor Actor, id string) error {
	if !actor.Has(permTenantAdminKey) {
		return ErrForbidden
	}
	if !IsUUID(id) {
		return ErrNotFound
	}
	var roleID, area, kind, key string
	var gid, mid, uid *string
	err := tx.QueryRow(ctx, `select c.area, c.kind, c.key, c.group_id::text, c.member_id::text, c.holder_unit_id::text, ra.role_id::text
		from config_assignments c join role_assignments ra on ra.tenant_id = c.tenant_id and ra.id = c.id
		where c.id = $1::uuid for update of ra`, id).Scan(&area, &kind, &key, &gid, &mid, &uid, &roleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
		revoked_by = nullif($2, '')::uuid where id = $1::uuid`, id, actor.MemberID); err != nil {
		return err
	}
	return recordConfigOwner(ctx, tx, actor, "role.unassign", roleID,
		map[string]any{"assignment": id, "area": area, "kind": kind, "key": key, "member": mid, "group": gid, "holder_unit": uid})
}

func recordConfigOwner(ctx context.Context, tx pgx.Tx, actor Actor, action, roleID string, payload map[string]any) error {
	if r := ByAdminReasonOf(ctx); r != "" {
		payload["by_admin_reason"] = r
	}
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "role", EntityID: roleID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload})
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
