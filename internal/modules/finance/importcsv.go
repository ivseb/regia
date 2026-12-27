package finance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/sqlval"
	"regia/internal/platform/xlsx"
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
	"order":         "ordine da scalare (numero)",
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
		if !seen["element"] && !seen["order"] && m.Defaults["element"] == "" {
			return engine.Required("mapping.columns", "serve la colonna dell'elemento o un elemento di default")
		}
		if !seen["category"] && !seen["order"] && m.Defaults["category"] == "" {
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
		elements: map[string]*engine.Element{}, fx: map[string]string{}, refs: map[string]bool{},
		orders: map[string][]structuresql.OrdersByRefRow{}, layout: dateLayouts[m.DateFormat]}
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
	orders   map[string][]structuresql.OrdersByRefRow // numero → ordini con quel numero
	layout   string
}

// row analizza una riga del file: se valida la aggiunge all'analisi, altrimenti segnala gli errori con fail.
func (ci *costImport) row(a *analysis, line int, get func(f string) string, fail func(field, msg string)) error {
	var p parsedRow
	p.Row = line
	order, ok, err := ci.order(&p, get, fail)
	if err != nil {
		return err
	}
	// Elemento: quello della colonna, o quello dell'ordine che la riga scala.
	key := strings.ToUpper(get("element"))
	if key == "" && order != nil {
		key = order.ElementID
	}
	el, seen := ci.elements[key]
	if !seen && key != "" {
		if e, err := ci.s.eng.Get(ci.ctx, ci.tx, ci.actor, key); err == nil {
			el = e
		} else if !errors.Is(err, engine.ErrNotFound) {
			return err
		}
		ci.elements[key] = el
	}
	if key == "" {
		// Con un ordine sbagliato il lavoro manca per quello: si dice un errore solo.
		if get("order") == "" {
			fail("element", "manca la richiesta o il progetto")
		}
		ok = false
	} else if el == nil {
		fail("element", fmt.Sprintf("elemento %q inesistente o non visibile", key))
		ok = false
	} else if order != nil && el.ID != order.ElementID {
		fail("order", fmt.Sprintf("l'ordine %q non è di %s", get("order"), el.Key))
		ok = false
	} else {
		p.elementID, p.ElementKey = el.ID, el.Key
	}
	rowOK, err := ci.rowValues(&p, order, get, fail)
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

// order trova l'ordine indicato dalla riga; nullo se la riga non ne indica. Con lo stesso numero usato da più fornitori
// decide il fornitore della riga. false se l'ordine non si può scalare: l'errore della riga è già segnalato.
func (ci *costImport) order(p *parsedRow, get func(f string) string, fail func(field, msg string)) (*structuresql.OrdersByRefRow, bool, error) {
	ref := get("order")
	if ref == "" {
		return nil, true, nil
	}
	found, seen := ci.orders[ref]
	if !seen {
		var err error
		if found, err = structuresql.New(ci.tx).OrdersByRef(ci.ctx, ref); err != nil {
			return nil, false, err
		}
		ci.orders[ref] = found
	}
	match := found
	if supplier := get("supplier"); len(found) > 1 && supplier != "" {
		match = nil
		for _, o := range found {
			if strings.EqualFold(sqlval.Deref(o.Supplier), supplier) {
				match = append(match, o)
			}
		}
	}
	switch {
	case len(match) == 0:
		fail("order", fmt.Sprintf("ordine %q non trovato: registralo o importalo prima delle sue fatture", ref))
	case len(match) > 1:
		fail("order", fmt.Sprintf("più ordini hanno il numero %q: indica il fornitore", ref))
	case match[0].OrderClosed:
		fail("order", fmt.Sprintf("l'ordine %q è chiuso", ref))
	default:
		p.orderID, p.OrderRef = match[0].ID, ref
		return &match[0], true, nil
	}
	return nil, false, nil
}

// rowValues legge e controlla data, importo, valuta, categoria, tipo, centro di costo, capitalizzabile, descrizione e
// fornitore; false se qualche valore non va.
func (ci *costImport) rowValues(p *parsedRow, order *structuresql.OrdersByRefRow, get func(f string) string, fail func(field, msg string)) (bool, error) {
	ok := true
	// Data
	if d, err := parseSheetDate(ci.layout, get("entry_date")); err != nil {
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
	} else if order != nil && get("category") == "" {
		p.categoryID, p.Category = order.CostCategoryID, order.Category
	} else {
		fail("category", fmt.Sprintf("categoria %q inesistente", get("category")))
		ok = false
	}
	// Tipo
	switch strings.ToLower(get("kind")) {
	case "", "actual", "consuntivo", "fattura", "speso", "spesa", "invoice", "spent":
		p.Kind = "actual"
	case "committed", "impegnato", "impegno", "ordine", "contratto", "order", "contract":
		p.Kind = "committed"
	default:
		fail("kind", fmt.Sprintf("tipo %q non riconosciuto (fattura o ordine)", get("kind")))
		ok = false
	}
	if order != nil && p.Kind == "committed" {
		fail("order", "solo una fattura o una spesa può scalare un ordine")
		ok = false
	}
	if order != nil {
		p.orgUnitID, p.supplier, p.capitalizable = order.OrgUnitID, order.Supplier, order.Capitalizable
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
	case "":
	case "no", "n", "false", "0":
		p.capitalizable = false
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

// parseSheetDate legge una data nel formato del file; una cella di Excel arriva come numero di giorni.
func parseSheetDate(layout, text string) (time.Time, error) {
	d, err := time.Parse(layout, text)
	if err != nil {
		if day, ok := xlsx.Date(text, time.UTC); ok && day.Year() >= 1990 {
			return day.Truncate(24 * time.Hour), nil
		}
	}
	return d, err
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
