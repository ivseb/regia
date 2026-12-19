package github

import (
	"context"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/i18n"
)

type CatalogSource struct {
	Repository          string                  `json:"repository"`
	Name                string                  `json:"name"`
	Default             string                  `json:"default"`
	Branch              string                  `json:"branch"`
	Enabled             bool                    `json:"enabled"`
	Revision            string                  `json:"revision"`
	Active              bool                    `json:"active"`
	Role                contract.RepositoryRole `json:"role"`
	DocumentationChecks bool                    `json:"documentation_checks"`
}

type SourceCatalog struct {
	Readers   map[string][]SourceReader `json:"readers,omitempty"`
	Items     []CatalogSource           `json:"items"`
	Configure bool                      `json:"configure"`
	Edit      bool                      `json:"edit"`
}

type SourceChange struct {
	PreserveAccess      bool                    `json:"-"`
	Role                contract.RepositoryRole `json:"role,omitempty"`
	DocumentationChecks bool                    `json:"documentation_checks,omitempty"`
	Readers             []SourceReader          `json:"readers,omitempty"`
	Repository          string                  `json:"repository"`
	PublicURL           string                  `json:"public_url"`
	Branch              string                  `json:"branch"`
	Enabled             bool                    `json:"enabled"`
	Revision            string                  `json:"revision"`
	Reason              string                  `json:"reason"`
	Link                bool                    `json:"link"`
	Remove              bool                    `json:"remove"`
}

// Il responsabile del team può scegliere il ramo della propria applicazione.
// Il consenso all'uso del codice rimane in capo all'amministratore.
func sourceRights(ctx context.Context, tx pgx.Tx, actor engine.Actor, app string) (SourceCatalog, error) {
	var rights SourceCatalog
	if !engine.IsUUID(app) {
		return rights, engine.ErrNotFound
	}
	rights.Configure = actor.Has("tenant.admin")
	if !rights.Configure && !actor.Has("element.read") {
		return rights, engine.ErrForbidden
	}
	var lead bool
	err := tx.QueryRow(ctx, `select coalesce(t.manager_id=$2 and not t.archived,false)
 from ext_application a join elements e on (e.tenant_id,e.id)=(a.tenant_id,a.element_id)
 left join org_units t on (t.tenant_id,t.id)=(a.tenant_id,a.owner_team_id)
 where a.element_id=$1 and e.deleted_at is null and a.joined_into is null`, app, actor.MemberID).Scan(&lead)
	if err == pgx.ErrNoRows {
		return rights, engine.ErrNotFound
	}
	rights.Edit = rights.Configure || lead || actor.Has(architecture.PermWrite)
	return rights, err
}

func ApplicationSources(ctx context.Context, tx pgx.Tx, actor engine.Actor, app string) (SourceCatalog, error) {
	result, err := sourceRights(ctx, tx, actor, app)
	if err != nil {
		return result, err
	}
	rows, err := tx.Query(ctx, `select r.id::text, r.full_name, r.default_branch,coalesce(a.branch,''),
 coalesce(a.enabled,false),coalesce(a.revision::text,''),i.active and not r.archived and r.missing_since is null,r.repository_role,r.documentation_checks
 from connector_repositories r join integrations i on (i.tenant_id,i.id)=(r.tenant_id,r.integration_id)
 left join application_sources a on (a.tenant_id,a.repository_id,a.application_id)=(r.tenant_id,r.id,r.application_element_id)
 where i.kind='github' and r.mapping_status='confirmed' and r.application_element_id=$1
 union all select '',source,'HEAD',branch,enabled,revision::text,true,'',false from application_sources
 where application_id=$1 and repository_id is null order by 2`, app)
	if err != nil {
		return result, err
	}
	result.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[CatalogSource])
	if err == nil && result.Configure {
		result.Readers = make(map[string][]SourceReader)
		err = loadReaders(ctx, tx, app, result.Readers)
	}
	return result, err
}

// Selezione limitata ai repository scoperti e ancora disponibili per l'associazione.
func SourceCandidates(ctx context.Context, tx pgx.Tx, q string) ([]CatalogSource, error) {
	rows, err := tx.Query(ctx, `select r.id::text,r.full_name,r.default_branch,'',false,'',true,r.repository_role,r.documentation_checks
 from connector_repositories r join integrations i on (i.tenant_id,i.id)=(r.tenant_id,r.integration_id)
 where i.kind='github' and i.active and r.mapping_status in ('none','suggested') and not r.archived and r.missing_since is null
 and strpos(lower(r.full_name),lower($1))>0 order by lower(r.full_name),r.id limit 31`, strings.TrimSpace(q))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[CatalogSource])
}

func ValidSourceBranch(branch string) bool {
	if branch == "" {
		return true
	}
	if len(branch) > 180 || branch == "@" || strings.HasPrefix(branch, "-") || strings.HasPrefix(branch, "refs/") || strings.HasSuffix(branch, ".") {
		return false
	}
	if strings.ContainsAny(branch, "~^:?*[\\#%") || strings.Contains(branch, "..") || strings.Contains(branch, "@{") ||
		strings.IndexFunc(branch, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return false
	}
	for _, part := range strings.Split(branch, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

func invalidSource(ctx context.Context, field, code string) error {
	return engine.InvalidCode(code, field, "%s", i18n.T(i18n.Lang(ctx), code))
}

func (s *Service) sourceBinding(ctx context.Context, tx pgx.Tx, a Actor, app string, in SourceChange) (string, error) {
	if in.Repository == "" {
		if _, ok := PublicDiscoveryRepo(in.PublicURL); !ok {
			return "", invalidSource(ctx, "repository", "validation.devsecops.source_repository")
		}
		return in.PublicURL, nil
	}
	if !validID(in.Repository) || in.PublicURL != "" {
		return "", invalidSource(ctx, "repository", "validation.devsecops.source_repository")
	}
	var name, integration, status, mapped string
	var active bool
	err := tx.QueryRow(ctx, `select r.full_name,i.id::text,r.mapping_status,coalesce(r.application_element_id::text,''),i.active and not r.archived and r.missing_since is null
 from connector_repositories r join integrations i on (i.tenant_id,i.id)=(r.tenant_id,r.integration_id)
 where r.id=$1 and i.kind='github' for update of r`, in.Repository).Scan(&name, &integration, &status, &mapped, &active)
	if err == pgx.ErrNoRows {
		return "", engine.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if !active && (in.Link || in.Enabled) {
		return "", engine.ErrConflict
	}
	if !in.Link {
		if mapped != app || status != "confirmed" {
			return "", engine.ErrConflict
		}
		return name, nil
	}
	if status != "none" && status != "suggested" {
		return "", engine.ErrConflict
	}
	_, err = s.mapOne(ctx, tx, a, integration, in.Repository, MapInput{Status: "confirmed", ApplicationID: &app})
	return name, err
}

func (s *Service) ChangeSource(ctx context.Context, tx pgx.Tx, actor engine.Actor, a Actor, app string, in SourceChange) error {
	rights, err := sourceRights(ctx, tx, actor, app)
	if err != nil {
		return err
	}
	if !rights.Edit || (!rights.Configure && (in.Link || in.Remove || in.Readers != nil)) {
		return engine.ErrForbidden
	}
	reason := strings.TrimSpace(in.Reason)
	if n := len([]rune(reason)); n < 10 || n > 500 {
		return invalidSource(ctx, "reason", "validation.devsecops.source_reason")
	}
	if !ValidSourceBranch(in.Branch) {
		return invalidSource(ctx, "branch", "validation.devsecops.source_branch")
	}
	name, err := s.sourceBinding(ctx, tx, a, app, in)
	if err != nil {
		return err
	}
	if in.PreserveAccess {
		err = tx.QueryRow(ctx, `select exists(select from application_sources where application_id=$1 and source=$2 and enabled)`, app, name).Scan(&in.Enabled)
		if err != nil {
			return err
		}
	}
	if err = saveSource(ctx, tx, app, name, rights.Configure, in); err != nil {
		return err
	}
	if err = changeRole(ctx, tx, rights.Configure, in); err != nil {
		return err
	}
	if rights.Configure {
		if err = saveReaders(ctx, tx, name, in); err != nil {
			return err
		}
	}
	return audited(ctx, tx, a, "architecture.source.updated", "application", app, map[string]any{
		"role": in.Role, "documentation_checks": in.DocumentationChecks, "source": name, "branch": in.Branch, "enabled": in.Enabled, "remove": in.Remove, "reason": reason, "readers_changed": in.Readers != nil || !in.Enabled, "reader_count": len(in.Readers),
	})
}

func saveSource(ctx context.Context, tx pgx.Tx, app, name string, admin bool, in SourceChange) error {
	var rev, owner string
	var enabled bool
	err := tx.QueryRow(ctx, `select revision::text,application_id::text,enabled from application_sources where source=$1 for update`, name).Scan(&rev, &owner, &enabled)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	if rev != in.Revision || (owner != "" && owner != app) {
		return engine.ErrConflict
	}
	if !admin && (enabled != in.Enabled || (rev == "" && in.Repository == "")) {
		return engine.ErrForbidden
	}
	if in.Remove {
		if rev == "" || in.Repository != "" {
			return engine.ErrConflict
		}
		_, err = tx.Exec(ctx, `delete from application_sources where source=$1`, name)
		return err
	}
	if rev == "" {
		tag, x := tx.Exec(ctx, `insert into application_sources (application_id,source,repository_id,branch,enabled)
  values($1,$2,nullif($3,'')::uuid,$4,$5) on conflict do nothing`, app, name, in.Repository, in.Branch, in.Enabled)
		if x != nil {
			return x
		}
		if tag.RowsAffected() != 1 {
			return engine.ErrConflict
		}
	} else {
		if _, err = tx.Exec(ctx, `update application_sources set enabled=$2,branch=$3,revision=gen_random_uuid()
  where source=$1`, name, in.Enabled, in.Branch); err != nil {
			return err
		}
	}
	// Trasferire un consenso esplicito evita che una vecchia eccezione riabiliti un repository scollegato.
	if admin {
		_, err = tx.Exec(ctx, `update discovery_config set repositories=array(select x from unnest(repositories) x where lower(x)<>lower($1))
    where exists(select from unnest(repositories) x where lower(x)=lower($1))`, name)
		return err
	}
	return nil
}
