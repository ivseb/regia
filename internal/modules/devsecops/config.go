package devsecops

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/sqlval"
)

// Configurazione → DevSecOps: impostazioni, ambienti, associazione dei servizi alle
// applicazioni, change (richiesta collegata e numero definitivo).

// ConfigService è un servizio nella pagina di configurazione.
type ConfigService struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Repository     *string    `json:"repository"`
	Provider       *string    `json:"provider"`
	Declared       *string    `json:"declared_application"`
	ApplicationID  *string    `json:"application_id"`
	ApplicationKey *string    `json:"application_key"`
	Application    *string    `json:"application"`
	Mapping        *string    `json:"mapping_source"`
	FirstSeen      *time.Time `json:"first_seen_at"`
	LastSeen       *time.Time `json:"last_seen_at"`
	ArchivedAt     *time.Time `json:"archived_at"`
	ArchivedNote   *string    `json:"archived_note"`
}

// ConfigApp è un'applicazione proposta per l'associazione.
type ConfigApp struct {
	ID   string  `json:"id"`
	Key  string  `json:"key"`
	Name string  `json:"name"`
	Code *string `json:"code"`
}

// FieldOption è un campo personalizzato della richiesta (per il numero di change).
type FieldOption struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type Config struct {
	Unmapped     int             `json:"unmapped"`
	Archived     int             `json:"archived"`
	Settings     Settings        `json:"settings"`
	Environments []EnvConfig     `json:"environments"`
	Services     []ConfigService `json:"services"`
	Applications []ConfigApp     `json:"applications"`
	Fields       []FieldOption   `json:"request_fields"`
	Changes      []ChangeRef     `json:"changes"`
	CanEdit      bool            `json:"can_edit"`
}

func (s *Service) Config(ctx context.Context, tx pgx.Tx, actor engine.Actor, summary bool) (*Config, error) {
	if !actor.Has(PermRead) && !CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	c := &Config{CanEdit: CanConfigure(actor)}
	var err error
	if c.Settings, err = loadSettings(ctx, tx); err != nil {
		return nil, err
	}
	if c.Environments, err = envConfigs(ctx, tx); err != nil {
		return nil, err
	}
	if err = tx.QueryRow(ctx, `select count(*) filter(where archived_at is null and application_element_id is null),
 count(*) filter(where archived_at is not null) from services`).Scan(&c.Unmapped, &c.Archived); err != nil {
		return nil, err
	}
	c.Services = []ConfigService{}
	c.Changes = []ChangeRef{}
	if !summary {
		if c.Services, err = s.configServices(ctx, tx, "", nil); err != nil {
			return nil, err
		}
	}
	rows, err := tx.Query(ctx, `select e.id::text, e.ref, e.title, a.code from elements e
		join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) order by e.title limit 2000`)
	if err != nil {
		return nil, err
	}
	if c.Applications, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ConfigApp]); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `select f.key, f.name from field_defs f
		join type_fields tf on tf.tenant_id = f.tenant_id and tf.field_id = f.id
		join element_types t on t.tenant_id = tf.tenant_id and t.id = tf.type_id and t.key = 'business_request'
		where not f.archived and f.data_type in ('text', 'string') group by f.key, f.name order by f.name`)
	if err != nil {
		return nil, err
	}
	if c.Fields, err = pgx.CollectRows(rows, pgx.RowToStructByPos[FieldOption]); err != nil {
		return nil, err
	}
	if summary {
		return c, nil
	}
	if c.Changes, err = s.changes(ctx, tx, "true order by c.updated_at desc limit 50"); err != nil {
		return nil, err
	}
	return c, nil
}

// ConfigHistory mantiene i totali separati dai filtri locali. Le modifiche
// a impostazioni e ambienti restano montate mentre si consulta un registro.
func (s *Service) ConfigHistory(ctx context.Context, tx pgx.Tx, actor engine.Actor, section string, page *HistoryPage) (any, error) {
	if !actor.Has(PermRead) && !CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	switch section {
	case "services", "archived":
		return s.configServices(ctx, tx, section, page)
	case "changes":
		where := "true"
		args := []any{}
		if page.Search != "" {
			where = `strpos(lower(concat_ws(' ',c.number,array_to_string(c.aliases,' '),c.title,re.ref,re.title,ce.ref)), lower($1::text))>0`
			args = append(args, page.Search)
		}
		if err := page.count(ctx, tx, configChangeFrom+where, args...); err != nil {
			return nil, err
		}
		return s.changes(ctx, tx, where+" order by c.updated_at desc,c.id desc"+page.window(""), args...)
	default:
		return nil, engine.ErrNotFound
	}
}

func (s *Service) configServices(ctx context.Context, tx pgx.Tx, section string, page *HistoryPage) ([]ConfigService, error) {
	from := ` from services s left join elements e on e.tenant_id=s.tenant_id and e.id=s.application_element_id
 left join ext_application a on a.tenant_id=e.tenant_id and a.element_id=e.id where true`
	if section == "services" {
		from += " and s.archived_at is null"
	} else if section == "archived" {
		from += " and s.archived_at is not null"
	}
	args := []any{}
	if page != nil && page.Search != "" {
		from += ` and strpos(lower(concat_ws(' ',s.name,s.repository,s.declared_application,e.ref,a.code,e.title)),lower($1::text))>0`
		args = append(args, page.Search)
	}
	if err := page.count(ctx, tx, from, args...); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select s.id::text, s.name, s.repository, s.provider, s.declared_application, s.application_element_id::text,
		e.ref, e.title, s.mapping_source, s.first_seen_at, s.last_seen_at, s.archived_at, s.archived_note`+from+" order by (s.archived_at is not null),(s.application_element_id is not null),s.name,s.id"+page.window(" limit 2000"), args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ConfigService])
}

const configChangeFrom = ` from changes c
		left join elements ce on ce.tenant_id = c.tenant_id and ce.id = c.element_id and ce.deleted_at is null
		left join elements re on re.tenant_id = c.tenant_id and re.id = c.request_element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
		left join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
		left join options ro on ro.tenant_id = re.tenant_id and ro.id = re.state_id where `

func (s *Service) changes(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]ChangeRef, error) {
	rows, err := tx.Query(ctx, `select c.id::text, c.number, c.aliases, c.title, c.request_element_id::text, re.ref, re.title, ro.name, c.request_source, ce.ref, ce.id::text
		`+configChangeFrom+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ChangeRef])
}

// EnvInput modifica un ambiente.
type EnvInput struct {
	Production *bool `json:"production"`
	Ordinal    *int  `json:"ordinal"`
	// Kind: development, integration, testing, preproduction, production o vuoto. «production»
	// e Production vanno insieme: uno porta l'altro.
	Kind *string `json:"kind"`
	// Ignored: non è un ambiente applicativo (il sito del repository): fuori da viste e numeri.
	Ignored *bool `json:"ignored"`
	// Aliases: altri nomi con cui i deploy indicano questo ambiente (production per prod).
	Aliases *[]string `json:"aliases"`
}

func (s *Service) UpdateEnvironment(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in EnvInput) error {
	if !CanConfigure(actor) {
		return engine.ErrForbidden
	}
	if in.Ordinal != nil && (*in.Ordinal < 0 || *in.Ordinal > 1000) {
		return engine.OutOfRange("ordinal", 0, 1000, "ordine fuori scala (0-1000)")
	}
	if in.Kind != nil {
		k := strings.TrimSpace(*in.Kind)
		if k != "" && !slices.Contains(EnvKinds, k) {
			return engine.InvalidValue("kind", "tipo di ambiente non ammesso")
		}
		in.Kind = &k
		if in.Production == nil {
			p := k == "production"
			in.Production = &p
		}
	}
	if in.Production != nil && in.Kind == nil {
		var cur string
		if err := tx.QueryRow(ctx, "select kind from environments where id::text = $1", id).Scan(&cur); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return engine.ErrNotFound
			}
			return err
		}
		k := cur
		if *in.Production {
			k = "production"
		} else if cur == "production" {
			k = ""
		}
		in.Kind = &k
	}
	if in.Ignored != nil && *in.Ignored {
		f := false
		in.Production = &f
	}
	var aliases []string
	if in.Aliases != nil {
		aliases = []string{}
		for _, a := range *in.Aliases {
			a = normEnv(strings.TrimSpace(a))
			if a != "" && !slices.Contains(aliases, a) {
				aliases = append(aliases, a)
			}
		}
		if len(aliases) > 20 {
			return engine.OutOfRange("aliases", 0, 20, "al massimo 20 alias")
		}
		var clash string
		err := tx.QueryRow(ctx, `select coalesce(string_agg(x, ', '), '') from unnest($2::text[]) x
			where exists (select 1 from environments e where e.id::text <> $1 and (lower(e.name) = x or x = any(e.aliases)))`, id, aliases).Scan(&clash)
		if err != nil {
			return err
		}
		if clash != "" {
			return engine.InvalidValue("aliases", "già usato da un altro ambiente: %s", clash)
		}
	}
	tag, err := tx.Exec(ctx, `update environments set is_production = coalesce($2, is_production), ordinal = coalesce($3, ordinal),
		kind = coalesce($4, kind), ignored = coalesce($5, ignored), aliases = coalesce($6, aliases) where id::text = $1`,
		id, in.Production, in.Ordinal, in.Kind, in.Ignored, aliases)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return engine.ErrNotFound
	}
	// Cambia cosa è "in produzione": si riallinea lo stato delle vulnerabilità.
	rows, err := tx.Query(ctx, "select distinct service_id::text from deployments where environment_id::text = $1 and service_id is not null", id)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, sid := range ids {
		if err := s.refreshFindings(ctx, tx, sid); err != nil {
			return err
		}
	}
	return auditEvent(ctx, tx, actor, "devsecops.environment.update", "environment", id, map[string]any{"production": in.Production, "ordinal": in.Ordinal,
		"kind": in.Kind, "ignored": in.Ignored, "aliases": aliases})
}

// ServiceInput associa un servizio a un'applicazione (vuoto = nessuna) e lo archivia o lo ripristina.
type ServiceInput struct {
	IntakeOwner *string `json:"intake_owner_id"`
	Application *string `json:"application"` // codice, chiave o id; "" toglie l'associazione
	Archived    *bool   `json:"archived"`    // true archivia, false ripristina; assente non cambia
	Note        string  `json:"note"`        // nota facoltativa dell'archiviazione o del ripristino
}

func (s *Service) UpdateService(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ServiceInput) (*ServiceView, error) {
	if !CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	var cur *string
	var archivedAt *time.Time
	if err := tx.QueryRow(ctx, "select application_element_id::text, archived_at from services where id::text = $1 for update", id).Scan(&cur, &archivedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	if in.IntakeOwner != nil {
		if cur != nil || archivedAt != nil {
			return nil, engine.InvalidValue("service", "il servizio non è più in attesa di associazione")
		}
		owner := strings.TrimSpace(*in.IntakeOwner)
		var ok bool
		if owner != "" {
			if err := tx.QueryRow(ctx, `select exists(select 1 from members where id::text=$1 and status='active'
       and member_type='standard' and (access_until is null or access_until>now()))`, owner).Scan(&ok); err != nil {
				return nil, err
			}
			if !ok {
				return nil, engine.InvalidValue("intake_owner_id", "scegli un referente interno attivo")
			}
		}
		if _, err := tx.Exec(ctx, "update services set intake_owner_id=$2 where id::text=$1", id, sqlval.NullableTrim(owner)); err != nil {
			return nil, err
		}
		if err := auditEvent(ctx, tx, actor, "devsecops.service.intake_owner", "service", id, map[string]any{"owner": owner}); err != nil {
			return nil, err
		}
	}
	if in.Archived != nil && *in.Archived != (archivedAt != nil) {
		note := strings.TrimSpace(in.Note)
		if len([]rune(note)) > 500 {
			return nil, engine.Invalid("note", "la nota è troppo lunga (massimo 500 caratteri)")
		}
		action := "devsecops.service.restore"
		if *in.Archived {
			action = "devsecops.service.archive"
			_, err := tx.Exec(ctx, "update services set archived_at = now(), archived_note = $2, archived_by_inventory = false where id::text = $1", id, sqlval.NullableTrim(note))
			if err != nil {
				return nil, err
			}
		} else if _, err := tx.Exec(ctx, "update services set archived_at = null, archived_note = null, archived_by_inventory = false where id::text = $1", id); err != nil {
			return nil, err
		}
		if err := auditEvent(ctx, tx, actor, action, "service", id, map[string]any{"note": note}); err != nil {
			return nil, err
		}
	}
	if in.Application != nil {
		app := ""
		if ref := strings.TrimSpace(*in.Application); ref != "" {
			var err error
			if app, err = appByRef(ctx, tx, ref); err != nil {
				return nil, err
			}
			if app == "" {
				return nil, engine.NotFound("application", "application", "applicazione inesistente: %s", ref)
			}
		}
		if app != sqlval.Deref(cur) {
			var src any = "manual"
			if app == "" {
				src = nil
			}
			if _, err := tx.Exec(ctx, "update services set application_element_id = $2, mapping_source = $3 where id::text = $1", id, sqlval.NullableTrim(app), src); err != nil {
				return nil, err
			}
			if err := s.remap(ctx, tx, actor, id, sqlval.Deref(cur), app, "manual"); err != nil {
				return nil, err
			}
		}
	}
	return s.serviceView(ctx, tx, id)
}

// ChangeInput collega un change a una richiesta o gli dà il numero definitivo (il numero
// precedente resta come alias).
type ChangeInput struct {
	Request *string `json:"request"` // chiave della richiesta (DEM-12); "" scollega
	Number  *string `json:"number"`
	Title   *string `json:"title"`
}

// UpdateChange modifica un change. L'id può essere anche il numero del change o un suo alias. Il numero e il titolo li cambia solo
// l'amministratore; la richiesta anche chi lavora sulla richiesta: demand manager, PM o PMO
// di quella già collegata e di quella nuova, e il release manager.
func (s *Service) UpdateChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ChangeInput) (*ChangeRef, error) {
	admin := CanConfigure(actor)
	if !admin && (in.Number != nil || in.Title != nil || in.Request == nil || !actor.Has(PermRead)) {
		return nil, engine.ErrForbidden
	}
	if err := lock(ctx, tx, "dso/change"); err != nil {
		return nil, err
	}
	found, err := findChangeID(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	id = found
	var number string
	var aliases []string
	if err := tx.QueryRow(ctx, "select number, aliases from changes where id::text = $1 for update", id).Scan(&number, &aliases); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	if in.Number != nil {
		n := normChange(*in.Number)
		if n == "" {
			return nil, engine.Required("number", "serve il numero del change")
		}
		if n != number {
			var clash bool
			if err := tx.QueryRow(ctx, "select exists (select 1 from changes where id::text <> $1 and (number = $2 or $2 = any(aliases)))", id, n).Scan(&clash); err != nil {
				return nil, err
			}
			if clash {
				return nil, engine.InvalidParams("validation.devsecops.change_number_taken", "number", map[string]any{"number": n}, "il numero %s è già di un altro change", n)
			}
			aliases = slices.DeleteFunc(append(aliases, number), func(a string) bool { return a == n })
			if _, err := tx.Exec(ctx, "update changes set number = $2, aliases = $3, updated_at = now() where id::text = $1", id, n, aliases); err != nil {
				return nil, err
			}
			if err := auditEvent(ctx, tx, actor, "devsecops.change.renumber", "change", id, map[string]any{"number": n, "previous": number}); err != nil {
				return nil, err
			}
		}
	}
	if in.Title != nil {
		if _, err := tx.Exec(ctx, "update changes set title = $2, updated_at = now() where id::text = $1", id, clip(*in.Title, 300)); err != nil {
			return nil, err
		}
	}
	if in.Request != nil {
		req := ""
		if ref := strings.TrimSpace(*in.Request); ref != "" {
			rid, _, _, typ, err := elementRef(ctx, tx, ref)
			if err != nil || typ != "business_request" {
				return nil, engine.NotFound("request", "request", "richiesta inesistente: %s", ref)
			}
			req = rid
		}
		// Il release manager collega qualunque change.
		if !admin && !CanManageReleases(actor) {
			cur, err := changeRequestID(ctx, tx, id)
			if err != nil {
				return nil, err
			}
			for _, r := range []string{cur, req} {
				if r == "" || (r == cur && r == req) {
					continue
				}
				ok, err := managesRequest(ctx, tx, actor, r)
				if err != nil {
					return nil, err
				}
				if !ok {
					return nil, engine.ErrForbidden
				}
			}
		}
		var src any = "manual"
		if req == "" {
			src = nil
		}
		if _, err := tx.Exec(ctx, "update changes set request_element_id = $2, request_source = $3, updated_at = now() where id::text = $1", id, sqlval.NullableTrim(req), src); err != nil {
			return nil, err
		}
		if err := auditEvent(ctx, tx, actor, "devsecops.change.link", "change", id, map[string]any{"request": req, "by": "manual"}); err != nil {
			return nil, err
		}
	}
	list, err := s.changes(ctx, tx, "c.id::text = $1", id)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// CreatePlannedService censisce dall'interfaccia un servizio non ancora sulla pipeline.
func (s *Service) CreatePlannedService(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.Service) (*ServiceView, error) {
	if !CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	if strings.TrimSpace(in.Application) == "" {
		return nil, engine.Required("application", "indica l'applicazione del servizio")
	}
	app, err := appByRef(ctx, tx, in.Application)
	if err != nil {
		return nil, err
	}
	if app == "" {
		return nil, engine.NotFound("application", "application", "applicazione inesistente: %s", in.Application)
	}
	return s.RegisterService(ctx, tx, actor, in, "manual")
}
