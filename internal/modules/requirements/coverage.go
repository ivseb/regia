package requirements

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements/internal/reqsql"
)

// Copertura dei requisiti: le celle della matrice (requisito × impatto) con lo stato
// calcolato. Servono ai fatti delle condizioni, al gate di rilascio, alla matrice e
// all'API delle pipeline: una sola lettura, piccola (decine di righe per richiesta).

// cellRow è un requisito con una sua cella (o senza celle: requisito di progetto su una
// richiesta ancora senza impatti).
type cellRow struct {
	RequestID                string
	ReqID, ReqKey, Title     string
	Scope, Category, Stage   string
	Phase, Origin, Method    string
	ImpactID, ImpactKey      string
	Application, AppID       string
	TeamID, Team             string
	ImpactCat, ImpactDeleted string
	Status, Progress         string
	ExceptionID              *string
	ExceptionKey             string
	ExceptionStage           string
	ExpiresOn                *time.Time
	ImplementedByID          *string
	ImplementedBy            *string
	ImplementedAt            *time.Time
	VerifiedByID             *string
	VerifiedBy               *string
	VerifiedAt               *time.Time
	CellID                   string
}

const selectCells = `
	select coalesce(x.request_id::text, ''), x.element_id::text, re.ref, re.title, x.scope, x.category, x.stage, coalesce(ro.name, ''),
	       x.origin, x.verification_method,
	       coalesce(c.target_element_id::text, ''), coalesce(ie.ref, ''), coalesce(ap.title, ''), coalesce(ap.id::text, ''),
	       coalesce(t.id::text, ''), coalesce(t.name, ''), coalesce(io.category, ''), case when ie.deleted_at is null then '' else 'x' end,
	       coalesce(c.status, ''), coalesce(c.progress, ''), c.exception_id::text,
	       coalesce(ee.ref, ''), coalesce(ex.stage, ''), ex.expires_on,
	       c.implemented_by::text, im.display_name, c.implemented_at, c.verified_by::text, vm.display_name, c.verified_at, coalesce(c.id::text, '')
	from ext_requirement x
	join elements re on re.tenant_id = x.tenant_id and re.id = x.element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
	join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
	left join options ro on ro.tenant_id = re.tenant_id and ro.id = re.state_id
	left join applicability c on c.tenant_id = x.tenant_id and c.requirement_element_id = x.element_id
	left join elements ie on (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) and ie.tenant_id = c.tenant_id and ie.id = c.target_element_id
	left join spaces isp on isp.tenant_id = ie.tenant_id and isp.id = ie.space_id
	left join options io on io.tenant_id = ie.tenant_id and io.id = ie.state_id
	left join ext_impact xi on xi.tenant_id = c.tenant_id and xi.element_id = c.target_element_id
	left join ext_work_package xw on xw.tenant_id = c.tenant_id and xw.element_id = c.target_element_id
	left join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = c.tenant_id and ap.id = coalesce(xi.application_id, xw.application_id)
	left join org_units t on t.tenant_id = c.tenant_id and t.id = coalesce(xi.team_id, xw.team_id)
	left join elements ee on (ee.confidential_root_id is null or conf_viewer_ok(ee.confidential_root_id)) and ee.tenant_id = c.tenant_id and ee.id = c.exception_id
	left join spaces es on es.tenant_id = ee.tenant_id and es.id = ee.space_id
	left join ext_exception ex on ex.tenant_id = c.tenant_id and ex.element_id = c.exception_id
	left join members im on im.tenant_id = c.tenant_id and im.id = c.implemented_by
	left join members vm on vm.tenant_id = c.tenant_id and vm.id = c.verified_by`

func (s *Service) loadCells(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]cellRow, error) {
	// Quando si parte dal requisito l'ordine scritto dei join è quello buono e lo si fissa. Con le statistiche ancora
	// quasi vuote (installazione nuova, una valutazione che accende cento voci del catalogo nella stessa transazione)
	// il pianificatore stima una riga per tabella e può annidare elementi × requisiti × celle: decine di secondi e il
	// timeout. Partendo dalla cella (c.target_element_id) decide lui.
	if !strings.HasPrefix(where, "c.") {
		q := reqsql.New(tx)
		limited, err := q.LimitJoinReordering(ctx)
		if err != nil {
			return nil, err
		}
		defer q.RestoreJoinReordering(context.WithoutCancel(ctx), limited.Previous) //nolint:errcheck
	}
	// Il frammento where è scelto da un insieme chiuso (per requisito, per richiesta, per progetto, per impatto) e
	// il resto della select è comune: sqlc non compone i frammenti, e una sola query con filtri facoltativi
	// cambierebbe il piano che qui si guida a mano con l'ordine dei join.
	rows, err := tx.Query(ctx, selectCells+" where "+where+" order by x.scope desc, re.number, ie.number", args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[cellRow])
}

// hasCell: la riga ha una cella su un impatto esistente.
func (r cellRow) hasCell() bool { return r.CellID != "" && r.ImpactID != "" && r.ImpactDeleted == "" }

// relevant: la cella conta (impatto non annullato, requisito e cella applicabili).
func (r cellRow) relevant() bool {
	return r.hasCell() && r.ImpactCat != "cancelled" && r.Status != "not_applicable" && r.Stage != StageNotApplicable
}

// exceptionValid: la deroga della cella è in vigore e non scaduta.
func (r cellRow) exceptionValid(today time.Time) bool {
	return r.ExceptionStage == "approved" && r.ExpiresOn != nil && !r.ExpiresOn.Before(today)
}

// exceptionExpired: la cella aveva una deroga che è scaduta (e non è stata verificata).
func (r cellRow) exceptionExpired(today time.Time) bool {
	if r.ExceptionID == nil || r.Progress == "verified" {
		return false
	}
	return r.ExceptionStage == "expired" || (r.ExceptionStage == "approved" && r.ExpiresOn != nil && r.ExpiresOn.Before(today))
}

// status è lo stato della cella: proposed, open, to_verify, verified, waived, not_applicable.
// Una deroga scaduta conta già come aperta, anche prima che il job la chiuda.
func (r cellRow) status(today time.Time) string {
	switch {
	case r.Status == "not_applicable" || r.Stage == StageNotApplicable:
		return "not_applicable"
	case r.Progress == "verified":
		return "verified"
	case r.Progress == "waived" && r.exceptionValid(today):
		return "waived"
	case r.Progress == "to_verify":
		return "to_verify"
	case r.Stage == StageProposed:
		return "proposed"
	}
	return "open"
}

// stageStatus: lo stato di un requisito senza celle, dal suo stadio.
func stageStatus(stage string) string {
	switch stage {
	case StageProposed:
		return "proposed"
	case StageToVerify:
		return "to_verify"
	case StageVerified:
		return "verified"
	case StageWaived:
		return "waived"
	case StageNotApplicable:
		return "not_applicable"
	}
	return "open"
}

var statusRank = map[string]int{"proposed": 0, "open": 1, "to_verify": 2, "waived": 3, "verified": 4}

// StatusLabels sono le etichette degli stati delle celle (anche per il CSV).
var StatusLabels = map[string]string{
	"proposed": "Da accettare", "open": "Da realizzare", "to_verify": "Da verificare", "verified": "Verificato",
	"waived": "In deroga", "not_applicable": "Non applicabile",
}

// Summary sono i conteggi della copertura (fatti delle condizioni e API di gate).
type Summary struct {
	Total             int           `json:"requirements"`
	Open              int           `json:"open_requirements"`
	ToVerify          int           `json:"requirements_to_verify"`
	Verified          int           `json:"verified_requirements"`
	Waived            int           `json:"waived_requirements"`
	ExpiredExceptions int           `json:"expired_waivers"`
	Ready             bool          `json:"release_ready"`
	Missing           []MissingItem `json:"missing"`
	// MissingTotal: solo nella matrice a pagine, dove Missing si ferma ai primi MatrixMissing:
	// quanti sono in tutto (la pagina mostra solo il numero).
	MissingTotal int `json:"missing_total,omitempty"`
}

// MissingItem è un requisito che ferma il rilascio.
type MissingItem struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	StatusLabel string `json:"status_label"`
	Impact      string `json:"impact,omitempty"`
	Application string `json:"application,omitempty"`
}

// summarize conta per cella (perCell, l'impatto) o per requisito (la richiesta: lo stato
// del requisito è quello della sua cella peggiore).
func summarize(rows []cellRow, today time.Time, perCell bool) Summary {
	sum := Summary{Missing: []MissingItem{}}
	if perCell {
		for _, r := range rows {
			if r.relevant() {
				sum.addRow(r.status(today), r, r.exceptionExpired(today), perCell)
			}
		}
	} else {
		summarizePerRequirement(&sum, rows, today)
	}
	sum.Ready = sum.Open == 0 && sum.ToVerify == 0
	return sum
}

// addRow conta una riga nello stato dato e, se non è a posto, la mette tra le mancanze.
func (sum *Summary) addRow(st string, r cellRow, expired, perCell bool) {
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
		m := MissingItem{Key: r.ReqKey, Title: r.Title, Status: st, StatusLabel: StatusLabels[st]}
		if perCell {
			m.Impact, m.Application = r.ImpactKey, r.Application
		}
		sum.Missing = append(sum.Missing, m)
	}
}

// summarizePerRequirement conta un requisito una volta sola, con lo stato peggiore tra le sue celle.
func summarizePerRequirement(sum *Summary, rows []cellRow, today time.Time) {
	type agg struct {
		row     cellRow
		status  string
		cells   int
		expired bool
	}
	var order []string
	byReq := map[string]*agg{}
	for _, r := range rows {
		a, ok := byReq[r.ReqID]
		if !ok {
			a = &agg{row: r, status: ""}
			byReq[r.ReqID] = a
			order = append(order, r.ReqID)
		}
		if !r.relevant() {
			continue
		}
		st := r.status(today)
		if a.cells == 0 || statusRank[st] < statusRank[a.status] {
			a.status = st
		}
		a.cells++
		a.expired = a.expired || r.exceptionExpired(today)
	}
	for _, id := range order {
		a := byReq[id]
		if a.row.Stage == StageNotApplicable {
			continue
		}
		if a.cells == 0 {
			// Senza celle conta solo un requisito di progetto (non ci sono ancora impatti).
			if a.row.Scope != "project" {
				continue
			}
			a.status = stageStatus(a.row.Stage)
		}
		sum.addRow(a.status, a.row, a.expired, false)
	}
}

// Coverage legge la copertura di una richiesta o di un impatto.
func (s *Service) Coverage(ctx context.Context, tx pgx.Tx, el *engine.Element) (Summary, []cellRow, error) {
	var rows []cellRow
	var err error
	perCell := false
	switch el.TypeKey {
	case RequestType:
		// I requisiti dei progetti (anche se nati dalla richiesta) si contano sul progetto e sui work package.
		rows, err = s.loadCells(ctx, tx, "x.request_id = $1 and x.project_id is null", el.ID)
	case ImpactType, WorkPackageType:
		rows, err = s.loadCells(ctx, tx, "c.target_element_id = $1", el.ID)
		perCell = true
	case ProjectType:
		rows, err = s.loadCells(ctx, tx, "x.project_id = $1", el.ID)
	default:
		return Summary{Missing: []MissingItem{}, Ready: true}, nil, nil
	}
	if err != nil {
		return Summary{}, nil, err
	}
	return summarize(rows, s.today(), perCell), rows, nil
}

func setCoverageFacts(f engine.Facts, sum Summary) {
	f.Set("requirements", sum.Total)
	f.Set("open_requirements", sum.Open)
	f.Set("requirements_to_verify", sum.ToVerify)
	f.Set("verified_requirements", sum.Verified)
	f.Set("waived_requirements", sum.Waived)
	f.Set("expired_waivers", sum.ExpiredExceptions)
	f.Set("release_ready", sum.Ready)
}

type previewSummaries struct{}

// WithRequestPreviews carica in una volta la copertura per le anteprime di «Da fare».
// Il contesto è limitato alla lettura dei prossimi passi, nella stessa transazione e per
// lo stesso attore. Nessun riuso nelle azioni (che rivalutano sempre i requisiti).
func (s *Service) WithRequestPreviews(ctx context.Context, tx pgx.Tx, ids []string) (context.Context, error) {
	if len(ids) == 0 {
		return ctx, nil
	}
	rows, err := s.loadCells(ctx, tx, "x.request_id = any($1::uuid[]) and x.project_id is null", ids)
	if err != nil {
		return nil, err
	}
	byRequest := make(map[string][]cellRow, len(ids))
	for _, row := range rows {
		byRequest[row.RequestID] = append(byRequest[row.RequestID], row)
	}
	sums := make(map[string]Summary, len(ids))
	today := s.today()
	for _, id := range ids {
		sums[id] = summarize(byRequest[id], today, false)
	}
	return context.WithValue(ctx, previewSummaries{}, sums), nil
}

func (s *Service) requestFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	if el.TypeKey == RequestType {
		sums, _ := ctx.Value(previewSummaries{}).(map[string]Summary)
		if sum, ok := sums[el.ID]; ok {
			setCoverageFacts(f, sum)
			return nil
		}
	}
	sum, _, err := s.Coverage(ctx, tx, el)
	if err != nil {
		return err
	}
	setCoverageFacts(f, sum)
	return nil
}

func (s *Service) impactFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	return s.requestFacts(ctx, tx, el, f)
}

var originNames = map[string]string{"prescription": "prescrizione", "catalog": "catalogo", "manual": "manuale", "questionnaire": "questionario"}

func (s *Service) requirementFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	r, err := reqsql.New(tx).RequirementFacts(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	f.Set("stage", r.Stage)
	f.Set("scope", r.Scope, map[string]string{"project": "progetto", "application": "applicazione"}[r.Scope])
	f.Set("origin", r.Origin, originNames[r.Origin])
	f.Set("category", r.Category)
	f.Set("verification", r.VerificationMethod, map[string]string{"manual": "manuale", "evidence": "evidenza", "pentest": "pentest", "audit": "audit"}[r.VerificationMethod])
	return nil
}

// releaseGuard è il controllo del gate di rilascio sull'impatto: tutti i requisiti
// applicabili verificati o coperti da una deroga valida. Il messaggio dice quali mancano.
func (s *Service) releaseGuard(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
	sum, _, err := s.Coverage(ctx, tx, el)
	if err != nil {
		return err
	}
	if sum.Ready {
		return nil
	}
	return engine.InvalidParams("validation.requirements.missing", "requisiti", map[string]any{"detail": missingMessage(sum.Missing)}, "%s", missingMessage(sum.Missing))
}

// MissingMessage è il motivo leggibile dei requisiti mancanti (il gate di rilascio lo mette
// accanto al nome della richiesta e dell'impatto).
func MissingMessage(ms []MissingItem) string { return missingMessage(ms) }

func missingMessage(ms []MissingItem) string {
	const max = 5
	parts := make([]string, 0, max)
	for i, m := range ms {
		if i == max {
			break
		}
		parts = append(parts, fmt.Sprintf("%s «%s» (%s)", m.Key, m.Title, strings.ToLower(m.StatusLabel)))
	}
	msg := fmt.Sprintf("requisiti non verificati né in deroga: %s", strings.Join(parts, ", "))
	if len(ms) > max {
		msg += fmt.Sprintf(" e altri %d", len(ms)-max)
	}
	return msg
}
