package architecture

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/sqlval"
)

// EACapability è una capability nel file di scambio: il genitore e le applicazioni sono indicati per codice o, se manca, per chiave, gli asset per nome.
type EACapability struct {
	Code         string   `json:"code,omitempty"`
	Name         string   `json:"name"`
	Parent       string   `json:"parent,omitempty"`
	Criticality  string   `json:"criticality,omitempty"`
	Description  string   `json:"description,omitempty"`
	Position     int      `json:"position"`
	Applications []string `json:"applications,omitempty"`
	Assets       []string `json:"assets,omitempty"`
}

// EADependency è una dipendenza nel file di scambio, con gli estremi per codice o chiave e gli attributi del tipo.
type EADependency struct {
	Source string         `json:"source"`
	Target string         `json:"target"`
	Type   string         `json:"type"`
	Attrs  map[string]any `json:"attrs,omitempty"`
}

// EATechnology è una tecnologia nel file di scambio, con le date AAAA-MM-GG di fine supporto e fine vita e le applicazioni che la usano.
type EATechnology struct {
	Name         string   `json:"name"`
	Version      string   `json:"version,omitempty"`
	Vendor       string   `json:"vendor,omitempty"`
	Category     string   `json:"category,omitempty"`
	EndOfSupport string   `json:"end_of_support,omitempty"`
	EndOfLife    string   `json:"end_of_life,omitempty"`
	Applications []string `json:"applications,omitempty"`
}

// EATime è la valutazione TIME di un'applicazione nel file di scambio.
type EATime struct {
	Application string `json:"application"`
	Rating      string `json:"time_rating"`
	Note        string `json:"note,omitempty"`
}

// EABundle è il catalogo di architettura nel formato di scambio EAFormat: capability, dipendenze, tecnologie, valutazioni TIME e tipi di relazione.
type EABundle struct {
	Format        string              `json:"format"`
	ExportedAt    string              `json:"exported_at,omitempty"`
	RelationTypes []RelationTypeInput `json:"relation_types,omitempty"`
	Capabilities  []EACapability      `json:"capabilities"`
	Dependencies  []EADependency      `json:"dependencies"`
	Technologies  []EATechnology      `json:"technologies,omitempty"`
	Time          []EATime            `json:"time,omitempty"`
}

// appRef: il codice dell'applicazione se c'è, altrimenti la chiave.
func appRef(code *string, key string) string {
	if code != nil && *code != "" {
		return *code
	}
	return key
}

// ExportCatalog esporta il catalogo nel formato EAFormat, con le sole dipendenze del catalogo (non i vincoli del piano di lavoro);
// serve il permesso di lettura del catalogo.
func (s *Service) ExportCatalog(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*EABundle, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	b := &EABundle{Format: EAFormat, ExportedAt: time.Now().UTC().Format(time.RFC3339), Capabilities: []EACapability{}, Dependencies: []EADependency{}}
	caps, err := capabilities(ctx, tx, "")
	if err != nil {
		return nil, err
	}
	refOf := map[string]string{}
	for _, c := range caps {
		refOf[c.ID] = appRef(c.Code, c.Name)
	}
	for _, c := range caps {
		ec := EACapability{Code: sqlval.Deref(c.Code), Name: c.Name, Criticality: sqlval.Deref(c.Criticality), Description: c.Description, Position: c.Position}
		if c.ParentID != nil {
			ec.Parent = refOf[*c.ParentID]
		}
		for _, a := range c.Apps {
			ec.Applications = append(ec.Applications, appRef(a.Code, a.Key))
		}
		for _, a := range c.Assets {
			ec.Assets = append(ec.Assets, a.Name)
		}
		b.Capabilities = append(b.Capabilities, ec)
	}
	// La pagina Dipendenze mostra anche i vincoli del lavoro, in una sezione
	// separata. Il file di scambio contiene solo le dipendenze del catalogo.
	// Filtra prima del limite, altrimenti i vincoli del piano occupano righe utili.
	st, err := settings(ctx, tx)
	if err != nil {
		return nil, err
	}
	depRows, err := archsql.New(tx).ExportDependencies(ctx, archsql.ExportDependenciesParams{Category: catDependency, NodeTypes: st.NodeTypes})
	if err != nil {
		return nil, err
	}
	rels, err := relationsFromRows(depRows)
	if err != nil {
		return nil, err
	}
	for _, r := range rels {
		d := EADependency{Source: appRef(r.SourceCode, r.SourceKey), Target: appRef(r.TargetCode, r.TargetKey), Type: r.Type}
		if len(r.Attrs) > 0 {
			d.Attrs = r.Attrs
		}
		b.Dependencies = append(b.Dependencies, d)
	}
	types, err := s.RelationTypes(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for _, t := range types {
		if t.System {
			continue
		}
		t := t
		b.RelationTypes = append(b.RelationTypes, RelationTypeInput{Key: t.Key, OutwardName: &t.OutwardName, InwardName: &t.InwardName,
			Category: &t.Category, ImpactDirection: &t.ImpactDirection, SourceTypes: &t.SourceTypes, TargetTypes: &t.TargetTypes, Schema: t.Schema})
	}
	q := archsql.New(tx)
	techs, err := q.ExportTechnologies(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range techs {
		b.Technologies = append(b.Technologies, EATechnology(t))
	}
	ratings, err := q.ExportTimeRatings(ctx)
	for _, r := range ratings {
		b.Time = append(b.Time, EATime{Application: r.Application, Rating: r.TimeRating, Note: r.TimeNote})
	}
	return b, err
}

// ExportCSV restituisce capability o dipendenze nel formato dell'import.
func (s *Service) ExportCSV(ctx context.Context, tx pgx.Tx, actor engine.Actor, what string) ([]byte, error) {
	b, err := s.ExportCatalog(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString(bom)
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	switch what {
	case "capabilities":
		_ = w.Write([]string{"codice", "nome", "padre", "criticita", "descrizione", "applicazioni", "asset"})
		for _, c := range b.Capabilities {
			crit := c.Criticality
			if n, ok := critNames[crit]; ok {
				crit = n
			}
			_ = w.Write([]string{c.Code, c.Name, c.Parent, crit, c.Description, strings.Join(c.Applications, "|"), strings.Join(c.Assets, "|")})
		}
	case "dependencies":
		_ = w.Write([]string{"origine", "destinazione", "tipo", "protocollo", "criticita", "dati", "classificazione"})
		for _, d := range b.Dependencies {
			str := func(k string) string {
				if v, ok := d.Attrs[k]; ok {
					if k == "criticality" {
						if n, ok := critNames[v.(string)]; ok {
							return n
						}
					}
					if sv, ok := v.(string); ok {
						return sv
					}
					j, _ := json.Marshal(v)
					return string(j)
				}
				return ""
			}
			_ = w.Write([]string{d.Source, d.Target, d.Type, str("protocol"), str("criticality"), str("data"), str("classification")})
		}
	default:
		return nil, engine.Required("what", "indica capabilities o dependencies")
	}
	w.Flush()
	return buf.Bytes(), nil
}

// importBundle importa un catalogo JSON: tipi di relazione, capability, dipendenze,
// tecnologie e valutazioni TIME, in quest'ordine.
func (s *Service) importBundle(ctx context.Context, tx pgx.Tx, actor engine.Actor, b *EABundle, rep *EAImportReport) error {
	if b.Format != EAFormat {
		return engine.InvalidValue("format", "formato %q non riconosciuto (atteso %s)", b.Format, EAFormat)
	}
	if n := len(b.Capabilities) + len(b.Dependencies) + len(b.Technologies) + len(b.Time); n > maxImportRows*4 {
		return engine.InvalidCode("validation.architecture.catalog_too_big", "json", "catalogo troppo grande")
	}
	if err := s.importBundleRelationTypes(ctx, tx, actor, b, rep); err != nil {
		return err
	}
	// Le capability passano dallo stesso percorso del CSV.
	rows := &csvRows{cols: map[string]int{"code": 0, "name": 1, "parent": 2, "criticality": 3, "description": 4, "apps": 5, "assets": 6, "position": 7}}
	for i, c := range b.Capabilities {
		rows.recs = append(rows.recs, []string{c.Code, c.Name, c.Parent, c.Criticality, c.Description,
			strings.Join(c.Applications, "|"), strings.Join(c.Assets, "|"), itoaPos(c.Position)})
		rows.line = append(rows.line, i+1)
	}
	if err := s.importCapabilities(ctx, tx, actor, rows, rep); err != nil {
		return err
	}
	for i, d := range b.Dependencies {
		if err := s.importDependency(ctx, tx, actor, i+1, d.Source, d.Target, d.Type, d.Attrs, rep); err != nil {
			return err
		}
	}
	if err := s.importBundleTechnologies(ctx, tx, actor, b, rep); err != nil {
		return err
	}
	return s.importBundleTime(ctx, tx, actor, b, rep)
}

// importBundleRelationTypes importa i tipi di relazione del catalogo, uno per savepoint.
func (s *Service) importBundleRelationTypes(ctx context.Context, tx pgx.Tx, actor engine.Actor, b *EABundle, rep *EAImportReport) error {
	for i, t := range b.RelationTypes {
		outcome, msg, err := inSavepoint(ctx, tx, func(tx pgx.Tx) (string, error) {
			if existing, err := relationType(ctx, tx, t.Key); err != nil {
				return "", err
			} else if existing != nil {
				t.Key = existing.Key
				if _, err := s.UpdateRelationType(ctx, tx, actor, existing.Key, t); err != nil {
					return "", err
				}
				return "updated", nil
			}
			if _, err := s.CreateRelationType(ctx, tx, actor, t); err != nil {
				return "", err
			}
			return "created", nil
		})
		if err != nil {
			return err
		}
		rep.add(EAImportRow{Kind: "relation_type", Line: i + 1, Name: t.Key, Outcome: outcome, Message: msg})
	}
	return nil
}

// importBundleTechnologies importa le tecnologie del catalogo, una per savepoint.
func (s *Service) importBundleTechnologies(ctx context.Context, tx pgx.Tx, actor engine.Actor, b *EABundle, rep *EAImportReport) error {
	for i, t := range b.Technologies {
		outcome, msg, err := inSavepoint(ctx, tx, func(tx pgx.Tx) (string, error) {
			return s.saveBundleTechnology(ctx, tx, actor, t)
		})
		if err != nil {
			return err
		}
		rep.add(EAImportRow{Kind: "technology", Line: i + 1, Name: strings.TrimSpace(t.Name + " " + t.Version), Outcome: outcome, Message: msg})
	}
	return nil
}

// saveBundleTechnology crea o aggiorna una tecnologia e la collega alle sue applicazioni.
func (s *Service) saveBundleTechnology(ctx context.Context, tx pgx.Tx, actor engine.Actor, t EATechnology) (string, error) {
	id, err := archsql.New(tx).TechnologyByNameVersion(ctx, archsql.TechnologyByNameVersionParams{Name: t.Name, Version: t.Version})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	outcome := "updated"
	if id == "" {
		outcome = "created"
	}
	tech, err := s.SaveTechnology(ctx, tx, actor, id, TechnologyInput{Name: &t.Name, Version: &t.Version, Vendor: &t.Vendor, Category: &t.Category,
		EndOfSupport: &t.EndOfSupport, EndOfLife: &t.EndOfLife})
	if err != nil {
		return "", err
	}
	for _, a := range t.Applications {
		n, err := resolveNode(ctx, tx, a, []string{AppType})
		if err != nil {
			return "", err
		}
		if n == nil {
			return "", engine.NotFound("applications", "application", "applicazione %q inesistente", a)
		}
		if err := archsql.New(tx).LinkApplicationTechnology(ctx, archsql.LinkApplicationTechnologyParams{ApplicationID: n.ID, TechnologyID: tech.ID}); err != nil {
			return "", err
		}
	}
	return outcome, nil
}

// importBundleTime importa le valutazioni TIME del catalogo, una per savepoint.
func (s *Service) importBundleTime(ctx context.Context, tx pgx.Tx, actor engine.Actor, b *EABundle, rep *EAImportReport) error {
	for i, t := range b.Time {
		outcome, msg, err := inSavepoint(ctx, tx, func(tx pgx.Tx) (string, error) {
			return "updated", s.SetTime(ctx, tx, actor, t.Application, TimeInput{Rating: t.Rating, Note: t.Note})
		})
		if err != nil {
			return err
		}
		rep.add(EAImportRow{Kind: "time", Line: i + 1, Name: t.Application, Outcome: outcome, Message: msg})
	}
	return nil
}

func itoaPos(n int) string {
	if n <= 0 {
		return ""
	}
	var d []byte
	for n > 0 {
		d = append([]byte{byte('0' + n%10)}, d...)
		n /= 10
	}
	return string(d)
}
