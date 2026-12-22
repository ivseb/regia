package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/strictjson"
)

// Cataloghi normativi del tenant. Un catalogo (framework) ha versioni: al massimo una bozza
// modificabile e una pubblicata; le pubblicate non cambiano più (trigger della migrazione
// 0028) e alla pubblicazione di una nuova versione le mappature dei controlli, le decisioni
// di applicabilità e le corrispondenze passano ai requisiti con lo stesso riferimento.
// L'abilitazione per tenant è la riga di tenant_frameworks della versione corrente.

// CatalogFile è il formato JSON di scambio di un catalogo (regia.grc.catalog/v1).
type CatalogFile struct {
	Format    string        `json:"format"`
	Framework FrameworkMeta `json:"framework"`
	Version   VersionMeta   `json:"version"`
	Items     []CatalogItem `json:"items"`
}

// FrameworkMeta descrive la normativa.
type FrameworkMeta struct {
	Key          string `json:"key"`
	Name         string `json:"name"`
	Kind         string `json:"kind"` // regulation | directive | standard | guideline | internal
	Jurisdiction string `json:"jurisdiction,omitempty"`
	Publisher    string `json:"publisher,omitempty"`
	Description  string `json:"description,omitempty"`
}

// VersionMeta descrive la versione del catalogo.
type VersionMeta struct {
	Version       string `json:"version"`
	EffectiveFrom string `json:"effective_from,omitempty"` // AAAA-MM-GG
	SourceURL     string `json:"source_url,omitempty"`
	LicenseNote   string `json:"license_note,omitempty"`
	Notes         string `json:"notes,omitempty"`
}

// CatalogItem è una voce: capo, articolo, paragrafo, requisito, controllo o allegato.
// Summary è una sintesi scritta dal tenant o da Regia, mai il testo protetto di una norma.
type CatalogItem struct {
	Ref     string `json:"ref"`
	Parent  string `json:"parent,omitempty"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Summary string `json:"summary,omitempty"`
	// Metadata resta una mappa: è il contenuto libero dei cataloghi normativi (campi che cambiano da
	// una norma all'altra) e si conserva così com'è.
	Metadata map[string]any `json:"metadata,omitempty"`
}

var frameworkKinds = []string{"regulation", "directive", "standard", "guideline", "internal"}

var itemKinds = []string{"chapter", "article", "paragraph", "requirement", "control", "annex"}

// KindNames sono i nomi italiani dei tipi di voce (CSV e interfaccia).
var KindNames = map[string]string{"chapter": "capo", "article": "articolo", "paragraph": "paragrafo",
	"requirement": "requisito", "control": "controllo", "annex": "allegato"}

// groupingKind: i capi e gli allegati raggruppano, non si valutano.
func groupingKind(k string) bool { return k == "chapter" || k == "annex" }

// DecodeCatalog legge un catalogo JSON rifiutando i campi sconosciuti.
func DecodeCatalog(raw []byte) (*CatalogFile, error) {
	c := &CatalogFile{}
	if err := strictjson.Unmarshal(raw, c); err != nil {
		return nil, engine.InvalidValue("catalog", "JSON non valido: %v", err)
	}
	if c.Format != core.CatalogFormat {
		return nil, engine.InvalidValue("format", "formato %q non riconosciuto (atteso %s)", c.Format, core.CatalogFormat)
	}
	return c, nil
}

// Validate controlla il catalogo senza il database. Le voci figlie seguono il padre.
func (c *CatalogFile) Validate() error {
	f := &c.Framework
	f.Key = strings.TrimSpace(f.Key)
	f.Name = strings.TrimSpace(f.Name)
	if !core.KeyRe.MatchString(f.Key) {
		return engine.InvalidValue("framework.key", "chiave non valida (minuscole, cifre e _, es. dora)")
	}
	if f.Name == "" || len(f.Name) > 200 {
		return engine.TooLong("framework.name", 200, "nome obbligatorio (massimo 200 caratteri)")
	}
	if f.Kind == "" {
		f.Kind = "regulation"
	}
	if !slices.Contains(frameworkKinds, f.Kind) {
		return engine.InvalidValue("framework.kind", "tipo non ammesso (%s)", strings.Join(frameworkKinds, ", "))
	}
	if len(f.Description) > 2000 || len(f.Publisher) > 200 || len(f.Jurisdiction) > 20 {
		return engine.InvalidCode("validation.grc.catalog_text_too_long", "framework", "descrizione, editore o giurisdizione troppo lunghi")
	}
	v := &c.Version
	v.Version = strings.TrimSpace(v.Version)
	if v.Version == "" || len(v.Version) > 40 {
		return engine.TooLong("version.version", 40, "versione obbligatoria (massimo 40 caratteri)")
	}
	if v.EffectiveFrom != "" {
		if _, err := time.Parse(time.DateOnly, v.EffectiveFrom); err != nil {
			return engine.InvalidCode("validation.date_invalid", "version.effective_from", "data non valida (AAAA-MM-GG)")
		}
	}
	if len(v.SourceURL) > 500 || len(v.LicenseNote) > 2000 || len(v.Notes) > 2000 {
		return engine.InvalidCode("validation.grc.version_text_too_long", "version", "fonte, nota di licenza o note troppo lunghe")
	}
	if len(c.Items) > 5000 {
		return engine.InvalidCode("validation.grc.catalog_items_too_many", "items", "al massimo 5000 voci per catalogo")
	}
	return c.validateItems()
}

// validateItems controlla le voci una per una: riferimento unico, tipo, titolo, sintesi e padre già comparso.
func (c *CatalogFile) validateItems() error {
	seen := map[string]string{}
	for i := range c.Items {
		it := &c.Items[i]
		p := fmt.Sprintf("items[%d]", i)
		it.Ref, it.Parent, it.Title = strings.TrimSpace(it.Ref), strings.TrimSpace(it.Parent), strings.TrimSpace(it.Title)
		if !core.RefRe.MatchString(it.Ref) {
			return engine.InvalidParams("validation.grc.item_ref_invalid", p+".ref", map[string]any{"ref": it.Ref}, "riferimento %q non valido (1-64 caratteri, non comincia con «:»)", it.Ref)
		}
		if _, dup := seen[it.Ref]; dup {
			return engine.InvalidParams("validation.grc.item_ref_repeated", p+".ref", map[string]any{"ref": it.Ref}, "riferimento %q ripetuto", it.Ref)
		}
		if it.Kind == "" {
			it.Kind = "requirement"
		}
		if !slices.Contains(itemKinds, it.Kind) {
			return engine.InvalidParams("validation.grc.item_kind_invalid", p+".kind", map[string]any{"kinds": strings.Join(itemKinds, ", ")}, "tipo di voce non ammesso (%s)", strings.Join(itemKinds, ", "))
		}
		if it.Title == "" || len(it.Title) > 300 {
			return engine.InvalidParams("validation.grc.item_title_required", p+".title", map[string]any{"ref": it.Ref}, "titolo obbligatorio per %s (massimo 300 caratteri)", it.Ref)
		}
		if len(it.Summary) > 2000 {
			return engine.InvalidParams("validation.grc.item_summary_too_long", p+".summary", map[string]any{"ref": it.Ref}, "sintesi di %s troppo lunga (massimo 2000 caratteri)", it.Ref)
		}
		if it.Parent != "" {
			if _, ok := seen[it.Parent]; !ok {
				return engine.InvalidParams("validation.grc.item_parent_order", p+".parent", map[string]any{"parent": it.Parent, "ref": it.Ref}, "il padre %q di %s deve comparire prima", it.Parent, it.Ref)
			}
		}
		seen[it.Ref] = it.Kind
	}
	return nil
}

// Assessable dice quali voci si valutano: le foglie che non sono capi o allegati.
func (c *CatalogFile) Assessable() map[string]bool {
	parents := map[string]bool{}
	for _, it := range c.Items {
		if it.Parent != "" {
			parents[it.Parent] = true
		}
	}
	out := map[string]bool{}
	for _, it := range c.Items {
		if !groupingKind(it.Kind) && !parents[it.Ref] {
			out[it.Ref] = true
		}
	}
	return out
}

// ---------------------------------------------------------------------
// Lettura

// VersionInfo è una versione di un catalogo.
type VersionInfo struct {
	ID            string     `json:"id"`
	Version       string     `json:"version"`
	Status        string     `json:"status"`
	EffectiveFrom *time.Time `json:"effective_from"`
	SourceURL     string     `json:"source_url"`
	LicenseNote   string     `json:"license_note"`
	Notes         string     `json:"notes"`
	PublishedAt   *time.Time `json:"published_at"`
	Items         int        `json:"items"`
	Assessable    int        `json:"assessable"`
}

// FrameworkInfo è un catalogo con le sue versioni e l'abilitazione nel tenant.
type FrameworkInfo struct {
	ID           string        `json:"id"`
	Key          string        `json:"key"`
	Name         string        `json:"name"`
	Kind         string        `json:"kind"`
	Jurisdiction string        `json:"jurisdiction"`
	Publisher    string        `json:"publisher"`
	Description  string        `json:"description"`
	System       bool          `json:"system"`
	Starter      *string       `json:"starter"`
	Status       string        `json:"status"` // active | paused | retired | "" (non abilitata)
	Current      *VersionInfo  `json:"current"`
	Draft        *VersionInfo  `json:"draft"`
	Versions     []VersionInfo `json:"versions"`
}

// LoadFrameworks legge i quadri normativi, o solo quello con la chiave data; a parità di chiave il catalogo del tenant prevale su quello di sistema.
func (s *Service) LoadFrameworks(ctx context.Context, tx pgx.Tx, key string) ([]*FrameworkInfo, error) {
	q := grcsql.New(tx)
	var rows []grcsql.ListFrameworksRow
	var err error
	if key == "" {
		rows, err = q.ListFrameworks(ctx)
	} else {
		var byKey []grcsql.ListFrameworksByKeyRow
		byKey, err = q.ListFrameworksByKey(ctx, key)
		for _, r := range byKey {
			rows = append(rows, grcsql.ListFrameworksRow(r))
		}
	}
	if err != nil {
		return nil, err
	}
	var out []*FrameworkInfo
	seen := map[string]bool{}
	for _, row := range rows {
		// Un catalogo del tenant prevale su quello di sistema con la stessa chiave.
		if seen[row.Key] {
			continue
		}
		seen[row.Key] = true
		out = append(out, &FrameworkInfo{ID: row.ID, Key: row.Key, Name: row.Name, Kind: row.Kind, Jurisdiction: row.Jurisdiction,
			Publisher: row.Publisher, Description: row.Description, System: row.System, Starter: row.Starter, Versions: []VersionInfo{}})
	}
	for _, f := range out {
		if err := loadVersions(ctx, q, f); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// loadVersions legge le versioni del catalogo, quella corrente e la bozza, e lo stato di abilitazione.
func loadVersions(ctx context.Context, q *grcsql.Queries, f *FrameworkInfo) error {
	rows, err := q.FrameworkVersions(ctx, f.ID)
	if err != nil {
		return err
	}
	vs := make([]VersionInfo, len(rows))
	for i, v := range rows {
		vs[i] = VersionInfo{ID: v.ID, Version: v.Version, Status: v.Status, EffectiveFrom: v.EffectiveFrom, SourceURL: v.SourceUrl,
			LicenseNote: v.LicenseNote, Notes: v.Notes, PublishedAt: v.PublishedAt, Items: int(v.Items), Assessable: int(v.Assessable)}
	}
	f.Versions = vs
	for i := range vs {
		switch vs[i].Status {
		case "published":
			f.Current = &vs[i]
		case "draft":
			f.Draft = &vs[i]
		}
	}
	if f.Current != nil {
		status, err := q.TenantFrameworkStatus(ctx, f.Current.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		f.Status = status
	}
	return nil
}

func (s *Service) framework(ctx context.Context, tx pgx.Tx, key string) (*FrameworkInfo, error) {
	fs, err := s.LoadFrameworks(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	if len(fs) == 0 {
		return nil, engine.ErrNotFound
	}
	return fs[0], nil
}

// StarterInfo è un pacchetto di partenza disponibile.
type StarterInfo struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	Items       int    `json:"items"`
	Imported    bool   `json:"imported"`
}

// Library è la pagina dei cataloghi: normative del tenant e pacchetti di partenza.
type Library struct {
	Frameworks []*FrameworkInfo `json:"frameworks"`
	Starters   []StarterInfo    `json:"starters"`
	Settings   *core.Settings   `json:"settings"`
	CanEdit    bool             `json:"can_edit"`
}

// Library elenca i cataloghi visibili (del tenant e di sistema) e i pacchetti di partenza.
func (s *Service) Library(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Library, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	fs, err := s.LoadFrameworks(ctx, tx, "")
	if err != nil {
		return nil, err
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &Library{Frameworks: fs, Starters: []StarterInfo{}, Settings: st, CanEdit: actor.Has(core.PermAdmin)}
	if out.Frameworks == nil {
		out.Frameworks = []*FrameworkInfo{}
	}
	for _, k := range StarterKeys {
		cf, err := StarterCatalog(k)
		if err != nil {
			return nil, err
		}
		imported := slices.ContainsFunc(fs, func(f *FrameworkInfo) bool { return f.Key == cf.Framework.Key && !f.System })
		out.Starters = append(out.Starters, StarterInfo{Key: k, Name: cf.Framework.Name, Description: cf.Framework.Description,
			Version: cf.Version.Version, Items: len(cf.Items), Imported: imported})
	}
	return out, nil
}

// ItemView è una voce di una versione.
type ItemView struct {
	ID         string `json:"id"`
	Ref        string `json:"ref"`
	Parent     string `json:"parent"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Summary    string `json:"summary"`
	Assessable bool   `json:"assessable"`
	// Metadata: contenuto libero del catalogo, come in CatalogItem.
	Metadata map[string]any `json:"metadata,omitempty"`
}

func loadItems(ctx context.Context, tx pgx.Tx, versionID string) ([]ItemView, error) {
	rows, err := grcsql.New(tx).VersionItems(ctx, versionID)
	if err != nil {
		return nil, err
	}
	out := make([]ItemView, len(rows))
	for i, r := range rows {
		out[i] = ItemView{ID: r.ID, Ref: r.Ref, Parent: r.Parent, Kind: r.Kind, Title: r.Title, Summary: r.Summary, Assessable: r.Assessable}
		if len(r.Metadata) > 2 {
			_ = json.Unmarshal(r.Metadata, &out[i].Metadata)
		}
	}
	return out, nil
}

// FrameworkDetail è un catalogo con le voci della versione corrente o della bozza.
type FrameworkDetail struct {
	*FrameworkInfo
	Shown   *VersionInfo `json:"shown"`
	Items   []ItemView   `json:"items"`
	CanEdit bool         `json:"can_edit"`
}

// Framework restituisce il catalogo con le voci (draft = la bozza, se c'è).
func (s *Service) Framework(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, draft bool) (*FrameworkDetail, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	f, err := s.framework(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	d := &FrameworkDetail{FrameworkInfo: f, Items: []ItemView{}, CanEdit: actor.Has(core.PermAdmin) && !f.System}
	d.Shown = f.Current
	if draft && f.Draft != nil || d.Shown == nil {
		d.Shown = f.Draft
	}
	if d.Shown != nil {
		if d.Items, err = loadItems(ctx, tx, d.Shown.ID); err != nil {
			return nil, err
		}
	}
	return d, nil
}

// ---------------------------------------------------------------------
// Riferimenti "chiave:riferimento"

// SplitRef separa "dora:Art. 9" in chiave e riferimento.
func SplitRef(s string) (fw, ref string, ok bool) {
	fw, ref, ok = strings.Cut(strings.TrimSpace(s), ":")
	fw, ref = strings.TrimSpace(fw), strings.TrimSpace(ref)
	return fw, ref, ok && core.KeyRe.MatchString(fw) && core.RefRe.MatchString(ref)
}

// reqRef è un requisito di una versione pubblicata.
type reqRef struct {
	ID, Framework, FrameworkName, Ref, Title, Kind string
	Assessable                                     bool
}

// ResolveRefs trova i requisiti delle versioni pubblicate per "chiave:riferimento".
func ResolveRefs(ctx context.Context, tx pgx.Tx, refs []string) (map[string]reqRef, error) {
	out := map[string]reqRef{}
	if len(refs) == 0 {
		return out, nil
	}
	keys, rs := make([]string, 0, len(refs)), make([]string, 0, len(refs))
	for _, r := range refs {
		fw, ref, ok := SplitRef(r)
		if !ok {
			return nil, engine.InvalidValue("ref", "riferimento %q non valido: chiave:riferimento (es. dora:Art. 9)", r)
		}
		keys, rs = append(keys, fw), append(rs, ref)
	}
	rows, err := grcsql.New(tx).ResolveRequirementRefs(ctx, grcsql.ResolveRequirementRefsParams{Frameworks: keys, Refs: rs})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		x := reqRef{ID: row.ID, Framework: row.FrameworkKey, FrameworkName: row.FrameworkName, Ref: row.Ref, Title: row.Title, Kind: row.Kind, Assessable: row.Assessable}
		k := x.Framework + ":" + x.Ref
		if _, ok := out[k]; !ok {
			out[k] = x
		}
	}
	return out, nil
}
