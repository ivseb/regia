package sonar

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/sonar/internal/sonarsql"
	"regia/internal/modules/devsecops/connectors/sonar/sonarapi"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// I progetti Sonar stanno in connector_repositories, la tabella generica dei connettori:
// external_id e full_name sono la chiave del progetto, name il nome mostrato da Sonar,
// description «project». service_name ha il prefisso «sonar:»: un progetto Sonar non è un
// servizio di rilascio.

// Project è un progetto Sonar scoperto, con la sua associazione e l'ultima lettura.
type Project struct {
	ID           string                 `json:"id"`
	Key          string                 `json:"key"`
	Name         string                 `json:"name"`
	Missing      bool                   `json:"missing"`
	Status       string                 `json:"status"` // none | suggested | confirmed | ignored
	Application  *ghconn.AppRef         `json:"application"`
	Suggestion   *ghconn.SuggestionView `json:"suggestion"`
	Gate         *string                `json:"gate"` // ok | warn | error | none; nil = mai letto
	AnalysisAt   *time.Time             `json:"analysis_at"`
	LastSyncedAt *time.Time             `json:"last_synced_at"`
	LastError    *string                `json:"last_error"`
	ConfirmedAt  *time.Time             `json:"confirmed_at"`
}

// projectFromRow compone un progetto dalla riga letta; le altre query dello stesso elenco di colonne
// (ProjectForUpdate, ProjectByID) si convertono in ProjectsRow.
func projectFromRow(r sonarsql.ProjectsRow) Project {
	p := Project{ID: r.ID, Key: r.ExternalID, Name: r.Name, Missing: r.Missing, Status: r.MappingStatus, Gate: r.GateStatus,
		AnalysisAt: r.AnalysisAt, LastSyncedAt: r.LastSyncedAt, LastError: r.LastError, ConfirmedAt: r.ConfirmedAt}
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

// Projects elenca i progetti di un'integrazione.
func (s *Service) Projects(ctx context.Context, tenantID, integrationID string) ([]Project, error) {
	out := []Project{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		rows, err := sonarsql.New(tx).Projects(ctx, integrationID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, projectFromRow(r))
		}
		return nil
	})
	return out, err
}

// DiscoverResult riassume una scoperta dei progetti.
type DiscoverResult struct {
	Found     int `json:"found"`
	New       int `json:"new"`
	Missing   int `json:"missing"`
	Suggested int `json:"suggested"`
}

// Discover legge l'elenco dei progetti da Sonar e aggiorna le proposte di associazione.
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
		return audited(ctx, tx, a, "devsecops.sonar.discover", "integration", integrationID, struct {
			Found   int `json:"found"`
			New     int `json:"new"`
			Missing int `json:"missing"`
		}{res.Found, res.New, res.Missing})
	})
	return res, err
}

// discover legge i progetti (tutti quelli visibili, o quelli indicati per chiave) e li salva.
func (s *Service) discover(ctx context.Context, tenantID string, it *Integration, cl *sonarapi.Client) (*DiscoverResult, error) {
	list, _, err := cl.Projects(ctx, MaxProjects)
	if err != nil {
		return nil, err
	}
	if len(it.Config.ProjectKeys) > 0 {
		names := map[string]string{}
		for _, p := range list {
			names[p.Key] = p.Name
		}
		list = list[:0]
		for _, k := range it.Config.ProjectKeys {
			n := names[k]
			if n == "" {
				n = k // non nell'elenco (oltre il limite o non visibile): la lettura dirà perché
			}
			list = append(list, sonarapi.Project{Key: k, Name: n})
		}
	}
	res := &DiscoverResult{Found: len(list)}
	err = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := sonarsql.New(tx)
		keys := make([]string, 0, len(list))
		for _, p := range list {
			inserted, err := q.UpsertProject(ctx, sonarsql.UpsertProjectParams{ID: db.NewID(), IntegrationID: it.ID, ExternalID: clip.Runes(p.Key, 400),
				Name: clip.Runes(p.Name, 200), HtmlUrl: sonarapi.DashboardURL(it.Config.BaseURL, p.Key, ""), ServiceName: "sonar:" + clip.Runes(p.Key, 300)})
			if err != nil {
				return err
			}
			if inserted {
				res.New++
			}
			keys = append(keys, p.Key)
		}
		// I progetti non più visibili restano, segnati come scomparsi: le associazioni
		// confermate non si perdono.
		missing, err := q.MarkProjectsMissing(ctx, sonarsql.MarkProjectsMissingParams{IntegrationID: it.ID, Keys: keys})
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

// candidates sono i nomi che una chiave di progetto può avere come servizio o repository:
// la chiave intera, la parte dopo l'ultimo «:» (groupId:artifactId di Maven), dopo il primo «_»
// (la chiave predefinita di SonarQube Cloud, «organizzazione_repository») e dopo l'ultimo «/».
func candidates(key string) []string {
	k := strings.ToLower(strings.TrimSpace(key))
	out := []string{k}
	add := func(v string) {
		if v = strings.Trim(v, "-_.:/ "); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	if i := strings.LastIndex(k, ":"); i >= 0 {
		add(k[i+1:])
	}
	if i := strings.Index(k, "_"); i >= 0 {
		add(k[i+1:])
	}
	if i := strings.LastIndex(k, "/"); i >= 0 {
		add(k[i+1:])
	}
	return out
}

type codeRef struct {
	name, label string
	app         ghconn.App
}

// codeRefs sono i servizi della pipeline e i repository dei connettori Git già associati a
// un'applicazione: i nomi con cui la chiave di un progetto Sonar si abbina.
func codeRefs(ctx context.Context, tx pgx.Tx) ([]codeRef, error) {
	rows, err := sonarsql.New(tx).CodeRefs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]codeRef, 0, len(rows))
	for _, r := range rows {
		out = append(out, codeRef{name: r.Name, label: r.Label,
			app: ghconn.App{ID: r.ID, Key: sqlval.Deref(r.Ref), Name: r.Title, Code: r.Code}})
	}
	return out, nil
}

// match propone l'applicazione di un progetto: prima per chiave (stesso nome di un servizio
// della pipeline o di un repository già associato), poi per nome come gli altri connettori.
func match(key, name string, refs []codeRef, apps []ghconn.App) *ghconn.Suggestion {
	cands := candidates(key)
	for _, c := range cands {
		for _, r := range refs {
			if r.name == c {
				return &ghconn.Suggestion{App: r.app, Score: 0.95, Reason: "la chiave corrisponde al " + r.label + " «" + r.name + "»"}
			}
		}
	}
	if sg := ghconn.Suggest(strings.ReplaceAll(name, "_", " "), apps); sg != nil {
		return sg
	}
	for _, c := range cands[1:] {
		if sg := ghconn.Suggest(strings.NewReplacer("_", " ", "-", " ", ".", " ").Replace(c), apps); sg != nil {
			return sg
		}
	}
	return nil
}

func loadApps(ctx context.Context, tx pgx.Tx) ([]ghconn.App, error) {
	rows, err := sonarsql.New(tx).CatalogApplications(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ghconn.App, 0, len(rows))
	for _, r := range rows {
		out = append(out, ghconn.App{ID: r.ID, Key: sqlval.Deref(r.Ref), Name: r.Title, Code: r.Code})
	}
	return out, nil
}

// suggest ricalcola le proposte dei progetti non ancora associati né ignorati.
func (s *Service) suggest(ctx context.Context, tx pgx.Tx, integrationID string) (int, error) {
	apps, err := loadApps(ctx, tx)
	if err != nil {
		return 0, err
	}
	refs, err := codeRefs(ctx, tx)
	if err != nil {
		return 0, err
	}
	q := sonarsql.New(tx)
	list, err := q.PendingProjects(ctx, integrationID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range list {
		sg := match(p.ExternalID, p.Name, refs, apps)
		if sg == nil {
			if err := q.ClearSuggestion(ctx, p.ID); err != nil {
				return n, err
			}
			continue
		}
		n++
		score := float32(sg.Score)
		if err := q.SetSuggestion(ctx, sonarsql.SetSuggestionParams{ID: p.ID, ElementID: &sg.App.ID, Score: &score, Reason: &sg.Reason}); err != nil {
			return n, err
		}
	}
	return n, nil
}

// MapInput conferma, ignora o annulla l'associazione di un progetto.
type MapInput struct {
	Status        string  `json:"status"` // confirmed | ignored | none
	ApplicationID *string `json:"application_id"`
}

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
		p, err := s.mapOne(ctx, tx, a, integrationID, projectID, in)
		out = p
		return err
	})
	return out, err
}

func (s *Service) mapOne(ctx context.Context, tx pgx.Tx, a Actor, integrationID, projectID string, in MapInput) (*Project, error) {
	q := sonarsql.New(tx)
	locked, err := q.ProjectForUpdate(ctx, sonarsql.ProjectForUpdateParams{IntegrationID: integrationID, ID: projectID})
	if err != nil {
		return nil, err
	}
	if len(locked) == 0 {
		return nil, ErrProjectNotFound
	}
	cur := projectFromRow(sonarsql.ProjectsRow(locked[0]))
	var appID string
	switch in.Status {
	case "confirmed":
		if in.ApplicationID != nil {
			appID = strings.TrimSpace(*in.ApplicationID)
		} else if cur.Application != nil {
			appID = cur.Application.ID
		} else if cur.Suggestion != nil {
			appID = cur.Suggestion.App.ID
		}
		if !validID(appID) {
			return nil, invalid("application_id", "scegli l'applicazione del catalogo")
		}
		exists, err := q.ApplicationExists(ctx, appID)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, invalid("application_id", "applicazione inesistente")
		}
		if err := q.ConfirmProject(ctx, sonarsql.ConfirmProjectParams{ID: projectID, ApplicationID: &appID, ConfirmedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
			return nil, err
		}
	case "ignored", "none":
		if err := q.ResetProject(ctx, sonarsql.ResetProjectParams{ID: projectID, Status: in.Status}); err != nil {
			return nil, err
		}
		if in.Status == "none" {
			if _, err := s.suggest(ctx, tx, integrationID); err != nil {
				return nil, err
			}
		}
	default:
		return nil, invalid("status", "ammessi confirmed, ignored e none")
	}
	// Prima la sincronizzazione legge solo i progetti associati: alla conferma la prossima
	// lettura parte subito.
	if in.Status == "confirmed" {
		if err := q.BringSyncNow(ctx, integrationID); err != nil {
			return nil, err
		}
	}
	if err := audited(ctx, tx, a, "devsecops.sonar.project_map", "integration", integrationID,
		projectMapPayload{Project: cur.Key, Status: in.Status, Application: sqlval.OptionalString(appID)}); err != nil {
		return nil, err
	}
	list, err := q.ProjectByID(ctx, projectID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	p := projectFromRow(sonarsql.ProjectsRow(list[0]))
	return &p, nil
}

// projectMapPayload è la decisione sull'associazione come finisce nel registro.
type projectMapPayload struct {
	Project     string  `json:"project"`
	Status      string  `json:"status"`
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
			suggested, err := sonarsql.New(tx).SuggestedElement(ctx, sonarsql.SuggestedElementParams{ID: id, IntegrationID: integrationID})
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
