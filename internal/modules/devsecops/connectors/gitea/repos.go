package gitea

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/gitea/giteaapi"
	"regia/internal/modules/devsecops/connectors/gitea/internal/giteasql"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// I repository scoperti stanno in connector_repositories (la tabella generica dei
// connettori), con l'id numerico del repository come external_id. La forma è quella del
// connettore GitHub (ghconn.Repository), così l'interfaccia riusa gli stessi tipi.

// Repo è un repository scoperto.
type Repo = ghconn.Repository

// repoRow è un repository con i cursori (uso interno).
type repoRow struct {
	Repo
	cursors []byte
}

// repoRowOf costruisce il repository dalla riga letta: le query che lo leggono (elenco, confermati,
// presenti, blocco per modifica, per id) hanno le stesse colonne e quindi la stessa conversione.
func repoRowOf(x giteasql.ReposRow) repoRow {
	r := repoRow{cursors: x.Cursors}
	r.ID, r.ExternalID, r.FullName, r.Name, r.DefaultBranch, r.HTMLURL, r.Description = x.ID, x.ExternalID, x.FullName, x.Name, x.DefaultBranch, x.HtmlUrl, x.Description
	r.Archived, r.Private, r.Missing, r.Status = x.Archived, x.Private, x.Missing, x.MappingStatus
	r.ServiceName, r.LastSyncedAt, r.LastError, r.ConfirmedAt = x.ServiceName, x.LastSyncedAt, x.LastError, x.ConfirmedAt
	if x.AppID != nil {
		r.Application = &ghconn.AppRef{ID: *x.AppID, Key: sqlval.Deref(x.AppRef), Name: sqlval.Deref(x.AppTitle), Code: x.AppCode}
	}
	if x.SuggestedID != nil && r.Status == "suggested" {
		r.Suggestion = &ghconn.SuggestionView{App: ghconn.AppRef{ID: *x.SuggestedID, Key: sqlval.Deref(x.SuggestedRef),
			Name: sqlval.Deref(x.SuggestedTitle), Code: x.SuggestedCode}, Reason: sqlval.Deref(x.SuggestionReason)}
		if x.SuggestionScore != nil {
			r.Suggestion.Score = float64(*x.SuggestionScore)
		}
	}
	return r
}

// serviceOf è il servizio del contratto per un repository associato.
func serviceOf(r Repo) contract.Service {
	s := contract.Service{Name: r.ServiceName, Repository: r.FullName, Provider: "gitea", URL: r.HTMLURL}
	if r.Application != nil {
		s.Application = ghconn.App{Key: r.Application.Key, Code: r.Application.Code}.Ref()
	}
	return s
}

// Repos elenca i repository scoperti di un'integrazione.
func (s *Service) Repos(ctx context.Context, tenantID, integrationID string) ([]Repo, error) {
	out := []Repo{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		rows, err := giteasql.New(tx).Repos(ctx, integrationID)
		for _, r := range rows {
			out = append(out, repoRowOf(r).Repo)
		}
		return err
	})
	return out, err
}

func loadApps(ctx context.Context, tx pgx.Tx) ([]ghconn.App, error) {
	rows, err := giteasql.New(tx).Applications(ctx)
	if err != nil {
		return nil, err
	}
	apps := make([]ghconn.App, len(rows))
	for i, r := range rows {
		apps[i] = ghconn.App{ID: r.ID, Key: sqlval.Deref(r.Ref), Name: r.Title, Code: r.Code}
	}
	return apps, nil
}

// DiscoverResult riassume una scoperta dei repository.
type DiscoverResult = ghconn.DiscoverResult

// Discover legge i repository dei proprietari e aggiorna le proposte di associazione.
func (s *Service) Discover(ctx context.Context, a Actor, integrationID string) (*DiscoverResult, error) {
	var it *Integration
	var sec secrets
	if err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		it, sec, err = s.load(ctx, tx, integrationID)
		return err
	}); err != nil {
		return nil, err
	}
	cl, err := s.client(it.Config, sec)
	if err != nil {
		return nil, &Error{Status: 422, Code: "integration.config", Msg: err.Error()}
	}
	res, err := s.discover(ctx, a.TenantID, it, cl)
	if err != nil {
		return nil, err
	}
	if res.TagQuestions, err = s.tagQuestions(ctx, a.TenantID, it, cl); err != nil {
		return nil, err
	}
	err = s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.gitea.discover", "integration", integrationID, discoverAudit{Found: res.Found, New: res.New, Missing: res.Missing})
	})
	return res, err
}

func (s *Service) discover(ctx context.Context, tenantID string, it *Integration, cl *giteaapi.Client) (*DiscoverResult, error) {
	seen := map[int64]bool{}
	var found []giteaapi.Repo
	add := func(p giteaapi.Repo) error {
		if seen[p.ID] || p.Fork || (p.Archived && !it.Config.IncludeArchived) {
			return nil
		}
		seen[p.ID] = true
		found = append(found, p)
		return nil
	}
	for _, o := range it.Config.Owners {
		if err := cl.OwnerRepos(ctx, o, add); err != nil {
			return nil, err
		}
	}
	for _, path := range it.Config.Repositories {
		p, err := cl.Repo(ctx, path)
		if err != nil {
			return nil, err
		}
		_ = add(*p)
	}
	res := &DiscoverResult{Found: len(found)}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := giteasql.New(tx)
		ids := make([]string, 0, len(found))
		for _, r := range found {
			ext := strconv.FormatInt(r.ID, 10)
			ids = append(ids, ext)
			branch := r.DefaultBranch
			if branch == "" {
				branch = "main"
			}
			name := r.Name
			inserted, err := q.UpsertRepo(ctx, giteasql.UpsertRepoParams{ID: db.NewID(), IntegrationID: it.ID, ExternalID: ext, FullName: r.FullName,
				Name: name, DefaultBranch: branch, HtmlUrl: r.HTMLURL, Description: clip.Runes(r.Description, 500), Archived: r.Archived,
				Private: r.Private, ServiceName: strings.ToLower(name)})
			if err != nil {
				return err
			}
			if inserted {
				res.New++
			}
		}
		missing, err := q.MarkReposMissing(ctx, giteasql.MarkReposMissingParams{IntegrationID: it.ID, Found: ids})
		if err != nil {
			return err
		}
		res.Missing = int(missing)
		n, err := s.suggest(ctx, tx, it.ID)
		res.Suggested = n
		return err
	})
	return res, err
}

// suggest ricalcola le proposte dei repository non ancora associati né ignorati.
func (s *Service) suggest(ctx context.Context, tx pgx.Tx, integrationID string) (int, error) {
	apps, err := loadApps(ctx, tx)
	if err != nil {
		return 0, err
	}
	q := giteasql.New(tx)
	list, err := q.PendingRepos(ctx, integrationID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range list {
		sg := ghconn.Suggest(p.Name, apps)
		if sg == nil {
			if err := q.ClearSuggestion(ctx, p.ID); err != nil {
				return n, err
			}
			continue
		}
		n++
		score := float32(sg.Score)
		if err := q.SetSuggestion(ctx, giteasql.SetSuggestionParams{ID: p.ID, Suggested: &sg.App.ID, Score: &score, Reason: &sg.Reason}); err != nil {
			return n, err
		}
	}
	return n, nil
}

// MapInput conferma, ignora o annulla l'associazione di un repository.
type MapInput = ghconn.MapInput

// MapRepo applica una decisione sull'associazione.
func (s *Service) MapRepo(ctx context.Context, a Actor, integrationID, repoID string, in MapInput) (*Repo, error) {
	if !validID(repoID) {
		return nil, ErrRepoNotFound
	}
	var out *Repo
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		r, err := s.mapOne(ctx, tx, a, integrationID, repoID, in)
		out = r
		return err
	})
	return out, err
}

func (s *Service) mapOne(ctx context.Context, tx pgx.Tx, a Actor, integrationID, repoID string, in MapInput) (*Repo, error) {
	q := giteasql.New(tx)
	locked, err := q.RepoForUpdate(ctx, giteasql.RepoForUpdateParams{IntegrationID: integrationID, ID: repoID})
	if err != nil {
		return nil, err
	}
	if len(locked) == 0 {
		return nil, ErrRepoNotFound
	}
	cur := repoRowOf(giteasql.ReposRow(locked[0]))
	svcName, err := mapServiceName(in, cur.ServiceName)
	if err != nil {
		return nil, err
	}
	switch in.Status {
	case "confirmed":
		if err := confirmRepo(ctx, q, a, repoID, svcName, in, cur); err != nil {
			return nil, err
		}
	case "ignored":
		if err := q.IgnoreRepo(ctx, repoID); err != nil {
			return nil, err
		}
	case "none":
		if err := q.ResetRepo(ctx, giteasql.ResetRepoParams{ID: repoID, ServiceName: svcName}); err != nil {
			return nil, err
		}
		if _, err := s.suggest(ctx, tx, integrationID); err != nil {
			return nil, err
		}
	default:
		return nil, invalid("status", "ammessi confirmed, ignored e none")
	}
	if err := audited(ctx, tx, a, "devsecops.gitea.repo_map", "integration", integrationID,
		repoMapAudit{Repo: cur.FullName, Status: in.Status, Service: svcName, Application: in.ApplicationID}); err != nil {
		return nil, err
	}
	list, err := q.RepoByID(ctx, giteasql.RepoByIDParams{ID: repoID})
	if err != nil || len(list) == 0 {
		return nil, err
	}
	out := repoRowOf(giteasql.ReposRow(list[0])).Repo
	if out.Status == "confirmed" {
		if si, ok := s.o.Ingestor.(contract.ServiceIngestor); ok {
			if err := si.IngestService(ctx, tx, systemActor(a), serviceOf(out)); err != nil {
				return nil, err
			}
		}
	}
	return &out, nil
}

// mapServiceName restituisce il nome del servizio: quello indicato, se valido, oppure l'attuale.
func mapServiceName(in MapInput, current string) (string, error) {
	svcName := current
	if in.ServiceName != nil {
		svcName = strings.ToLower(strings.TrimSpace(*in.ServiceName))
		if svcName == "" || len(svcName) > 100 || strings.ContainsAny(svcName, " /\\") {
			return "", invalid("service_name", "nome del servizio non valido (minuscole, senza spazi né barre, al massimo 100 caratteri)")
		}
	}
	return svcName, nil
}

// confirmRepo associa il repository a un'applicazione, controllando che esista e che il nome del servizio sia libero.
func confirmRepo(ctx context.Context, q *giteasql.Queries, a Actor, repoID, svcName string, in MapInput, cur repoRow) error {
	appID := ""
	if in.ApplicationID != nil {
		appID = strings.TrimSpace(*in.ApplicationID)
	} else if cur.Application != nil {
		appID = cur.Application.ID
	} else if cur.Suggestion != nil {
		appID = cur.Suggestion.App.ID
	}
	if !validID(appID) {
		return invalid("application_id", "scegli l'applicazione del catalogo")
	}
	exists, err := q.ApplicationExists(ctx, appID)
	if err != nil {
		return err
	}
	if !exists {
		return invalid("application_id", "applicazione inesistente")
	}
	dup, err := q.ServiceNameOwner(ctx, giteasql.ServiceNameOwnerParams{ServiceName: svcName, ID: repoID})
	if err == nil {
		return invalid("service_name", "il nome del servizio «"+svcName+"» è già usato da "+dup+": scegline un altro")
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err := q.ConfirmRepo(ctx, giteasql.ConfirmRepoParams{ID: repoID, Application: appID, ServiceName: svcName,
		ConfirmedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return err
	}
	return nil
}

// AcceptSuggestions conferma in blocco le proposte dei repository indicati.
func (s *Service) AcceptSuggestions(ctx context.Context, a Actor, integrationID string, ids []string) (int, error) {
	if len(ids) > 500 {
		return 0, invalid("ids", "al massimo 500 repository alla volta")
	}
	n := 0
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		for _, id := range ids {
			if !validID(id) {
				return ErrRepoNotFound
			}
			suggested, err := giteasql.New(tx).SuggestedApplication(ctx, giteasql.SuggestedApplicationParams{ID: id, IntegrationID: integrationID})
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					continue
				}
				return err
			}
			if suggested == nil {
				continue
			}
			if _, err := s.mapOne(ctx, tx, a, integrationID, id, MapInput{Status: "confirmed", ApplicationID: suggested}); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}
