package github

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// AppRef è un'applicazione del catalogo come appare accanto a un repository.
type AppRef struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
	Code string `json:"code"`
}

// SuggestionView è la proposta di associazione.
type SuggestionView struct {
	App    AppRef  `json:"application"`
	Score  float64 `json:"score"`
	Reason string  `json:"reason"`
}

// Repository è un repository scoperto.
type Repository struct {
	Role                contract.RepositoryRole `json:"role"`
	DocumentationChecks bool                    `json:"documentation_checks"`
	Versions            bool                    `json:"versions"`
	ID                  string                  `json:"id"`
	ExternalID          string                  `json:"external_id"`
	FullName            string                  `json:"full_name"`
	Name                string                  `json:"name"`
	DefaultBranch       string                  `json:"default_branch"`
	HTMLURL             string                  `json:"html_url"`
	Description         string                  `json:"description"`
	Archived            bool                    `json:"archived"`
	Private             bool                    `json:"private"`
	Missing             bool                    `json:"missing"`
	Status              string                  `json:"status"` // none | suggested | confirmed | ignored
	Application         *AppRef                 `json:"application"`
	Suggestion          *SuggestionView         `json:"suggestion"`
	ServiceName         string                  `json:"service_name"`
	LastSyncedAt        *time.Time              `json:"last_synced_at"`
	LastError           *string                 `json:"last_error"`
	ConfirmedAt         *time.Time              `json:"confirmed_at"`
	// BareTags: anche i tag senza Release valgono come rilasci (scelta nel profilo).
	BareTags bool `json:"bare_tags"`
}

// repoRow è un repository con i cursori (uso interno).
type repoRow struct {
	Repository
	cursors []byte
}

// service è il servizio del contratto per un repository associato.
func (r *Repository) service() contract.Service {
	s := contract.Service{Name: r.ServiceName, Repository: r.FullName, Provider: "github", URL: r.HTMLURL}
	if r.Application != nil {
		s.Application = App{Key: r.Application.Key, Code: r.Application.Code}.Ref()
	}
	return s
}

// Repositories elenca i repository scoperti di un'integrazione.
func (s *Service) Repositories(ctx context.Context, tenantID, integrationID string) ([]Repository, error) {
	out := []Repository{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		it, _, err := s.load(ctx, tx, integrationID)
		if err != nil {
			return err
		}
		def, _, err := definitionFor(ctx, tx, it.Config.ProfileID)
		if err != nil {
			return err
		}
		list, err := orderedRepos(ctx, tx, integrationID)
		for _, r := range list {
			r.BareTags = r.Versions && def.ReadsBareTags(r.FullName)
			out = append(out, r.Repository)
		}
		return err
	})
	return out, err
}

func loadApps(ctx context.Context, tx pgx.Tx) ([]App, error) {
	rows, err := githubsql.New(tx).ListApplicationRefs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]App, len(rows))
	for i, r := range rows {
		out[i] = App{ID: r.ID, Key: r.Ref, Name: r.Title, Code: r.Code}
	}
	return out, nil
}

// DiscoverResult riassume una scoperta dei repository.
type DiscoverResult struct {
	Found     int `json:"found"`
	New       int `json:"new"`
	Missing   int `json:"missing"`
	Suggested int `json:"suggested"`
	// TagQuestions: repository con più schemi di tag, per cui scegliere il rilascio vero (tagfilter.go).
	TagQuestions []TagQuestion `json:"tag_questions"`
}

// Discover legge i repository delle organizzazioni e aggiorna le proposte di associazione.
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
	cl, err := s.client(integrationID, it.Config, sec)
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
		return audited(ctx, tx, a, "devsecops.github.discover", "integration", integrationID, discoverAudit{Found: res.Found, New: res.New, Missing: res.Missing})
	})
	return res, err
}

func (s *Service) discover(ctx context.Context, tenantID string, it *Integration, cl *ghapi.Client) (*DiscoverResult, error) {
	var found []ghapi.Repo
	for _, owner := range it.Config.Owners {
		if err := cl.OwnerRepos(ctx, owner, func(r ghapi.Repo) error {
			if r.Fork || (r.Archived && !it.Config.IncludeArchived) {
				return nil
			}
			found = append(found, r)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	res := &DiscoverResult{Found: len(found)}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := githubsql.New(tx)
		ids := make([]string, 0, len(found))
		for _, r := range found {
			ext := strconv.FormatInt(r.ID, 10)
			ids = append(ids, ext)
			branch := r.DefaultBranch
			if branch == "" {
				branch = "main"
			}
			inserted, err := q.UpsertRepository(ctx, githubsql.UpsertRepositoryParams{ID: db.NewID(), IntegrationID: it.ID, ExternalID: ext, FullName: r.FullName,
				Name: r.Name, DefaultBranch: branch, HtmlUrl: r.HTMLURL, Description: clip.Runes(r.Description, 500), Archived: r.Archived, Private: r.Private,
				ServiceName: strings.ToLower(r.Name)})
			if err != nil {
				return err
			}
			if inserted {
				res.New++
			}
		}
		missing, err := q.MarkRepositoriesMissing(ctx, githubsql.MarkRepositoriesMissingParams{IntegrationID: it.ID, ExternalIds: ids})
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
	q := githubsql.New(tx)
	list, err := q.PendingSuggestions(ctx, integrationID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range list {
		sg := Suggest(p.Name, apps)
		if sg == nil {
			if err := q.ClearSuggestion(ctx, p.ID); err != nil {
				return n, err
			}
			continue
		}
		n++
		score := float32(sg.Score)
		if err := q.SetSuggestion(ctx, githubsql.SetSuggestionParams{ID: p.ID, SuggestedElementID: &sg.App.ID, SuggestionScore: &score, SuggestionReason: &sg.Reason}); err != nil {
			return n, err
		}
	}
	return n, nil
}

// MapInput conferma, ignora o annulla l'associazione di un repository.
type MapInput struct {
	Role          contract.RepositoryRole `json:"role,omitempty"`
	Reason        string                  `json:"reason,omitempty"`
	Status        string                  `json:"status"` // confirmed | ignored | none
	ApplicationID *string                 `json:"application_id"`
	ServiceName   *string                 `json:"service_name"`
}

// MapRepository applica una decisione sull'associazione.
func (s *Service) MapRepository(ctx context.Context, a Actor, integrationID, repoID string, in MapInput) (*Repository, error) {
	if !validID(repoID) {
		return nil, ErrRepoNotFound
	}
	var out *Repository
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

// confirmRepositoryMapping associa il repository all'applicazione del catalogo, rifiutando un nome di servizio già usato.
func confirmRepositoryMapping(ctx context.Context, tx pgx.Tx, a Actor, repoID, svcName string, in MapInput, cur repoRow) error {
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
	q := githubsql.New(tx)
	exists, err := q.ApplicationExists(ctx, appID)
	if err != nil {
		return err
	}
	if !exists {
		return invalid("application_id", "applicazione inesistente")
	}
	dup, err := q.DuplicateServiceName(ctx, githubsql.DuplicateServiceNameParams{ServiceName: svcName, ID: repoID})
	if err == nil {
		return invalid("service_name", "il nome del servizio «"+svcName+"» è già usato da "+dup+": scegline un altro")
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err := q.ConfirmRepositoryMapping(ctx, githubsql.ConfirmRepositoryMappingParams{ID: repoID, ApplicationElementID: &appID, ServiceName: svcName,
		ConfirmedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return err
	}
	return nil
}

// mappedServiceName è il nome del servizio dopo l'associazione: quello richiesto, se valido, altrimenti quello attuale.
func mappedServiceName(cur repoRow, in MapInput) (string, error) {
	svcName := cur.ServiceName
	if in.ServiceName != nil {
		svcName = strings.ToLower(strings.TrimSpace(*in.ServiceName))
		if svcName == "" || len(svcName) > 100 || strings.ContainsAny(svcName, " /\\") {
			return "", invalid("service_name", "nome del servizio non valido (minuscole, senza spazi né barre, al massimo 100 caratteri)")
		}
	}
	return svcName, nil
}

func (s *Service) mapOne(ctx context.Context, tx pgx.Tx, a Actor, integrationID, repoID string, in MapInput) (*Repository, error) {
	list, err := lockedRepos(ctx, tx, integrationID, repoID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrRepoNotFound
	}
	cur := list[0]
	if err := initialRole(ctx, tx, cur, in); err != nil {
		return nil, err
	}
	svcName, err := mappedServiceName(cur, in)
	if err != nil {
		return nil, err
	}
	switch in.Status {
	case "confirmed":
		if err := confirmRepositoryMapping(ctx, tx, a, repoID, svcName, in, cur); err != nil {
			return nil, err
		}
	case "ignored":
		if err := githubsql.New(tx).IgnoreRepositoryMapping(ctx, repoID); err != nil {
			return nil, err
		}
	case "none":
		if err := githubsql.New(tx).ResetRepositoryMapping(ctx, githubsql.ResetRepositoryMappingParams{ID: repoID, ServiceName: svcName}); err != nil {
			return nil, err
		}
		if _, err := s.suggest(ctx, tx, integrationID); err != nil {
			return nil, err
		}
	default:
		return nil, invalid("status", "ammessi confirmed, ignored e none")
	}
	if err := audited(ctx, tx, a, "devsecops.github.repository_map", "integration", integrationID,
		repositoryMapAudit{Repository: cur.FullName, Status: in.Status, Service: svcName, Application: in.ApplicationID, Role: in.Role, Reason: strings.TrimSpace(in.Reason)}); err != nil {
		return nil, err
	}
	list, err = repoByID(ctx, tx, repoID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	out := list[0].Repository
	// Il servizio appena associato si annuncia al modulo devsecops, se lo vuole sapere.
	if out.Status == "confirmed" {
		if si, ok := s.o.Ingestor.(contract.ServiceIngestor); ok {
			if err := si.IngestService(ctx, tx, systemActor(a), out.service()); err != nil {
				return nil, err
			}
		}
	}
	return &out, nil
}

// AcceptSuggestions conferma in blocco le proposte dei repository indicati.
func (s *Service) AcceptSuggestions(ctx context.Context, a Actor, integrationID string, repoIDs []string) (int, error) {
	if len(repoIDs) > 500 {
		return 0, invalid("ids", "al massimo 500 repository alla volta")
	}
	n := 0
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		for _, id := range repoIDs {
			if !validID(id) {
				return ErrRepoNotFound
			}
			suggested, err := githubsql.New(tx).SuggestedElement(ctx, githubsql.SuggestedElementParams{ID: id, IntegrationID: integrationID})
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
