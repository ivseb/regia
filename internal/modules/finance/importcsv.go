package finance

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Import CSV delle voci di costo (demand.md §10): profili di mappatura salvati, prova senza
// salvare con il report degli errori riga per riga, conferma dello stesso file (sha256) e
// annullamento. Reimportare lo stesso file non duplica: ogni riga ha un riferimento
// (colonna mappata su source_ref, oppure l'impronta dei suoi dati) e le righe già presenti
// sono riconosciute come duplicati.

// Campi di destinazione di una colonna.
var importFields = map[string]string{
	"element":       "elemento (chiave, es. DEM-12)",
	"entry_date":    "data",
	"amount":        "importo",
	"currency":      "valuta",
	"category":      "categoria (codice o nome)",
	"kind":          "tipo (consuntivo/impegnato)",
	"source_ref":    "riferimento (numero del documento)",
	"description":   "descrizione",
	"supplier":      "fornitore",
	"org_unit":      "centro di costo",
	"capitalizable": "capitalizzabile (sì/no)",
}

// Campi di destinazione delle ore (target work_logs): le etichette sono quelle del catalogo
// dell'interfaccia, qui servono i codici.
var hoursFields = map[string]string{
	"element":       "attività o elemento (chiave)",
	"member":        "persona (email)",
	"work_date":     "data",
	"hours":         "ore",
	"minutes":       "minuti",
	"activity_type": "tipo di attività",
	"text":          "testo",
	"capitalizable": "capitalizzabile (sì/no)",
	"source_ref":    "riferimento (numero della riga)",
}

// Target dell'import CSV.
const (
	TargetCosts = "cost_entries"
	TargetHours = "work_logs"
)

func validTarget(t string) bool { return t == TargetCosts || t == TargetHours }

// ImportFields sono i campi a cui si può mappare una colonna dei costi, con l'etichetta.
func ImportFields() map[string]string { return importFields }

// ImportFieldsFor sono i campi del target indicato (costi se vuoto).
func ImportFieldsFor(target string) map[string]string {
	if target == TargetHours {
		return hoursFields
	}
	return importFields
}

// NormTarget legge il target di una richiesta: vuoto = costi.
func NormTarget(t string) (string, error) {
	t = strings.TrimSpace(t)
	if t == "" {
		return TargetCosts, nil
	}
	if !validTarget(t) {
		return "", engine.InvalidCode("validation.finance.import_target", "target", "destinazione dell'import non ammessa (costi od ore)")
	}
	return t, nil
}

// Mapping è la mappatura di un profilo: colonne del file → campi, formati e valori di default.
type Mapping struct {
	Columns    map[string]string `json:"columns"`     // intestazione → campo
	Delimiter  string            `json:"delimiter"`   // "," ";" "\t"; vuoto = automatico
	DateFormat string            `json:"date_format"` // AAAA-MM-GG | GG/MM/AAAA | GG.MM.AAAA | MM/GG/AAAA
	Decimal    string            `json:"decimal"`     // "," (default) o "."
	Defaults   map[string]string `json:"defaults"`    // campo → valore se la colonna manca o è vuota
}

var dateLayouts = map[string]string{"": "2006-01-02", "AAAA-MM-GG": "2006-01-02", "GG/MM/AAAA": "02/01/2006",
	"GG.MM.AAAA": "02.01.2006", "MM/GG/AAAA": "01/02/2006", "GG-MM-AAAA": "02-01-2006"}

func (m *Mapping) validate(target string) error {
	fields := ImportFieldsFor(target)
	if len(m.Columns) == 0 {
		return engine.InvalidCode("validation.finance.mapping_no_columns", "mapping.columns", "mappa almeno una colonna")
	}
	seen := map[string]bool{}
	for col, f := range m.Columns {
		if _, ok := fields[f]; !ok {
			return engine.InvalidValue("mapping.columns", "campo %q sconosciuto per la colonna %q", f, col)
		}
		if seen[f] {
			return engine.InvalidParams("validation.finance.mapping_column_twice", "mapping.columns", map[string]any{"field": f}, "il campo %q è mappato due volte", f)
		}
		seen[f] = true
	}
	for f := range m.Defaults {
		if _, ok := fields[f]; !ok {
			return engine.InvalidValue("mapping.defaults", "campo %q sconosciuto", f)
		}
	}
	if target == TargetHours {
		if err := m.validateHours(seen); err != nil {
			return err
		}
	} else {
		for _, need := range []string{"entry_date", "amount"} {
			if !seen[need] {
				return engine.Required("mapping.columns", "manca la colonna per il campo %q", importFields[need])
			}
		}
		if !seen["element"] && m.Defaults["element"] == "" {
			return engine.Required("mapping.columns", "serve la colonna dell'elemento o un elemento di default")
		}
		if !seen["category"] && m.Defaults["category"] == "" {
			return engine.Required("mapping.columns", "serve la colonna della categoria o una categoria di default")
		}
	}
	if _, ok := dateLayouts[m.DateFormat]; !ok {
		return engine.InvalidValue("mapping.date_format", "formato di data non ammesso")
	}
	if m.Decimal != "" && m.Decimal != "," && m.Decimal != "." {
		return engine.InvalidValue("mapping.decimal", "separatore decimale non ammesso")
	}
	if len([]rune(m.Delimiter)) > 1 {
		return engine.InvalidCode("validation.finance.mapping_delimiter", "mapping.delimiter", "il separatore è un solo carattere")
	}
	return nil
}

// ---------------------------------------------------------------------
// Profili
// ---------------------------------------------------------------------

type Profile struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Target    string    `json:"target"`
	Mapping   Mapping   `json:"mapping"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Profiles elenca i profili del target (costi se vuoto).
func (s *Service) Profiles(ctx context.Context, tx pgx.Tx, target string) ([]Profile, error) {
	target, err := NormTarget(target)
	if err != nil {
		return nil, err
	}
	rows, err := structuresql.New(tx).Profiles(ctx, target)
	if err != nil {
		return []Profile{}, err
	}
	out := make([]Profile, 0, len(rows))
	for _, r := range rows {
		p := Profile{ID: r.ID, Name: r.Name, Target: r.Target, UpdatedAt: r.UpdatedAt}
		if err := json.Unmarshal(r.Mapping, &p.Mapping); err != nil {
			return out, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Service) profile(ctx context.Context, tx pgx.Tx, id string) (*Profile, error) {
	row, err := structuresql.New(tx).GetProfile(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("profile_id", "profile", "profilo inesistente")
	}
	if err != nil {
		return nil, err
	}
	p := Profile{ID: row.ID, Name: row.Name, Target: row.Target, UpdatedAt: row.UpdatedAt}
	return &p, json.Unmarshal(row.Mapping, &p.Mapping)
}

type ProfileInput struct {
	Name    string  `json:"name"`
	Target  string  `json:"target"` // vuoto = costi; di un profilo esistente non cambia
	Mapping Mapping `json:"mapping"`
}

// SaveProfile crea (id vuoto) o sostituisce un profilo di import.
func (s *Service) SaveProfile(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ProfileInput) (*Profile, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, engine.Required("name", "serve un nome")
	}
	target, err := NormTarget(in.Target)
	if err != nil {
		return nil, err
	}
	if id != "" { // un profilo esistente tiene il suo target
		old, err := s.profile(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		target = old.Target
	}
	if err := in.Mapping.validate(target); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(in.Mapping)
	action := "import_profile.update"
	if id == "" {
		id, action = db.NewID(), "import_profile.create"
		err = structuresql.New(tx).InsertProfile(ctx, structuresql.InsertProfileParams{ID: id, Name: in.Name, Target: target, Mapping: raw,
			CreatedBy: sqlval.OptionalString(actor.MemberID)})
	} else {
		var n int64
		n, err = structuresql.New(tx).UpdateProfile(ctx, structuresql.UpdateProfileParams{ID: id, Name: in.Name, Mapping: raw})
		if err == nil && n == 0 {
			return nil, engine.ErrNotFound
		}
	}
	if err != nil {
		if isUnique(err) {
			return nil, engine.Duplicate("name", "esiste già un profilo con questo nome")
		}
		return nil, err
	}
	if err := s.audTyped(ctx, tx, actor, action, "import_profile", id, nil); err != nil {
		return nil, err
	}
	return s.profile(ctx, tx, id)
}

func (s *Service) DeleteProfile(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	n, err := structuresql.New(tx).DeleteProfile(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	return s.audTyped(ctx, tx, actor, "import_profile.delete", "import_profile", id, nil)
}

// ---------------------------------------------------------------------
// Analisi del file
// ---------------------------------------------------------------------

// RowError è un errore di una riga (la riga 1 è l'intestazione).
type RowError struct {
	Row     int    `json:"row"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// PreviewRow è una riga valida come verrà importata.
type PreviewRow struct {
	Row             int    `json:"row"`
	ElementKey      string `json:"element_key"`
	EntryDate       string `json:"entry_date"`
	AmountCents     int64  `json:"amount_cents"`
	Currency        string `json:"currency"`
	AmountBaseCents int64  `json:"amount_base_cents"`
	Category        string `json:"category"`
	Kind            string `json:"kind"`
	Description     string `json:"description"`
	SourceRef       string `json:"source_ref"`
	Duplicate       bool   `json:"duplicate"`
	// Solo per le ore (target work_logs).
	Person       string `json:"person,omitempty"`
	Minutes      int    `json:"minutes,omitempty"`
	ActivityType string `json:"activity_type,omitempty"`
}

type parsedRow struct {
	PreviewRow
	elementID, categoryID string
	orgUnitID             *string
	supplier              *string
	fxRate                string
	date                  time.Time
	capitalizable         bool
	memberID              string  // ore: la persona
	roleKey               *string // ore: il ruolo con cui ha lavorato, fotografato
}

type analysis struct {
	total, duplicates int
	rows              []parsedRow // valide, duplicati compresi
	errors            []RowError
}

const maxImportRows = 50_000

// errorRows conta le righe con almeno un errore (una riga può avere più errori).
func (a *analysis) errorRows() int {
	rows := map[int]bool{}
	for _, e := range a.errors {
		rows[e.Row] = true
	}
	return len(rows)
}

// sheet è un CSV aperto: intestazione letta e colonne dei campi risolte.
type sheet struct {
	rd       *csv.Reader
	fieldCol map[string]int
	defaults map[string]string
}

// openSheet legge l'intestazione e collega ogni campo mappato alla sua colonna.
func openSheet(m Mapping, content string) (*sheet, error) {
	content = strings.TrimPrefix(content, string(rune(0xFEFF)))
	delim := m.Delimiter
	if delim == "" {
		first, _, _ := strings.Cut(content, "\n")
		delim = ","
		if strings.Count(first, ";") > strings.Count(first, ",") {
			delim = ";"
		} else if strings.Count(first, "\t") > strings.Count(first, ",") {
			delim = "\t"
		}
	}
	rd := csv.NewReader(strings.NewReader(content))
	rd.Comma = []rune(delim)[0]
	rd.FieldsPerRecord = -1
	rd.TrimLeadingSpace = true
	header, err := rd.Read()
	if err != nil {
		return nil, engine.InvalidCode("validation.finance.csv_unreadable", "csv", "file vuoto o non leggibile come CSV")
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	fieldCol := map[string]int{}
	for h, f := range m.Columns {
		i, ok := col[strings.ToLower(strings.TrimSpace(h))]
		if !ok {
			return nil, engine.InvalidParams("validation.finance.mapping_column_missing", "mapping.columns", map[string]any{"column": h}, "nel file manca la colonna %q", h)
		}
		fieldCol[f] = i
	}
	return &sheet{rd: rd, fieldCol: fieldCol, defaults: m.Defaults}, nil
}

// each scorre le righe del file (la riga 1 è l'intestazione): conta le righe e gli errori di
// lettura nell'analisi, salta le vuote e passa a fn il valore dei campi (con i default) e la
// funzione che registra un errore della riga.
func (sh *sheet) each(a *analysis, fn func(line int, get func(f string) string, fail func(field, msg string)) error) error {
	for line := 2; ; line++ {
		rec, err := sh.rd.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			a.errors = append(a.errors, RowError{Row: line, Message: "riga non leggibile: " + err.Error()})
			a.total++
			continue
		}
		if len(rec) == 1 && strings.TrimSpace(rec[0]) == "" {
			continue // riga vuota
		}
		a.total++
		if a.total > maxImportRows {
			return engine.InvalidParams("validation.finance.csv_too_many_rows", "csv", map[string]any{"max": maxImportRows}, "al massimo %d righe per file", maxImportRows)
		}
		get := func(f string) string {
			if i, ok := sh.fieldCol[f]; ok && i < len(rec) {
				if v := strings.TrimSpace(rec[i]); v != "" {
					return v
				}
			}
			return strings.TrimSpace(sh.defaults[f])
		}
		fail := func(field, msg string) {
			a.errors = append(a.errors, RowError{Row: line, Field: field, Message: msg})
		}
		if err := fn(line, get, fail); err != nil {
			return err
		}
	}
}

func (s *Service) analyze(ctx context.Context, tx pgx.Tx, actor engine.Actor, m Mapping, content string) (*analysis, error) {
	sh, err := openSheet(m, content)
	if err != nil {
		return nil, err
	}
	base, err := BaseCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	// Tabelle di riferimento caricate una volta.
	q := structuresql.New(tx)
	catRows, err := q.ActiveCategories(ctx)
	if err != nil {
		return nil, err
	}
	cats := map[string][2]string{} // codice o nome minuscolo → id, nome
	for _, c := range catRows {
		cats[strings.ToLower(c.Name)] = [2]string{c.ID, c.Name}
		if c.Code != nil {
			cats[strings.ToLower(*c.Code)] = [2]string{c.ID, c.Name}
		}
	}
	unitRows, err := q.OrgUnitNames(ctx)
	if err != nil {
		return nil, err
	}
	units := map[string]string{}
	for _, u := range unitRows {
		units[strings.ToLower(u.Name)] = u.ID
	}
	ci := &costImport{s: s, ctx: ctx, tx: tx, actor: actor, m: m, base: base, cats: cats, units: units,
		elements: map[string]*engine.Element{}, fx: map[string]string{}, refs: map[string]bool{}, layout: dateLayouts[m.DateFormat]}
	a := &analysis{}
	err = sh.each(a, func(line int, get func(f string) string, fail func(field, msg string)) error {
		return ci.row(a, line, get, fail)
	})
	if err != nil {
		return nil, err
	}
	// Righe già importate (anche da file precedenti).
	if len(a.rows) > 0 {
		if err := ci.markImported(q, a); err != nil {
			return nil, err
		}
	}
	for _, r := range a.rows {
		if r.Duplicate {
			a.duplicates++
		}
	}
	return a, nil
}

// costImport tiene lo stato dell'analisi del file dei costi: le tabelle di riferimento caricate una volta, le cache
// di elementi e cambi e i riferimenti già visti.
type costImport struct {
	s        *Service
	ctx      context.Context
	tx       pgx.Tx
	actor    engine.Actor
	m        Mapping
	base     string
	cats     map[string][2]string
	units    map[string]string
	elements map[string]*engine.Element
	fx       map[string]string // valuta|data → errore o ""
	refs     map[string]bool
	layout   string
}

// row analizza una riga del file: se valida la aggiunge all'analisi, altrimenti segnala gli errori con fail.
func (ci *costImport) row(a *analysis, line int, get func(f string) string, fail func(field, msg string)) error {
	var p parsedRow
	p.Row = line
	ok := true
	// Elemento
	key := strings.ToUpper(get("element"))
	el, seen := ci.elements[key]
	if !seen {
		if e, err := ci.s.eng.Get(ci.ctx, ci.tx, ci.actor, key); err == nil {
			el = e
		} else if !errors.Is(err, engine.ErrNotFound) {
			return err
		}
		ci.elements[key] = el
	}
	if el == nil {
		fail("element", fmt.Sprintf("elemento %q inesistente o non visibile", key))
		ok = false
	} else {
		p.elementID, p.ElementKey = el.ID, el.Key
	}
	rowOK, err := ci.rowValues(&p, get, fail)
	if err != nil {
		return err
	}
	if !ok || !rowOK {
		return nil
	}
	// Conversione: un controllo per valuta e data.
	k := p.Currency + "|" + p.EntryDate
	if msg, done := ci.fx[k]; done && msg != "" {
		fail("currency", msg)
		return nil
	}
	base2, rate, err := convert(ci.ctx, ci.tx, p.AmountCents, p.Currency, ci.base, p.date)
	if errors.Is(err, ErrNoRate) {
		ci.fx[k] = err.Error()
		fail("currency", err.Error())
		return nil
	}
	if err != nil {
		return err
	}
	ci.fx[k] = ""
	p.AmountBaseCents, p.fxRate = base2, rate
	// Riferimento per l'idempotenza.
	if ref := get("source_ref"); ref != "" {
		p.SourceRef = "ref:" + ref
	} else {
		sum := sha256.Sum256([]byte(strings.Join([]string{p.elementID, p.EntryDate, fmt.Sprint(p.AmountCents), p.Currency,
			p.categoryID, p.Kind, p.Description, get("supplier")}, "\x1f")))
		p.SourceRef = "sha:" + hex.EncodeToString(sum[:16])
	}
	if ci.refs[p.SourceRef] {
		p.Duplicate = true
	}
	ci.refs[p.SourceRef] = true
	a.rows = append(a.rows, p)
	return nil
}

// rowValues legge e controlla data, importo, valuta, categoria, tipo, centro di costo, capitalizzabile, descrizione e
// fornitore; false se qualche valore non va.
func (ci *costImport) rowValues(p *parsedRow, get func(f string) string, fail func(field, msg string)) (bool, error) {
	ok := true
	// Data
	if d, err := time.Parse(ci.layout, get("entry_date")); err != nil {
		fail("entry_date", fmt.Sprintf("data %q non valida (formato %s)", get("entry_date"), dateFormatName(ci.m.DateFormat)))
		ok = false
	} else {
		p.date, p.EntryDate = d, d.Format(time.DateOnly)
		if closed, err := closedPeriodOn(ci.ctx, ci.tx, d); err != nil {
			return false, err
		} else if closed != "" {
			fail("entry_date", fmt.Sprintf("la data cade nel periodo %s, già chiuso: riapri il periodo o usa una data successiva", closed))
			ok = false
		}
	}
	// Importo
	if c, err := parseAmount(get("amount"), ci.m.Decimal); err != nil {
		fail("amount", err.Error())
		ok = false
	} else {
		p.AmountCents = c
	}
	// Valuta
	if cur, err := normCurrency(get("currency"), ci.base); err != nil {
		fail("currency", "valuta non valida")
		ok = false
	} else {
		p.Currency = cur
	}
	// Categoria
	if c, found := ci.cats[strings.ToLower(get("category"))]; found {
		p.categoryID, p.Category = c[0], c[1]
	} else {
		fail("category", fmt.Sprintf("categoria %q inesistente", get("category")))
		ok = false
	}
	// Tipo
	switch strings.ToLower(get("kind")) {
	case "", "actual", "consuntivo", "fattura", "speso":
		p.Kind = "actual"
	case "committed", "impegnato", "impegno", "ordine":
		p.Kind = "committed"
	default:
		fail("kind", fmt.Sprintf("tipo %q non riconosciuto (consuntivo o impegnato)", get("kind")))
		ok = false
	}
	if u := get("org_unit"); u != "" {
		if id, found := ci.units[strings.ToLower(u)]; found {
			p.orgUnitID = &id
		} else {
			fail("org_unit", fmt.Sprintf("centro di costo %q inesistente", u))
			ok = false
		}
	}
	switch strings.ToLower(get("capitalizable")) {
	case "", "no", "n", "false", "0":
	case "si", "sì", "s", "yes", "y", "true", "1":
		p.capitalizable = true
	default:
		fail("capitalizable", "valore non riconosciuto (sì o no)")
		ok = false
	}
	p.Description = get("description")
	if v := get("supplier"); v != "" {
		p.supplier = &v
	}
	return ok, nil
}

// markImported segna come duplicate le righe i cui riferimenti risultano già importati da file precedenti.
func (ci *costImport) markImported(q *structuresql.Queries, a *analysis) error {
	all := make([]string, 0, len(ci.refs))
	for r := range ci.refs {
		all = append(all, r)
	}
	found, err := q.ImportedCostRefs(ci.ctx, all)
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	for _, r := range found {
		existing[sqlval.Deref(r)] = true
	}
	for i := range a.rows {
		if existing[a.rows[i].SourceRef] {
			a.rows[i].Duplicate = true
		}
	}
	return nil
}

func dateFormatName(f string) string {
	if f == "" {
		return "AAAA-MM-GG"
	}
	return f
}

// parseAmount legge un importo con il separatore decimale indicato ("," di default) e
// restituisce i centesimi. Ammessi i separatori delle migliaia, il segno e le parentesi.
func parseAmount(v, decimal string) (int64, error) {
	if decimal == "" {
		decimal = ","
	}
	orig := v
	v = strings.NewReplacer(" ", "", " ", "", "€", "", "'", "").Replace(v)
	neg := false
	if strings.HasPrefix(v, "(") && strings.HasSuffix(v, ")") {
		neg, v = true, v[1:len(v)-1]
	}
	if decimal == "," {
		v = strings.ReplaceAll(v, ".", "")
		v = strings.ReplaceAll(v, ",", ".")
	} else {
		v = strings.ReplaceAll(v, ",", "")
	}
	r, ok := new(big.Rat).SetString(v)
	if v == "" || !ok {
		return 0, fmt.Errorf("importo %q non valido", orig)
	}
	r.Mul(r, big.NewRat(100, 1))
	if !r.IsInt() {
		// Oltre i centesimi si arrotonda (mezzo lontano da zero).
		f, _ := r.Float64()
		if f < 0 {
			f -= 0.5
		} else {
			f += 0.5
		}
		r = new(big.Rat).SetInt64(int64(f))
	}
	if !r.Num().IsInt64() {
		return 0, fmt.Errorf("importo %q troppo grande", orig)
	}
	c := r.Num().Int64()
	if neg {
		c = -c
	}
	if c == 0 {
		return 0, fmt.Errorf("importo %q nullo", orig)
	}
	return c, nil
}

// ---------------------------------------------------------------------
// Esecuzioni: prova, conferma, annullamento
// ---------------------------------------------------------------------

type Run struct {
	ID         string       `json:"id"`
	Target     string       `json:"target"`
	ProfileID  *string      `json:"profile_id"`
	Profile    *string      `json:"profile"`
	FileName   string       `json:"file_name"`
	Status     string       `json:"status"` // preview | done | rolled_back | failed
	RowsTotal  int          `json:"rows_total"`
	RowsOK     int          `json:"rows_ok"`
	RowsError  int          `json:"rows_error"`
	RowsDup    int          `json:"rows_duplicate"`
	Errors     []RowError   `json:"errors"`
	Preview    []PreviewRow `json:"preview"`
	DryRun     bool         `json:"dry_run"`
	CreatedBy  *string      `json:"created_by"`
	CreatedAt  time.Time    `json:"created_at"`
	FinishedAt *time.Time   `json:"finished_at"`
}

// runFromRow compone un'esecuzione dalla riga letta; errori e anteprima sono JSON salvati nella tabella.
func runFromRow(r structuresql.ListRunsRow) (Run, error) {
	x := Run{ID: r.ID, Target: r.Target, ProfileID: r.ProfileID, Profile: r.ProfileName, FileName: r.FileName, Status: r.Status,
		RowsTotal: int(r.RowsTotal), RowsOK: int(r.RowsOk), RowsError: int(r.RowsError), RowsDup: int(r.RowsDuplicate), DryRun: r.DryRun,
		CreatedBy: r.CreatedByName, CreatedAt: r.CreatedAt, FinishedAt: r.FinishedAt}
	if err := json.Unmarshal(r.Errors, &x.Errors); err != nil {
		return x, err
	}
	return x, json.Unmarshal(r.Preview, &x.Preview)
}

// Runs elenca le ultime esecuzioni del target (costi se vuoto).
func (s *Service) Runs(ctx context.Context, tx pgx.Tx, target string) ([]Run, error) {
	target, err := NormTarget(target)
	if err != nil {
		return nil, err
	}
	rows, err := structuresql.New(tx).ListRuns(ctx, target)
	if err != nil {
		return nil, err
	}
	runs := make([]Run, 0, len(rows))
	for _, r := range rows {
		x, err := runFromRow(r)
		if err != nil {
			return runs, err
		}
		x.Preview, x.Errors = []PreviewRow{}, []RowError{} // l'elenco resta leggero: anteprima ed errori nel dettaglio
		runs = append(runs, x)
	}
	return runs, nil
}

// RunDetail è un'esecuzione con gli errori e l'anteprima.
func (s *Service) RunDetail(ctx context.Context, tx pgx.Tx, id string) (*Run, error) {
	return s.run(ctx, tx, id)
}

func (s *Service) run(ctx context.Context, tx pgx.Tx, id string) (*Run, error) {
	rows, err := structuresql.New(tx).GetRun(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, engine.ErrNotFound
	}
	x, err := runFromRow(structuresql.ListRunsRow(rows[0]))
	if err != nil {
		return nil, err
	}
	return &x, nil
}

// ImportInput: un file con un profilo salvato, oppure con una mappatura indicata qui
// (prova di una mappatura senza salvarla).
type ImportInput struct {
	Target    string   `json:"target"` // solo con una mappatura senza profilo; vuoto = costi
	ProfileID string   `json:"profile_id"`
	Mapping   *Mapping `json:"mapping"`
	FileName  string   `json:"file_name"`
	CSV       string   `json:"csv"`
}

func fileSHA(content string) []byte {
	sum := sha256.Sum256([]byte(content))
	return sum[:]
}

// Preview analizza il file senza scrivere voci: registra un'esecuzione in stato preview
// con i conteggi, gli errori riga per riga e le prime righe come saranno importate.
func (s *Service) Preview(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ImportInput) (*Run, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	target, m, profileID, err := s.mappingOf(ctx, tx, in)
	if err != nil {
		return nil, err
	}
	a, err := s.analyzeFor(ctx, tx, actor, target, m, in.CSV)
	if err != nil {
		return nil, err
	}
	preview := make([]PreviewRow, 0, 20)
	for _, r := range a.rows {
		if len(preview) == 20 {
			break
		}
		preview = append(preview, r.PreviewRow)
	}
	errs := a.errors
	if len(errs) > 200 {
		errs = errs[:200]
	}
	errsJSON, _ := json.Marshal(errs)
	if errs == nil {
		errsJSON = []byte("[]")
	}
	prevJSON, _ := json.Marshal(preview)
	mapJSON, _ := json.Marshal(m)
	name := strings.TrimSpace(in.FileName)
	if name == "" {
		name = "import.csv"
	}
	id := db.NewID()
	if err := structuresql.New(tx).InsertPreviewRun(ctx, structuresql.InsertPreviewRunParams{ID: id, ProfileID: sqlval.OptionalString(profileID),
		Target: target, FileName: name, FileSha256: fileSHA(in.CSV), RowsTotal: int32(a.total), RowsOk: int32(len(a.rows) - a.duplicates),
		RowsError: int32(a.errorRows()), RowsDuplicate: int32(a.duplicates), Errors: errsJSON, Preview: prevJSON, Mapping: mapJSON,
		CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	return s.run(ctx, tx, id)
}

// mappingOf restituisce il target, la mappatura e l'id del profilo (se c'è) di una richiesta.
func (s *Service) mappingOf(ctx context.Context, tx pgx.Tx, in ImportInput) (string, Mapping, string, error) {
	if len(in.CSV) == 0 {
		return "", Mapping{}, "", engine.InvalidCode("validation.finance.csv_empty", "csv", "il file è vuoto")
	}
	if in.ProfileID != "" {
		p, err := s.profile(ctx, tx, in.ProfileID)
		if err != nil {
			return "", Mapping{}, "", err
		}
		return p.Target, p.Mapping, p.ID, nil
	}
	if in.Mapping == nil {
		return "", Mapping{}, "", engine.Required("profile_id", "indica un profilo o una mappatura")
	}
	target, err := NormTarget(in.Target)
	if err != nil {
		return "", Mapping{}, "", err
	}
	return target, *in.Mapping, "", in.Mapping.validate(target)
}

// analyzeFor analizza il file secondo il target.
func (s *Service) analyzeFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, target string, m Mapping, content string) (*analysis, error) {
	if target == TargetHours {
		return s.analyzeHours(ctx, tx, actor, m, content)
	}
	return s.analyze(ctx, tx, actor, m, content)
}

// ConfirmInput conferma un'anteprima con lo stesso file.
type ConfirmInput struct {
	CSV        string `json:"csv"`
	SkipErrors bool   `json:"skip_errors"` // importa le righe valide anche se altre hanno errori
}

// Confirm importa le righe valide e non duplicate del file già provato. Il file deve
// essere identico (sha256) a quello dell'anteprima; l'analisi si ripete perché i dati di
// riferimento possono essere cambiati nel frattempo.
func (s *Service) Confirm(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string, in ConfirmInput) (*Run, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	q := structuresql.New(tx)
	locked, err := q.LockRunToConfirm(ctx, runID)
	status, target, sha, mapRaw := locked.Status, locked.Target, locked.FileSha256, locked.Mapping
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "preview" {
		return nil, engine.InvalidCode("validation.finance.import_not_preview", "status", "l'esecuzione non è un'anteprima da confermare")
	}
	if !bytes.Equal(sha, fileSHA(in.CSV)) {
		return nil, engine.InvalidCode("validation.finance.import_file_changed", "csv", "il file è diverso da quello provato: rifai la prova")
	}
	var m Mapping
	if err := json.Unmarshal(mapRaw, &m); err != nil {
		return nil, err
	}
	a, err := s.analyzeFor(ctx, tx, actor, target, m, in.CSV)
	if err != nil {
		return nil, err
	}
	if len(a.errors) > 0 && !in.SkipErrors {
		return nil, engine.InvalidParams("validation.finance.import_rows_with_errors", "csv", map[string]any{"n": a.errorRows()}, "%d righe con errori: correggile o conferma ignorandole", a.errorRows())
	}
	var inserted int64
	if target == TargetHours {
		inserted, err = s.insertHours(ctx, tx, actor, runID, a.rows)
	} else {
		inserted, err = insertCosts(ctx, tx, actor, runID, a.rows)
		// Lo sforamento del budget si segnala anche per le voci importate, una volta per elemento.
		done := map[string]bool{}
		for _, r := range a.rows {
			if err != nil || r.Duplicate || done[r.elementID] {
				continue
			}
			done[r.elementID] = true
			_, err = s.noteOverrun(ctx, tx, actor, r.elementID)
		}
	}
	if err != nil {
		return nil, err
	}
	dups := len(a.rows) - int(inserted)
	errsJSON, _ := json.Marshal(a.errors)
	if a.errors == nil {
		errsJSON = []byte("[]")
	}
	if err := q.FinishRun(ctx, structuresql.FinishRunParams{ID: runID, RowsTotal: int32(a.total), RowsOk: int32(inserted), RowsError: int32(a.errorRows()),
		RowsDuplicate: int32(dups), Errors: errsJSON}); err != nil {
		return nil, err
	}
	if err := s.audTyped(ctx, tx, actor, "import.confirm", "import_run", runID, importConfirmAudit{RowsTotal: a.total, RowsOK: inserted,
		RowsDuplicate: dups, RowsError: a.errorRows(), FileSHA256: hex.EncodeToString(sha)}); err != nil {
		return nil, err
	}
	return s.run(ctx, tx, runID)
}

// insertCosts scrive in un solo insert le righe nuove (un array per colonna); i riferimenti
// già presenti sono ignorati. Unità e fornitori mancanti viaggiano con un array di indicatori,
// perché un array di testo tipizzato non ammette elementi nulli.
func insertCosts(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string, rows []parsedRow) (int64, error) {
	p := structuresql.InsertImportedCostsParams{RunID: runID, CreatedBy: sqlval.OptionalString(actor.MemberID)}
	for _, r := range rows {
		if r.Duplicate {
			continue
		}
		p.Elements, p.Categories, p.Refs, p.Currencies = append(p.Elements, r.elementID), append(p.Categories, r.categoryID), append(p.Refs, r.SourceRef), append(p.Currencies, r.Currency)
		p.Descriptions, p.Kinds, p.Rates = append(p.Descriptions, r.Description), append(p.Kinds, r.Kind), append(p.Rates, r.fxRate)
		p.Units, p.UnitNulls = append(p.Units, sqlval.Deref(r.orgUnitID)), append(p.UnitNulls, r.orgUnitID == nil)
		p.Suppliers, p.SupplierNulls = append(p.Suppliers, sqlval.Deref(r.supplier)), append(p.SupplierNulls, r.supplier == nil)
		p.Dates = append(p.Dates, r.date)
		p.Amounts, p.Bases, p.Caps = append(p.Amounts, r.AmountCents), append(p.Bases, r.AmountBaseCents), append(p.Caps, r.capitalizable)
	}
	if len(p.Elements) == 0 {
		return 0, nil
	}
	return structuresql.New(tx).InsertImportedCosts(ctx, p)
}

// Rollback annulla un import: le sue voci o le sue ore si eliminano (gli aggregati si aggiornano).
func (s *Service) Rollback(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string) (*Run, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	q := structuresql.New(tx)
	locked, err := q.LockRunToRollback(ctx, runID)
	status, target := locked.Status, locked.Target
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "done" {
		return nil, engine.InvalidCode("validation.finance.import_undo_only_completed", "status", "si annullano solo gli import completati")
	}
	var deleted int64
	if target == TargetHours {
		// i costi calcolati dalle ore se ne vanno con loro (on delete cascade)
		deleted, err = q.DeleteRunHours(ctx, &runID)
	} else {
		deleted, err = q.DeleteRunCosts(ctx, &runID)
	}
	if err != nil {
		return nil, err
	}
	if err := q.MarkRunRolledBack(ctx, runID); err != nil {
		return nil, err
	}
	if err := s.audTyped(ctx, tx, actor, "import.rollback", "import_run", runID, importRollbackAudit{Deleted: deleted}); err != nil {
		return nil, err
	}
	return s.run(ctx, tx, runID)
}
