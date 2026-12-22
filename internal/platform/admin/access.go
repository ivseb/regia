package admin

// Spiegazione dei permessi effettivi di un membro: da quale ruolo, assegnato a quale gruppo
// e attraverso quale gruppo arriva ogni permesso.

import (
	"context"
	"sort"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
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
		q := membersql.New(tx)
		exists, err := q.MemberIDExists(ctx, memberID)
		if err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		names, err := loadAccessGroups(ctx, q, memberID, out)
		if err != nil {
			return err
		}
		return loadAccessGrants(ctx, q, memberID, names, rules, out)
	})
	if err != nil {
		return nil, err
	}
	out.Permissions = accessPermissions(out.Grants)
	return out, nil
}

// loadAccessGroups elenca i gruppi del membro e restituisce i loro nomi per identificativo.
func loadAccessGroups(ctx context.Context, q *membersql.Queries, memberID string, out *AccessExplain) (map[string]string, error) {
	groups, err := q.MemberGroups(ctx, memberID)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, g := range groups {
		names[g.ID] = g.Name
		out.Groups = append(out.Groups, AccessGroup(g))
	}
	return names, nil
}

func loadAccessGrants(ctx context.Context, q *membersql.Queries, memberID string, names map[string]string, rules rbac.Rules, out *AccessExplain) error {
	rows, err := q.AccessGrants(ctx, memberID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		g := AccessGrant{RoleID: r.ID, Role: r.Name, Permissions: r.Permissions, Space: r.Space, Scope: "tenant"}
		if g.Space == nil {
			g.Permissions = rules.Permissions(g.Permissions)
		}
		if g.Space != nil {
			g.Scope = "space"
		}
		switch {
		case r.IsMember:
			g.Source, g.Chain = "direct", []string{}
		case r.GroupID != nil && names[*r.GroupID] != "":
			g.Chain = []string{names[*r.GroupID]}
			g.Source = "group"
		default:
			continue // gruppo a cui la persona non appartiene
		}
		out.Grants = append(out.Grants, g)
	}
	return nil
}

// accessPermissions raggruppa i permessi per ambito: un ruolo di spazio non concede il permesso del tenant.
func accessPermissions(grants []AccessGrant) []AccessPermission {
	type key struct{ perm, space string }
	byPerm := map[key][]int{}
	for i, g := range grants {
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
	out := []AccessPermission{}
	for _, k := range keys {
		ap := AccessPermission{Permission: k.perm, From: byPerm[k]}
		if k.space != "" {
			sp := k.space
			ap.Space = &sp
		}
		out = append(out, ap)
	}
	return out
}
