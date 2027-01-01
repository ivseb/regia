package finance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/orgcsv"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/db"
)

// ---------------------------------------------------------------------
// Import CSV
// ---------------------------------------------------------------------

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
	rows, err := orgcsv.Parse(data, delim)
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
		rep.Rows = append(rep.Rows, OrgImportRow{Line: p.row.Line, Action: p.action, Code: p.row.Code, Name: p.row.Name, Parent: p.row.Parent, Message: p.msg})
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
	row     orgcsv.Row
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
func newOrgImporter(ctx context.Context, q *structuresql.Queries, rows []orgcsv.Row) (*orgImporter, error) {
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
	case r.Name == "":
		p.action, p.msg = "error", "manca il nome"
	case r.HasKind && r.Kind != "" && kindWords[r.Kind] == "":
		p.action, p.msg = "error", "tipo sconosciuto: "+r.Kind
	}
	if p.action == "error" {
		return
	}
	if r.Code != "" {
		if prev := imp.fileByCode[strings.ToLower(r.Code)]; prev != nil {
			p.action, p.msg = "error", fmt.Sprintf("il codice %s è ripetuto (riga %d)", r.Code, prev.row.Line)
			return
		}
		p.known = imp.byCode[strings.ToLower(r.Code)]
	} else {
		if prev := imp.fileByName[strings.ToLower(r.Name)]; prev != nil {
			p.action, p.msg = "error", fmt.Sprintf("il nome %s è ripetuto (riga %d)", r.Name, prev.row.Line)
			return
		}
		p.known = imp.byName[strings.ToLower(r.Name)]
	}
	if p.known != nil {
		p.id = p.known.id
	} else {
		p.id = db.NewID()
	}
	if r.Code != "" {
		imp.fileByCode[strings.ToLower(r.Code)] = p
	}
	imp.fileByName[strings.ToLower(r.Name)] = p
	if r.HasManager && r.Manager != "" {
		id, ok := imp.memberByEmail(r.Manager)
		if !ok {
			p.action, p.msg = "error", "responsabile non trovato: "+r.Manager
			return
		}
		p.mgr = id
	}
	if r.HasFinanceRef && r.FinanceRef != "" {
		id, ok := imp.memberByEmail(r.FinanceRef)
		if !ok {
			p.action, p.msg = "error", "referente non trovato: "+r.FinanceRef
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
		if p.action == "error" || !p.row.HasParent {
			continue
		}
		if p.row.Parent == "" {
			delete(imp.parentOf, p.id)
			imp.parents[p] = ""
			continue
		}
		pid, ok := imp.resolveParentRef(p.row.Parent)
		if !ok {
			p.action, p.msg = "error", "unità padre non trovata: "+p.row.Parent
			continue
		}
		imp.parentOf[p.id] = pid
		imp.parents[p] = pid
	}
	for _, p := range imp.plans {
		if p.action == "error" || !p.row.HasParent {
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
	changed := p.row.Name != p.known.name
	if p.row.HasKind && p.row.Kind != "" && kindWords[p.row.Kind] != p.known.kind {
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
		if p.row.Kind != "" {
			kind = kindWords[p.row.Kind]
		}
		switch p.action {
		case "create":
			if err := q.ImportCreateUnit(ctx, structuresql.ImportCreateUnitParams{ID: p.id, Name: p.row.Name, Kind: kind,
				Code: emptyToNil(&p.row.Code), ManagerID: emptyToNil(&p.mgr)}); err != nil {
				if isUnique(err) {
					return engine.Duplicate("csv", "riga %d: il codice è già usato", p.row.Line)
				}
				return err
			}
		case "update":
			if err := q.ImportUpdateUnit(ctx, structuresql.ImportUpdateUnitParams{ID: p.id, Name: p.row.Name,
				SetKind: p.row.HasKind && p.row.Kind != "", NewKind: kind, NewCode: p.row.Code, NewManager: p.mgr}); err != nil {
				return err
			}
		}
	}
	// I padri: si applicano in ordine di profondità per non far scattare il controllo dei cicli
	// su uno stato intermedio (il risultato finale è già verificato aciclico).
	for _, p := range imp.plans {
		if pid, ok := imp.parents[p]; ok && (p.action == "create" || p.action == "update") {
			if err := q.ImportSetParent(ctx, structuresql.ImportSetParentParams{ID: p.id, ParentID: emptyToNil(&pid)}); err != nil {
				return engine.InvalidParams("validation.finance.csv_row_error", "csv", map[string]any{"row": p.row.Line, "detail": err.Error()}, "riga %d: %v", p.row.Line, err)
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
