package deploy

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/deploysql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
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

// Config è la configurazione dei deploy: ambienti, servizi, applicazioni e campi della richiesta
// per il numero di change; CanEdit dice se chi legge può modificarla.
type Config struct {
	Unmapped     int               `json:"unmapped"`
	Archived     int               `json:"archived"`
	Settings     core.Settings     `json:"settings"`
	Environments []EnvConfig       `json:"environments"`
	Services     []ConfigService   `json:"services"`
	Applications []ConfigApp       `json:"applications"`
	Fields       []FieldOption     `json:"request_fields"`
	Changes      []vulns.ChangeRef `json:"changes"`
	CanEdit      bool              `json:"can_edit"`
}

// Config legge la configurazione per chi ha il permesso di lettura o può configurare. Con summary
// mancano l'elenco dei servizi e dei change, restano i conteggi.
func (s *Service) Config(ctx context.Context, tx pgx.Tx, actor engine.Actor, summary bool) (*Config, error) {
	if !actor.Has(core.PermRead) && !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	c := &Config{CanEdit: core.CanConfigure(actor)}
	var err error
	if c.Settings, err = core.LoadSettings(ctx, tx); err != nil {
		return nil, err
	}
	if c.Environments, err = envConfigs(ctx, tx); err != nil {
		return nil, err
	}
	counts, err := deploysql.New(tx).ConfigServiceCounts(ctx)
	if err != nil {
		return nil, err
	}
	c.Unmapped, c.Archived = int(counts.Unmapped), int(counts.Archived)
	c.Services = []ConfigService{}
	c.Changes = []vulns.ChangeRef{}
	if !summary {
		if c.Services, err = s.configServices(ctx, tx, "", nil); err != nil {
			return nil, err
		}
	}
	apps, err := deploysql.New(tx).ConfigApplications(ctx)
	if err != nil {
		return nil, err
	}
	c.Applications = make([]ConfigApp, len(apps))
	for i, a := range apps {
		c.Applications[i] = ConfigApp(a)
	}
	fields, err := deploysql.New(tx).ConfigRequestFields(ctx)
	if err != nil {
		return nil, err
	}
	c.Fields = make([]FieldOption, len(fields))
	for i, f := range fields {
		c.Fields[i] = FieldOption(f)
	}
	if summary {
		return c, nil
	}
	if c.Changes, err = s.visibleChanges(ctx, tx, "true order by c.updated_at desc limit 50"); err != nil {
		return nil, err
	}
	return c, nil
}

// ConfigHistory mantiene i totali separati dai filtri locali. Le modifiche
// a impostazioni e ambienti restano montate mentre si consulta un registro.
func (s *Service) ConfigHistory(ctx context.Context, tx pgx.Tx, actor engine.Actor, section string, page *core.HistoryPage) (any, error) {
	if !actor.Has(core.PermRead) && !core.CanConfigure(actor) {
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
		if err := page.Count(ctx, tx, configChangeFrom+where, args...); err != nil {
			return nil, err
		}
		return s.visibleChanges(ctx, tx, where+" order by c.updated_at desc,c.id desc"+page.Window(""), args...)
	default:
		return nil, engine.ErrNotFound
	}
}

func (s *Service) configServices(ctx context.Context, tx pgx.Tx, section string, page *core.HistoryPage) ([]ConfigService, error) {
	q := deploysql.New(tx)
	var search *string
	if page != nil && page.Search != "" {
		search = &page.Search
	}
	if page != nil {
		total, err := q.ConfigServicesCount(ctx, deploysql.ConfigServicesCountParams{Section: section, Search: search})
		if err != nil {
			return nil, err
		}
		page.Total = int(total)
	}
	limit, offset := page.LimitOffset(2000)
	rows, err := q.ConfigServices(ctx, deploysql.ConfigServicesParams{Section: section, Search: search, RowLimit: limit, RowOffset: offset})
	if err != nil {
		return nil, err
	}
	out := make([]ConfigService, len(rows))
	for i, r := range rows {
		out[i] = ConfigService(r)
	}
	return out, nil
}

const configChangeFrom = ` from changes c
		left join elements ce on ce.tenant_id = c.tenant_id and ce.id = c.element_id and ce.deleted_at is null
		left join elements re on re.tenant_id = c.tenant_id and re.id = c.request_element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
		left join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
		left join options ro on ro.tenant_id = re.tenant_id and ro.id = re.state_id where `

// visibleChanges è Changes senza i change che portano solo rilasci o installazioni di applicazioni
// riservate che chi legge non vede: il loro numero direbbe che l'applicazione esiste.
func (s *Service) visibleChanges(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]vulns.ChangeRef, error) {
	list, err := s.Changes(ctx, tx, where, args...)
	if err != nil || len(list) == 0 {
		return list, err
	}
	ids := make([]string, len(list))
	for i, c := range list {
		ids[i] = c.ID
	}
	hidden, err := deploysql.New(tx).HiddenChanges(ctx, ids)
	if err != nil || len(hidden) == 0 {
		return list, err
	}
	return slices.DeleteFunc(list, func(c vulns.ChangeRef) bool { return slices.Contains(hidden, c.ID) }), nil
}

// Changes resta testuale: il filtro lo compone chi chiama (elenco paginato, ricerca, id multipli del piano).
func (s *Service) Changes(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]vulns.ChangeRef, error) {
	rows, err := tx.Query(ctx, `select c.id::text, c.number, c.aliases, c.title, c.request_element_id::text, re.ref, re.title, ro.name, c.request_source, ce.ref, ce.id::text
		`+configChangeFrom+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[vulns.ChangeRef])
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

// UpdateEnvironment cambia ordine, tipo, produzione, esclusione e alias di un ambiente; solo chi
// configura. Se cambia cosa è produzione riallinea lo stato delle vulnerabilità dei servizi. Scrive nel registro.
func (s *Service) UpdateEnvironment(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in EnvInput) error {
	if !core.CanConfigure(actor) {
		return engine.ErrForbidden
	}
	if in.Ordinal != nil && (*in.Ordinal < 0 || *in.Ordinal > 1000) {
		return engine.OutOfRange("ordinal", 0, 1000, "ordine fuori scala (0-1000)")
	}
	if err := normalizeEnvKind(&in); err != nil {
		return err
	}
	if err := inferEnvKind(ctx, tx, id, &in); err != nil {
		return err
	}
	if in.Ignored != nil && *in.Ignored {
		f := false
		in.Production = &f
	}
	aliases, err := checkedEnvAliases(ctx, tx, id, in)
	if err != nil {
		return err
	}
	update := deploysql.UpdateEnvironmentParams{ID: id, Production: in.Production, Kind: in.Kind, Ignored: in.Ignored, Aliases: aliases}
	if in.Ordinal != nil {
		ordinal := int32(*in.Ordinal) // già limitato a 0-1000 sopra
		update.Ordinal = &ordinal
	}
	updated, err := deploysql.New(tx).UpdateEnvironment(ctx, update)
	if err != nil {
		return err
	}
	if updated == 0 {
		return engine.ErrNotFound
	}
	// Cambia cosa è "in produzione": si riallinea lo stato delle vulnerabilità.
	ids, err := deploysql.New(tx).EnvironmentServiceIDs(ctx, id)
	if err != nil {
		return err
	}
	for _, sid := range ids {
		if err := s.RefreshFindings(ctx, tx, sid); err != nil {
			return err
		}
	}
	return core.AuditDeployPayload(ctx, tx, actor, "devsecops.environment.update", "environment", id,
		EnvironmentUpdateAudit{Production: in.Production, Ordinal: in.Ordinal, Kind: in.Kind, Ignored: in.Ignored, Aliases: aliases})
}

// normalizeEnvKind valida il tipo indicato e, se manca, ne deriva il flag production.
func normalizeEnvKind(in *EnvInput) error {
	if in.Kind == nil {
		return nil
	}
	k := strings.TrimSpace(*in.Kind)
	if k != "" && !slices.Contains(EnvKinds, k) {
		return engine.InvalidValue("kind", "tipo di ambiente non ammesso")
	}
	in.Kind = &k
	if in.Production == nil {
		p := k == "production"
		in.Production = &p
	}
	return nil
}

// inferEnvKind deriva il tipo dal flag production quando arriva solo quello.
func inferEnvKind(ctx context.Context, tx pgx.Tx, id string, in *EnvInput) error {
	if in.Production == nil || in.Kind != nil {
		return nil
	}
	cur, err := deploysql.New(tx).EnvironmentKind(ctx, id)
	if err != nil {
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
	return nil
}

// checkedEnvAliases normalizza gli alias e verifica limite e collisioni con altri ambienti.
func checkedEnvAliases(ctx context.Context, tx pgx.Tx, id string, in EnvInput) ([]string, error) {
	var aliases []string
	if in.Aliases == nil {
		return aliases, nil
	}
	aliases = []string{}
	for _, a := range *in.Aliases {
		a = core.NormEnv(strings.TrimSpace(a))
		if a != "" && !slices.Contains(aliases, a) {
			aliases = append(aliases, a)
		}
	}
	if len(aliases) > 20 {
		return aliases, engine.OutOfRange("aliases", 0, 20, "al massimo 20 alias")
	}
	clash, err := deploysql.New(tx).EnvironmentAliasClash(ctx, deploysql.EnvironmentAliasClashParams{ID: id, Aliases: aliases})
	if err != nil {
		return aliases, err
	}
	if clash != "" {
		return aliases, engine.InvalidValue("aliases", "già usato da un altro ambiente: %s", clash)
	}
	return aliases, nil
}

// ServiceInput associa un servizio a un'applicazione (vuoto = nessuna) e lo archivia o lo ripristina.
type ServiceInput struct {
	IntakeOwner *string `json:"intake_owner_id"`
	Application *string `json:"application"` // codice, chiave o id; "" toglie l'associazione
	Archived    *bool   `json:"archived"`    // true archivia, false ripristina; assente non cambia
	Note        string  `json:"note"`        // nota facoltativa dell'archiviazione o del ripristino
}

// UpdateService assegna il referente di un servizio in attesa, lo archivia o ripristina e lo associa
// a un'applicazione; solo chi configura. Restituisce il servizio aggiornato.
func (s *Service) UpdateService(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ServiceInput) (*vulns.ServiceView, error) {
	if !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	// Prima di qualunque modifica: per chi non vede l'applicazione il servizio non esiste, e non
	// può nemmeno essere associato a un'applicazione che non vede.
	if err := core.ServiceReadable(ctx, tx, id); err != nil {
		return nil, err
	}
	if in.Application != nil {
		if err := s.targetApplicationReadable(ctx, tx, *in.Application); err != nil {
			return nil, err
		}
	}
	locked, err := deploysql.New(tx).LockServiceForConfig(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	cur, archivedAt := locked.ApplicationElementID, locked.ArchivedAt
	if in.IntakeOwner != nil {
		if cur != nil || archivedAt != nil {
			return nil, engine.InvalidValue("service", "il servizio non è più in attesa di associazione")
		}
		if err := setServiceIntakeOwner(ctx, tx, actor, id, *in.IntakeOwner); err != nil {
			return nil, err
		}
	}
	if in.Archived != nil && *in.Archived != (archivedAt != nil) {
		if err := setServiceArchived(ctx, tx, actor, id, *in.Archived, in.Note); err != nil {
			return nil, err
		}
	}
	if in.Application != nil {
		if err := s.mapServiceToApplication(ctx, tx, actor, id, cur, *in.Application); err != nil {
			return nil, err
		}
	}
	return s.ServiceView(ctx, tx, id)
}

// targetApplicationReadable risponde «inesistente» se l'applicazione indicata è riservata e chi scrive non la vede.
func (s *Service) targetApplicationReadable(ctx context.Context, tx pgx.Tx, ref string) error {
	app, err := AppByRef(ctx, tx, ref)
	if err != nil || app == "" {
		return err
	}
	if err := core.AppReadable(ctx, tx, app); err != nil {
		return engine.NotFound("application", "application", "applicazione inesistente: %s", strings.TrimSpace(ref))
	}
	return nil
}

// setServiceIntakeOwner assegna (o toglie, se vuoto) il referente interno di un servizio in attesa.
func setServiceIntakeOwner(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, raw string) error {
	owner := strings.TrimSpace(raw)
	if owner != "" {
		ok, err := deploysql.New(tx).ActiveInternalMember(ctx, owner)
		if err != nil {
			return err
		}
		if !ok {
			return engine.InvalidValue("intake_owner_id", "scegli un referente interno attivo")
		}
	}
	if err := deploysql.New(tx).SetServiceIntakeOwner(ctx, deploysql.SetServiceIntakeOwnerParams{ID: id, Owner: sqlval.OptionalString(owner)}); err != nil {
		return err
	}
	return core.AuditDeployPayload(ctx, tx, actor, "devsecops.service.intake_owner", "service", id, serviceOwnerAudit{Owner: owner})
}

// setServiceArchived archivia o ripristina il servizio, con una nota facoltativa.
func setServiceArchived(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, archive bool, rawNote string) error {
	note := strings.TrimSpace(rawNote)
	if len([]rune(note)) > 500 {
		return engine.Invalid("note", "la nota è troppo lunga (massimo 500 caratteri)")
	}
	action := "devsecops.service.restore"
	if archive {
		action = "devsecops.service.archive"
		err := deploysql.New(tx).ArchiveService(ctx, deploysql.ArchiveServiceParams{ID: id, ArchivedNote: sqlval.OptionalString(note)})
		if err != nil {
			return err
		}
	} else if err := deploysql.New(tx).RestoreService(ctx, id); err != nil {
		return err
	}
	return core.AuditDeployPayload(ctx, tx, actor, action, "service", id, serviceNoteAudit{Note: note})
}

// mapServiceToApplication associa il servizio all'applicazione indicata ("" toglie l'associazione)
// solo se è diversa da quella corrente.
func (s *Service) mapServiceToApplication(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, cur *string, appRef string) error {
	app := ""
	if ref := strings.TrimSpace(appRef); ref != "" {
		var err error
		if app, err = AppByRef(ctx, tx, ref); err != nil {
			return err
		}
		if app == "" {
			return engine.NotFound("application", "application", "applicazione inesistente: %s", ref)
		}
	}
	if app == sqlval.Deref(cur) {
		return nil
	}
	src := sqlval.OptionalString("manual")
	if app == "" {
		src = nil
	}
	if err := deploysql.New(tx).MapServiceApplication(ctx, deploysql.MapServiceApplicationParams{ID: id, ApplicationID: sqlval.OptionalString(app), Source: src}); err != nil {
		return err
	}
	return s.remap(ctx, tx, actor, id, sqlval.Deref(cur), app, "manual")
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
func (s *Service) UpdateChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ChangeInput) (*vulns.ChangeRef, error) {
	admin := core.CanConfigure(actor)
	if !admin && (in.Number != nil || in.Title != nil || in.Request == nil || !actor.Has(core.PermRead)) {
		return nil, engine.ErrForbidden
	}
	if err := core.Lock(ctx, tx, "dso/change"); err != nil {
		return nil, err
	}
	found, err := plan.FindChangeID(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	id = found
	locked, err := deploysql.New(tx).LockChange(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if in.Number != nil {
		if err := renumberChange(ctx, tx, actor, id, *in.Number, locked.Number, locked.Aliases); err != nil {
			return nil, err
		}
	}
	if in.Title != nil {
		if err := deploysql.New(tx).RetitleChange(ctx, deploysql.RetitleChangeParams{ID: id, Title: core.Clip(*in.Title, 300)}); err != nil {
			return nil, err
		}
	}
	if in.Request != nil {
		if err := linkChangeToRequest(ctx, tx, actor, admin, id, *in.Request); err != nil {
			return nil, err
		}
	}
	list, err := s.Changes(ctx, tx, "c.id::text = $1", id)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// renumberChange dà al change il numero definitivo; il precedente resta come alias.
func renumberChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, raw, number string, aliases []string) error {
	n := plan.NormChange(raw)
	if n == "" {
		return engine.Required("number", "serve il numero del change")
	}
	if n == number {
		return nil
	}
	clash, err := deploysql.New(tx).ChangeNumberTaken(ctx, deploysql.ChangeNumberTakenParams{ID: id, Number: n})
	if err != nil {
		return err
	}
	if clash {
		// I parametri di traduzione sono una mappa per costruzione di engine.InvalidParams.
		return engine.InvalidParams("validation.devsecops.change_number_taken", "number", map[string]any{"number": n}, "il numero %s è già di un altro change", n)
	}
	aliases = slices.DeleteFunc(append(aliases, number), func(a string) bool { return a == n })
	if err := deploysql.New(tx).RenumberChange(ctx, deploysql.RenumberChangeParams{ID: id, Number: n, Aliases: aliases}); err != nil {
		return err
	}
	return core.AuditDeployPayload(ctx, tx, actor, "devsecops.change.renumber", "change", id, ChangeRenumberAudit{Number: n, Previous: number})
}

// linkChangeToRequest collega il change alla richiesta indicata ("" scollega), dopo aver
// verificato che chi agisce possa gestire la richiesta già collegata e la nuova.
func linkChangeToRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, admin bool, id, ref string) error {
	req := ""
	if ref := strings.TrimSpace(ref); ref != "" {
		rid, _, _, typ, err := vulns.ElementRef(ctx, tx, ref)
		if err != nil || typ != "business_request" {
			return engine.NotFound("request", "request", "richiesta inesistente: %s", ref)
		}
		req = rid
	}
	// Il release manager collega qualunque change.
	if !admin && !plan.CanManageReleases(actor) {
		cur, err := plan.ChangeRequestID(ctx, tx, id)
		if err != nil {
			return err
		}
		for _, r := range []string{cur, req} {
			if r == "" || (r == cur && r == req) {
				continue
			}
			ok, err := plan.ManagesRequest(ctx, tx, actor, r)
			if err != nil {
				return err
			}
			if !ok {
				return engine.ErrForbidden
			}
		}
	}
	src := sqlval.OptionalString("manual")
	if req == "" {
		src = nil
	}
	if err := deploysql.New(tx).LinkChangeRequest(ctx, deploysql.LinkChangeRequestParams{ID: id, RequestID: sqlval.OptionalString(req), Source: src}); err != nil {
		return err
	}
	return core.AuditDeployPayload(ctx, tx, actor, "devsecops.change.link", "change", id, changeLinkAudit{Request: req, By: "manual"})
}

// CreatePlannedService censisce dall'interfaccia un servizio non ancora sulla pipeline.
func (s *Service) CreatePlannedService(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.Service) (*vulns.ServiceView, error) {
	if !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	if strings.TrimSpace(in.Application) == "" {
		return nil, engine.Required("application", "indica l'applicazione del servizio")
	}
	app, err := AppByRef(ctx, tx, in.Application)
	if err != nil {
		return nil, err
	}
	if app == "" {
		return nil, engine.NotFound("application", "application", "applicazione inesistente: %s", in.Application)
	}
	return s.RegisterService(ctx, tx, actor, in, "manual")
}
