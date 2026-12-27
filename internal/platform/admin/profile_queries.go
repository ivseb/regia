package admin

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
	"regia/internal/platform/rbac"
)

// GroupRef è un gruppo con il suo nome.
type GroupRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// MemberRoleKeys dà le chiavi dei ruoli del membro (assegnati o da gruppo), dei ruoli che ha sugli
// oggetti visibili e i nomi dei team di cui fa parte.
func MemberRoleKeys(ctx context.Context, tx pgx.Tx, memberID string) (roles, objectRoles, teams []string, err error) {
	r, err := membersql.New(tx).MemberRoleKeys(ctx, memberID)
	return r.Roles, r.ObjectRoles, r.Teams, err
}

// MenuRoles dà i ruoli che dicono di che cosa si occupa la persona e se lavora in un team (o ne guida l'unità).
func MenuRoles(ctx context.Context, tx pgx.Tx, memberID string) (roles []rbac.MenuRole, team bool, err error) {
	q := membersql.New(tx)
	rows, err := q.MenuRoles(ctx, memberID)
	if err != nil {
		return nil, false, err
	}
	for _, r := range rows {
		roles = append(roles, rbac.MenuRole{Key: r.Key, Permissions: r.Permissions, Areas: r.MenuAreas, Object: r.Object})
	}
	team, err = q.WorksInTeam(ctx, &memberID)
	return roles, team, err
}

// SearchGroups elenca i gruppi il cui nome contiene il testo (già reso sicuro per ilike) o con gli id indicati.
func SearchGroups(ctx context.Context, tx pgx.Tx, like string, ids []string, limit int) ([]GroupRef, error) {
	rows, err := membersql.New(tx).SearchGroups(ctx, membersql.SearchGroupsParams{Pattern: like, Ids: ids, MaxRows: int64(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]GroupRef, len(rows))
	for i, r := range rows {
		out[i] = GroupRef(r)
	}
	return out, nil
}

// GrantorNames dà i nomi (al massimo 3) di chi amministra l'organizzazione, escluso il membro che chiede.
func GrantorNames(ctx context.Context, tx pgx.Tx, me string) ([]string, error) {
	names, err := membersql.New(tx).GrantorNames(ctx, me)
	if names == nil {
		names = []string{}
	}
	return names, err
}
