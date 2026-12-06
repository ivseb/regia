package devsecops

import (
	"context"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
)

// ServiceInventory è l'elenco completo dei servizi che una fonte (per esempio un repository
// infrastrutturale) dichiara di gestire.
type ServiceInventory struct {
	Source   string             `json:"source"`
	Services []contract.Service `json:"services"`
}

// InventoryResult dice che cosa è cambiato allineando l'elenco.
type InventoryResult struct {
	Source   string   `json:"source"`
	Declared int      `json:"declared"`
	Created  []string `json:"created"`
	Restored []string `json:"restored"`
	Archived []string `json:"archived"`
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
	out := &InventoryResult{Source: source, Created: []string{}, Restored: []string{}, Archived: []string{}}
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
		ref, err := s.ensureService(ctx, tx, actor, sv, "pipeline", false)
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
	sort.Strings(out.Created)
	sort.Strings(out.Restored)
	return out, nil
}
