package catalog

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/internal/grcsql"
)

func (s *Service) ownFramework(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*FrameworkInfo, error) {
	if err := core.RequireAdmin(actor); err != nil {
		return nil, err
	}
	f, err := s.framework(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	if f.System {
		return nil, engine.InvalidParams("validation.grc.system_catalog_readonly", "framework", map[string]any{"key": key}, "il catalogo di sistema %s non si modifica: importane una copia", key)
	}
	return f, nil
}

// NewDraft apre una nuova versione in bozza a partire dalla corrente.
func (s *Service) NewDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key, version string) (*FrameworkInfo, error) {
	f, err := s.ownFramework(ctx, tx, actor, key)
	if err != nil {
		return nil, err
	}
	if f.Draft != nil {
		return nil, engine.Duplicate("draft", "c'è già una bozza (%s): pubblicala o scartala", f.Draft.Version)
	}
	if f.Current == nil {
		return nil, engine.InvalidCode("validation.grc.no_published_version", "draft", "nessuna versione pubblicata da cui partire")
	}
	c, err := CatalogFromDB(ctx, tx, f, f.Current)
	if err != nil {
		return nil, err
	}
	c.Version.Version = strings.TrimSpace(version)
	c.Version.Notes = ""
	return s.ImportCatalog(ctx, tx, actor, c, ImportOptions{})
}

// DraftItem aggiunge o sostituisce una voce della bozza (per completare un catalogo a mano).
func (s *Service) DraftItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, it CatalogItem, remove bool) (*FrameworkDetail, error) {
	f, err := s.ownFramework(ctx, tx, actor, key)
	if err != nil {
		return nil, err
	}
	if f.Draft == nil {
		return nil, engine.InvalidCode("validation.grc.open_draft_first", "draft", "apri prima una nuova versione in bozza")
	}
	c, err := CatalogFromDB(ctx, tx, f, f.Draft)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(c.Items, func(x CatalogItem) bool { return x.Ref == strings.TrimSpace(it.Ref) })
	switch {
	case remove && idx < 0:
		return nil, engine.ErrNotFound
	case remove:
		ref := c.Items[idx].Ref
		if slices.ContainsFunc(c.Items, func(x CatalogItem) bool { return x.Parent == ref }) {
			return nil, engine.InvalidParams("validation.grc.item_has_children", "ref", map[string]any{"ref": ref}, "%s ha voci figlie: toglile prima", ref)
		}
		c.Items = slices.Delete(c.Items, idx, idx+1)
	case idx >= 0:
		c.Items[idx] = it
	default:
		// La nuova voce va dopo l'ultima del suo padre (o in fondo).
		pos := len(c.Items)
		if it.Parent != "" {
			for i, x := range c.Items {
				if x.Ref == it.Parent || x.Parent == it.Parent {
					pos = i + 1
				}
			}
		}
		c.Items = slices.Insert(c.Items, pos, it)
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if _, err := s.writeDraft(ctx, tx, actor, f.ID, c); err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "grc.catalog.draft_item", "framework", f.ID, map[string]any{"ref": it.Ref, "removed": remove}); err != nil {
		return nil, err
	}
	return s.Framework(ctx, tx, actor, key, true)
}

// DiscardDraft scarta la bozza.
func (s *Service) DiscardDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) error {
	f, err := s.ownFramework(ctx, tx, actor, key)
	if err != nil {
		return err
	}
	if f.Draft == nil {
		return engine.ErrNotFound
	}
	q := grcsql.New(tx)
	if err := q.DeleteVersionRequirements(ctx, f.Draft.ID); err != nil {
		return err
	}
	if err := q.DeleteVersion(ctx, f.Draft.ID); err != nil {
		return err
	}
	if f.Current == nil {
		// Normativa mai pubblicata: sparisce con la sua unica bozza.
		if err := q.DeleteFramework(ctx, f.ID); err != nil {
			return err
		}
	}
	return core.Audited(ctx, tx, actor, "grc.catalog.discard", "framework", f.ID, map[string]any{"key": key, "version": f.Draft.Version})
}

// Publish pubblica la bozza.
func (s *Service) Publish(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*FrameworkInfo, error) {
	f, err := s.ownFramework(ctx, tx, actor, key)
	if err != nil {
		return nil, err
	}
	if f.Draft == nil {
		return nil, engine.InvalidCode("validation.grc.no_draft", "draft", "nessuna bozza da pubblicare")
	}
	if err := s.publishVersion(ctx, tx, actor, f.ID, f.Draft.ID); err != nil {
		return nil, err
	}
	return s.framework(ctx, tx, key)
}

// SetStatus abilita (active), sospende (paused) o ritira (retired) la normativa nel tenant.
func (s *Service) SetStatus(ctx context.Context, tx pgx.Tx, actor engine.Actor, key, status string) (*FrameworkInfo, error) {
	if err := core.RequireAdmin(actor); err != nil {
		return nil, err
	}
	if err := s.setStatus(ctx, tx, actor, key, status); err != nil {
		return nil, err
	}
	if _, err := s.Recompute(ctx, tx, actor); err != nil {
		return nil, err
	}
	return s.framework(ctx, tx, key)
}

func (s *Service) setStatus(ctx context.Context, tx pgx.Tx, actor engine.Actor, key, status string) error {
	if !slices.Contains([]string{"active", "paused", "retired"}, status) {
		return engine.InvalidValue("status", "stato non ammesso (active, paused, retired)")
	}
	f, err := s.framework(ctx, tx, key)
	if err != nil {
		return err
	}
	if f.Current == nil {
		return engine.InvalidParams("validation.grc.no_published_for", "status", map[string]any{"key": key}, "%s non ha una versione pubblicata", key)
	}
	if err := grcsql.New(tx).SetTenantFrameworkStatus(ctx, grcsql.SetTenantFrameworkStatusParams{VersionID: f.Current.ID, Status: status}); err != nil {
		return err
	}
	return core.Audited(ctx, tx, actor, "grc.catalog.status", "framework", f.ID, map[string]any{"key": key, "status": status, "version_id": f.Current.ID})
}
