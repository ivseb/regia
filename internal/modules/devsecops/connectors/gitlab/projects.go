package gitlab

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/gitlab/glapi"
	"regia/internal/modules/devsecops/connectors/gitlab/internal/gitlabsql"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// I progetti scoperti stanno in connector_repositories (la tabella generica dei
// connettori), con l'id numerico del progetto come external_id. La forma è quella del
// connettore GitHub (ghconn.Repository), così l'interfaccia riusa gli stessi tipi.

// Project è un progetto scoperto.
type Project = ghconn.Repository

// projectRow è un progetto con i cursori (uso interno).
type projectRow struct {
	Project
	cursors []byte
}

func (p projectRow) pid() int64 {
	n, _ := strconv.ParseInt(p.ExternalID, 10, 64)
	return n
}

// projectFromRow compone un progetto dalla riga letta; le altre query con le stesse colonne
// (PresentProjects, ProjectForUpdate, ProjectByID, ConfirmedProjects) si convertono in ProjectsRow.
func projectFromRow(r gitlabsql.ProjectsRow) projectRow {
	p := projectRow{cursors: r.Cursors}
	p.ID, p.ExternalID, p.FullName, p.Name, p.DefaultBranch, p.HTMLURL, p.Description = r.ID, r.ExternalID, r.FullName, r.Name, r.DefaultBranch, r.HtmlUrl, r.Description
	p.Archived, p.Private, p.Missing, p.Status, p.ServiceName = r.Archived, r.Private, r.Missing, r.MappingStatus, r.ServiceName
	p.LastSyncedAt, p.LastError, p.ConfirmedAt = r.LastSyncedAt, r.LastError, r.ConfirmedAt
	if r.AppID != nil {
		p.Application = &ghconn.AppRef{ID: *r.AppID, Key: sqlval.Deref(r.AppKey), Name: sqlval.Deref(r.AppName), Code: r.AppCode}
	}
	if r.SugID != nil && p.Status == "suggested" {
		p.Suggestion = &ghconn.SuggestionView{App: ghconn.AppRef{ID: *r.SugID, Key: sqlval.Deref(r.SugKey), Name: sqlval.Deref(r.SugName), Code: r.SugCode},
			Reason: sqlval.Deref(r.SuggestionReason)}
		if r.SuggestionScore != nil {
			p.Suggestion.Score = float64(*r.SuggestionScore)
		}
	}
	return p
}

// serviceOf è il servizio del contratto per un progetto associato.
func serviceOf(r Project) contract.Service {
	s := contract.Service{Name: r.ServiceName, Repository: r.FullName, Provider: "gitlab", URL: r.HTMLURL}
	if r.Application != nil {
		s.Application = ghconn.App{Key: r.Application.Key, Code: r.Application.Code}.Ref()
	}
	return s
}

// Projects elenca i progetti scoperti di un'integrazione.
func (s *Service) Projects(ctx context.Context, tenantID, integrationID string) ([]Project, error) {
	out := []Project{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		rows, err := gitlabsql.New(tx).Projects(ctx, integrationID)
		for _, r := range rows {
			out = append(out, projectFromRow(r).Project)
		}
		return err
	})
	return out, err
}

func loadApps(ctx context.Context, tx pgx.Tx) ([]ghconn.App, error) {
	rows, err := gitlabsql.New(tx).CatalogApplications(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ghconn.App, 0, len(rows))
	for _, r := range rows {
		out = append(out, ghconn.App{ID: r.ID, Key: sqlval.Deref(r.Ref), Name: r.Title, Code: r.Code})
	}
	return out, nil
}

// DiscoverResult riassume una scoperta dei progetti.
type DiscoverResult = ghconn.DiscoverResult

// Discover legge i progetti dei gruppi e aggiorna le proposte di associazione.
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
	err = s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.gitlab.discover", "integration", integrationID, struct {
			Found   int `json:"found"`
			New     int `json:"new"`
			Missing int `json:"missing"`
		}{res.Found, res.New, res.Missing})
	})
	return res, err
}

func (s *Service) discover(ctx context.Context, tenantID string, it *Integration, cl *glapi.Client) (*DiscoverResult, error) {
	seen := map[int64]bool{}
	var found []glapi.Project
	add := func(p glapi.Project) error {
		if seen[p.ID] || p.IsFork() || (p.Archived && !it.Config.IncludeArchived) {
			return nil
		}
		seen[p.ID] = true
		found = append(found, p)
		return nil
	}
	for _, g := range it.Config.Groups {
		if err := cl.GroupProjects(ctx, g, add); err != nil {
			return nil, err
		}
	}
	for _, path := range it.Config.Projects {
		p, err := cl.Project(ctx, path)
		if err != nil {
			return nil, err
		}
		_ = add(*p)
	}
	res := &DiscoverResult{Found: len(found)}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := gitlabsql.New(tx)
		ids := make([]string, 0, len(found))
		for _, r := range found {
			ext := strconv.FormatInt(r.ID, 10)
			ids = append(ids, ext)
			branch := r.DefaultBranch
			if branch == "" {
				branch = "main"
			}
			name := r.Path
			if name == "" {
				name = r.Name
			}
			inserted, err := q.UpsertProject(ctx, gitlabsql.UpsertProjectParams{ID: db.NewID(), IntegrationID: it.ID, ExternalID: ext,
				FullName: r.PathWithNamespace, Name: name, DefaultBranch: branch, HtmlUrl: r.WebURL, Description: clip.Runes(r.Description, 500),
				Archived: r.Archived, Private: r.Visibility != "public", ServiceName: strings.ToLower(name)})
			if err != nil {
				return err
			}
			if inserted {
				res.New++
			}
		}
		missing, err := q.MarkProjectsMissing(ctx, gitlabsql.MarkProjectsMissingParams{IntegrationID: it.ID, Ids: ids})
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

// suggest ricalcola le proposte dei progetti non ancora associati né ignorati.
func (s *Service) suggest(ctx context.Context, tx pgx.Tx, integrationID string) (int, error) {
	apps, err := loadApps(ctx, tx)
	if err != nil {
		return 0, err
	}
	q := gitlabsql.New(tx)
	list, err := q.PendingProjects(ctx, integrationID)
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
		if err := q.SetSuggestion(ctx, gitlabsql.SetSuggestionParams{ID: p.ID, ElementID: &sg.App.ID, Score: &score, Reason: &sg.Reason}); err != nil {
			return n, err
		}
	}
	return n, nil
}

// MapInput conferma, ignora o annulla l'associazione di un progetto.
type MapInput = ghconn.MapInput

// MapProject applica una decisione sull'associazione.
func (s *Service) MapProject(ctx context.Context, a Actor, integrationID, projectID string, in MapInput) (*Project, error) {
	if !validID(projectID) {
		return nil, ErrProjectNotFound
	}
	var out *Project
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		r, err := s.mapOne(ctx, tx, a, integrationID, projectID, in)
		out = r
		return err
	})
	return out, err
}

func (s *Service) mapOne(ctx context.Context, tx pgx.Tx, a Actor, integrationID, projectID string, in MapInput) (*Project, error) {
	q := gitlabsql.New(tx)
	locked, err := q.ProjectForUpdate(ctx, gitlabsql.ProjectForUpdateParams{IntegrationID: integrationID, ID: projectID})
	if err != nil {
		return nil, err
	}
	if len(locked) == 0 {
		return nil, ErrProjectNotFound
	}
	cur := projectFromRow(gitlabsql.ProjectsRow(locked[0]))
	svcName, err := mapServiceName(in, cur.ServiceName)
	if err != nil {
		return nil, err
	}
	switch in.Status {
	case "confirmed":
		if err := confirmProject(ctx, q, a, projectID, svcName, in, cur); err != nil {
			return nil, err
		}
	case "ignored":
		if err := q.IgnoreProject(ctx, projectID); err != nil {
			return nil, err
		}
	case "none":
		if err := q.UnmapProject(ctx, gitlabsql.UnmapProjectParams{ID: projectID, ServiceName: svcName}); err != nil {
			return nil, err
		}
		if _, err := s.suggest(ctx, tx, integrationID); err != nil {
			return nil, err
		}
	default:
		return nil, invalid("status", "ammessi confirmed, ignored e none")
	}
	if err := audited(ctx, tx, a, "devsecops.gitlab.project_map", "integration", integrationID,
		projectMapPayload{Project: cur.FullName, Status: in.Status, Service: svcName, Application: in.ApplicationID}); err != nil {
		return nil, err
	}
	list, err := q.ProjectByID(ctx, projectID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	out := projectFromRow(gitlabsql.ProjectsRow(list[0])).Project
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

// confirmProject associa il progetto a un'applicazione, controllando che esista e che il nome del servizio sia libero.
func confirmProject(ctx context.Context, q *gitlabsql.Queries, a Actor, projectID, svcName string, in MapInput, cur projectRow) error {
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
	dup, err := q.DuplicateServiceOwner(ctx, gitlabsql.DuplicateServiceOwnerParams{ServiceName: svcName, ID: projectID})
	if err == nil {
		return invalid("service_name", "il nome del servizio «"+svcName+"» è già usato da "+dup+": scegline un altro")
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err := q.ConfirmProject(ctx, gitlabsql.ConfirmProjectParams{ID: projectID, ApplicationID: &appID, ServiceName: svcName,
		ConfirmedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return err
	}
	return nil
}

// projectMapPayload è la decisione sull'associazione come finisce nel registro.
type projectMapPayload struct {
	Project     string  `json:"project"`
	Status      string  `json:"status"`
	Service     string  `json:"service"`
	Application *string `json:"application"`
}

// AcceptSuggestions conferma in blocco le proposte dei progetti indicati.
func (s *Service) AcceptSuggestions(ctx context.Context, a Actor, integrationID string, ids []string) (int, error) {
	if len(ids) > 500 {
		return 0, invalid("ids", "al massimo 500 progetti alla volta")
	}
	n := 0
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		for _, id := range ids {
			if !validID(id) {
				return ErrProjectNotFound
			}
			suggested, err := gitlabsql.New(tx).SuggestedElement(ctx, gitlabsql.SuggestedElementParams{ID: id, IntegrationID: integrationID})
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
