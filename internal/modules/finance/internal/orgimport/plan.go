package orgimport

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Kinds sono le parole del CSV per i tipi, in italiano o con il codice.
var Kinds = map[string]string{"società": "company", "societa": "company", "company": "company",
	"divisione": "division", "area": "division", "division": "division",
	"reparto": "department", "department": "department", "ufficio": "department",
	"programma": "program", "program": "program"}

// existing è un'unità già presente nell'organizzazione, come la vede l'importazione.
type existing struct {
	id, name, kind string
	code, parent   *string
	manager        *string
}

// Plan è l'esito dell'analisi di una riga del file: l'azione prevista, l'id (provvisorio se nuova) e i riferimenti risolti.
type Plan struct {
	Row     Row
	Action  string // create | update | unchanged | error
	Msg     string
	id      string
	known   *existing
	mgr, fr string
}

// Import tiene lo stato dell'importazione dell'organizzazione: le unità presenti, le righe del file e le
// relazioni di padre ipotizzate a importazione finita.
type Import struct {
	ctx            context.Context
	q              *structuresql.Queries
	byCode, byName map[string]*existing
	Plans          []*Plan
	// Quante righe per azione.
	Create, Update, Unchanged, Errors int
	fileByCode, fileByName            map[string]*Plan
	parentOf                          map[string]string // id → id padre (stato finale ipotizzato)
	parents                           map[*Plan]string
}

// Analyze legge le unità attive per codice e per nome e decide che cosa fare di ogni riga del file. Non scrive.
func Analyze(ctx context.Context, q *structuresql.Queries, rows []Row) (*Import, error) {
	curRows, err := q.ActiveUnitsForImport(ctx)
	if err != nil {
		return nil, err
	}
	byCode, byName := map[string]*existing{}, map[string]*existing{}
	for _, r := range curRows {
		e := &existing{id: r.ID, name: r.Name, kind: r.Kind, code: r.Code, parent: r.ParentID, manager: r.ManagerID}
		if e.code != nil {
			byCode[strings.ToLower(*e.code)] = e
		}
		byName[strings.ToLower(e.name)] = e
	}
	plans := make([]*Plan, len(rows))
	for i, r := range rows {
		plans[i] = &Plan{Row: r}
	}
	imp := &Import{ctx: ctx, q: q, byCode: byCode, byName: byName, Plans: plans,
		fileByCode: map[string]*Plan{}, fileByName: map[string]*Plan{}, parents: map[*Plan]string{}}
	// Prima passata: validazione e riconoscimento. Le unità nuove hanno un id provvisorio.
	for _, p := range imp.Plans {
		imp.planRow(p)
	}
	imp.resolveParents()
	imp.classify()
	return imp, nil
}

// memberByEmail trova il membro attivo con l'email indicata.
func (imp *Import) memberByEmail(email string) (string, bool) {
	id, err := imp.q.ActiveMemberByEmail(imp.ctx, &email)
	return id, err == nil
}

// planRow valida la riga (nome, tipo, ripetizioni nel file, responsabile e referente) e riconosce l'unità già presente; gli errori finiscono in p.Msg.
func (imp *Import) planRow(p *Plan) {
	r := p.Row
	switch {
	case r.Name == "":
		p.Action, p.Msg = "error", "manca il nome"
	case r.HasKind && r.Kind != "" && Kinds[r.Kind] == "":
		p.Action, p.Msg = "error", "tipo sconosciuto: "+r.Kind
	}
	if p.Action == "error" {
		return
	}
	if r.Code != "" {
		if prev := imp.fileByCode[strings.ToLower(r.Code)]; prev != nil {
			p.Action, p.Msg = "error", fmt.Sprintf("il codice %s è ripetuto (riga %d)", r.Code, prev.Row.Line)
			return
		}
		p.known = imp.byCode[strings.ToLower(r.Code)]
	} else {
		if prev := imp.fileByName[strings.ToLower(r.Name)]; prev != nil {
			p.Action, p.Msg = "error", fmt.Sprintf("il nome %s è ripetuto (riga %d)", r.Name, prev.Row.Line)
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
			p.Action, p.Msg = "error", "responsabile non trovato: "+r.Manager
			return
		}
		p.mgr = id
	}
	if r.HasFinanceRef && r.FinanceRef != "" {
		id, ok := imp.memberByEmail(r.FinanceRef)
		if !ok {
			p.Action, p.Msg = "error", "referente non trovato: "+r.FinanceRef
			return
		}
		p.fr = id
	}
}

// resolveParentRef trova l'id dell'unità indicata come padre: nel file (se la riga è valida) o già presente, prima per codice e poi per nome.
func (imp *Import) resolveParentRef(ref string) (string, bool) {
	k := strings.ToLower(ref)
	if p := imp.fileByCode[k]; p != nil && p.Action != "error" {
		return p.id, true
	}
	if e := imp.byCode[k]; e != nil {
		return e.id, true
	}
	if p := imp.fileByName[k]; p != nil && p.Action != "error" {
		return p.id, true
	}
	if e := imp.byName[k]; e != nil {
		return e.id, true
	}
	return "", false
}

// resolveParents risolve il padre di ogni riga (nel file o già presente) e segnala quelli che creerebbero un ciclo.
func (imp *Import) resolveParents() {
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
	for _, p := range imp.Plans {
		if p.Action == "error" || !p.Row.HasParent {
			continue
		}
		if p.Row.Parent == "" {
			delete(imp.parentOf, p.id)
			imp.parents[p] = ""
			continue
		}
		pid, ok := imp.resolveParentRef(p.Row.Parent)
		if !ok {
			p.Action, p.Msg = "error", "unità padre non trovata: "+p.Row.Parent
			continue
		}
		imp.parentOf[p.id] = pid
		imp.parents[p] = pid
	}
	for _, p := range imp.Plans {
		if p.Action == "error" || !p.Row.HasParent {
			continue
		}
		seen := map[string]bool{p.id: true}
		for at := imp.parentOf[p.id]; at != ""; at = imp.parentOf[at] {
			if seen[at] {
				p.Action, p.Msg = "error", "il padre indicato crea un ciclo"
				break
			}
			seen[at] = true
		}
	}
}

// changed dice se la riga cambia qualcosa dell'unità già presente (nome, tipo, padre, responsabile, referente).
func (imp *Import) changed(p *Plan) bool {
	changed := p.Row.Name != p.known.name
	if p.Row.HasKind && p.Row.Kind != "" && Kinds[p.Row.Kind] != p.known.kind {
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

// classify assegna a ogni riga valida l'azione (crea, aggiorna, invariata) e conta azioni ed errori.
func (imp *Import) classify() {
	for _, p := range imp.Plans {
		if p.Action == "error" {
			imp.Errors++
			continue
		}
		switch {
		case p.known == nil:
			p.Action = "create"
		case imp.changed(p):
			p.Action = "update"
		default:
			p.Action = "unchanged"
		}
		switch p.Action {
		case "create":
			imp.Create++
		case "update":
			imp.Update++
		default:
			imp.Unchanged++
		}
	}
}

// Write applica le righe: prima si creano e aggiornano le unità (senza padre), poi i padri, poi i referenti della finanza.
func (imp *Import) Write(ctx context.Context, q *structuresql.Queries) error {
	for _, p := range imp.Plans {
		kind := "department"
		if p.Row.Kind != "" {
			kind = Kinds[p.Row.Kind]
		}
		switch p.Action {
		case "create":
			if err := q.ImportCreateUnit(ctx, structuresql.ImportCreateUnitParams{ID: p.id, Name: p.Row.Name, Kind: kind,
				Code: sqlval.OptionalString(p.Row.Code), ManagerID: sqlval.OptionalString(p.mgr)}); err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					return engine.Duplicate("csv", "riga %d: il codice è già usato", p.Row.Line)
				}
				return err
			}
		case "update":
			if err := q.ImportUpdateUnit(ctx, structuresql.ImportUpdateUnitParams{ID: p.id, Name: p.Row.Name,
				SetKind: p.Row.HasKind && p.Row.Kind != "", NewKind: kind, NewCode: p.Row.Code, NewManager: p.mgr}); err != nil {
				return err
			}
		}
	}
	// I padri: si applicano in ordine di profondità per non far scattare il controllo dei cicli
	// su uno stato intermedio (il risultato finale è già verificato aciclico).
	for _, p := range imp.Plans {
		if pid, ok := imp.parents[p]; ok && (p.Action == "create" || p.Action == "update") {
			if err := q.ImportSetParent(ctx, structuresql.ImportSetParentParams{ID: p.id, ParentID: sqlval.OptionalString(pid)}); err != nil {
				return engine.InvalidParams("validation.finance.csv_row_error", "csv", map[string]any{"row": p.Row.Line, "detail": err.Error()}, "riga %d: %v", p.Row.Line, err)
			}
		}
	}
	for _, p := range imp.Plans {
		if p.fr != "" {
			if err := q.ImportMarkFinanceRef(ctx, structuresql.ImportMarkFinanceRefParams{UnitID: p.id, MemberID: p.fr}); err != nil {
				return err
			}
		}
	}
	return nil
}
