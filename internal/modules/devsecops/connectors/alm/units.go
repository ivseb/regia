package alm

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/alm/almapi"
	"regia/internal/modules/devsecops/connectors/alm/internal/almsql"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Le unità ALM stanno in connector_repositories, la tabella generica dei connettori. Un'unità
// è ciò che corrisponde a un'applicazione del catalogo, secondo la configurazione:
//
//	progetto  external_id «p:<dominio>/<progetto>», nome = progetto
//	cartella  external_id «f:<dominio>/<progetto>/<id>», nome = cartella di primo livello del Test Lab
//	campo     external_id «v:<valore in minuscolo>», nome = valore del campo del test set
//
// description dice il tipo (progetto, cartella, campo), full_name il percorso leggibile.
// service_name ha il prefisso «alm:»: un'unità ALM non è un servizio di rilascio.

// Unit è un'unità scoperta, con la sua associazione.
type Unit struct {
	ID           string                 `json:"id"`
	Kind         string                 `json:"kind"` // project | folder | value
	Name         string                 `json:"name"`
	Path         string                 `json:"path"`
	Missing      bool                   `json:"missing"`
	Status       string                 `json:"status"` // none | suggested | confirmed | ignored
	Application  *ghconn.AppRef         `json:"application"`
	Suggestion   *ghconn.SuggestionView `json:"suggestion"`
	TestSets     int                    `json:"test_sets"`
	LastSyncedAt *time.Time             `json:"last_synced_at"`
	ConfirmedAt  *time.Time             `json:"confirmed_at"`
}

// unitOf costruisce l'unità dalla riga letta: le tre query che la leggono (elenco, blocco per
// modifica, rilettura) hanno le stesse colonne e quindi la stessa conversione.
func unitOf(r almsql.UnitsRow) Unit {
	u := Unit{ID: r.ID, Kind: r.Description, Name: r.Name, Path: r.FullName, Missing: r.Missing, Status: r.MappingStatus,
		TestSets: int(r.TestSets), LastSyncedAt: r.LastSyncedAt, ConfirmedAt: r.ConfirmedAt}
	if r.AppID != nil {
		u.Application = &ghconn.AppRef{ID: *r.AppID, Key: sqlval.Deref(r.AppRef), Name: sqlval.Deref(r.AppTitle), Code: r.AppCode}
	}
	if r.SuggestedID != nil && u.Status == "suggested" {
		u.Suggestion = &ghconn.SuggestionView{App: ghconn.AppRef{ID: *r.SuggestedID, Key: sqlval.Deref(r.SuggestedRef),
			Name: sqlval.Deref(r.SuggestedTitle), Code: r.SuggestedCode}, Reason: sqlval.Deref(r.SuggestionReason)}
		if r.SuggestionScore != nil {
			u.Suggestion.Score = float64(*r.SuggestionScore)
		}
	}
	return u
}

// Units elenca le unità di un'integrazione.
func (s *Service) Units(ctx context.Context, tenantID, integrationID string) ([]Unit, error) {
	out := []Unit{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		rows, err := almsql.New(tx).Units(ctx, integrationID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, unitOf(r))
		}
		return nil
	})
	return out, err
}

// unitRef è un'unità come la calcola la sincronizzazione.
type unitRef struct {
	external, kind, name, path string
}

func projectUnit(p Project) unitRef {
	return unitRef{external: "p:" + p.key(), kind: "project", name: p.Project, path: p.key()}
}

func folderUnit(p Project, id, name string) unitRef {
	return unitRef{external: "f:" + p.key() + "/" + id, kind: "folder", name: name, path: p.key() + " · " + name}
}

func valueUnit(v string) unitRef {
	v = strings.Join(strings.Fields(v), " ")
	return unitRef{external: "v:" + strings.ToLower(clip.Runes(v, 200)), kind: "value", name: clip.Runes(v, 200), path: v}
}

// ensureUnits crea le unità che mancano (e toglie il segno «scomparsa» a quelle viste) e
// restituisce external_id → (id della riga, applicazione confermata).
func (s *Service) ensureUnits(ctx context.Context, tx pgx.Tx, integrationID string, units []unitRef) (map[string]unitRow, int, error) {
	created := 0
	q := almsql.New(tx)
	for _, u := range units {
		inserted, err := q.UpsertUnit(ctx, almsql.UpsertUnitParams{ID: db.NewID(), IntegrationID: integrationID, ExternalID: clip.Runes(u.external, 400),
			FullName: clip.Runes(u.path, 400), Name: clip.Runes(u.name, 200), Kind: u.kind, ServiceName: "alm:" + clip.Runes(u.external, 300)})
		if err != nil {
			return nil, 0, err
		}
		if inserted {
			created++
		}
	}
	if created > 0 {
		if _, err := s.suggest(ctx, tx, integrationID); err != nil {
			return nil, 0, err
		}
	}
	m, err := loadUnitRows(ctx, tx, integrationID)
	return m, created, err
}

type unitRow struct {
	id  string
	app *string
}

func loadUnitRows(ctx context.Context, tx pgx.Tx, integrationID string) (map[string]unitRow, error) {
	rows, err := almsql.New(tx).UnitMappings(ctx, integrationID)
	if err != nil {
		return nil, err
	}
	m := map[string]unitRow{}
	for _, r := range rows {
		m[r.ExternalID] = unitRow{id: r.ID, app: r.App}
	}
	return m, nil
}

// DiscoverResult riassume una scoperta delle unità.
type DiscoverResult struct {
	Found     int `json:"found"`
	New       int `json:"new"`
	Missing   int `json:"missing"`
	Suggested int `json:"suggested"`
}

// Discover legge le unità da ALM (progetti, cartelle di primo livello del Test Lab o valori del
// campo nei test set recenti) e aggiorna le proposte di associazione.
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
	defer cl.Logout(ctx)
	res, err := s.discover(ctx, a.TenantID, it, cl)
	if err != nil {
		return nil, err
	}
	err = s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.alm.discover", "integration", integrationID, discoverAudit{Found: res.Found, New: res.New, Missing: res.Missing})
	})
	return res, err
}

// MaxValues è il numero massimo di test set letti per scoprire i valori del campo applicazione.
const MaxValues = 5000

func (s *Service) discover(ctx context.Context, tenantID string, it *Integration, cl *almapi.Client) (*DiscoverResult, error) {
	var found []unitRef
	seen := map[string]bool{}
	add := func(u unitRef) {
		if !seen[u.external] {
			seen[u.external] = true
			found = append(found, u)
		}
	}
	for _, p := range it.Config.Projects {
		switch it.Config.AppSource {
		case AppProject:
			add(projectUnit(p))
		case AppFolder:
			err := cl.Entities(ctx, almapi.Query{Domain: p.Domain, Project: p.Project, Collection: "test-set-folders", Filter: "parent-id[0]",
				Fields: []string{"id", "name", "parent-id"}, OrderBy: "name[ASC]", Limit: 2000}, func(e almapi.Entity) (bool, error) {
				if name := strings.TrimSpace(e["name"]); name != "" && e["id"] != "" {
					add(folderUnit(p, e["id"], name))
				}
				return false, nil
			})
			if err != nil {
				return nil, err
			}
		case AppTestSetField:
			err := cl.Entities(ctx, almapi.Query{Domain: p.Domain, Project: p.Project, Collection: "test-sets",
				Fields: []string{"id", it.Config.AppField}, OrderBy: "last-modified[DESC]", Limit: MaxValues}, func(e almapi.Entity) (bool, error) {
				if v := strings.TrimSpace(e[it.Config.AppField]); v != "" {
					add(valueUnit(v))
				}
				return false, nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	res := &DiscoverResult{Found: len(found)}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		if _, res.New, err = s.ensureUnits(ctx, tx, it.ID, found); err != nil {
			return err
		}
		ids := make([]string, 0, len(found))
		for _, u := range found {
			ids = append(ids, u.external)
		}
		// Le unità di un altro tipo (la configurazione è cambiata) o non più trovate restano,
		// segnate come scomparse: le associazioni confermate non si perdono.
		missing, err := almsql.New(tx).MarkUnitsMissing(ctx, almsql.MarkUnitsMissingParams{IntegrationID: it.ID, Found: ids})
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

func loadApps(ctx context.Context, tx pgx.Tx) ([]ghconn.App, error) {
	rows, err := almsql.New(tx).Applications(ctx)
	if err != nil {
		return nil, err
	}
	apps := make([]ghconn.App, len(rows))
	for i, r := range rows {
		apps[i] = ghconn.App{ID: r.ID, Key: sqlval.Deref(r.Ref), Name: r.Title, Code: r.Code}
	}
	return apps, nil
}

// suggest ricalcola le proposte delle unità non ancora associate né ignorate, dal nome
// (i trattini bassi dei progetti valgono come spazi).
func (s *Service) suggest(ctx context.Context, tx pgx.Tx, integrationID string) (int, error) {
	apps, err := loadApps(ctx, tx)
	if err != nil {
		return 0, err
	}
	q := almsql.New(tx)
	list, err := q.PendingUnits(ctx, integrationID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range list {
		sg := ghconn.Suggest(strings.ReplaceAll(p.Name, "_", " "), apps)
		if sg == nil {
			if err := q.ClearSuggestion(ctx, p.ID); err != nil {
				return n, err
			}
			continue
		}
		n++
		score := float32(sg.Score)
		if err := q.SetSuggestion(ctx, almsql.SetSuggestionParams{ID: p.ID, Suggested: &sg.App.ID, Score: &score, Reason: &sg.Reason}); err != nil {
			return n, err
		}
	}
	return n, nil
}

// MapInput conferma, ignora o annulla l'associazione di un'unità.
type MapInput struct {
	Status        string  `json:"status"` // confirmed | ignored | none
	ApplicationID *string `json:"application_id"`
}

// MapUnit applica una decisione sull'associazione.
func (s *Service) MapUnit(ctx context.Context, a Actor, integrationID, unitID string, in MapInput) (*Unit, error) {
	if !validID(unitID) {
		return nil, ErrUnitNotFound
	}
	var out *Unit
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		u, err := s.mapOne(ctx, tx, a, integrationID, unitID, in)
		out = u
		return err
	})
	return out, err
}

func (s *Service) mapOne(ctx context.Context, tx pgx.Tx, a Actor, integrationID, unitID string, in MapInput) (*Unit, error) {
	q := almsql.New(tx)
	locked, err := q.UnitForUpdate(ctx, almsql.UnitForUpdateParams{IntegrationID: integrationID, ID: unitID})
	if err != nil {
		return nil, err
	}
	if len(locked) == 0 {
		return nil, ErrUnitNotFound
	}
	cur := unitOf(almsql.UnitsRow(locked[0]))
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
		if err := q.ConfirmUnit(ctx, almsql.ConfirmUnitParams{ID: unitID, Application: appID, ConfirmedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
			return nil, err
		}
	case "ignored", "none":
		if err := q.ResetUnit(ctx, almsql.ResetUnitParams{ID: unitID, Status: in.Status}); err != nil {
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
	// I test set già letti seguono l'associazione.
	if err := q.SetUnitSetsApplication(ctx, almsql.SetUnitSetsApplicationParams{RepositoryID: unitID, Application: sqlval.OptionalString(appID)}); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, a, "devsecops.alm.unit_map", "integration", integrationID,
		unitMapAudit{Unit: cur.Path, Kind: cur.Kind, Status: in.Status, Application: sqlval.OptionalString(appID)}); err != nil {
		return nil, err
	}
	list, err := q.UnitByID(ctx, unitID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	out := unitOf(almsql.UnitsRow(list[0]))
	return &out, nil
}

// AcceptSuggestions conferma in blocco le proposte delle unità indicate.
func (s *Service) AcceptSuggestions(ctx context.Context, a Actor, integrationID string, ids []string) (int, error) {
	if len(ids) > 500 {
		return 0, invalid("ids", "al massimo 500 unità alla volta")
	}
	n := 0
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		for _, id := range ids {
			if !validID(id) {
				return ErrUnitNotFound
			}
			suggested, err := almsql.New(tx).SuggestedApplication(ctx, almsql.SuggestedApplicationParams{ID: id, IntegrationID: integrationID})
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
