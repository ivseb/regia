package github

import (
	"context"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/i18n"
)

// CatalogSource è un repository nel catalogo delle sorgenti di un'applicazione: il ramo scelto, se il codice può essere usato (Enabled), il ruolo e il consenso a leggere la documentazione.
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

// SourceCatalog è l'elenco delle sorgenti di un'applicazione con i diritti di chi lo chiede: Configure per l'amministratore, Edit per chi può cambiare il ramo.
type SourceCatalog struct {
	Readers   map[string][]SourceReader `json:"readers,omitempty"`
	Items     []CatalogSource           `json:"items"`
	Configure bool                      `json:"configure"`
	Edit      bool                      `json:"edit"`
}

// SourceChange è la modifica di una sorgente: Revision è quella letta (se è cambiata la modifica è rifiutata) e Reason, da 10 a 500 caratteri, finisce nel registro.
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
	lead, err := githubsql.New(tx).SourceLead(ctx, githubsql.SourceLeadParams{MemberID: actor.MemberID, ApplicationID: app})
	if err == pgx.ErrNoRows {
		return rights, engine.ErrNotFound
	}
	rights.Edit = rights.Configure || lead || actor.Has(architecture.PermWrite)
	return rights, err
}

// ApplicationSources elenca le sorgenti di un'applicazione. Serve tenant.admin o element.read; ErrNotFound se l'identificativo non è valido o l'applicazione non c'è. I lettori delegati compaiono solo per l'amministratore.
func ApplicationSources(ctx context.Context, tx pgx.Tx, actor engine.Actor, app string) (SourceCatalog, error) {
	result, err := sourceRights(ctx, tx, actor, app)
	if err != nil {
		return result, err
	}
	rows, err := githubsql.New(tx).ApplicationSources(ctx, app)
	if err != nil {
		return result, err
	}
	result.Items = make([]CatalogSource, 0, len(rows))
	for _, r := range rows {
		result.Items = append(result.Items, CatalogSource{Repository: r.Repository, Name: r.Name, Default: r.Default, Branch: r.Branch, Enabled: r.Enabled,
			Revision: r.Revision, Active: r.Active, Role: contract.RepositoryRole(r.Role), DocumentationChecks: r.DocumentationChecks})
	}
	if result.Configure {
		result.Readers = make(map[string][]SourceReader)
		err = loadReaders(ctx, tx, app, result.Readers)
	}
	return result, err
}

// Selezione limitata ai repository scoperti e ancora disponibili per l'associazione.
func SourceCandidates(ctx context.Context, tx pgx.Tx, q string) ([]CatalogSource, error) {
	rows, err := githubsql.New(tx).SourceCandidates(ctx, strings.TrimSpace(q))
	if err != nil {
		return nil, err
	}
	out := make([]CatalogSource, len(rows))
	for i, r := range rows {
		out[i] = CatalogSource{Repository: r.Repository, Name: r.Name, Default: r.Default, Branch: r.Branch, Enabled: r.Enabled,
			Revision: r.Revision, Active: r.Active, Role: contract.RepositoryRole(r.Role), DocumentationChecks: r.DocumentationChecks}
	}
	return out, nil
}

// ValidSourceBranch dice se il nome del ramo è accettabile; il nome vuoto vale (ramo predefinito). Rifiuta ciò che git non ammette, i prefissi refs/ e - e i nomi oltre 180 caratteri.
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
	repo, err := githubsql.New(tx).LockSourceRepository(ctx, in.Repository)
	if err == pgx.ErrNoRows {
		return "", engine.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	name, integration, status, mapped, active := repo.FullName, repo.IntegrationID, repo.MappingStatus, repo.MappedTo, repo.Active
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

// ChangeSource applica la modifica di una sorgente nella transazione data e la scrive nel registro. Modificare il ramo spetta a chi ha Edit; collegare, rimuovere e delegare lettori solo all'amministratore. ErrConflict se la revisione non è più quella letta.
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
		in.Enabled, err = githubsql.New(tx).SourceEnabled(ctx, githubsql.SourceEnabledParams{ApplicationID: app, Source: name})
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
	return audited(ctx, tx, a, "architecture.source.updated", "application", app, sourceChangeAudit{
		Role: in.Role, DocumentationChecks: in.DocumentationChecks, Source: name, Branch: in.Branch, Enabled: in.Enabled, Remove: in.Remove, Reason: reason,
		ReadersChanged: in.Readers != nil || !in.Enabled, ReaderCount: len(in.Readers),
	})
}

func saveSource(ctx context.Context, tx pgx.Tx, app, name string, admin bool, in SourceChange) error {
	q := githubsql.New(tx)
	cur, err := q.LockSource(ctx, name)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	rev, owner, enabled := cur.Revision, cur.Owner, cur.Enabled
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
		return q.DeleteSource(ctx, name)
	}
	if rev == "" {
		n, x := q.InsertSource(ctx, githubsql.InsertSourceParams{ApplicationID: app, Source: name, RepositoryID: in.Repository, Branch: in.Branch, Enabled: in.Enabled})
		if x != nil {
			return x
		}
		if n != 1 {
			return engine.ErrConflict
		}
	} else if err = q.UpdateSource(ctx, githubsql.UpdateSourceParams{Source: name, Enabled: in.Enabled, Branch: in.Branch}); err != nil {
		return err
	}
	// Trasferire un consenso esplicito evita che una vecchia eccezione riabiliti un repository scollegato.
	if admin {
		return q.DropDiscoveryConsent(ctx, name)
	}
	return nil
}
