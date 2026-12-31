// Package importcosts legge il file delle voci di costo e controlla ogni riga contro l'organizzazione: lavori, categorie,
// centri di costo, ordini, cambi e periodi chiusi. Non salva niente.
//
// Reimportare lo stesso file non duplica: ogni riga ha un riferimento (la colonna mappata su source_ref, oppure
// l'impronta dei suoi dati) e le righe già presenti si riconoscono.
package importcosts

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
	"regia/internal/modules/finance/internal/importsheet"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/sqlval"
)

// ErrNoRate: manca il cambio di una valuta per la data.
var ErrNoRate = errors.New("cambio mancante")

// Lookup è ciò che la lettura chiede al modulo della finanza e al motore.
type Lookup struct {
	// Element trova un lavoro per chiave o id, con la visibilità di chi importa.
	Element func(key string) (*engine.Element, error)
	// Convert porta un importo nella valuta base e dice il cambio usato; ErrNoRate se manca.
	Convert func(amount int64, currency string, on time.Time) (int64, string, error)
	// Currency normalizza il codice di una valuta (vuoto = quella base).
	Currency func(code string) (string, error)
	// ClosedPeriod è il nome del periodo chiuso in cui cade la data, vuoto se è aperto.
	ClosedPeriod func(day time.Time) (string, error)
}

// Analyze legge il file con la mappatura indicata e restituisce le righe valide, gli errori e i doppioni.
func Analyze(ctx context.Context, tx pgx.Tx, look Lookup, m importsheet.Mapping, content string) (*importsheet.Analysis, error) {
	sh, err := importsheet.Open(m, content)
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
	ci := &costImport{look: look, ctx: ctx, tx: tx, m: m, cats: cats, units: units,
		elements: map[string]*engine.Element{}, fx: map[string]string{}, refs: map[string]bool{},
		orders: map[string][]structuresql.OrdersByRefRow{}, layout: importsheet.DateLayouts[m.DateFormat]}
	a := &importsheet.Analysis{}
	err = sh.Each(a, func(line int, get func(f string) string, fail func(field, msg string)) error {
		return ci.row(a, line, get, fail)
	})
	if err != nil {
		return nil, err
	}
	// Righe già importate (anche da file precedenti).
	if len(a.Rows) > 0 {
		if err := ci.markImported(q, a); err != nil {
			return nil, err
		}
	}
	for _, r := range a.Rows {
		if r.Duplicate {
			a.Duplicates++
		}
	}
	return a, nil
}

// costImport tiene lo stato dell'analisi del file dei costi: le tabelle di riferimento caricate una volta, le cache
// di elementi e cambi e i riferimenti già visti.
type costImport struct {
	look     Lookup
	ctx      context.Context
	tx       pgx.Tx
	m        importsheet.Mapping
	cats     map[string][2]string
	units    map[string]string
	elements map[string]*engine.Element
	fx       map[string]string // valuta|data → errore o ""
	refs     map[string]bool
	orders   map[string][]structuresql.OrdersByRefRow // numero → ordini con quel numero
	layout   string
}

// row analizza una riga del file: se valida la aggiunge all'analisi, altrimenti segnala gli errori con fail.
func (ci *costImport) row(a *importsheet.Analysis, line int, get func(f string) string, fail func(field, msg string)) error {
	var p importsheet.ParsedRow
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
	el, err := ci.element(key)
	if err != nil {
		return err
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
		p.ElementID, p.ElementKey = el.ID, el.Key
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
	base2, rate, err := ci.look.Convert(p.AmountCents, p.Currency, p.Date)
	if errors.Is(err, ErrNoRate) {
		ci.fx[k] = err.Error()
		fail("currency", err.Error())
		return nil
	}
	if err != nil {
		return err
	}
	ci.fx[k] = ""
	p.AmountBaseCents, p.FxRate = base2, rate
	// Riferimento per l'idempotenza.
	if ref := get("source_ref"); ref != "" {
		p.SourceRef = "ref:" + ref
	} else {
		sum := sha256.Sum256([]byte(strings.Join([]string{p.ElementID, p.EntryDate, fmt.Sprint(p.AmountCents), p.Currency,
			p.CategoryID, p.Kind, p.Description, get("supplier")}, "\x1f")))
		p.SourceRef = "sha:" + hex.EncodeToString(sum[:16])
	}
	if ci.refs[p.SourceRef] {
		p.Duplicate = true
	}
	ci.refs[p.SourceRef] = true
	a.Rows = append(a.Rows, p)
	return nil
}

// element trova il lavoro con quella chiave; nullo se manca o chi importa non lo vede.
func (ci *costImport) element(key string) (*engine.Element, error) {
	el, seen := ci.elements[key]
	if !seen && key != "" {
		if e, err := ci.look.Element(key); err == nil {
			el = e
		} else if !errors.Is(err, engine.ErrNotFound) {
			return nil, err
		}
		ci.elements[key] = el
	}
	return el, nil
}

// order trova l'ordine indicato dalla riga; nullo se la riga non ne indica. Con lo stesso numero usato da più fornitori
// decide il fornitore della riga. false se l'ordine non si può scalare: l'errore della riga è già segnalato.
func (ci *costImport) order(p *importsheet.ParsedRow, get func(f string) string, fail func(field, msg string)) (*structuresql.OrdersByRefRow, bool, error) {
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
		p.OrderID, p.OrderRef = match[0].ID, ref
		return &match[0], true, nil
	}
	return nil, false, nil
}

// rowValues legge e controlla data, importo, valuta, categoria, tipo, centro di costo, capitalizzabile, descrizione e
// fornitore; false se qualche valore non va.
func (ci *costImport) rowValues(p *importsheet.ParsedRow, order *structuresql.OrdersByRefRow, get func(f string) string, fail func(field, msg string)) (bool, error) {
	ok := true
	// Data
	if d, err := importsheet.ParseDate(ci.layout, get("entry_date")); err != nil {
		fail("entry_date", fmt.Sprintf("data %q non valida (formato %s)", get("entry_date"), importsheet.DateFormatName(ci.m.DateFormat)))
		ok = false
	} else {
		p.Date, p.EntryDate = d, d.Format(time.DateOnly)
		if closed, err := ci.look.ClosedPeriod(d); err != nil {
			return false, err
		} else if closed != "" {
			fail("entry_date", fmt.Sprintf("la data cade nel periodo %s, già chiuso: riapri il periodo o usa una data successiva", closed))
			ok = false
		}
	}
	// Importo
	if c, err := importsheet.ParseAmount(get("amount"), ci.m.Decimal); err != nil {
		fail("amount", err.Error())
		ok = false
	} else {
		p.AmountCents = c
	}
	// Valuta
	if cur, err := ci.look.Currency(get("currency")); err != nil {
		fail("currency", "valuta non valida")
		ok = false
	} else {
		p.Currency = cur
	}
	// Categoria
	if c, found := ci.cats[strings.ToLower(get("category"))]; found {
		p.CategoryID, p.Category = c[0], c[1]
	} else if order != nil && get("category") == "" {
		p.CategoryID, p.Category = order.CostCategoryID, order.Category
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
		p.OrgUnitID, p.Supplier, p.Capitalizable = order.OrgUnitID, order.Supplier, order.Capitalizable
	}
	if u := get("org_unit"); u != "" {
		if id, found := ci.units[strings.ToLower(u)]; found {
			p.OrgUnitID = &id
		} else {
			fail("org_unit", fmt.Sprintf("centro di costo %q inesistente", u))
			ok = false
		}
	}
	switch strings.ToLower(get("capitalizable")) {
	case "":
	case "no", "n", "false", "0":
		p.Capitalizable = false
	case "si", "sì", "s", "yes", "y", "true", "1":
		p.Capitalizable = true
	default:
		fail("capitalizable", "valore non riconosciuto (sì o no)")
		ok = false
	}
	p.Description = get("description")
	if v := get("supplier"); v != "" {
		p.Supplier = &v
	}
	return ok, nil
}

// markImported segna come duplicate le righe i cui riferimenti risultano già importati da file precedenti.
func (ci *costImport) markImported(q *structuresql.Queries, a *importsheet.Analysis) error {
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
	for i := range a.Rows {
		if existing[a.Rows[i].SourceRef] {
			a.Rows[i].Duplicate = true
		}
	}
	return nil
}
