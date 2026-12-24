package admin

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// AccessGrant è un incarico della persona, anche non più valido, con il percorso da cui arriva.
type AccessGrant struct {
	RoleID      string   `json:"role_id"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
	// Scope: "tenant", "unit" o "space"; ScopeID e ScopeName dicono quale unità o quale spazio.
	Scope      string  `json:"scope"`
	ScopeID    string  `json:"scope_id"`
	UnitKind   string  `json:"unit_kind"`
	ScopeName  string  `json:"scope_name"`
	Space      *string `json:"space"`
	IncludeSub bool    `json:"include_sub"`
	// Source: "direct", "group", "unit" (dato a un'unità di cui fa parte), "substitute" (di chi sostituisce),
	// "manager" (guida l'unità) o "membership" (ne fa parte). Holder è il titolare dell'incarico.
	Source       string `json:"source"`
	HolderID     string `json:"holder_id"`
	HolderName   string `json:"holder_name"`
	AssignmentID string `json:"assignment_id"`
	Origin       string `json:"origin"`
	// State: "active", "expired", "scheduled", "inactive" o "revoked". Solo gli attivi danno permessi.
	State     string     `json:"state"`
	StartsAt  *time.Time `json:"starts_at"`
	ExpiresAt *time.Time `json:"expires_at"`
	// HolderExpiry: fino a quando la persona sta nel gruppo o nell'unità, o sostituisce il titolare.
	HolderExpiry *time.Time `json:"holder_expiry"`
	// LastDay e HolderLastDay: l'ultimo giorno compreso, da mostrare. Un incarico su un'unità scade alla mezzanotte
	// del giorno dopo, e la data della scadenza direbbe un giorno di troppo.
	LastDay       *string `json:"last_day"`
	HolderLastDay *string `json:"holder_last_day"`
}

// AccessPermission è un permesso effettivo in un ambito, con gli incarichi che lo danno (indici in Grants).
type AccessPermission struct {
	Permission string  `json:"permission"`
	Scope      string  `json:"scope"`
	ScopeID    string  `json:"scope_id"`
	ScopeName  string  `json:"scope_name"`
	Space      *string `json:"space"`
	IncludeSub bool    `json:"include_sub"`
	From       []int   `json:"from"`
}

// AccessExplain è la risposta di GET /admin/members/{id}/access. Enabled: la persona può entrare adesso.
type AccessExplain struct {
	Groups      []AccessGroup      `json:"groups"`
	Enabled     bool               `json:"enabled"`
	Grants      []AccessGrant      `json:"grants"`
	Permissions []AccessPermission `json:"permissions"`
}

// AccessGroup è un gruppo di cui il membro fa parte.
type AccessGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ExplainAccess dice che cosa può fare la persona, dove, fino a quando e da dove le arriva.
func (s *Service) ExplainAccess(ctx context.Context, tenantID, memberID string) (*AccessExplain, error) {
	if !ValidID(memberID) {
		return nil, ErrNotFound
	}
	out := &AccessExplain{Groups: []AccessGroup{}, Grants: []AccessGrant{}, Permissions: []AccessPermission{}}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		q := membersql.New(tx)
		member, err := q.MemberAccess(ctx, memberID)
		if err != nil {
			return notFound(err)
		}
		out.Enabled = member.Enabled
		groups, err := q.MemberGroups(ctx, memberID)
		if err != nil {
			return err
		}
		for _, g := range groups {
			out.Groups = append(out.Groups, AccessGroup(g))
		}
		rows, err := q.AccessGrants(ctx, membersql.AccessGrantsParams{MemberID: memberID, MemberType: member.MemberType})
		if err != nil {
			return err
		}
		for _, r := range rows {
			out.Grants = append(out.Grants, accessGrant(r))
		}
		return applyOrgRules(ctx, tx, memberID, member.MemberType, out.Grants)
	})
	if err != nil {
		return nil, err
	}
	out.Permissions = effectiveAccess(out.Grants, out.Enabled)
	return out, nil
}

func accessGrant(r membersql.AccessGrantsRow) AccessGrant {
	str := sqlval.Deref
	g := AccessGrant{RoleID: str(r.RoleID), Role: str(r.Role), Permissions: r.Permissions, Scope: str(r.Scope), ScopeID: str(r.ScopeID),
		UnitKind: str(r.UnitKind), ScopeName: str(r.ScopeName), IncludeSub: r.IncludeSub != nil && *r.IncludeSub, Source: str(r.Source),
		HolderID: str(r.HolderID), HolderName: str(r.HolderName), AssignmentID: str(r.AssignmentID), Origin: str(r.Origin),
		State: str(r.State), StartsAt: r.StartsAt, ExpiresAt: r.ExpiresAt, HolderExpiry: r.HolderExpiry,
		LastDay: r.LastDay, HolderLastDay: r.HolderLastDay}
	if g.Scope == "space" {
		g.Space = &g.ScopeName
	}
	return g
}

// applyOrgRules porta gli incarichi sull'organizzazione a ciò che l'accesso concede davvero: le regole di governo
// dei ruoli e, per quelli attivi, lo stesso calcolo dei permessi che si fa all'ingresso.
func applyOrgRules(ctx context.Context, tx pgx.Tx, memberID, memberType string, grants []AccessGrant) error {
	rules, err := rbac.Governance(ctx, tx)
	if err != nil {
		return err
	}
	org, err := auth.MemberPermissions(ctx, tx, auth.Membership{MemberID: memberID, MemberType: memberType})
	if err != nil {
		return err
	}
	for i := range grants {
		g := &grants[i]
		if g.Scope != "tenant" {
			continue
		}
		if memberType != "supplier" {
			g.Permissions = rules.Permissions(g.Permissions)
			if slices.Contains(g.Permissions, rbac.TenantAdmin) && !slices.Contains(g.Permissions, rbac.All) {
				g.Permissions = append(g.Permissions, rbac.All)
			}
		}
		if g.State == "active" {
			g.Permissions = slices.DeleteFunc(g.Permissions, func(p string) bool { return !slices.Contains(org, p) })
		}
	}
	return nil
}

// effectiveAccess raggruppa per ambito i permessi degli incarichi attivi: un permesso su un'unità o su uno spazio
// non vale altrove.
func effectiveAccess(grants []AccessGrant, enabled bool) []AccessPermission {
	out := []AccessPermission{}
	if !enabled {
		return out
	}
	type key struct {
		perm, scope, id string
		sub             bool
	}
	byScope := map[key]int{}
	for i, g := range grants {
		if g.State != "active" {
			continue
		}
		for _, p := range g.Permissions {
			k := key{p, g.Scope, g.ScopeID, g.IncludeSub}
			if index, exists := byScope[k]; exists {
				if !slices.Contains(out[index].From, i) {
					out[index].From = append(out[index].From, i)
				}
				continue
			}
			byScope[k] = len(out)
			out = append(out, AccessPermission{Permission: p, Scope: g.Scope, ScopeID: g.ScopeID, ScopeName: g.ScopeName,
				Space: g.Space, IncludeSub: g.IncludeSub, From: []int{i}})
		}
	}
	slices.SortFunc(out, func(a, b AccessPermission) int {
		return slices.Compare([]string{a.Scope, a.ScopeName, a.Permission, a.ScopeID},
			[]string{b.Scope, b.ScopeName, b.Permission, b.ScopeID})
	})
	return out
}
