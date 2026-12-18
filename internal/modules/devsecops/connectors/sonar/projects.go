package sonar

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	ghconn "regia/internal/modules/devsecops/connectors/github"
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

const selectProject = `
	select r.id, r.external_id, r.name, r.missing_since is not null, r.mapping_status,
	  a.id, a.ref, a.title, coalesce(xa.code, ''),
	  g.id, g.ref, g.title, coalesce(xg.code, ''), r.suggestion_score, r.suggestion_reason,
	  q.gate_status, q.analysis_at, r.last_synced_at, r.last_error, r.confirmed_at
	from connector_repositories r
	left join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
	left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
	left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
	left join elements g on g.tenant_id = r.tenant_id and g.id = r.suggested_element_id and g.deleted_at is null
	left join spaces sg on sg.tenant_id = g.tenant_id and sg.id = g.space_id
	left join ext_application xg on xg.tenant_id = g.tenant_id and xg.element_id = g.id
	left join code_quality q on q.tenant_id = r.tenant_id and q.repository_id = r.id
	where true`

func scanProjects(rows pgx.Rows) ([]Project, error) {
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var p Project
		var aID, aKey, aName, aCode, gID, gKey, gName, gCode, reason *string
		var score *float32
		if err := rows.Scan(&p.ID, &p.Key, &p.Name, &p.Missing, &p.Status, &aID, &aKey, &aName, &aCode,
			&gID, &gKey, &gName, &gCode, &score, &reason, &p.Gate, &p.AnalysisAt, &p.LastSyncedAt, &p.LastError, &p.ConfirmedAt); err != nil {
			return nil, err
		}
		if aID != nil {
			p.Application = &ghconn.AppRef{ID: *aID, Key: sqlval.Deref(aKey), Name: sqlval.Deref(aName), Code: sqlval.Deref(aCode)}
		}
		if gID != nil && p.Status == "suggested" {
			p.Suggestion = &ghconn.SuggestionView{App: ghconn.AppRef{ID: *gID, Key: sqlval.Deref(gKey), Name: sqlval.Deref(gName), Code: sqlval.Deref(gCode)}, Reason: sqlval.Deref(reason)}
			if score != nil {
				p.Suggestion.Score = float64(*score)
			}
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Projects elenca i progetti di un'integrazione.
func (s *Service) Projects(ctx context.Context, tenantID, integrationID string) ([]Project, error) {
	out := []Project{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, selectProject+` and r.integration_id = $1
			order by r.missing_since is not null, case r.mapping_status when 'suggested' then 0 when 'none' then 1 when 'confirmed' then 2 else 3 end, lower(r.name), r.external_id`, integrationID)
		if err != nil {
			return err
		}
		out, err = scanProjects(rows)
		return err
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
		return audited(ctx, tx, a, "devsecops.sonar.discover", "integration", integrationID, map[string]any{"found": res.Found, "new": res.New, "missing": res.Missing})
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
		keys := make([]string, 0, len(list))
		for _, p := range list {
			var inserted bool
			if err := tx.QueryRow(ctx, `
				insert into connector_repositories (tenant_id, id, integration_id, external_id, full_name, name, default_branch, html_url, description, service_name)
				values (app_tenant(), $1, $2, $3, $3, $4, '', $5, 'project', $6)
				on conflict (tenant_id, integration_id, external_id) do update set name = excluded.name, html_url = excluded.html_url,
				  missing_since = null, updated_at = now()
				returning (xmax = 0)`, db.NewID(), it.ID, clip.Runes(p.Key, 400), clip.Runes(p.Name, 200),
				sonarapi.DashboardURL(it.Config.BaseURL, p.Key, ""), "sonar:"+clip.Runes(p.Key, 300)).Scan(&inserted); err != nil {
				return err
			}
			if inserted {
				res.New++
			}
			keys = append(keys, p.Key)
		}
		// I progetti non più visibili restano, segnati come scomparsi: le associazioni
		// confermate non si perdono.
		tag, err := tx.Exec(ctx, `update connector_repositories set missing_since = now(), updated_at = now()
			where integration_id = $1 and missing_since is null and not (external_id = any($2))`, it.ID, keys)
		if err != nil {
			return err
		}
		res.Missing = int(tag.RowsAffected())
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
	rows, err := tx.Query(ctx, `
		select lower(sv.name), 'servizio', e.id, e.ref, e.title, coalesce(a.code, '')
		from services sv
		join elements e on e.tenant_id = sv.tenant_id and e.id = sv.application_element_id and e.deleted_at is null and sv.archived_at is null
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		union all
		select lower(x.n), 'repository', e.id, e.ref, e.title, coalesce(a.code, '')
		from connector_repositories r
		join integrations i on i.tenant_id = r.tenant_id and i.id = r.integration_id and i.kind in ('github', 'gitlab', 'gitea')
		cross join lateral (values (r.name), (r.full_name), (replace(r.full_name, '/', '_'))) as x(n)
		join elements e on e.tenant_id = r.tenant_id and e.id = r.application_element_id and e.deleted_at is null
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		where r.mapping_status = 'confirmed'`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (codeRef, error) {
		var c codeRef
		err := r.Scan(&c.name, &c.label, &c.app.ID, &c.app.Key, &c.app.Name, &c.app.Code)
		return c, err
	})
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
	rows, err := tx.Query(ctx, `
		select e.id, e.ref, e.title, coalesce(a.code, '')
		from elements e
		join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		where e.deleted_at is null`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ghconn.App, error) {
		var a ghconn.App
		err := r.Scan(&a.ID, &a.Key, &a.Name, &a.Code)
		return a, err
	})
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
	rows, err := tx.Query(ctx, `select id, external_id, name from connector_repositories
		where integration_id = $1 and mapping_status in ('none', 'suggested') and missing_since is null`, integrationID)
	if err != nil {
		return 0, err
	}
	type pending struct{ id, key, name string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (pending, error) {
		var p pending
		err := r.Scan(&p.id, &p.key, &p.name)
		return p, err
	})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range list {
		sg := match(p.key, p.name, refs, apps)
		if sg == nil {
			if _, err := tx.Exec(ctx, `update connector_repositories set mapping_status = 'none', suggested_element_id = null,
				suggestion_score = null, suggestion_reason = null where id = $1`, p.id); err != nil {
				return n, err
			}
			continue
		}
		n++
		if _, err := tx.Exec(ctx, `update connector_repositories set mapping_status = 'suggested', suggested_element_id = $2,
			suggestion_score = $3, suggestion_reason = $4 where id = $1`, p.id, sg.App.ID, sg.Score, sg.Reason); err != nil {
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
	rows, err := tx.Query(ctx, selectProject+" and r.integration_id = $1 and r.id = $2 for update of r", integrationID, projectID)
	if err != nil {
		return nil, err
	}
	list, err := scanProjects(rows)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrProjectNotFound
	}
	cur := list[0]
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
		var exists bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from ext_application a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
			where a.element_id = $1 and e.deleted_at is null)`, appID).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return nil, invalid("application_id", "applicazione inesistente")
		}
		if _, err := tx.Exec(ctx, `update connector_repositories set mapping_status = 'confirmed', application_element_id = $2,
			confirmed_by = $3, confirmed_at = now(), updated_at = now() where id = $1`, projectID, appID, sqlval.Nullable(a.MemberID)); err != nil {
			return nil, err
		}
	case "ignored", "none":
		if _, err := tx.Exec(ctx, `update connector_repositories set mapping_status = $2, application_element_id = null,
			confirmed_by = null, confirmed_at = null, updated_at = now() where id = $1`, projectID, in.Status); err != nil {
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
		if _, err := tx.Exec(ctx, "update connector_sync_state set next_run_at = least(next_run_at, now()) where integration_id = $1", integrationID); err != nil {
			return nil, err
		}
	}
	if err := audited(ctx, tx, a, "devsecops.sonar.project_map", "integration", integrationID,
		map[string]any{"project": cur.Key, "status": in.Status, "application": sqlval.Nullable(appID)}); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, selectProject+" and r.id = $1", projectID)
	if err != nil {
		return nil, err
	}
	list, err = scanProjects(rows)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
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
			var suggested *string
			if err := tx.QueryRow(ctx, "select suggested_element_id::text from connector_repositories where id = $1 and integration_id = $2 and mapping_status = 'suggested'",
				id, integrationID).Scan(&suggested); err != nil {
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
