package responsibilities

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/responsibilities/internal/responsibilitiessql"
	"regia/internal/platform/rbac"
)

// DutyHolder è una persona attiva con i permessi che ha di suo (senza «*»).
type DutyHolder struct {
	ID    string
	Name  string
	Perms []string
	Admin bool
}

// LoadDutyHolders legge le persone attive con i loro permessi propri, già espansi.
func LoadDutyHolders(ctx context.Context, tx pgx.Tx) ([]DutyHolder, error) {
	rules, err := rbac.Governance(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := responsibilitiessql.New(tx).DutyHolders(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]DutyHolder, len(rows))
	for i, r := range rows {
		perms := make([]string, 0, len(r.Perms))
		for _, p := range r.Perms {
			if area, ok := strings.CutPrefix(p, "area:"); ok {
				p = rbac.AreaPermission(area)
			}
			if p != "" {
				perms = append(perms, p)
			}
		}
		out[i] = DutyHolder{ID: r.ID, Name: r.DisplayName, Perms: rules.Permissions(perms), Admin: r.Admin}
	}
	return out, nil
}

// DutyRole è un ruolo dell'organizzazione che permette un'azione (mai quello con «*»).
type DutyRole struct {
	ID   string `json:"id"`
	Key  string `json:"key,omitempty"`
	Name string `json:"name"`
}

// RoleWithPerms è un ruolo dell'organizzazione con i permessi che dà.
type RoleWithPerms struct {
	DutyRole
	Perms []string
}

// LoadRolesWithPerms elenca i ruoli dell'organizzazione con i loro permessi, tradotti secondo le regole di
// governo in vigore.
func LoadRolesWithPerms(ctx context.Context, tx pgx.Tx) ([]RoleWithPerms, error) {
	rules, err := rbac.Governance(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := responsibilitiessql.New(tx).OrganizationRoles(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RoleWithPerms, len(rows))
	for i, r := range rows {
		out[i] = RoleWithPerms{DutyRole: DutyRole{ID: r.ID, Key: r.Key, Name: r.Name}, Perms: rules.Permissions(r.Permissions)}
	}
	return out, nil
}

// ProjectManager è una persona attiva che guida almeno un progetto aperto.
type ProjectManager struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Projects int    `json:"projects"`
}

// ProjectManagers: chi ha il ruolo project_manager su progetti aperti (non chiusi né annullati, non
// bozze), di persona o con un gruppo, con quanti progetti guida. Il ruolo si dà sul progetto, non
// nell'organizzazione: per questo non sta in rbac.Duties.
func ProjectManagers(ctx context.Context, tx pgx.Tx) ([]ProjectManager, error) {
	rows, err := responsibilitiessql.New(tx).ProjectManagers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ProjectManager, len(rows))
	for i, r := range rows {
		out[i] = ProjectManager{ID: r.ID, Name: r.DisplayName, Projects: int(r.Projects)}
	}
	return out, nil
}
