package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Scrittura

// ImportOptions: pubblica subito la versione, abilita la normativa nel tenant, pacchetto di partenza.
type ImportOptions struct {
	Publish bool
	Enable  bool
	Starter string
}

// ImportCatalog porta un catalogo nel tenant: crea la normativa se manca e mette le voci in
// una bozza (sostituendo quella esistente). Con Publish la pubblica, con Enable la abilita.
func (s *Service) ImportCatalog(ctx context.Context, tx pgx.Tx, actor engine.Actor, c *CatalogFile, o ImportOptions) (*FrameworkInfo, error) {
	if err := core.RequireAdmin(actor); err != nil {
		return nil, err
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	f := c.Framework
	q := grcsql.New(tx)
	fwID, err := q.OwnFrameworkID(ctx, f.Key)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		fwID = db.NewID()
		if err := q.InsertFramework(ctx, grcsql.InsertFrameworkParams{ID: fwID, Key: f.Key, Name: f.Name, Kind: f.Kind,
			Jurisdiction: sqlval.OptionalString(f.Jurisdiction), Publisher: sqlval.OptionalString(f.Publisher), Description: f.Description,
			Starter: sqlval.OptionalString(o.Starter)}); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		if err := q.UpdateFramework(ctx, grcsql.UpdateFrameworkParams{ID: fwID, Name: f.Name, Kind: f.Kind,
			Jurisdiction: sqlval.OptionalString(f.Jurisdiction), Publisher: sqlval.OptionalString(f.Publisher), Description: f.Description}); err != nil {
			return nil, err
		}
	}
	dup, err := q.FrameworkVersionTaken(ctx, grcsql.FrameworkVersionTakenParams{FrameworkID: fwID, Version: c.Version.Version})
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, engine.InvalidParams("validation.grc.version_already_published", "version.version", map[string]any{"version": c.Version.Version, "key": f.Key}, "la versione %q di %s è già pubblicata: indica un numero di versione nuovo", c.Version.Version, f.Key)
	}
	versionID, err := s.writeDraft(ctx, tx, actor, fwID, c)
	if err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "grc.catalog.import", "framework", fwID, map[string]any{
		"key": f.Key, "version": c.Version.Version, "items": len(c.Items), "starter": o.Starter}); err != nil {
		return nil, err
	}
	if o.Publish {
		if err := s.publishVersion(ctx, tx, actor, fwID, versionID); err != nil {
			return nil, err
		}
		if o.Enable {
			if err := s.setStatus(ctx, tx, actor, f.Key, "active"); err != nil {
				return nil, err
			}
		}
	}
	return s.framework(ctx, tx, f.Key)
}

// writeDraft sostituisce la bozza della normativa con le voci del catalogo.
func (s *Service) writeDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, fwID string, c *CatalogFile) (string, error) {
	q := grcsql.New(tx)
	versionID, err := q.DraftVersionID(ctx, fwID)
	// La data è già stata controllata da Validate.
	var eff *time.Time
	if c.Version.EffectiveFrom != "" {
		d, _ := time.Parse(time.DateOnly, c.Version.EffectiveFrom)
		eff = &d
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		versionID = db.NewID()
		if err := q.InsertDraftVersion(ctx, grcsql.InsertDraftVersionParams{ID: versionID, FrameworkID: fwID, Version: c.Version.Version,
			EffectiveFrom: eff, SourceUrl: sqlval.OptionalString(c.Version.SourceURL), LicenseNote: sqlval.OptionalString(c.Version.LicenseNote),
			Notes: c.Version.Notes, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return "", err
		}
	case err != nil:
		return "", err
	default:
		if err := q.DeleteVersionRequirements(ctx, versionID); err != nil {
			return "", err
		}
		if err := q.UpdateDraftVersion(ctx, grcsql.UpdateDraftVersionParams{ID: versionID, Version: c.Version.Version, EffectiveFrom: eff,
			SourceUrl: sqlval.OptionalString(c.Version.SourceURL), LicenseNote: sqlval.OptionalString(c.Version.LicenseNote), Notes: c.Version.Notes}); err != nil {
			return "", err
		}
	}
	return versionID, writeItems(ctx, q, versionID, c.Items)
}

// writeItems scrive le voci della bozza nell'ordine del catalogo; le figlie seguono il padre.
func writeItems(ctx context.Context, q *grcsql.Queries, versionID string, items []CatalogItem) error {
	ids := map[string]string{}
	for i, it := range items {
		id := db.NewID()
		ids[it.Ref] = id
		var parent *string
		if it.Parent != "" {
			p := ids[it.Parent]
			parent = &p
		}
		meta := it.Metadata
		if meta == nil {
			meta = map[string]any{}
		}
		raw, err := json.Marshal(meta)
		if err != nil {
			return err
		}
		if err := q.InsertRequirement(ctx, grcsql.InsertRequirementParams{ID: id, VersionID: versionID, ParentID: parent, Ref: it.Ref, Title: it.Title,
			Body: sqlval.OptionalString(strings.TrimSpace(it.Summary)), Kind: it.Kind, Ordinal: int32(i), Metadata: raw}); err != nil {
			return err
		}
	}
	return nil
}

// fromDB ricostruisce il file del catalogo di una versione.
func CatalogFromDB(ctx context.Context, tx pgx.Tx, f *FrameworkInfo, v *VersionInfo) (*CatalogFile, error) {
	items, err := loadItems(ctx, tx, v.ID)
	if err != nil {
		return nil, err
	}
	c := &CatalogFile{Format: core.CatalogFormat,
		Framework: FrameworkMeta{Key: f.Key, Name: f.Name, Kind: f.Kind, Jurisdiction: f.Jurisdiction, Publisher: f.Publisher, Description: f.Description},
		Version:   VersionMeta{Version: v.Version, SourceURL: v.SourceURL, LicenseNote: v.LicenseNote, Notes: v.Notes},
		Items:     make([]CatalogItem, 0, len(items))}
	if v.EffectiveFrom != nil {
		c.Version.EffectiveFrom = v.EffectiveFrom.Format(time.DateOnly)
	}
	for _, it := range items {
		c.Items = append(c.Items, CatalogItem{Ref: it.Ref, Parent: it.Parent, Kind: it.Kind, Title: it.Title, Summary: it.Summary, Metadata: it.Metadata})
	}
	return c, nil
}

// Export restituisce il catalogo di una versione (vuota = la corrente, oppure la bozza).
func (s *Service) Export(ctx context.Context, tx pgx.Tx, actor engine.Actor, key, version string) (*CatalogFile, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	f, err := s.framework(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	var v *VersionInfo
	for i := range f.Versions {
		if version == "" && f.Versions[i].Status == "published" || version != "" && f.Versions[i].Version == version {
			v = &f.Versions[i]
			break
		}
	}
	if v == nil && version == "" {
		v = f.Draft
	}
	if v == nil {
		return nil, engine.ErrNotFound
	}
	return CatalogFromDB(ctx, tx, f, v)
}
