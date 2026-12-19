package admin

// Spiegazione dei permessi effettivi di un membro: da quale ruolo, assegnato a quale gruppo
// e attraverso quale gruppo arriva ogni permesso.

import (
	"context"
	"sort"

	"github.com/jackc/pgx/v5"
	"regia/internal/platform/rbac"
)

// AccessGrant è un ruolo che arriva al membro, con il gruppo che lo porta fin lì.
type AccessGrant struct {
	RoleID      string   `json:"role_id"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
	// Scope: "tenant" oppure "space" (Space = nome dello spazio).
	Scope string  `json:"scope"`
	Space *string `json:"space"`
	// Source: "direct" (assegnato alla persona) | "group" (assegnato a un gruppo di cui è membro).
	Source string `json:"source"`
	// Chain: il nome del gruppo che porta il ruolo (vuota se il ruolo è assegnato alla persona).
	Chain []string `json:"chain"`
}

// AccessPermission è un permesso con le fonti che lo concedono (indici in Grants).
type AccessPermission struct {
	Permission string  `json:"permission"`
	Space      *string `json:"space"` // null = a livello di tenant
	From       []int   `json:"from"`
}

// AccessExplain è la risposta di GET /admin/members/{id}/access.
type AccessExplain struct {
	Groups      []AccessGroup      `json:"groups"`
	Grants      []AccessGrant      `json:"grants"`
	Permissions []AccessPermission `json:"permissions"`
}

// AccessGroup è un gruppo di cui il membro fa parte.
type AccessGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ExplainAccess calcola i permessi effettivi del membro e la loro provenienza.
func (s *Service) ExplainAccess(ctx context.Context, tenantID, memberID string) (*AccessExplain, error) {
	if !ValidID(memberID) {
		return nil, ErrNotFound
	}
	out := &AccessExplain{Groups: []AccessGroup{}, Grants: []AccessGrant{}, Permissions: []AccessPermission{}}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		rules, err := rbac.Governance(ctx, tx)
		if err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, "select exists (select 1 from members where id = $1)", memberID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		rows, err := tx.Query(ctx, `select g.id, g.name from groups g
			where g.id in (select group_id from group_members where member_id = $1) order by g.name`, memberID)
		if err != nil {
			return err
		}
		names := map[string]string{}
		for rows.Next() {
			var g AccessGroup
			if err := rows.Scan(&g.ID, &g.Name); err != nil {
				rows.Close()
				return err
			}
			names[g.ID] = g.Name
			out.Groups = append(out.Groups, g)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		rows, err = tx.Query(ctx, `select r.id, r.name, r.permissions, ra.group_id, ra.member_id is not null, sp.name
			from role_assignments ra
			join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
			left join spaces sp on sp.tenant_id = ra.tenant_id and sp.id = ra.space_id
			where ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and (ra.member_id = $1 or ra.group_id is not null)
			order by r.name`, memberID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var g AccessGrant
			var gid *string
			var isMember bool
			if err := rows.Scan(&g.RoleID, &g.Role, &g.Permissions, &gid, &isMember, &g.Space); err != nil {
				return err
			}
			g.Scope = "tenant"
			if g.Space == nil {
				g.Permissions = rules.Permissions(g.Permissions)
			}
			if g.Space != nil {
				g.Scope = "space"
			}
			switch {
			case isMember:
				g.Source, g.Chain = "direct", []string{}
			case gid != nil && names[*gid] != "":
				g.Chain = []string{names[*gid]}
				g.Source = "group"
			default:
				continue // gruppo a cui la persona non appartiene
			}
			out.Grants = append(out.Grants, g)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	// Il permesso vale per ambito: un ruolo di spazio non concede il permesso del tenant.
	type key struct{ perm, space string }
	byPerm := map[key][]int{}
	for i, g := range out.Grants {
		for _, p := range g.Permissions {
			k := key{perm: p}
			if g.Space != nil {
				k.space = *g.Space
			}
			byPerm[k] = append(byPerm[k], i)
		}
	}
	keys := make([]key, 0, len(byPerm))
	for k := range byPerm {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].space != keys[j].space {
			return keys[i].space < keys[j].space
		}
		return keys[i].perm < keys[j].perm
	})
	for _, k := range keys {
		ap := AccessPermission{Permission: k.perm, From: byPerm[k]}
		if k.space != "" {
			sp := k.space
			ap.Space = &sp
		}
		out.Permissions = append(out.Permissions, ap)
	}
	return out, nil
}
