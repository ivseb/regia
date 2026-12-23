package vulns

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
)

// Configurazione: tutto ciò che serve a scegliere nell'editor della politica.

// VulnConfig è la configurazione con le scelte disponibili.
type VulnConfig struct {
	Policy          VulnPolicy       `json:"policy"`
	ExceptionPolicy *ExceptionPolicy `json:"exception_policy"`
	Teams           []IDName         `json:"teams"`
	Groups          []IDName         `json:"groups"`
	Members         []IDName         `json:"members"`
	Roles           []IDName         `json:"roles"`
	Bodies          []IDName         `json:"bodies"`
	Fields          []IDName         `json:"fields"`
	// PublicLists: a che punto sono gli elenchi pubblici dei problemi usati in attacchi.
	PublicLists []PublicList `json:"public_lists"`
	CanEdit     bool         `json:"can_edit"`
}

// VulnConfig legge la configurazione.
func (s *Service) VulnConfig(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*VulnConfig, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	c := &VulnConfig{CanEdit: core.CanConfigure(actor)}
	var err error
	if c.Policy, err = LoadVulnPolicy(ctx, tx); err != nil {
		return nil, err
	}
	if c.ExceptionPolicy, err = s.GetExceptionPolicy(ctx, tx); err != nil {
		return nil, err
	}
	q := vulnsql.New(tx)
	if c.PublicLists, err = publicLists(ctx, q); err != nil {
		return nil, err
	}
	teams, err := q.ConfigTeams(ctx)
	if err != nil {
		return nil, err
	}
	c.Teams = make([]IDName, 0, len(teams))
	for _, x := range teams {
		c.Teams = append(c.Teams, IDName{ID: x.ID, Name: x.Name})
	}
	groups, err := q.ConfigGroups(ctx)
	if err != nil {
		return nil, err
	}
	c.Groups = make([]IDName, 0, len(groups))
	for _, x := range groups {
		c.Groups = append(c.Groups, IDName{ID: x.ID, Name: x.Name})
	}
	members, err := q.ConfigMembers(ctx)
	if err != nil {
		return nil, err
	}
	c.Members = make([]IDName, 0, len(members))
	for _, x := range members {
		c.Members = append(c.Members, IDName{ID: x.ID, Name: x.Name})
	}
	roles, err := q.ConfigRoles(ctx)
	if err != nil {
		return nil, err
	}
	c.Roles = make([]IDName, 0, len(roles))
	for _, x := range roles {
		c.Roles = append(c.Roles, IDName{ID: x.ID, Name: x.Name})
	}
	bodies, err := q.ConfigBodies(ctx)
	if err != nil {
		return nil, err
	}
	c.Bodies = make([]IDName, 0, len(bodies))
	for _, x := range bodies {
		c.Bodies = append(c.Bodies, IDName{ID: x.ID, Name: x.Name})
	}
	fields, err := q.ConfigFields(ctx)
	if err != nil {
		return nil, err
	}
	c.Fields = make([]IDName, 0, len(fields))
	for _, x := range fields {
		c.Fields = append(c.Fields, IDName{ID: x.ID, Name: x.Name})
	}
	return c, nil
}

// RiskChoices elenca i rischi del registro a cui collegare un'eccezione.
func (s *Service) RiskChoices(ctx context.Context, tx pgx.Tx, q string) ([]IDName, error) {
	rows, err := vulnsql.New(tx).RiskChoices(ctx, strings.TrimSpace(q))
	if err != nil {
		return nil, err
	}
	out := make([]IDName, len(rows))
	for i, r := range rows {
		out[i] = IDName{ID: r.ID, Key: r.Key, Name: r.Name}
	}
	return out, nil
}
