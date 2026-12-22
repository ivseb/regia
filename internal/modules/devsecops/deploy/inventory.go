package deploy

import (
	"context"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/deploysql"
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
	if !actor.Has(core.PermWrite) {
		return nil, engine.ErrForbidden
	}
	source := core.Clip(strings.TrimSpace(in.Source), 120)
	if source == "" {
		return nil, engine.Required("source", "serve il nome dell'inventario (source)")
	}
	if len(in.Services) == 0 {
		return nil, engine.Invalid("services", "l'elenco è vuoto: non archivio tutti i servizi di «%s». Controlla che la pipeline abbia letto l'inventario", source)
	}
	if len(in.Services) > maxInventory {
		return nil, engine.Invalid("services", "troppi servizi in un solo inventario")
	}
	if err := core.Lock(ctx, tx, "dso/inventario/"+strings.ToLower(source)); err != nil {
		return nil, err
	}
	origin, err := inventoryOrigin(in)
	if err != nil {
		return nil, err
	}
	out := &InventoryResult{Source: source, Created: []string{}, Restored: []string{}, Archived: []string{},
		ApplicationsCreated: []string{}, ApplicationsRetired: []string{}, ApplicationsRestored: []string{}}
	declared := map[string]bool{}
	for _, sv := range in.Services {
		name := core.Clip(sv.Name, 200)
		if name == "" {
			return nil, engine.Required("services.name", "ogni servizio dell'inventario vuole il nome")
		}
		if declared[strings.ToLower(name)] {
			continue
		}
		declared[strings.ToLower(name)] = true
		if err := s.syncDeclaredService(ctx, tx, actor, in, sv, name, source, origin, out); err != nil {
			return nil, err
		}
	}
	out.Declared = len(declared)

	if err := s.archiveUndeclared(ctx, tx, actor, source, declared, out); err != nil {
		return nil, err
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

// inventoryOrigin è l'origine delle applicazioni create dall'inventario (vuota se non ne crea).
func inventoryOrigin(in ServiceInventory) (string, error) {
	origin := ""
	if in.CreateApplications {
		origin = "third_party"
		if o := strings.TrimSpace(in.Origin); o != "" {
			var ok bool
			if origin, ok = architecture.NormOrigin(o); !ok {
				return "", engine.InvalidValue("origin", "origine non ammessa (internal, third_party)")
			}
		}
	}
	return origin, nil
}

// syncDeclaredService censisce un servizio dichiarato dall'inventario, con la sua applicazione se
// richiesta, e lo ripristina se l'inventario l'aveva archiviato.
func (s *Service) syncDeclaredService(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ServiceInventory, sv InventoryService, name, source, origin string, out *InventoryResult) error {
	existed, err := deploysql.New(tx).ServiceNameExists(ctx, name)
	if err != nil {
		return err
	}
	decl := sv.Service
	if in.CreateApplications {
		code, created, err := s.inventoryApplication(ctx, tx, actor, sv, name, source, origin)
		if err != nil {
			return err
		}
		decl.Application = code
		if created != "" {
			out.ApplicationsCreated = append(out.ApplicationsCreated, created)
		}
	}
	ref, err := s.EnsureService(ctx, tx, actor, decl, "pipeline", false)
	if err != nil {
		return err
	}
	if !existed {
		out.Created = append(out.Created, ref.Name)
	}
	restored, err := deploysql.New(tx).RestoreInventoryService(ctx, deploysql.RestoreInventoryServiceParams{ID: ref.ID, Source: &source})
	if err != nil {
		return err
	}
	if restored {
		out.Restored = append(out.Restored, ref.Name)
		return core.AuditDeployPayload(ctx, tx, actor, "devsecops.service.restore", "service", ref.ID, inventorySourceAudit{By: "inventory", Source: source})
	}
	return nil
}

// archiveUndeclared archivia i servizi attivi della fonte che l'inventario non dichiara più.
func (s *Service) archiveUndeclared(ctx context.Context, tx pgx.Tx, actor engine.Actor, source string, declared map[string]bool, out *InventoryResult) error {
	spariti, err := deploysql.New(tx).InventoryServicesActive(ctx, &source)
	if err != nil {
		return err
	}
	note := "Non è più dichiarato nell'inventario «" + source + "»"
	for _, r := range spariti {
		if declared[strings.ToLower(r.Name)] {
			continue
		}
		if err := deploysql.New(tx).ArchiveInventoryService(ctx, deploysql.ArchiveInventoryServiceParams{ID: r.ID, ArchivedNote: &note}); err != nil {
			return err
		}
		if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.service.archive", "service", r.ID, inventoryArchiveAudit{By: "inventory", Source: source, Note: note}); err != nil {
			return err
		}
		out.Archived = append(out.Archived, r.Name)
	}
	return nil
}

// inventoryApplication dà il codice dell'applicazione del servizio, creandola nel catalogo se non c'è
// (con lo stesso percorso del catalogo: spazio, chiave, processo). Un servizio già associato a mano
// dall'interfaccia non crea nulla: la sua associazione prevale. created è il titolo, se l'ha creata.
func (s *Service) inventoryApplication(ctx context.Context, tx pgx.Tx, actor engine.Actor, sv InventoryService, name, source, origin string) (code, created string, err error) {
	code = core.Clip(strings.TrimSpace(sv.Application), 60)
	if code == "" {
		code = core.Clip(name, 60)
	}
	manual, err := deploysql.New(tx).ServiceManuallyMapped(ctx, name)
	if err != nil {
		return "", "", err
	}
	if manual {
		return "", "", nil
	}
	if err := core.Lock(ctx, tx, "dso/app/"+strings.ToLower(code)); err != nil {
		return "", "", err
	}
	id, err := AppByRef(ctx, tx, code)
	if err != nil || id != "" {
		return code, "", err // già in catalogo: non si modifica
	}
	title := core.Clip(strings.TrimSpace(sv.ApplicationName), 500)
	if title == "" {
		title = name
	}
	id, err = architecture.CreateApplicationElement(ctx, tx, s.Eng, actor, architecture.ApplicationInput{Name: &title, Code: &code, Origin: &origin})
	if err != nil {
		return "", "", err
	}
	if err := deploysql.New(tx).MarkInventoryApplication(ctx, deploysql.MarkInventoryApplicationParams{ElementID: id, InventorySource: &source}); err != nil {
		return "", "", err
	}
	if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.application.create", "application", id, inventoryApplicationAudit{By: "inventory", Source: source, Code: code, Origin: origin}); err != nil {
		return "", "", err
	}
	return code, title, nil
}

// inventoryLifecycle porta a «ritirata» le applicazioni create da questo inventario che non hanno
// più servizi attivi, e a «in esercizio» quelle ritirate che ne hanno di nuovo. Le applicazioni che
// non ha creato l'inventario non si toccano mai.
func (s *Service) inventoryLifecycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, source string, out *InventoryResult) error {
	q := deploysql.New(tx)
	retired, err := q.RetireInventoryApplications(ctx, &source)
	if err != nil {
		return err
	}
	for _, r := range retired {
		if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.application.retire", "application", r.ID, inventorySourceAudit{By: "inventory", Source: source}); err != nil {
			return err
		}
		out.ApplicationsRetired = append(out.ApplicationsRetired, r.Title)
	}
	restored, err := q.RestoreInventoryApplications(ctx, &source)
	if err != nil {
		return err
	}
	for _, r := range restored {
		if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.application.restore", "application", r.ID, inventorySourceAudit{By: "inventory", Source: source}); err != nil {
			return err
		}
		out.ApplicationsRestored = append(out.ApplicationsRestored, r.Title)
	}
	return nil
}
