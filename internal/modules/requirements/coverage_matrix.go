package requirements

import (
	"context"
	"encoding/csv"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Matrice di tracciabilità

// MatrixColumn è un impatto (applicazione) della richiesta.
type MatrixColumn struct {
	ImpactID    string `json:"impact_id"`
	ImpactKey   string `json:"impact_key"`
	Application string `json:"application"`
	Team        string `json:"team"`
	Phase       string `json:"phase"`
}

// MatrixCell è lo stato di un requisito su un impatto.
type MatrixCell struct {
	Status           string  `json:"status"`
	ExceptionKey     string  `json:"exception_key,omitempty"`
	ExpiresOn        *string `json:"expires_on,omitempty"`
	ExceptionExpired bool    `json:"exception_expired,omitempty"`
	VerifiedBy       *string `json:"verified_by,omitempty"`
	VerifiedAt       *string `json:"verified_at,omitempty"`
}

// MatrixRow è un requisito con le sue celle, allineate alle colonne (nil = non si applica).
type MatrixRow struct {
	ID        string        `json:"id"`
	Key       string        `json:"key"`
	Title     string        `json:"title"`
	Scope     string        `json:"scope"`
	Category  string        `json:"category"`
	Stage     string        `json:"stage"`
	Phase     string        `json:"phase"`
	Origin    string        `json:"origin"`
	Method    string        `json:"method"`
	ImpactKey string        `json:"impact_key,omitempty"`
	Status    string        `json:"status"` // il peggiore tra le celle visibili
	Cells     []*MatrixCell `json:"cells"`
}

// Matrix è la matrice di tracciabilità di una richiesta (o di un solo impatto).
type Matrix struct {
	Request    engine.LinkedElement `json:"request"`
	Impact     string               `json:"impact,omitempty"`
	Columns    []MatrixColumn       `json:"columns"`
	Rows       []MatrixRow          `json:"rows"`
	Summary    Summary              `json:"summary"`
	Teams      []string             `json:"teams"`
	Categories []string             `json:"categories"`
	Statuses   map[string]string    `json:"statuses"`
	// Righe che rispettano i filtri (tutte, anche quelle fuori pagina), da dove parte la pagina e se
	// ce ne sono altre dopo: il riepilogo (Summary) riguarda sempre tutta la matrice.
	TotalRows int  `json:"total_rows"`
	Offset    int  `json:"offset"`
	More      bool `json:"more"`
	Can       struct {
		Create bool `json:"create"`
	} `json:"can"`
}

// MatrixFilter filtra la matrice: team delle colonne, categoria e stato delle righe.
type MatrixFilter struct {
	Team, Category, Status string
	// Limit > 0 pagina le righe (per requisito) dall'Offset; 0 = tutte. Per richieste e progetti.
	Limit, Offset int
}

// MatrixScope applica i controlli di accesso comuni alla matrice, al suo CSV e alla
// diagnosi amministrativa senza dover materializzare tutte le righe per ogni persona.
func (s *Service) MatrixScope(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, *engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, nil, err
	}
	var req *engine.Element // la richiesta, oppure il progetto
	switch el.TypeKey {
	case RequestType, ProjectType:
		req = el
	case ImpactType, WorkPackageType:
		if req, err = s.eng.Get(ctx, tx, reader(actor.MemberID), sqlval.Deref(el.ParentID)); err != nil {
			return nil, nil, err
		}
	default:
		return nil, nil, engine.InvalidCode("validation.requirements.matrix_element", "element", "la matrice dei requisiti è della richiesta, dell'impatto, del progetto o del work package")
	}
	return el, req, nil
}

// Matrix costruisce la matrice per una richiesta o per un impatto (solo la sua colonna).
func (s *Service) Matrix(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, flt MatrixFilter) (*Matrix, error) {
	el, req, err := s.MatrixScope(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	single := el.TypeKey == ImpactType || el.TypeKey == WorkPackageType // la matrice di un solo impatto o work package
	today := s.today()
	m := &Matrix{Request: engine.LinkedElement{ID: req.ID, Key: req.Key, Title: req.Title, Type: req.TypeKey, TypeName: req.TypeName,
		State: req.State, StateCategory: req.StateCategory}, Columns: []MatrixColumn{}, Rows: []MatrixRow{},
		Teams: []string{}, Categories: []string{}, Statuses: StatusLabels}
	if single {
		m.Impact = el.Key
	}
	// Colonne: gli impatti attivi della richiesta, oppure i work package attivi del progetto (anche
	// senza requisiti), nell'ordine.
	all, err := s.matrixColumns(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	colIdx := fillMatrixColumns(m, all, el, single, flt)
	if flt.Limit > 0 && el.TypeKey == RequestType {
		return s.matrixPage(ctx, tx, actor, req, el, m, colIdx, all, flt, today)
	}
	where := "x.request_id = $1 and x.project_id is null"
	if req.TypeKey == ProjectType {
		where = "x.project_id = $1"
	}
	rows, err := s.loadCells(ctx, tx, where, req.ID)
	if err != nil {
		return nil, err
	}
	byReq, order, inScope := buildMatrixRows(m, rows, colIdx, today)
	slices.Sort(m.Categories)
	finishMatrixRows(m, byReq, order, single, flt)
	if single {
		m.Summary = summarize(inScope, today, true)
	} else {
		m.Summary = summarize(rows, today, false)
	}
	m.TotalRows = len(m.Rows)
	if el.TypeKey == ProjectType && flt.Limit > 0 {
		lo := min(max(flt.Offset, 0), m.TotalRows)
		hi := lo + min(flt.Limit, m.TotalRows-lo)
		m.Rows, m.More = m.Rows[lo:hi], hi < m.TotalRows
	}
	m.Can.Create, err = s.canCreate(ctx, tx, actor, req, el)
	return m, err
}

// fillMatrixColumns sceglie le colonne che si mostrano (impatto unico, filtro per team), raccoglie i team e restituisce l'indice di colonna di ogni impatto.
func fillMatrixColumns(m *Matrix, all []MatrixColumn, el *engine.Element, single bool, flt MatrixFilter) map[string]int {
	colIdx := map[string]int{}
	for _, c := range all {
		if c.Team != "" && !slices.Contains(m.Teams, c.Team) {
			m.Teams = append(m.Teams, c.Team)
		}
		if single && c.ImpactID != el.ID {
			continue
		}
		if flt.Team != "" && !strings.EqualFold(c.Team, flt.Team) {
			continue
		}
		colIdx[c.ImpactID] = len(m.Columns)
		m.Columns = append(m.Columns, c)
	}
	slices.Sort(m.Teams)
	return colIdx
}

// buildMatrixRows ordina le celle in righe per requisito (con le categorie incontrate) e restituisce anche le celle nel perimetro mostrato.
func buildMatrixRows(m *Matrix, rows []cellRow, colIdx map[string]int, today time.Time) (map[string]*MatrixRow, []string, []cellRow) {
	byReq := map[string]*MatrixRow{}
	var order []string
	inScope := []cellRow{}
	for _, r := range rows {
		if r.Category != "" && !slices.Contains(m.Categories, r.Category) {
			m.Categories = append(m.Categories, r.Category)
		}
		row, ok := byReq[r.ReqID]
		if !ok {
			row = &MatrixRow{ID: r.ReqID, Key: r.ReqKey, Title: r.Title, Scope: r.Scope, Category: r.Category, Stage: r.Stage,
				Phase: r.Phase, Origin: r.Origin, Method: r.Method, Cells: make([]*MatrixCell, len(m.Columns))}
			byReq[r.ReqID] = row
			order = append(order, r.ReqID)
		}
		if r.Scope == "application" && r.hasCell() {
			row.ImpactKey = r.ImpactKey
		}
		i, ok := colIdx[r.ImpactID]
		if !ok || !r.hasCell() {
			continue
		}
		c := &MatrixCell{Status: r.status(today), ExceptionKey: r.ExceptionKey, ExceptionExpired: r.exceptionExpired(today), VerifiedBy: r.VerifiedBy}
		if r.ExpiresOn != nil {
			d := r.ExpiresOn.Format(time.DateOnly)
			c.ExpiresOn = &d
		}
		if r.VerifiedAt != nil {
			d := r.VerifiedAt.UTC().Format(time.RFC3339)
			c.VerifiedAt = &d
		}
		row.Cells[i] = c
		inScope = append(inScope, r)
	}
	return byReq, order, inScope
}

// finishMatrixRows calcola lo stato di ogni riga (il peggiore tra le celle visibili), toglie quelle che non si mostrano e applica i filtri.
func finishMatrixRows(m *Matrix, byReq map[string]*MatrixRow, order []string, single bool, flt MatrixFilter) {
	for _, id := range order {
		row := byReq[id]
		visible := 0
		row.Status = ""
		for _, c := range row.Cells {
			if c == nil || c.Status == "not_applicable" {
				continue
			}
			if visible == 0 || statusRank[c.Status] < statusRank[row.Status] {
				row.Status = c.Status
			}
			visible++
		}
		if row.Stage == StageNotApplicable {
			row.Status = "not_applicable"
		} else if visible == 0 {
			// Un requisito di applicazione di un impatto escluso (filtri, impatto annullato) non
			// si mostra; uno di progetto senza celle sì, con lo stato del suo stadio.
			if row.Scope == "application" || (single && len(m.Columns) > 0) {
				continue
			}
			row.Status = stageStatus(row.Stage)
		}
		if flt.Category != "" && !strings.EqualFold(row.Category, flt.Category) {
			continue
		}
		if flt.Status != "" && !rowHasStatus(row, flt.Status) {
			continue
		}
		m.Rows = append(m.Rows, *row)
	}
}

// matrixColumns sono gli impatti attivi della richiesta, oppure i work package attivi del progetto (anche
// senza requisiti), nell'ordine.
func (s *Service) matrixColumns(ctx context.Context, tx pgx.Tx, req *engine.Element) ([]MatrixColumn, error) {
	q := reqsql.New(tx)
	if req.TypeKey == ProjectType {
		rows, err := q.MatrixWorkPackageColumns(ctx, req.ID)
		out := make([]MatrixColumn, len(rows))
		for i, r := range rows {
			out[i] = MatrixColumn(r)
		}
		return out, err
	}
	rows, err := q.MatrixImpactColumns(ctx, req.ID)
	out := make([]MatrixColumn, len(rows))
	for i, r := range rows {
		out[i] = MatrixColumn(r)
	}
	return out, err
}

func rowHasStatus(r *MatrixRow, status string) bool {
	if r.Status == status {
		return true
	}
	for _, c := range r.Cells {
		if c != nil && c.Status == status {
			return true
		}
	}
	return false
}

var scopeLabels = map[string]string{"project": "Progetto", "application": "Applicazione"}

// WriteCSV scrive la matrice con separatore ";" e BOM per Excel.
func (m *Matrix) WriteCSV(w io.Writer) error {
	if _, err := io.WriteString(w, "\xEF\xBB\xBF"); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	head := []string{"Requisito", "Titolo", "Ambito", "Categoria", "Origine", "Fase", "Stato"}
	for _, c := range m.Columns {
		head = append(head, c.ImpactKey+" "+c.Application)
	}
	if err := cw.Write(head); err != nil {
		return err
	}
	for _, r := range m.Rows {
		line := []string{r.Key, r.Title, scopeLabels[r.Scope], r.Category, originNames[r.Origin], r.Phase, StatusLabels[r.Status]}
		for _, c := range r.Cells {
			v := ""
			if c != nil {
				v = StatusLabels[c.Status]
				if c.Status == "waived" && c.ExpiresOn != nil {
					v += " fino al " + *c.ExpiresOn
				}
			}
			line = append(line, v)
		}
		if err := cw.Write(line); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
