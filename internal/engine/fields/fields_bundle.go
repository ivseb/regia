package fields

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/fieldsql"
	"regia/internal/platform/db"
	"regia/internal/platform/strictjson"
)

// Export e import della configurazione dei campi in JSON, sul modello dei pacchetti dei
// processi: i riferimenti sono per chiave e per nome (tipi, opzioni, gruppi), mai per id,
// così il file passa da un tenant all'altro (collaudo → produzione).

// FieldsBundle è il file di export e import.
type FieldsBundle struct {
	Format     string        `json:"format"`
	ExportedAt string        `json:"exported_at,omitempty"`
	Fields     []BundleField `json:"fields"`
}

// BundleField è un campo nel file, con opzioni e associazioni.
type BundleField struct {
	Key      string        `json:"key"`
	Name     string        `json:"name"`
	DataType string        `json:"data_type"`
	Multi    bool          `json:"multi,omitempty"`
	Help     string        `json:"help,omitempty"`
	Default  any           `json:"default,omitempty"` // opzioni per nome, gruppi per nome, elementi per chiave
	Settings FieldSettings `json:"settings"`
	Aliases  []string      `json:"aliases,omitempty"`
	Archived bool          `json:"archived,omitempty"`
	// OptionSet: nome dell'insieme di valori; campi con lo stesso nome lo condividono.
	OptionSet string         `json:"option_set,omitempty"`
	Options   []BundleOption `json:"options,omitempty"`
	Types     []FieldAssoc   `json:"types,omitempty"`
}

// BundleOption è un'opzione nel file.
type BundleOption struct {
	Name     string            `json:"name"`
	Color    string            `json:"color,omitempty"`
	Archived bool              `json:"archived,omitempty"`
	Labels   map[string]string `json:"labels,omitempty"`
}

// ImportReport è l'esito di un import (anche di prova).
type ImportReport struct {
	Created      []string `json:"created"`
	Updated      []string `json:"updated"`
	Associations int      `json:"associations"`
	Warnings     []string `json:"warnings"`
}

// ExportFields restituisce la configurazione dei campi del tenant.
func (s *Service) ExportFields(ctx context.Context, tx pgx.Tx, actor core.Actor) (*FieldsBundle, error) {
	list, err := s.ListFields(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	b := &FieldsBundle{Format: FieldsBundleFormat, ExportedAt: time.Now().UTC().Format(time.RFC3339), Fields: []BundleField{}}
	for _, c := range list {
		bf := BundleField{Key: c.Key, Name: c.Name, DataType: c.DataType, Multi: c.Multi, Help: c.Help, Settings: c.Settings,
			Aliases: c.Aliases, Archived: c.Archived, OptionSet: c.OptionSet}
		bf.Settings.Formula = formulaToNames(c.Settings.Formula, list)
		for _, o := range c.Options {
			bf.Options = append(bf.Options, BundleOption{Name: o.Name, Color: o.Color, Archived: o.Archived, Labels: o.Labels})
		}
		for _, a := range c.Types {
			a.TypeName, a.Problem = "", ""
			bf.Types = append(bf.Types, a)
		}
		// Il default in forma portabile: le opzioni per nome; persone, gruppi ed elementi
		// non si esportano (gli id non valgono in un altro tenant).
		switch {
		case c.Default == nil:
		case choiceType(c.DataType):
			names := []any{}
			for _, id := range StringsOf(c.Default) {
				for _, o := range c.Options {
					if o.ID == id {
						names = append(names, o.Name)
					}
				}
			}
			if c.Multi {
				bf.Default = names
			} else if len(names) > 0 {
				bf.Default = names[0]
			}
		case c.DataType == "member" || c.DataType == "group" || c.DataType == "element":
		default:
			bf.Default = c.Default
		}
		b.Fields = append(b.Fields, bf)
	}
	return b, nil
}

// ParseFieldsBundle legge il file JSON, rifiutando i campi sconosciuti.
func ParseFieldsBundle(raw []byte) (*FieldsBundle, error) {
	var head struct {
		Format string `json:"format"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, core.InvalidValue("bundle", "JSON non valido: %v", err)
	}
	if head.Format != FieldsBundleFormat {
		return nil, core.InvalidValue("format", "formato %q non riconosciuto (atteso %s)", head.Format, FieldsBundleFormat)
	}
	b := &FieldsBundle{}
	if err := strictjson.Unmarshal(raw, b); err != nil {
		return nil, core.InvalidValue("bundle", "JSON non valido: %v", err)
	}
	if len(b.Fields) > 2000 {
		return nil, core.Invalid("fields", "al massimo 2000 campi per file")
	}
	return b, nil
}

// ImportFields porta la configurazione nel tenant: crea i campi mancanti, aggiorna quelli
// esistenti (stessa chiave e stesso tipo di dato), aggiunge le opzioni mancanti per nome e
// applica le associazioni ai tipi esistenti. Non elimina niente.
func (s *Service) ImportFields(ctx context.Context, tx pgx.Tx, actor core.Actor, b *FieldsBundle) (*ImportReport, error) {
	if err := requireFieldsAdmin(actor); err != nil {
		return nil, err
	}
	rep := &ImportReport{Created: []string{}, Updated: []string{}, Warnings: []string{}}
	sets := map[string]string{} // nome dell'insieme → id, per condividerlo tra i campi del file
	for _, bf := range b.Fields {
		if err := s.importField(ctx, tx, actor, bf, sets, rep); err != nil {
			return nil, err
		}
	}
	if err := auditField(ctx, tx, actor, "fields.import", "", ImportAudit{Created: rep.Created, Updated: rep.Updated,
		Associations: rep.Associations}); err != nil {
		return nil, err
	}
	return rep, nil
}

// importField crea o aggiorna un campo del file e ne importa le associazioni ai tipi.
func (s *Service) importField(ctx context.Context, tx pgx.Tx, actor core.Actor, bf BundleField, sets map[string]string, rep *ImportReport) error {
	path := func(msg string) string { return "campo " + bf.Key + ": " + msg }
	var defRaw json.RawMessage
	if bf.Default != nil {
		defRaw, _ = json.Marshal(bf.Default)
	}
	settings := bf.Settings
	if settings.Formula != nil {
		f, err := formulaToIDs(ctx, tx, settings.Formula)
		if err != nil {
			return prefixed(err, path)
		}
		settings.Formula = f
	}
	aliases := bf.Aliases
	if aliases == nil {
		aliases = []string{}
	}
	existing, err := loadFieldRow(ctx, tx, bf.Key, false)
	switch {
	case errors.Is(err, core.ErrNotFound):
		if err := s.importCreate(ctx, tx, actor, bf, settings, aliases, defRaw, sets, rep, path); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if err := s.importUpdate(ctx, tx, actor, bf, existing, settings, aliases, defRaw, sets, rep, path); err != nil {
			return err
		}
	}
	return s.importAssociations(ctx, tx, actor, bf, rep, path)
}

// importCreate crea un campo che nel tenant non esiste, condividendo gli insiemi di opzioni del file.
func (s *Service) importCreate(ctx context.Context, tx pgx.Tx, actor core.Actor, bf BundleField, settings FieldSettings, aliases []string,
	defRaw json.RawMessage, sets map[string]string, rep *ImportReport, path func(string) string) error {
	name, help, multi := bf.Name, bf.Help, bf.Multi
	in := FieldInput{Key: &bf.Key, Name: &name, DataType: bf.DataType, Multi: &multi, Help: &help,
		Settings: &settings, Aliases: &aliases}
	if choiceType(bf.DataType) {
		if id, ok := sets[strings.ToLower(bf.OptionSet)]; ok && bf.OptionSet != "" {
			in.OptionSetID = &id
		} else {
			for _, o := range bf.Options {
				in.Options = append(in.Options, OptionInput{Name: o.Name, Color: o.Color, Archived: o.Archived, Labels: o.Labels})
			}
		}
	}
	c, err := s.CreateField(ctx, tx, actor, in)
	if err != nil {
		return prefixed(err, path)
	}
	if c.OptionSetID != nil && bf.OptionSet != "" {
		sets[strings.ToLower(bf.OptionSet)] = *c.OptionSetID
	}
	if len(defRaw) > 0 || bf.Archived {
		up := FieldInput{Default: defRaw}
		if bf.Archived {
			up.Archived = &bf.Archived
		}
		if _, err := s.UpdateField(ctx, tx, actor, c.ID, up); err != nil {
			return prefixed(err, path)
		}
	}
	rep.Created = append(rep.Created, bf.Key)
	return nil
}

// importUpdate aggiorna un campo già presente, senza cambiarne il tipo, e unisce le opzioni.
func (s *Service) importUpdate(ctx context.Context, tx pgx.Tx, actor core.Actor, bf BundleField, existing *fieldRow, settings FieldSettings, aliases []string,
	defRaw json.RawMessage, sets map[string]string, rep *ImportReport, path func(string) string) error {
	if existing.dataType != bf.DataType {
		return core.Invalid("fields", "%s", path("nel tenant è di tipo "+existing.dataType+", nel file "+bf.DataType+": non si converte"))
	}
	name, help := bf.Name, bf.Help
	up := FieldInput{Name: &name, Help: &help, Settings: &settings, Aliases: &aliases, Default: defRaw, Archived: &bf.Archived}
	if bf.Multi != existing.multi {
		up.Multi = &bf.Multi
	}
	if _, err := s.UpdateField(ctx, tx, actor, existing.id, up); err != nil {
		return prefixed(err, path)
	}
	if existing.optionSetID != nil {
		if err := mergeOptions(ctx, tx, *existing.optionSetID, bf.Options); err != nil {
			return prefixed(err, path)
		}
		if bf.OptionSet != "" {
			sets[strings.ToLower(bf.OptionSet)] = *existing.optionSetID
		}
	}
	rep.Updated = append(rep.Updated, bf.Key)
	return nil
}

// importAssociations associa il campo ai tipi del file, saltando con un avviso quelli mancanti.
func (s *Service) importAssociations(ctx context.Context, tx pgx.Tx, actor core.Actor, bf BundleField, rep *ImportReport, path func(string) string) error {
	for _, a := range bf.Types {
		exists, err := fieldsql.New(tx).ElementTypeKeyExists(ctx, a.Type)
		if err != nil {
			return err
		}
		if !exists {
			rep.Warnings = append(rep.Warnings, path("tipo «"+a.Type+"» inesistente in questo tenant: associazione saltata"))
			continue
		}
		ord, until := a.Ordinal, a.EditableUntil
		if bf.Archived {
			rep.Warnings = append(rep.Warnings, path("archiviato: associazione a «"+a.Type+"» saltata"))
			continue
		}
		if _, err := s.AssociateField(ctx, tx, actor, bf.Key, a.Type, AssocInput{Required: a.Required, RequiredFrom: a.RequiredFrom,
			EditableUntil: &until, VisibleWhen: a.VisibleWhen, Section: a.Section, Ordinal: &ord}); err != nil {
			return prefixed(err, path)
		}
		if err := s.importCorrection(ctx, tx, actor, bf.Key, a, rep, path); err != nil {
			return prefixed(err, path)
		}
		rep.Associations++
	}
	return nil
}

// importCorrection porta la scelta su come si corregge il campo bloccato. I ruoli che qui non esistono si
// saltano con un avviso; se non ne resta nessuno, il campo si cambia tornando indietro di fase.
func (s *Service) importCorrection(ctx context.Context, tx pgx.Tx, actor core.Actor, key string, a FieldAssoc, rep *ImportReport, path func(string) string) error {
	if len(a.CorrectBy) == 0 {
		return nil
	}
	known, err := fieldsql.New(tx).ElementRoleNames(ctx, a.CorrectBy)
	if err != nil {
		return err
	}
	roles := make([]string, len(known))
	for i, r := range known {
		roles[i] = r.Key
	}
	if len(roles) < len(a.CorrectBy) {
		rep.Warnings = append(rep.Warnings, path("alcuni ruoli che possono correggerlo in «"+a.Type+"» non esistono qui: saltati"))
	}
	if len(roles) == 0 {
		return nil
	}
	return s.SetCorrection(ctx, tx, actor, a.Type, key, roles)
}

// mergeOptions aggiunge le opzioni mancanti (per nome) e aggiorna colore, ordine e
// archiviazione di quelle esistenti; le opzioni del tenant assenti dal file restano.
func mergeOptions(ctx context.Context, tx pgx.Tx, setID string, in []BundleOption) error {
	q := fieldsql.New(tx)
	for i, o := range in {
		name := strings.Join(strings.Fields(o.Name), " ")
		if name == "" {
			return core.Invalid("options", "opzione senza nome")
		}
		if !ValidColor(o.Color) {
			return core.InvalidValue("options", "colore %q non ammesso", o.Color)
		}
		lb, err := core.CleanLabels("options", o.Labels, 100)
		if err != nil {
			return err
		}
		// Le etichette del file si aggiungono a quelle già presenti (quelle del tenant non si perdono).
		n, err := q.MergeOptionByName(ctx, fieldsql.MergeOptionByNameParams{OptionSetID: setID, Name: name, Color: o.Color,
			Ordinal: int32(i), Archived: o.Archived, Labels: core.LabelsJSON(lb)})
		if err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if err := q.InsertOption(ctx, fieldsql.InsertOptionParams{ID: db.NewID(), OptionSetID: setID, Name: name, Color: o.Color,
			Ordinal: int32(i), Archived: o.Archived, Labels: core.LabelsJSON(lb)}); err != nil {
			return err
		}
	}
	return nil
}

// prefixed aggiunge il contesto (il campo del file) a un errore di validazione.
func prefixed(err error, path func(string) string) error {
	var ve *core.ValidationError
	if errors.As(err, &ve) {
		return &core.ValidationError{Field: "fields", Msg: path(ve.Error())}
	}
	return err
}

// formulaToNames porta le celle di una tabella da id a nome delle opzioni (nel file i riferimenti sono per nome).
func formulaToNames(f *Formula, list []FieldConfig) *Formula {
	if f == nil || f.Kind != "matrix" {
		return f
	}
	names := func(key string) map[string]string {
		m := map[string]string{}
		for _, c := range list {
			if c.Key == key {
				for _, o := range c.Options {
					m[o.ID] = o.Name
				}
			}
		}
		return m
	}
	rows, cols := names(f.Rows), names(f.Cols)
	out := *f
	out.Cells = map[string]map[string]string{}
	for r, cs := range f.Cells {
		if rows[r] == "" {
			continue
		}
		out.Cells[rows[r]] = map[string]string{}
		for c, v := range cs {
			if cols[c] != "" {
				out.Cells[rows[r]][cols[c]] = v
			}
		}
	}
	return &out
}

// formulaToIDs è l'inverso, all'import: nomi delle opzioni dei campi riga e colonna, già nel tenant, in id.
func formulaToIDs(ctx context.Context, tx pgx.Tx, f *Formula) (*Formula, error) {
	if f.Kind != "matrix" {
		return f, nil
	}
	ids := func(key string) (map[string]string, error) {
		rows, err := fieldsql.New(tx).OptionIDsByFieldKey(ctx, key)
		if err != nil {
			return nil, err
		}
		m := map[string]string{}
		for _, r := range rows {
			m[r.Name] = r.ID
		}
		return m, nil
	}
	rows, err := ids(f.Rows)
	if err != nil {
		return nil, err
	}
	cols, err := ids(f.Cols)
	if err != nil {
		return nil, err
	}
	out := *f
	out.Cells = map[string]map[string]string{}
	for r, cs := range f.Cells {
		rid := rows[strings.ToLower(r)]
		if rid == "" {
			return nil, core.InvalidCode("validation.fields.formula_cell", "settings.formula.cells", "la tabella cita l'opzione «%s», che non c'è nel campo «%s»", r, f.Rows)
		}
		out.Cells[rid] = map[string]string{}
		for c, v := range cs {
			cid := cols[strings.ToLower(c)]
			if cid == "" {
				return nil, core.InvalidCode("validation.fields.formula_cell", "settings.formula.cells", "la tabella cita l'opzione «%s», che non c'è nel campo «%s»", c, f.Cols)
			}
			out.Cells[rid][cid] = v
		}
	}
	return &out, nil
}
