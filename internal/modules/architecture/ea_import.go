package architecture

// Import ed export del catalogo esteso: capability e
// dipendenze in CSV (sul modello dell'import delle applicazioni: prova senza salvare,
// savepoint per riga) e l'intero catalogo in JSON (formato regia.ea/v1).
//
// CSV delle capability:  codice; nome; padre; criticita; descrizione; applicazioni; asset
//   "padre" è il codice o il nome della capability che la contiene; "applicazioni" e
//   "asset" sono codici o nomi separati da "|". La capability si trova per codice, se
//   c'è, altrimenti per nome.
// CSV delle dipendenze: origine; destinazione; tipo; protocollo; criticita; dati; classificazione
//   origine e destinazione sono chiavi, codici o nomi; tipo è la chiave o il nome diretto
//   ("chiama le API di"). Una dipendenza già presente si aggiorna negli attributi.

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
)

// EAFormat è l'identificativo di versione del file di scambio del catalogo.
const EAFormat = "regia.ea/v1"

var capHeaders = map[string]string{
	"codice": "code", "code": "code",
	"nome": "name", "name": "name", "capability": "name",
	"padre": "parent", "parent": "parent", "genitore": "parent",
	"criticita": "criticality", "criticità": "criticality", "criticality": "criticality", "importanza": "criticality",
	"descrizione": "description", "description": "description",
	"applicazioni": "apps", "applications": "apps", "supportata_da": "apps",
	"asset": "assets", "assets": "assets", "asset_logici": "assets",
	"posizione": "position", "position": "position",
}

var depHeaders = map[string]string{
	"origine": "source", "source": "source", "da": "source", "from": "source",
	"destinazione": "target", "target": "target", "a": "target", "to": "target",
	"tipo": "type", "type": "type", "relazione": "type",
	"protocollo": "protocol", "protocol": "protocol",
	"criticita": "criticality", "criticità": "criticality", "criticality": "criticality",
	"dati": "data", "data": "data", "dati_scambiati": "data",
	"classificazione": "classification", "classification": "classification", "classificazione_dati": "classification",
}

type csvRows struct {
	cols map[string]int
	recs [][]string
	line []int
}

func readCSV(data string, aliases map[string]string, required ...string) (*csvRows, error) {
	data = strings.TrimPrefix(data, bom)
	first, _, _ := strings.Cut(data, "\n")
	r := csv.NewReader(strings.NewReader(data))
	if strings.Count(first, ";") >= strings.Count(first, ",") {
		r.Comma = ';'
	}
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	header, err := r.Read()
	if err != nil {
		return nil, engine.InvalidParams("validation.architecture.csv_unreadable", "csv", map[string]any{"detail": err}, "file vuoto o non leggibile: %v", err)
	}
	out := &csvRows{cols: map[string]int{}}
	for i, h := range header {
		key, ok := aliases[strings.ToLower(strings.TrimSpace(h))]
		if !ok {
			return nil, engine.InvalidValue("csv", "colonna %q non riconosciuta", h)
		}
		out.cols[key] = i
	}
	for _, k := range required {
		if _, ok := out.cols[k]; !ok {
			return nil, engine.Required("csv", "manca la colonna %q", k)
		}
	}
	line := 1
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		line++
		if err != nil {
			return nil, engine.InvalidParams("validation.architecture.csv_row", "csv", map[string]any{"row": line, "detail": err}, "riga %d: %v", line, err)
		}
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue
		}
		if len(out.recs) >= maxImportRows {
			return nil, engine.InvalidParams("validation.architecture.import_too_many_rows", "csv", map[string]any{"max": maxImportRows}, "troppe righe (massimo %d per import)", maxImportRows)
		}
		out.recs = append(out.recs, rec)
		out.line = append(out.line, line)
	}
	return out, nil
}

func (c *csvRows) getter(i int) func(string) string {
	rec := c.recs[i]
	return func(k string) string {
		if j, ok := c.cols[k]; ok && j < len(rec) {
			return strings.TrimSpace(rec[j])
		}
		return ""
	}
}

// EAImportRow è l'esito di una riga di importazione: Kind dice che cosa era e Line la riga del CSV; Outcome è created, updated o error.
type EAImportRow struct {
	Kind    string `json:"kind"` // capability | dependency | technology | relation_type
	Line    int    `json:"line"`
	Name    string `json:"name"`
	Outcome string `json:"outcome"` // created | updated | error
	Message string `json:"message,omitempty"`
}

// EAImportReport è l'esito di un'importazione del catalogo, con i totali e una riga per voce; in prova (DryRun) non si salva nulla.
type EAImportReport struct {
	DryRun  bool          `json:"dry_run"`
	Created int           `json:"created"`
	Updated int           `json:"updated"`
	Errors  int           `json:"errors"`
	Rows    []EAImportRow `json:"rows"`
}

func (rep *EAImportReport) add(row EAImportRow) {
	switch row.Outcome {
	case "created":
		rep.Created++
	case "updated":
		rep.Updated++
	default:
		rep.Errors++
	}
	rep.Rows = append(rep.Rows, row)
}

// inSavepoint esegue fn in un savepoint: un errore di validazione annulla solo la riga.
func inSavepoint(ctx context.Context, tx pgx.Tx, fn func(pgx.Tx) (string, error)) (string, string, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	outcome, err := fn(sp)
	if err != nil {
		_ = sp.Rollback(ctx)
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			return "error", ve.Error(), nil
		}
		if errors.Is(err, engine.ErrNotFound) {
			return "error", "elemento non trovato", nil
		}
		return "", "", err
	}
	return outcome, "", sp.Commit(ctx)
}

// EAImportInput è il contenuto da importare: un CSV (Kind capabilities o dependencies) oppure un catalogo JSON.
type EAImportInput struct {
	Kind string    `json:"kind"` // capabilities | dependencies (per il CSV)
	CSV  string    `json:"csv"`
	JSON *EABundle `json:"json"`
}

// ImportCatalog importa capability o dipendenze da CSV, oppure un catalogo JSON. Con
// dryRun restituisce l'esito e ErrDryRun, che fa annullare la transazione.
func (s *Service) ImportCatalog(ctx context.Context, tx pgx.Tx, actor engine.Actor, in EAImportInput, dryRun bool) (*EAImportReport, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	rep := &EAImportReport{DryRun: dryRun, Rows: []EAImportRow{}}
	var err error
	switch {
	case in.JSON != nil:
		err = s.importBundle(ctx, tx, actor, in.JSON, rep)
	case in.Kind == "capabilities":
		var rows *csvRows
		if rows, err = readCSV(in.CSV, capHeaders, "name"); err == nil {
			err = s.importCapabilities(ctx, tx, actor, rows, rep)
		}
	case in.Kind == "dependencies":
		var rows *csvRows
		if rows, err = readCSV(in.CSV, depHeaders, "source", "target", "type"); err == nil {
			err = s.importDependencies(ctx, tx, actor, rows, rep)
		}
	default:
		return nil, engine.Required("kind", "indica cosa importare (capabilities, dependencies) oppure un catalogo JSON")
	}
	if err != nil {
		return nil, err
	}
	if err := s.auditEA(ctx, tx, actor, "architecture.import", "catalog", "", struct {
		importAudit
		Kind string `json:"kind"`
	}{importAudit{Created: rep.Created, Updated: rep.Updated, Errors: rep.Errors, DryRun: dryRun}, in.Kind}); err != nil {
		return nil, err
	}
	if dryRun {
		return rep, ErrDryRun
	}
	return rep, nil
}

type capRow struct {
	line int
	get  func(string) string
}

func (s *Service) importCapabilities(ctx context.Context, tx pgx.Tx, actor engine.Actor, rows *csvRows, rep *EAImportReport) error {
	pending := make([]capRow, len(rows.recs))
	for i := range rows.recs {
		pending[i] = capRow{rows.line[i], rows.getter(i)}
	}
	// Un padre può comparire più avanti nel file: le righe il cui padre non esiste ancora
	// aspettano il giro successivo, finché qualcosa avanza.
	names := map[string]bool{}
	for _, r := range pending {
		names[strings.ToLower(r.get("name"))], names[strings.ToLower(r.get("code"))] = true, true
	}
	for len(pending) > 0 {
		var wait []capRow
		for _, r := range pending {
			if p := r.get("parent"); p != "" && names[strings.ToLower(p)] {
				id, err := capabilityByCodeOrName(ctx, tx, p)
				if err != nil {
					return err
				}
				if id == "" {
					wait = append(wait, r)
					continue
				}
			}
			if err := s.importCapRow(ctx, tx, actor, r, rep); err != nil {
				return err
			}
		}
		if len(wait) == len(pending) {
			for _, r := range wait {
				rep.add(EAImportRow{Kind: "capability", Line: r.line, Name: r.get("name"), Outcome: "error",
					Message: "padre: la capability «" + r.get("parent") + "» non è stata importata (padre mancante o ciclo)"})
			}
			break
		}
		pending = wait
	}
	return nil
}

// importCapRow importa una riga di capability in un savepoint e ne riporta l'esito.
func (s *Service) importCapRow(ctx context.Context, tx pgx.Tx, actor engine.Actor, r capRow, rep *EAImportReport) error {
	outcome, msg, err := inSavepoint(ctx, tx, func(tx pgx.Tx) (string, error) {
		return s.saveCapRow(ctx, tx, actor, r)
	})
	if err != nil {
		return err
	}
	rep.add(EAImportRow{Kind: "capability", Line: r.line, Name: r.get("name"), Outcome: outcome, Message: msg})
	return nil
}

// capRowInput legge la riga in un CapabilityInput, risolvendo il padre e la posizione.
func capRowInput(ctx context.Context, tx pgx.Tx, r capRow) (CapabilityInput, error) {
	get := r.get
	name := get("name")
	if name == "" {
		return CapabilityInput{}, engine.Required("nome", "manca il nome")
	}
	in := CapabilityInput{Name: &name}
	set := func(k string, dst **string) {
		if v := get(k); v != "" {
			*dst = &v
		}
	}
	set("description", &in.Description)
	set("code", &in.Code)
	set("criticality", &in.Criticality)
	parent := ""
	if p := get("parent"); p != "" {
		id, err := capabilityByCodeOrName(ctx, tx, p)
		if err != nil {
			return in, err
		}
		if id == "" {
			return in, engine.NotFound("padre", "", "capability %q inesistente", p)
		}
		parent = id
	}
	in.ParentID = &parent
	if v := get("position"); v != "" {
		n, err := atoiField("posizione", v)
		if err != nil {
			return in, err
		}
		in.Position = &n
	}
	return in, nil
}

// saveCapRow crea o aggiorna la capability della riga e ne collega applicazioni e asset.
func (s *Service) saveCapRow(ctx context.Context, tx pgx.Tx, actor engine.Actor, r capRow) (string, error) {
	get := r.get
	in, err := capRowInput(ctx, tx, r)
	if err != nil {
		return "", err
	}
	name := get("name")
	ref := get("code")
	if ref == "" {
		ref = name
	}
	existing, err := resolveNode(ctx, tx, ref, []string{CapabilityType})
	if err != nil {
		return "", err
	}
	outcome := "updated"
	var id string
	if existing == nil {
		outcome = "created"
		if id, err = s.createCapability(ctx, tx, actor, in); err != nil {
			return "", err
		}
	} else {
		id = existing.ID
		if _, err := s.UpdateCapability(ctx, tx, actor, id, in); err != nil {
			return "", err
		}
	}
	if err := s.linkCapRowTargets(ctx, tx, actor, id, get); err != nil {
		return "", err
	}
	return outcome, nil
}

// linkCapRowTargets collega la capability alle applicazioni e agli asset elencati nella riga.
func (s *Service) linkCapRowTargets(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, get func(string) string) error {
	for _, list := range [][2]string{{"apps", AppType}, {"assets", AssetType}} {
		for _, ref := range strings.Split(get(list[0]), "|") {
			ref = strings.TrimSpace(ref)
			if ref == "" {
				continue
			}
			n, err := resolveNode(ctx, tx, ref, []string{list[1]})
			if err != nil {
				return err
			}
			if n == nil {
				what := "applicazione"
				if list[1] == AssetType {
					what = "asset logico"
				}
				return engine.NotFound(list[0], "", "%s %q inesistente", what, ref)
			}
			if err := s.LinkCapability(ctx, tx, actor, id, n.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func atoiField(field, v string) (int, error) {
	n := 0
	for _, c := range v {
		if c < '0' || c > '9' || n > 1e8 {
			return 0, engine.InvalidParams("validation.architecture.integer_invalid", field, map[string]any{"value": v}, "%q non è un numero intero", v)
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}

func (s *Service) importDependencies(ctx context.Context, tx pgx.Tx, actor engine.Actor, rows *csvRows, rep *EAImportReport) error {
	for i := range rows.recs {
		get := rows.getter(i)
		attrs := map[string]any{}
		for _, k := range []string{"protocol", "criticality", "data", "classification"} {
			if v := get(k); v != "" {
				attrs[k] = v
			}
		}
		if err := s.importDependency(ctx, tx, actor, rows.line[i], get("source"), get("target"), get("type"), attrs, rep); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) importDependency(ctx context.Context, tx pgx.Tx, actor engine.Actor, line int, source, target, typ string, attrs map[string]any, rep *EAImportReport) error {
	outcome, msg, err := inSavepoint(ctx, tx, func(tx pgx.Tx) (string, error) {
		rt, err := relationType(ctx, tx, typ, catDependency)
		if err != nil {
			return "", err
		}
		if rt == nil {
			return "", engine.NotFound("tipo", "type", "tipo di relazione %q inesistente", typ)
		}
		src, err := resolveNode(ctx, tx, source, nil)
		if err != nil {
			return "", err
		}
		tgt, err := resolveNode(ctx, tx, target, nil)
		if err != nil {
			return "", err
		}
		if src != nil && tgt != nil {
			id, err := archsql.New(tx).RelationBetween(ctx, archsql.RelationBetweenParams{TypeID: rt.ID, SourceID: src.ID, TargetID: tgt.ID})
			if err == nil {
				if _, err := s.UpdateRelation(ctx, tx, actor, id, attrs); err != nil {
					return "", err
				}
				return "updated", nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return "", err
			}
		}
		if _, err := s.createRelation(ctx, tx, actor, RelationInput{Type: rt.Key, Source: source, Target: target, Attrs: attrs}, false); err != nil {
			return "", err
		}
		return "created", nil
	})
	if err != nil {
		return err
	}
	rep.add(EAImportRow{Kind: "dependency", Line: line, Name: source + " → " + target, Outcome: outcome, Message: msg})
	return nil
}

// ---------------------------------------------------------------------------
// Export
