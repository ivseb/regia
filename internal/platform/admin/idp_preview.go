package admin

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// GroupPreviewInput utilizza "idp:<uuid>" per le mappature esistenti e "local:<uuid>"
// per provare un nuovo gruppo aziendale senza collegare la directory.
type GroupPreviewInput struct {
	Member string `json:"member_id"`
	From   string `json:"from"`
	To     string `json:"to"`
}
type GroupState struct {
	Memberships []string `json:"memberships"`
	Permissions []string `json:"permissions"`
	Sources     []string `json:"sources"`
	ObjectRoles []string `json:"object_roles"`
}
type GroupPreview struct {
	Before  GroupState `json:"before"`
	After   GroupState `json:"after"`
	NoAdmin bool       `json:"no_admin"`
}

func groupState(ctx context.Context, tx pgx.Tx, m auth.Membership) (GroupState, error) {
	var out GroupState
	var err error
	out.Permissions, err = auth.MemberPermissions(ctx, tx, m)
	if err != nil {
		return out, err
	}
	if out.Permissions == nil {
		out.Permissions = []string{}
	}
	slices.Sort(out.Permissions)
	list := func(q string) ([]string, error) {
		rows, err := tx.Query(ctx, q, m.MemberID)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowTo[string])
	}
	out.Memberships, err = list(`select 'idp:'||idp_group_id::text from idp_group_members where member_id=$1
 union select 'local:'||group_id::text from group_members where member_id=$1 order by 1`)
	if err != nil {
		return out, err
	}
	out.Sources, err = list(`select distinct concat_ws(' → ',g.name,r.name,sp.name)
  from role_assignments a join roles r on r.tenant_id=a.tenant_id and r.id=a.role_id
  left join groups g on g.tenant_id=a.tenant_id and g.id=a.group_id
  left join spaces sp on sp.tenant_id=a.tenant_id and sp.id=a.space_id
  where a.element_id is null and a.unit_id is null and a.discovery_id is null and a.config_kind is null and (a.member_id=$1 or a.group_id in (select member_groups($1))) order by 1`)
	if err != nil {
		return out, err
	}
	out.ObjectRoles, err = list(`select concat_ws(' → ',g.name,r.name)||' ('||count(distinct sh.element_id)||')'
  from role_assignments sh join roles r on r.tenant_id=sh.tenant_id and r.id=sh.role_id
  join elements e on e.id=sh.element_id and e.tenant_id=sh.tenant_id and e.deleted_at is null
  left join groups g on g.tenant_id=sh.tenant_id and g.id=sh.group_id
  where sh.element_id is not null and (sh.member_id=$1 or sh.group_id in (select member_groups($1)))
  group by g.name,r.name order by 1`)
	return out, err
}

// PreviewGroups esegue il riconciliatore reale in una transazione che termina
// SEMPRE con rollback. Niente login OIDC, chiamate SCIM, inviti o cambio di sessione.
func (s *Service) PreviewGroups(ctx context.Context, tenantID string, in GroupPreviewInput) (GroupPreview, error) {
	var result GroupPreview
	if !ValidID(in.Member) || in.From != "" && in.From == in.To {
		return result, ErrNotFound
	}
	rollback := errors.New("fine anteprima gruppi")
	err := s.db.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		m := auth.Membership{MemberID: in.Member, TenantID: tenantID}
		err := tx.QueryRow(ctx, `select member_type from members where id=$1 and status='active'
   and member_type<>'supplier' and account_id is not null and (access_until is null or access_until>now())`, in.Member).Scan(&m.MemberType)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if result.Before, err = groupState(ctx, tx, m); err != nil {
			return err
		}
		for i, key := range []string{in.From, in.To} {
			if key == "" {
				continue
			}
			kind, id, _ := strings.Cut(key, ":")
			if !ValidID(id) || slices.Contains(result.Before.Memberships, key) != (i == 0) {
				return ErrNotFound
			}
			switch kind {
			case "idp":
				var mapped bool
				if err := tx.QueryRow(ctx, `select exists(select 1 from idp_group_mappings where idp_group_id=$1)`, id).Scan(&mapped); err != nil {
					return err
				}
				if !mapped {
					return ErrNotFound
				}
			case "local":
				// Una mappatura effimera riproduce il risultato di una directory ipotetica.
				// I gruppi reali gestiti da directory si cambiano solo tramite l'origine IdP.
				var valid bool
				if err := tx.QueryRow(ctx, `select exists(select 1 from groups g where g.id=$1 and g.system_kind is null
      and not exists(select 1 from idp_group_mappings where group_id=g.id))`, id).Scan(&valid); err != nil {
					return err
				}
				if !valid {
					return ErrNotFound
				}
				temporary := db.NewID()
				if _, err := tx.Exec(ctx, `insert into idp_groups(tenant_id,id,external_id,source) values(app_tenant(),$1,$2,'manual')`, temporary, "preview-"+temporary); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `insert into idp_group_mappings(tenant_id,idp_group_id,group_id) values(app_tenant(),$1,$2)`, temporary, id); err != nil {
					return err
				}
				id = temporary
			default:
				return ErrNotFound
			}
			if i == 0 {
				_, err = tx.Exec(ctx, `delete from idp_group_members where idp_group_id=$1 and member_id=$2`, id, in.Member)
			} else {
				_, err = tx.Exec(ctx, `insert into idp_group_members(tenant_id,idp_group_id,member_id) values(app_tenant(),$1,$2)`, id, in.Member)
			}
			if err != nil {
				return err
			}
		}
		if in.From != "" || in.To != "" {
			if err := reconcile(ctx, tx, []string{in.Member}); errors.Is(err, ErrLastAdmin) {
				result.NoAdmin = true
			} else if err != nil {
				return err
			}
		}
		if result.After, err = groupState(ctx, tx, m); err != nil {
			return err
		}
		return rollback
	})
	if err == rollback {
		return result, nil
	}
	return GroupPreview{}, err
}
