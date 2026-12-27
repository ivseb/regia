package finance

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/db"
)

// ---------------------------------------------------------------------
// Import CSV
// ---------------------------------------------------------------------

// Colonne riconosciute (intestazione italiana o inglese): codice, nome, padre (codice
// dell'unità padre), tipo, responsabile (email), referente (email del referente finanziario).
var orgColumns = map[string]string{
	"codice": "code", "code": "code", "nome": "name", "name": "name", "padre": "parent", "parent": "parent",
	"tipo": "kind", "kind": "kind", "responsabile": "manager", "manager": "manager",
	"referente": "finance_ref", "referente finanziario": "finance_ref", "finance_ref": "finance_ref",
}

// OrgImportRow è l'esito di una riga nell'anteprima.
type OrgImportRow struct {
	Line    int    `json:"line"`
	Action  string `json:"action"` // create | update | unchanged | error
	Code    string `json:"code"`
	Name    string `json:"name"`
	Parent  string `json:"parent"`
	Message string `json:"message,omitempty"`
}

// OrgImportReport è l'esito di un'importazione dell'organigramma da file: righe e conteggi per voci da creare, aggiornare, invariate ed errate.
// Applied dice se è stata applicata o era solo una prova; SHA256 identifica il file letto.
type OrgImportReport struct {
	SHA256    string         `json:"sha256"`
	Rows      []OrgImportRow `json:"rows"`
	Create    int            `json:"create"`
	Update    int            `json:"update"`
	Unchanged int            `json:"unchanged"`
	Errors    int            `json:"errors"`
	Applied   bool           `json:"applied"`
}

type orgRow struct {
	line                                          int
	code, name, parent, kind, manager, financeRef string
	hasKind, hasParent, hasManager, hasFinanceRef bool
}

// newOrgCSVReader apre il CSV con il separatore indicato o, se manca, quello più frequente nella prima riga (virgola, punto e virgola, tabulazione).
func newOrgCSVReader(data, delim string) *csv.Reader {
	r := csv.NewReader(strings.NewReader(data))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	switch {
	case delim != "":
		r.Comma = []rune(delim)[0]
	default:
		first, _, _ := strings.Cut(data, "\n")
		switch {
		case strings.Count(first, ";") > strings.Count(first, ","):
			r.Comma = ';'
		case strings.Count(first, "\t") > strings.Count(first, ","):
			r.Comma = '\t'
		}
	}
	return r
}

// orgRowOf legge una riga del CSV nei campi delle colonne riconosciute; empty è vero se tutte le celle sono vuote.
func orgRowOf(rec []string, cols map[int]string, has map[string]bool, line int) (o orgRow, empty bool) {
	o = orgRow{line: line, hasKind: has["kind"], hasParent: has["parent"], hasManager: has["manager"], hasFinanceRef: has["finance_ref"]}
	empty = true
	for i, v := range rec {
		v = strings.TrimSpace(v)
		if v != "" {
			empty = false
		}
		switch cols[i] {
		case "code":
			o.code = v
		case "name":
			o.name = v
		case "parent":
			o.parent = v
		case "kind":
			o.kind = strings.ToLower(v)
		case "manager":
			o.manager = strings.ToLower(v)
		case "finance_ref":
			o.financeRef = strings.ToLower(v)
		}
	}
	return o, empty
}

func parseOrgCSV(data string, delim string) ([]orgRow, error) {
	data = strings.TrimPrefix(data, "\ufeff")
	if strings.TrimSpace(data) == "" {
		return nil, engine.InvalidCode("validation.finance.csv_empty", "csv", "il file è vuoto")
	}
	r := newOrgCSVReader(data, delim)
	head, err := r.Read()
	if err != nil {
		return nil, engine.InvalidCode("validation.finance.csv_header_unreadable", "csv", "intestazione non leggibile")
	}
	cols := map[int]string{}
	for i, h := range head {
		if f, ok := orgColumns[strings.ToLower(strings.TrimSpace(h))]; ok {
			cols[i] = f
		}
	}
	has := map[string]bool{}
	for _, f := range cols {
		has[f] = true
	}
	if !has["name"] {
		return nil, engine.Required("csv", "serve la colonna «nome»")
	}
	var out []orgRow
	line := 1
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		line++
		if err != nil {
			return nil, engine.InvalidParams("validation.finance.csv_row_unreadable", "csv", map[string]any{"row": line}, "riga %d non leggibile", line)
		}
		o, empty := orgRowOf(rec, cols, has, line)
		if !empty {
			out = append(out, o)
		}
		if len(out) > 5000 {
			return nil, engine.InvalidParams("validation.finance.csv_too_many_rows", "csv", map[string]any{"max": 5000}, "al massimo 5000 righe per file")
		}
	}
	if len(out) == 0 {
		return nil, engine.InvalidCode("validation.finance.csv_no_rows", "csv", "il file non ha righe")
	}
	return out, nil
}

// Parole del CSV per i tipi, in italiano o con il codice.
var kindWords = map[string]string{"società": "company", "societa": "company", "company": "company",

	"divisione": "division", "area": "division", "division": "division",
	"reparto": "department", "department": "department", "ufficio": "department",
	"programma": "program", "program": "program"}

// ImportOrg legge il CSV e, con apply = false, restituisce l'anteprima senza scrivere nulla;
// con apply = true (e lo stesso file, verificato con l'impronta) applica le righe valide
// solo se non ci sono errori. Le unità si riconoscono per codice (o per nome, senza codice
// e solo sotto lo stesso padre); il padre si indica con il codice (o il nome) di un'unità
// già presente o del file stesso.
func (s *Service) ImportOrg(ctx context.Context, tx pgx.Tx, a engine.Actor, data, delim, sha string, apply bool) (*OrgImportReport, error) {
	check, err := s.startOrgChange(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(data))
	rep := &OrgImportReport{SHA256: hex.EncodeToString(sum[:]), Rows: []OrgImportRow{}}
	if apply && sha != rep.SHA256 {
		return nil, engine.InvalidCode("validation.finance.csv_changed_preview", "sha256", "il file è diverso da quello visto nell'anteprima: rifai l'anteprima")
	}
	rows, err := parseOrgCSV(data, delim)
	if err != nil {
		return nil, err
	}
	// Stato attuale: per codice e per nome.
	q := structuresql.New(tx)
	imp, err := newOrgImporter(ctx, q, rows)
	if err != nil {
		return nil, err
	}
	// Prima passata: validazione e riconoscimento. Le unità nuove hanno un id provvisorio.
	for _, p := range imp.plans {
		imp.planRow(p)
	}
	imp.resolveParents()
	imp.classify(rep)
	for _, p := range imp.plans {
		rep.Rows = append(rep.Rows, OrgImportRow{Line: p.row.line, Action: p.action, Code: p.row.code, Name: p.row.name, Parent: p.row.parent, Message: p.msg})
	}
	if !apply {
		return rep, nil
	}
	if rep.Errors > 0 {
		return rep, engine.InvalidParams("validation.finance.csv_rows_with_errors", "csv", map[string]any{"n": rep.Errors}, "ci sono %d righe con errori: correggi il file e rifai l'anteprima", rep.Errors)
	}
	if err := imp.write(ctx, q); err != nil {
		return nil, err
	}
	if err := check(); err != nil {
		return nil, err
	}
	rep.Applied = true
	return rep, s.audTyped(ctx, tx, a, "org.import", "org_unit", "", orgImportAudit{SHA256: rep.SHA256, Create: rep.Create, Update: rep.Update})
}

// orgExist è un'unità già presente nell'organizzazione, come la vede l'importazione.
type orgExist struct {
	id, name, kind string
	code, parent   *string
	manager        *string
}

// orgPlan è l'esito dell'analisi di una riga del file: l'azione prevista, l'id (provvisorio se nuova) e i riferimenti risolti.
type orgPlan struct {
	row     orgRow
	action  string
	id      string
	known   *orgExist
	mgr, fr string
	msg     string
}

// orgImporter tiene lo stato dell'importazione dell'organizzazione: le unità presenti, le righe del file e le
// relazioni di padre ipotizzate a importazione finita.
type orgImporter struct {
	ctx                    context.Context
	q                      *structuresql.Queries
	byCode, byName         map[string]*orgExist
	plans                  []*orgPlan
	fileByCode, fileByName map[string]*orgPlan
	parentOf               map[string]string // id → id padre (stato finale ipotizzato)
	parents                map[*orgPlan]string
}

// newOrgImporter legge le unità attive per codice e per nome e prepara un piano per ogni riga del file.
func newOrgImporter(ctx context.Context, q *structuresql.Queries, rows []orgRow) (*orgImporter, error) {
	curRows, err := q.ActiveUnitsForImport(ctx)
	if err != nil {
		return nil, err
	}
	byCode, byName := map[string]*orgExist{}, map[string]*orgExist{}
	for _, r := range curRows {
		e := &orgExist{id: r.ID, name: r.Name, kind: r.Kind, code: r.Code, parent: r.ParentID, manager: r.ManagerID}
		if e.code != nil {
			byCode[strings.ToLower(*e.code)] = e
		}
		byName[strings.ToLower(e.name)] = e
	}
	plans := make([]*orgPlan, len(rows))
	for i, r := range rows {
		plans[i] = &orgPlan{row: r}
	}
	return &orgImporter{ctx: ctx, q: q, byCode: byCode, byName: byName, plans: plans,
		fileByCode: map[string]*orgPlan{}, fileByName: map[string]*orgPlan{}, parents: map[*orgPlan]string{}}, nil
}

// memberByEmail trova il membro attivo con l'email indicata.
func (imp *orgImporter) memberByEmail(email string) (string, bool) {
	id, err := imp.q.ActiveMemberByEmail(imp.ctx, &email)
	return id, err == nil
}

// planRow valida la riga (nome, tipo, ripetizioni nel file, responsabile e referente) e riconosce l'unità già presente; gli errori finiscono in p.msg.
func (imp *orgImporter) planRow(p *orgPlan) {
	r := p.row
	switch {
	case r.name == "":
		p.action, p.msg = "error", "manca il nome"
	case r.hasKind && r.kind != "" && kindWords[r.kind] == "":
		p.action, p.msg = "error", "tipo sconosciuto: "+r.kind
	}
	if p.action == "error" {
		return
	}
	if r.code != "" {
		if prev := imp.fileByCode[strings.ToLower(r.code)]; prev != nil {
			p.action, p.msg = "error", fmt.Sprintf("il codice %s è ripetuto (riga %d)", r.code, prev.row.line)
			return
		}
		p.known = imp.byCode[strings.ToLower(r.code)]
	} else {
		if prev := imp.fileByName[strings.ToLower(r.name)]; prev != nil {
			p.action, p.msg = "error", fmt.Sprintf("il nome %s è ripetuto (riga %d)", r.name, prev.row.line)
			return
		}
		p.known = imp.byName[strings.ToLower(r.name)]
	}
	if p.known != nil {
		p.id = p.known.id
	} else {
		p.id = db.NewID()
	}
	if r.code != "" {
		imp.fileByCode[strings.ToLower(r.code)] = p
	}
	imp.fileByName[strings.ToLower(r.name)] = p
	if r.hasManager && r.manager != "" {
		id, ok := imp.memberByEmail(r.manager)
		if !ok {
			p.action, p.msg = "error", "responsabile non trovato: "+r.manager
			return
		}
		p.mgr = id
	}
	if r.hasFinanceRef && r.financeRef != "" {
		id, ok := imp.memberByEmail(r.financeRef)
		if !ok {
			p.action, p.msg = "error", "referente non trovato: "+r.financeRef
			return
		}
		p.fr = id
	}
}

// resolveParentRef trova l'id dell'unità indicata come padre: nel file (se la riga è valida) o già presente, prima per codice e poi per nome.
func (imp *orgImporter) resolveParentRef(ref string) (string, bool) {
	k := strings.ToLower(ref)
	if p := imp.fileByCode[k]; p != nil && p.action != "error" {
		return p.id, true
	}
	if e := imp.byCode[k]; e != nil {
		return e.id, true
	}
	if p := imp.fileByName[k]; p != nil && p.action != "error" {
		return p.id, true
	}
	if e := imp.byName[k]; e != nil {
		return e.id, true
	}
	return "", false
}

// resolveParents risolve il padre di ogni riga (nel file o già presente) e segnala quelli che creerebbero un ciclo.
func (imp *orgImporter) resolveParents() {
	imp.parentOf = map[string]string{}
	for _, e := range imp.byCode {
		if e.parent != nil {
			imp.parentOf[e.id] = *e.parent
		}
	}
	for _, e := range imp.byName {
		if e.parent != nil {
			imp.parentOf[e.id] = *e.parent
		}
	}
	for _, p := range imp.plans {
		if p.action == "error" || !p.row.hasParent {
			continue
		}
		if p.row.parent == "" {
			delete(imp.parentOf, p.id)
			imp.parents[p] = ""
			continue
		}
		pid, ok := imp.resolveParentRef(p.row.parent)
		if !ok {
			p.action, p.msg = "error", "unità padre non trovata: "+p.row.parent
			continue
		}
		imp.parentOf[p.id] = pid
		imp.parents[p] = pid
	}
	for _, p := range imp.plans {
		if p.action == "error" || !p.row.hasParent {
			continue
		}
		seen := map[string]bool{p.id: true}
		for at := imp.parentOf[p.id]; at != ""; at = imp.parentOf[at] {
			if seen[at] {
				p.action, p.msg = "error", "il padre indicato crea un ciclo"
				break
			}
			seen[at] = true
		}
	}
}

// changed dice se la riga cambia qualcosa dell'unità già presente (nome, tipo, padre, responsabile, referente).
func (imp *orgImporter) changed(p *orgPlan) bool {
	changed := p.row.name != p.known.name
	if p.row.hasKind && p.row.kind != "" && kindWords[p.row.kind] != p.known.kind {
		changed = true
	}
	if pid, ok := imp.parents[p]; ok {
		cur := ""
		if p.known.parent != nil {
			cur = *p.known.parent
		}
		if pid != cur {
			changed = true
		}
	}
	if p.mgr != "" && (p.known.manager == nil || *p.known.manager != p.mgr) {
		changed = true
	}
	if p.fr != "" {
		changed = true
	}
	return changed
}

// classify assegna a ogni riga valida l'azione (crea, aggiorna, invariata) e conta nel rapporto azioni ed errori.
func (imp *orgImporter) classify(rep *OrgImportReport) {
	for _, p := range imp.plans {
		if p.action == "error" {
			rep.Errors++
			continue
		}
		switch {
		case p.known == nil:
			p.action = "create"
		case imp.changed(p):
			p.action = "update"
		default:
			p.action = "unchanged"
		}
		switch p.action {
		case "create":
			rep.Create++
		case "update":
			rep.Update++
		default:
			rep.Unchanged++
		}
	}
}

// write applica le righe: prima si creano e aggiornano le unità (senza padre), poi i padri, poi i referenti della finanza.
func (imp *orgImporter) write(ctx context.Context, q *structuresql.Queries) error {
	for _, p := range imp.plans {
		kind := "department"
		if p.row.kind != "" {
			kind = kindWords[p.row.kind]
		}
		switch p.action {
		case "create":
			if err := q.ImportCreateUnit(ctx, structuresql.ImportCreateUnitParams{ID: p.id, Name: p.row.name, Kind: kind,
				Code: emptyToNil(&p.row.code), ManagerID: emptyToNil(&p.mgr)}); err != nil {
				if isUnique(err) {
					return engine.Duplicate("csv", "riga %d: il codice è già usato", p.row.line)
				}
				return err
			}
		case "update":
			if err := q.ImportUpdateUnit(ctx, structuresql.ImportUpdateUnitParams{ID: p.id, Name: p.row.name,
				SetKind: p.row.hasKind && p.row.kind != "", NewKind: kind, NewCode: p.row.code, NewManager: p.mgr}); err != nil {
				return err
			}
		}
	}
	// I padri: si applicano in ordine di profondità per non far scattare il controllo dei cicli
	// su uno stato intermedio (il risultato finale è già verificato aciclico).
	for _, p := range imp.plans {
		if pid, ok := imp.parents[p]; ok && (p.action == "create" || p.action == "update") {
			if err := q.ImportSetParent(ctx, structuresql.ImportSetParentParams{ID: p.id, ParentID: emptyToNil(&pid)}); err != nil {
				return engine.InvalidParams("validation.finance.csv_row_error", "csv", map[string]any{"row": p.row.line, "detail": err.Error()}, "riga %d: %v", p.row.line, err)
			}
		}
	}
	for _, p := range imp.plans {
		if p.fr != "" {
			if err := q.ImportMarkFinanceRef(ctx, structuresql.ImportMarkFinanceRefParams{UnitID: p.id, MemberID: p.fr}); err != nil {
				return err
			}
		}
	}
	return nil
}
