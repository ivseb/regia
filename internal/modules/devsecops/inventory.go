package devsecops

import (
	"context"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/contract"
)

// ServiceInventory è l'elenco completo dei servizi che una fonte (per esempio un repository
// infrastrutturale) dichiara di gestire.
type ServiceInventory struct {
	Source   string             `json:"source"`
	Services []InventoryService `json:"services"`
	// CreateApplications: ogni servizio diventa un'applicazione del catalogo (se non c'è già) e vi si
	// associa. Origin è quella delle applicazioni create: third_party se non indicata.
	CreateApplications bool   `json:"create_applications"`
	Origin             string `json:"origin"`
}

// InventoryService è un servizio dell'elenco. Application (codice) e ApplicationName (titolo) dicono
// l'applicazione da creare o a cui associarlo; mancanti, valgono entrambi il nome del servizio.
type InventoryService struct {
	contract.Service
	ApplicationName string `json:"application_name,omitempty"`
}

// InventoryResult dice che cosa è cambiato allineando l'elenco.
type InventoryResult struct {
	Source   string   `json:"source"`
	Declared int      `json:"declared"`
	Created  []string `json:"created"`
	Restored []string `json:"restored"`
	Archived []string `json:"archived"`
	// Le applicazioni create dall'inventario, ritirate (senza più servizi attivi) e di nuovo in
	// esercizio (un servizio è tornato). Vuote se l'inventario non crea applicazioni.
	ApplicationsCreated  []string `json:"applications_created"`
	ApplicationsRetired  []string `json:"applications_retired"`
	ApplicationsRestored []string `json:"applications_restored"`
}

const maxInventory = 2000

// SyncInventory allinea i servizi di una fonte al suo elenco: crea quelli nuovi, ripristina quelli
// che l'inventario aveva archiviato e che sono tornati, archivia quelli della stessa fonte che non
// sono più dichiarati. Non tocca i servizi di altre fonti né quelli archiviati a mano. Un elenco
// vuoto si rifiuta: quasi sempre è una pipeline che ha letto male, e archivierebbe tutto.
func (s *Service) SyncInventory(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ServiceInventory) (*InventoryResult, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	source := clip(strings.TrimSpace(in.Source), 120)
	if source == "" {
		return nil, engine.Required("source", "serve il nome dell'inventario (source)")
	}
	if len(in.Services) == 0 {
		return nil, engine.Invalid("services", "l'elenco è vuoto: non archivio tutti i servizi di «%s». Controlla che la pipeline abbia letto l'inventario", source)
	}
	if len(in.Services) > maxInventory {
		return nil, engine.Invalid("services", "troppi servizi in un solo inventario")
	}
	if err := lock(ctx, tx, "dso/inventario/"+strings.ToLower(source)); err != nil {
		return nil, err
	}
	origin := ""
	if in.CreateApplications {
		origin = "third_party"
		if o := strings.TrimSpace(in.Origin); o != "" {
			var ok bool
			if origin, ok = architecture.NormOrigin(o); !ok {
				return nil, engine.InvalidValue("origin", "origine non ammessa (internal, third_party)")
			}
		}
	}
	out := &InventoryResult{Source: source, Created: []string{}, Restored: []string{}, Archived: []string{},
		ApplicationsCreated: []string{}, ApplicationsRetired: []string{}, ApplicationsRestored: []string{}}
	declared := map[string]bool{}
	for _, sv := range in.Services {
		name := clip(sv.Name, 200)
		if name == "" {
			return nil, engine.Required("services.name", "ogni servizio dell'inventario vuole il nome")
		}
		if declared[strings.ToLower(name)] {
			continue
		}
		declared[strings.ToLower(name)] = true
		var existed bool
		if err := tx.QueryRow(ctx, "select exists (select 1 from services where lower(name) = lower($1))", name).Scan(&existed); err != nil {
			return nil, err
		}
		decl := sv.Service
		if in.CreateApplications {
			code, created, err := s.inventoryApplication(ctx, tx, actor, sv, name, source, origin)
			if err != nil {
				return nil, err
			}
			decl.Application = code
			if created != "" {
				out.ApplicationsCreated = append(out.ApplicationsCreated, created)
			}
		}
		ref, err := s.ensureService(ctx, tx, actor, decl, "pipeline", false)
		if err != nil {
			return nil, err
		}
		if !existed {
			out.Created = append(out.Created, ref.Name)
		}
		var restored bool
		if err := tx.QueryRow(ctx, `with prima as (select archived_at is not null and archived_by_inventory as torna from services where id::text = $1 for update)
			update services sv set inventory_source = $2,
				archived_at = case when prima.torna then null else sv.archived_at end,
				archived_note = case when prima.torna then null else sv.archived_note end,
				archived_by_inventory = case when prima.torna then false else sv.archived_by_inventory end
			from prima where sv.id::text = $1 returning prima.torna`, ref.ID, source).Scan(&restored); err != nil {
			return nil, err
		}
		if restored {
			out.Restored = append(out.Restored, ref.Name)
			if err := auditEvent(ctx, tx, actor, "devsecops.service.restore", "service", ref.ID, map[string]any{"by": "inventory", "source": source}); err != nil {
				return nil, err
			}
		}
	}
	out.Declared = len(declared)

	rows, err := tx.Query(ctx, "select id::text, name from services where inventory_source = $1 and archived_at is null order by name for update", source)
	if err != nil {
		return nil, err
	}
	type riga struct{ ID, Name string }
	spariti, err := pgx.CollectRows(rows, pgx.RowToStructByPos[riga])
	if err != nil {
		return nil, err
	}
	note := "Non è più dichiarato nell'inventario «" + source + "»"
	for _, r := range spariti {
		if declared[strings.ToLower(r.Name)] {
			continue
		}
		if _, err := tx.Exec(ctx, "update services set archived_at = now(), archived_note = $2, archived_by_inventory = true where id::text = $1", r.ID, note); err != nil {
			return nil, err
		}
		if err := auditEvent(ctx, tx, actor, "devsecops.service.archive", "service", r.ID, map[string]any{"by": "inventory", "source": source, "note": note}); err != nil {
			return nil, err
		}
		out.Archived = append(out.Archived, r.Name)
	}
	if in.CreateApplications {
		if err := s.inventoryLifecycle(ctx, tx, actor, source, out); err != nil {
			return nil, err
		}
	}
	sort.Strings(out.Created)
	sort.Strings(out.Restored)
	sort.Strings(out.ApplicationsCreated)
	sort.Strings(out.ApplicationsRetired)
	sort.Strings(out.ApplicationsRestored)
	return out, nil
}

// inventoryApplication dà il codice dell'applicazione del servizio, creandola nel catalogo se non c'è
// (con lo stesso percorso del catalogo: spazio, chiave, processo). Un servizio già associato a mano
// dall'interfaccia non crea nulla: la sua associazione prevale. created è il titolo, se l'ha creata.
func (s *Service) inventoryApplication(ctx context.Context, tx pgx.Tx, actor engine.Actor, sv InventoryService, name, source, origin string) (code, created string, err error) {
	code = clip(strings.TrimSpace(sv.Application), 60)
	if code == "" {
		code = clip(name, 60)
	}
	var manual bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from services where lower(name) = lower($1) and mapping_source = 'manual')", name).Scan(&manual); err != nil {
		return "", "", err
	}
	if manual {
		return "", "", nil
	}
	if err := lock(ctx, tx, "dso/app/"+strings.ToLower(code)); err != nil {
		return "", "", err
	}
	id, err := appByRef(ctx, tx, code)
	if err != nil || id != "" {
		return code, "", err // già in catalogo: non si modifica
	}
	title := clip(strings.TrimSpace(sv.ApplicationName), 500)
	if title == "" {
		title = name
	}
	id, err = architecture.CreateApplicationElement(ctx, tx, s.eng, actor, architecture.ApplicationInput{Name: &title, Code: &code, Origin: &origin})
	if err != nil {
		return "", "", err
	}
	if _, err := tx.Exec(ctx, "update ext_application set inventory_source = $2, lifecycle = 'run' where element_id = $1", id, source); err != nil {
		return "", "", err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.application.create", "application", id, map[string]any{"by": "inventory", "source": source, "code": code, "origin": origin}); err != nil {
		return "", "", err
	}
	return code, title, nil
}

// inventoryLifecycle porta a «ritirata» le applicazioni create da questo inventario che non hanno
// più servizi attivi, e a «in esercizio» quelle ritirate che ne hanno di nuovo. Le applicazioni che
// non ha creato l'inventario non si toccano mai.
func (s *Service) inventoryLifecycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, source string, out *InventoryResult) error {
	const attive = `exists (select 1 from services sv where sv.tenant_id = a.tenant_id and sv.application_element_id = a.element_id and sv.archived_at is null)`
	for _, c := range []struct{ to, from, cond, action string }{
		{"retired", "coalesce(a.lifecycle, '') <> 'retired'", "not " + attive, "devsecops.application.retire"},
		{"run", "a.lifecycle = 'retired'", attive, "devsecops.application.restore"},
	} {
		rows, err := tx.Query(ctx, `update ext_application a set lifecycle = $2 from elements e
			where e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null and a.inventory_source = $1 and `+c.from+` and `+c.cond+`
			returning e.id::text, e.title`, source, c.to)
		if err != nil {
			return err
		}
		type riga struct{ ID, Title string }
		list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[riga])
		if err != nil {
			return err
		}
		for _, r := range list {
			if err := auditEvent(ctx, tx, actor, c.action, "application", r.ID, map[string]any{"by": "inventory", "source": source}); err != nil {
				return err
			}
			if c.to == "retired" {
				out.ApplicationsRetired = append(out.ApplicationsRetired, r.Title)
			} else {
				out.ApplicationsRestored = append(out.ApplicationsRestored, r.Title)
			}
		}
	}
	return nil
}
