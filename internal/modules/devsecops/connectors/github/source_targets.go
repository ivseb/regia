package github

import (
	"context"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/db"
	"strings"
)

// Il riferimento viene risolto dal server e rientra nell'impronta dell'anteprima.
type SourceTarget struct {
	Role               contract.RepositoryRole `json:"role,omitempty"`
	ApplicationVersion bool                    `json:"application_version"`
	Versions           bool                    `json:"versions"`
	Ref                string                  `json:"catalog_application,omitempty"`
	Name               string                  `json:"name"`
	Repository         string                  `json:"repository,omitempty"`
	Application        string                  `json:"application,omitempty"`
	Branch             string                  `json:"branch,omitempty"`
	Revision           string                  `json:"revision,omitempty"`
	Commit             string                  `json:"commit,omitempty"`
}

// Targets indicizza per nome del repository le sorgenti che chi chiede può usare.
type Targets map[string]SourceTarget

// I consensi del catalogo prevalgono sulle eccezioni configurate a mano.
// Non si ripiega su un indirizzo pubblico se un connettore smette di rispondere.
func AllowedSources(ctx context.Context, tx pgx.Tx, catalog bool, eng *engine.Service, actor engine.Actor) ([]string, Targets, error) {
	list, err := githubsql.New(tx).AllowedSources(ctx, githubsql.AllowedSourcesParams{Catalog: catalog, Admin: actor.Has("tenant.admin"), MemberID: actor.MemberID})
	if err != nil {
		return nil, nil, err
	}
	visible := map[string]bool{}
	if !actor.Has("tenant.admin") {
		ids := make([]string, 0, len(list))
		for _, v := range list {
			ids = append(ids, v.Application)
		}
		found, x := eng.VisibleElementIDs(ctx, tx, actor, ids)
		if x != nil {
			return nil, nil, x
		}
		for _, id := range found {
			visible[id] = true
		}
	}
	refs := Targets{}
	var names []string
	for _, v := range list {
		if !actor.Has("tenant.admin") && !visible[v.Application] {
			continue
		}
		if _, ok := PublicDiscoveryRepo(v.Name); !ok && v.Repository == "" {
			continue
		}
		role := contract.RepositoryRole(v.Role)
		refs[v.Name] = SourceTarget{Role: role, ApplicationVersion: v.Repository != "" && role.Application(), Versions: v.Repository != "" && role.Versions(), Ref: v.Ref, Name: v.Name, Repository: v.Repository, Application: v.Application, Branch: v.Branch, Revision: v.Revision}
		names = append(names, v.Name)
	}
	return names, refs, nil
}

func (s *Service) sourceClient(ctx context.Context, tenant string, target SourceTarget) (*Integration, secrets, error) {
	var it *Integration
	var sec secrets
	err := s.o.DB.InTenant(ctx, tenant, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		integration, err := githubsql.New(tx).SourceIntegration(ctx, githubsql.SourceIntegrationParams{RepositoryID: target.Repository, FullName: target.Name})
		if err != nil {
			return err
		}
		it, sec, err = s.load(ctx, tx, integration)
		return err
	})
	return it, sec, err
}

// Reference è il punto del repository da leggere: il commit fissato, altrimenti il ramo, altrimenti HEAD.
func (t SourceTarget) Reference() string {
	if t.Commit != "" {
		return t.Commit
	}
	if strings.TrimSpace(t.Branch) == "" {
		return "HEAD"
	}
	return t.Branch
}
