package requirements

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements/internal/reqsql"
)

// Matrice a pagine (benchmark 2026-11-24, 300 requisiti × 30 impatti = 9.000 celle: 681 ms e
// 1,3 MB). La matrice intera si calcola in SQL a livello di requisito (300 righe invece di
// 9.000), con le stesse regole di cellRow.status e di summarize; il dettaglio delle celle si
// legge solo per i requisiti della pagina. Il riepilogo riguarda sempre tutta la matrice.

// reqAgg è un requisito con lo stato aggregato delle sue celle: sulle celle visibili (impatto tra le colonne)
// non «non applicabili» contano Visible e il peggior grado Worst, Present sono gli stati presenti (anche «non
// applicabili», per il filtro per stato); sulle celle pertinenti al riepilogo Cells, WorstCell e Expired (una
// deroga scaduta).
type reqAgg = reqsql.RequirementAggregatesRow

// MatrixMissing: requisiti mancanti elencati nel riepilogo della matrice a pagine.
const MatrixMissing = 25

// statusByRank: i gradi di stato (statusRank) in ordine.
var statusByRank = []string{"proposed", "open", "to_verify", "waived", "verified"}

func (s *Service) loadAggs(ctx context.Context, tx pgx.Tx, requestID string, today time.Time, live, visible []string) ([]reqAgg, error) {
	// L'aggregazione sulle celle gira su poche colonne (ordinare 9.000 righe larghe costava 16 ms);
	// requisito, chiave e fase si uniscono dopo, sulle 300 righe già aggregate. Le celle si leggono solo
	// sugli impatti vivi della richiesta (live: gli id delle colonne senza il filtro per team, già letti da
	// Matrix): non annullati e non cancellati, quindi senza un join per cella su impatto, stato, ext_impact
	// e team (9.000 celle: da 40 a 20 ms).
	return reqsql.New(tx).RequirementAggregates(ctx, reqsql.RequirementAggregatesParams{RequestID: requestID, Today: today, LiveIds: live, VisibleIds: visible})
}

// matrixPage è Matrix con le righe a pagine: m ha già colonne e team, colIdx le colonne per impatto.
func (s *Service) matrixPage(ctx context.Context, tx pgx.Tx, actor engine.Actor, req, el *engine.Element, m *Matrix,
	colIdx map[string]int, live []MatrixColumn, flt MatrixFilter, today time.Time) (*Matrix, error) {
	liveIDs, visibleIDs := make([]string, len(live)), make([]string, 0, len(colIdx))
	for i, c := range live {
		liveIDs[i] = c.ImpactID
		if _, ok := colIdx[c.ImpactID]; ok {
			visibleIDs = append(visibleIDs, c.ImpactID)
		}
	}
	aggs, err := s.loadAggs(ctx, tx, req.ID, today, liveIDs, visibleIDs)
	if err != nil {
		return nil, err
	}
	sum, all := filterMatrixRows(aggs, m, flt)
	slices.Sort(m.Categories)
	sum.Ready = sum.Open == 0 && sum.ToVerify == 0
	// L'elenco dei mancanti in una matrice da 300 requisiti pesa quanto la metà della risposta e la
	// pagina ne mostra solo il numero: si manda l'inizio e il totale.
	if len(sum.Missing) > MatrixMissing {
		sum.MissingTotal, sum.Missing = len(sum.Missing), sum.Missing[:MatrixMissing]
	}
	m.Summary = sum
	m.TotalRows = len(all)
	lo := min(max(flt.Offset, 0), len(all))
	hi := min(lo+flt.Limit, len(all))
	m.Offset, m.More = lo, hi < len(all)
	m.Rows = all[lo:hi]
	if err := s.matrixCells(ctx, tx, m, colIdx, today); err != nil {
		return nil, err
	}
	m.Can.Create, err = s.canCreate(ctx, tx, actor, req, el)
	return m, err
}

// filterMatrixRows riepiloga i requisiti (lo stato di ciascuno è quello della sua cella peggiore), raccoglie le categorie e tiene le righe che passano i filtri.
func filterMatrixRows(aggs []reqAgg, m *Matrix, flt MatrixFilter) (Summary, []MatrixRow) {
	sum := Summary{Missing: []MissingItem{}}
	all := []MatrixRow{}
	for _, a := range aggs {
		if a.Category != "" && !slices.Contains(m.Categories, a.Category) {
			m.Categories = append(m.Categories, a.Category)
		}
		// Riepilogo: lo stato del requisito è quello della sua cella peggiore; senza celle conta solo
		// un requisito di progetto (non ci sono ancora impatti), con lo stato del suo stadio.
		if a.Stage != StageNotApplicable {
			switch {
			case a.Cells > 0:
				addToSummary(&sum, a, statusByRank[a.WorstCell], a.Expired)
			case a.Scope == "project":
				addToSummary(&sum, a, stageStatus(a.Stage), false)
			}
		}
		status := ""
		switch {
		case a.Stage == StageNotApplicable:
			status = "not_applicable"
		case a.Visible == 0:
			// Un requisito di applicazione di un impatto escluso non si mostra; uno di progetto
			// senza celle sì, con lo stato del suo stadio.
			if a.Scope == "application" {
				continue
			}
			status = stageStatus(a.Stage)
		default:
			status = statusByRank[a.Worst]
		}
		if flt.Category != "" && !strings.EqualFold(a.Category, flt.Category) {
			continue
		}
		if flt.Status != "" && status != flt.Status && !slices.Contains(a.Present, flt.Status) {
			continue
		}
		all = append(all, MatrixRow{ID: a.ID, Key: a.Key, Title: a.Title, Scope: a.Scope, Category: a.Category, Stage: a.Stage,
			Phase: a.Phase, Origin: a.Origin, Method: a.Method, Status: status, Cells: make([]*MatrixCell, len(m.Columns))})
	}
	return sum, all
}

// matrixCells completa le righe della pagina con le celle (stato, deroga, chi ha verificato).
func (s *Service) matrixCells(ctx context.Context, tx pgx.Tx, m *Matrix, colIdx map[string]int, today time.Time) error {
	if len(m.Rows) == 0 {
		return nil
	}
	ids := make([]string, len(m.Rows))
	byID := make(map[string]*MatrixRow, len(m.Rows))
	for i := range m.Rows {
		ids[i] = m.Rows[i].ID
		byID[m.Rows[i].ID] = &m.Rows[i]
	}
	full, err := s.loadCells(ctx, tx, "x.element_id = any($1::uuid[])", ids)
	if err != nil {
		return err
	}
	for _, r := range full {
		row := byID[r.ReqID]
		if row == nil {
			continue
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
	}
	return nil
}

// addToSummary conta un requisito nel riepilogo con il suo stato; i non applicabili non contano e i non chiusi finiscono tra i mancanti.
func addToSummary(sum *Summary, a reqAgg, st string, expired bool) {
	if st == "not_applicable" {
		return
	}
	sum.Total++
	switch st {
	case "proposed", "open":
		sum.Open++
	case "to_verify":
		sum.ToVerify++
	case "verified":
		sum.Verified++
	case "waived":
		sum.Waived++
	}
	if expired {
		sum.ExpiredExceptions++
	}
	if st != "verified" && st != "waived" {
		sum.Missing = append(sum.Missing, MissingItem{Key: a.Key, Title: a.Title, Status: st, StatusLabel: StatusLabels[st]})
	}
}
