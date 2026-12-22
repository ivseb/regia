package servicenow

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/servicenow/internal/servicenowsql"
	"regia/internal/modules/devsecops/connectors/servicenow/snapi"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// I servizi della CMDB stanno in connector_repositories, la tabella generica dei
// connettori: external_id = sys_id, full_name e name = nome del CI, description = classe
// (sys_class_name), html_url = link al CI, cursors = codice letto dal campo configurato e
// cursori della sincronizzazione (sys_updated_on già letto di incidenti e change).
// service_name ha il prefisso «servicenow:»: un servizio CMDB non è un servizio di
// rilascio e non deve scontrarsi con i nomi dei repository.

// CMDBService è un servizio scoperto, con la sua associazione.
type CMDBService struct {
	ID           string                 `json:"id"`
	SysID        string                 `json:"sys_id"`
	Name         string                 `json:"name"`
	Class        string                 `json:"class"`
	Code         string                 `json:"code,omitempty"`
	URL          string                 `json:"url"`
	Missing      bool                   `json:"missing"`
	Status       string                 `json:"status"` // none | suggested | confirmed | ignored
	Application  *ghconn.AppRef         `json:"application"`
	Suggestion   *ghconn.SuggestionView `json:"suggestion"`
	Incidents    int                    `json:"incidents"`
	Changes      int                    `json:"changes"`
	LastSyncedAt *time.Time             `json:"last_synced_at"`
	LastError    *string                `json:"last_error"`
	ConfirmedAt  *time.Time             `json:"confirmed_at"`
}

type svcCursors struct {
	Code      string `json:"code,omitempty"`
	Incidents string `json:"incidents,omitempty"` // sys_updated_on (UTC, formato della Table API)
	Changes   string `json:"changes,omitempty"`
}

type svcRow struct {
	CMDBService
	cur svcCursors
}

// serviceFromRow compone il servizio dalla riga letta; le altre query con le stesse colonne
// (ServiceForUpdate, ServiceByID, MappedServices) si convertono in ServicesRow.
func serviceFromRow(r servicenowsql.ServicesRow) svcRow {
	x := svcRow{CMDBService: CMDBService{ID: r.ID, SysID: r.ExternalID, Name: r.Name, Class: r.Description, URL: r.HtmlUrl, Missing: r.Missing,
		Status: r.MappingStatus, Incidents: int(r.Incidents), Changes: int(r.Changes), LastSyncedAt: r.LastSyncedAt, LastError: r.LastError, ConfirmedAt: r.ConfirmedAt}}
	_ = json.Unmarshal(r.Cursors, &x.cur)
	x.Code = x.cur.Code
	if r.AppID != nil {
		x.Application = &ghconn.AppRef{ID: *r.AppID, Key: sqlval.Deref(r.AppKey), Name: sqlval.Deref(r.AppName), Code: r.AppCode}
	}
	if r.SugID != nil && x.Status == "suggested" {
		x.Suggestion = &ghconn.SuggestionView{App: ghconn.AppRef{ID: *r.SugID, Key: sqlval.Deref(r.SugKey), Name: sqlval.Deref(r.SugName), Code: r.SugCode},
			Reason: sqlval.Deref(r.SuggestionReason)}
		if r.SuggestionScore != nil {
			x.Suggestion.Score = float64(*r.SuggestionScore)
		}
	}
	return x
}

// Services elenca i servizi scoperti di un'integrazione.
func (s *Service) Services(ctx context.Context, tenantID, integrationID string) ([]CMDBService, error) {
	out := []CMDBService{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		rows, err := servicenowsql.New(tx).Services(ctx, integrationID)
		for _, r := range rows {
			out = append(out, serviceFromRow(r).CMDBService)
		}
		return err
	})
	return out, err
}

func loadApps(ctx context.Context, tx pgx.Tx) ([]ghconn.App, error) {
	rows, err := servicenowsql.New(tx).CatalogApplications(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ghconn.App, 0, len(rows))
	for _, r := range rows {
		out = append(out, ghconn.App{ID: r.ID, Key: sqlval.Deref(r.Ref), Name: r.Title, Code: r.Code})
	}
	return out, nil
}

// DiscoverResult riassume una scoperta dei servizi.
type DiscoverResult struct {
	Found     int `json:"found"`
	New       int `json:"new"`
	Missing   int `json:"missing"`
	Suggested int `json:"suggested"`
}

var sysIDRe = regexp.MustCompile(`^[0-9A-Za-z]{1,64}$`)

// MaxServices è il numero massimo di servizi letti dalla CMDB per integrazione: oltre,
// serve un filtro (per esempio operational_status=1 o un gruppo di supporto).
const MaxServices = 3000

// Discover legge i servizi della classe CMDB e aggiorna le proposte di associazione.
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
		return audited(ctx, tx, a, "devsecops.servicenow.discover", "integration", integrationID, struct {
			Found   int `json:"found"`
			New     int `json:"new"`
			Missing int `json:"missing"`
		}{res.Found, res.New, res.Missing})
	})
	return res, err
}

type cmdbItem struct{ sysID, name, class, code string }

func (s *Service) discover(ctx context.Context, tenantID string, it *Integration, cl *snapi.Client) (*DiscoverResult, error) {
	fields := []string{"sys_id", "name", "sys_class_name"}
	if it.Config.CodeField != "" {
		fields = append(fields, it.Config.CodeField)
	}
	q := it.Config.ServiceFilter
	if q != "" {
		q += "^"
	}
	q += "ORDERBYname"
	var found []cmdbItem
	seen := map[string]bool{}
	err := cl.Table(ctx, snapi.Query{Table: it.Config.ServiceClass, Query: q, Fields: fields, Limit: MaxServices + 1}, func(r map[string]string) (bool, error) {
		id := strings.TrimSpace(r["sys_id"])
		name := strings.Join(strings.Fields(r["name"]), " ")
		// Il sys_id finisce nelle encoded query della sincronizzazione: solo lettere e cifre.
		if !sysIDRe.MatchString(id) || name == "" || seen[id] {
			return false, nil
		}
		seen[id] = true
		class := r["sys_class_name"]
		if class == "" {
			class = it.Config.ServiceClass
		}
		found = append(found, cmdbItem{sysID: clip.Runes(id, 64), name: clip.Runes(name, 200), class: clip.Runes(class, 80), code: clip.Runes(strings.TrimSpace(r[it.Config.CodeField]), 100)})
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	if len(found) > MaxServices {
		return nil, invalid("service_filter", "la classe ha più di 3000 servizi: aggiungi un filtro (per esempio operational_status=1)")
	}
	res := &DiscoverResult{Found: len(found)}
	err = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := servicenowsql.New(tx)
		ids := make([]string, 0, len(found))
		for _, r := range found {
			ids = append(ids, r.sysID)
			inserted, err := q.UpsertService(ctx, servicenowsql.UpsertServiceParams{ID: db.NewID(), IntegrationID: it.ID, ExternalID: r.sysID, Name: r.name,
				HtmlUrl: snapi.RecordURL(it.Config.BaseURL, r.class, r.sysID), Description: r.class,
				ServiceName: "servicenow:" + strings.ToLower(r.sysID), Code: r.code})
			if err != nil {
				return err
			}
			if inserted {
				res.New++
			}
		}
		missing, err := q.MarkServicesMissing(ctx, servicenowsql.MarkServicesMissingParams{IntegrationID: it.ID, Ids: ids})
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

// suggest ricalcola le proposte dei servizi non ancora associati né ignorati: vince il
// confronto migliore tra il nome del CI e, se c'è, il codice letto dal campo configurato.
func (s *Service) suggest(ctx context.Context, tx pgx.Tx, integrationID string) (int, error) {
	apps, err := loadApps(ctx, tx)
	if err != nil {
		return 0, err
	}
	q := servicenowsql.New(tx)
	list, err := q.PendingServices(ctx, integrationID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range list {
		sg := ghconn.Suggest(p.Name, apps)
		if p.Code != "" {
			if byCode := ghconn.Suggest(p.Code, apps); byCode != nil && (sg == nil || byCode.Score > sg.Score) {
				byCode.Reason = "codice del CI «" + p.Code + "» (" + byCode.Reason + ")"
				sg = byCode
			}
		}
		if sg == nil {
			if err := q.ClearSuggestion(ctx, p.ID); err != nil {
				return n, err
			}
			continue
		}
		n++
		score := float32(sg.Score)
		if err := q.SetSuggestion(ctx, servicenowsql.SetSuggestionParams{ID: p.ID, ElementID: &sg.App.ID, Score: &score, Reason: &sg.Reason}); err != nil {
			return n, err
		}
	}
	return n, nil
}

// MapInput conferma, ignora o annulla l'associazione di un servizio.
type MapInput struct {
	Status        string  `json:"status"` // confirmed | ignored | none
	ApplicationID *string `json:"application_id"`
}

// MapService applica una decisione sull'associazione.
func (s *Service) MapService(ctx context.Context, a Actor, integrationID, serviceID string, in MapInput) (*CMDBService, error) {
	if !validID(serviceID) {
		return nil, ErrServiceNotFound
	}
	var out *CMDBService
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		r, err := s.mapOne(ctx, tx, a, integrationID, serviceID, in)
		out = r
		return err
	})
	return out, err
}

func (s *Service) mapOne(ctx context.Context, tx pgx.Tx, a Actor, integrationID, serviceID string, in MapInput) (*CMDBService, error) {
	q := servicenowsql.New(tx)
	locked, err := q.ServiceForUpdate(ctx, servicenowsql.ServiceForUpdateParams{IntegrationID: integrationID, ID: serviceID})
	if err != nil {
		return nil, err
	}
	if len(locked) == 0 {
		return nil, ErrServiceNotFound
	}
	cur := serviceFromRow(servicenowsql.ServicesRow(locked[0]))
	var appID string
	switch in.Status {
	case "confirmed":
		var err error
		if appID, err = confirmService(ctx, q, a, serviceID, in, cur); err != nil {
			return nil, err
		}
	case "ignored":
		if err := q.ResetService(ctx, servicenowsql.ResetServiceParams{ID: serviceID, Status: "ignored"}); err != nil {
			return nil, err
		}
	case "none":
		if err := q.ResetService(ctx, servicenowsql.ResetServiceParams{ID: serviceID, Status: "none"}); err != nil {
			return nil, err
		}
		if _, err := s.suggest(ctx, tx, integrationID); err != nil {
			return nil, err
		}
	default:
		return nil, invalid("status", "ammessi confirmed, ignored e none")
	}
	// Gli incidenti e le change già letti seguono l'associazione: senza applicazione escono
	// dalle metriche, con un'altra applicazione passano a quella.
	app := sqlval.OptionalString(appID)
	if err := q.SetIncidentsApplication(ctx, servicenowsql.SetIncidentsApplicationParams{RepositoryID: &serviceID, ApplicationID: app}); err != nil {
		return nil, err
	}
	if err := q.SetChangesApplication(ctx, servicenowsql.SetChangesApplicationParams{RepositoryID: &serviceID, ApplicationID: app}); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, a, "devsecops.servicenow.service_map", "integration", integrationID,
		serviceMapPayload{Service: cur.Name, SysID: cur.SysID, Status: in.Status, Application: app}); err != nil {
		return nil, err
	}
	list, err := q.ServiceByID(ctx, serviceID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	out := serviceFromRow(servicenowsql.ServicesRow(list[0])).CMDBService
	return &out, nil
}

// confirmService associa il servizio a un'applicazione esistente e ne restituisce l'identificativo.
func confirmService(ctx context.Context, q *servicenowsql.Queries, a Actor, serviceID string, in MapInput, cur svcRow) (string, error) {
	var appID string
	if in.ApplicationID != nil {
		appID = strings.TrimSpace(*in.ApplicationID)
	} else if cur.Application != nil {
		appID = cur.Application.ID
	} else if cur.Suggestion != nil {
		appID = cur.Suggestion.App.ID
	}
	if !validID(appID) {
		return "", invalid("application_id", "scegli l'applicazione del catalogo")
	}
	exists, err := q.ApplicationExists(ctx, appID)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", invalid("application_id", "applicazione inesistente")
	}
	if err := q.ConfirmService(ctx, servicenowsql.ConfirmServiceParams{ID: serviceID, ApplicationID: &appID, ConfirmedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return "", err
	}
	return appID, nil
}

// serviceMapPayload è la decisione sull'associazione come finisce nel registro.
type serviceMapPayload struct {
	Service     string  `json:"service"`
	SysID       string  `json:"sys_id"`
	Status      string  `json:"status"`
	Application *string `json:"application"`
}

// AcceptSuggestions conferma in blocco le proposte dei servizi indicati.
func (s *Service) AcceptSuggestions(ctx context.Context, a Actor, integrationID string, ids []string) (int, error) {
	if len(ids) > 500 {
		return 0, invalid("ids", "al massimo 500 servizi alla volta")
	}
	n := 0
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		for _, id := range ids {
			if !validID(id) {
				return ErrServiceNotFound
			}
			suggested, err := servicenowsql.New(tx).SuggestedElement(ctx, servicenowsql.SuggestedElementParams{ID: id, IntegrationID: integrationID})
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
