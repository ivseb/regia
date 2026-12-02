package testmgmt

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Regressione per rischio (docs/sviluppo/test-management.md «Regressione per rischio»): per un
// ciclo di test Regia propone i casi da aggiungere, con un punteggio e i motivi, senza AI. I
// segnali, uno per tipo e per caso:
//   - changed: il caso verifica un elemento cambiato nella versione del ciclo (o il suo genitore);
//   - files: il caso verifica un elemento i cui commit hanno toccato file cambiati adesso;
//   - failed: l'ultima esecuzione conclusa del caso, negli ultimi 90 giorni, è fallita o bloccata;
//   - bugs: il caso verifica bug aperti;
//   - dependent: il caso è di un'applicazione che dipende da quella del ciclo (grafo);
//   - application: il caso è dell'applicazione del ciclo (pesa poco e da solo non basta).
// L'AI (funzione «regressione», facoltativa) ordina e spiega; le proposte si conservano in
// test_regression_proposals e la persona sceglie quali aggiungere al ciclo.

// Pesi dei segnali.
const (
	riskChanged     = 5
	riskFiles       = 4
	riskFailed      = 3
	riskBug         = 2
	riskBugMax      = 4
	riskDependent   = 2
	riskDependentFr = 1 // dipendente non diretta
	riskApplication = 1

	// MaxRegression è il tetto di casi proposti.
	MaxRegression    = 40
	failedLookback   = 90 * 24 * time.Hour
	maxRegressionIDs = 5000
)

// Tipi di motivo.
const (
	ReasonChanged     = "changed"
	ReasonFiles       = "files"
	ReasonFailed      = "failed"
	ReasonBugs        = "bugs"
	ReasonDependent   = "dependent"
	ReasonApplication = "application"
)

// RiskReason è un motivo del punteggio. Il testo lo compone chi lo mostra, nella sua lingua.
type RiskReason struct {
	Kind   string     `json:"kind"`
	Points int        `json:"points"`
	Ref    string     `json:"ref,omitempty"`   // elemento cambiato, bug o applicazione
	Title  string     `json:"title,omitempty"` // il suo titolo
	Path   string     `json:"path,omitempty"`  // primo file in comune
	More   int        `json:"more,omitempty"`  // altri elementi o file oltre il primo
	At     *time.Time `json:"at,omitempty"`    // ultimo fallimento
	Via    string     `json:"via,omitempty"`   // relazione nel grafo
	Level  int        `json:"level,omitempty"` // distanza nel grafo
}

// Describe è il motivo in una riga, in italiano: è il dato che riceve il modello (l'interfaccia
// compone il testo nella lingua di chi guarda).
func (r RiskReason) Describe() string {
	more := ""
	if r.More > 0 {
		more = fmt.Sprintf(" (e altri %d)", r.More)
	}
	switch r.Kind {
	case ReasonChanged:
		return fmt.Sprintf("verifica %s «%s», cambiato in questa versione%s", r.Ref, r.Title, more)
	case ReasonFiles:
		return fmt.Sprintf("verifica lavoro che ha toccato file cambiati adesso: %s%s", r.Path, more)
	case ReasonFailed:
		if r.At != nil {
			return "fallito o bloccato nell'ultima esecuzione, il " + r.At.Format(time.DateOnly)
		}
		return "fallito o bloccato nell'ultima esecuzione"
	case ReasonBugs:
		return fmt.Sprintf("bug aperto %s «%s»%s", r.Ref, r.Title, more)
	case ReasonDependent:
		return fmt.Sprintf("applicazione dipendente %s «%s» (livello %d, %s)", r.Ref, r.Title, r.Level, r.Via)
	case ReasonApplication:
		return fmt.Sprintf("caso dell'applicazione %s", r.Title)
	}
	return r.Kind
}

// DependentApp è un'applicazione che dipende da quella del ciclo.
type DependentApp struct {
	ID, Key, Name, Via string
	Level              int
}

// RegressionInput sono i dati che il modulo non calcola da sé: cosa è cambiato (DevSecOps) e chi
// dipende dall'applicazione (architettura).
type RegressionInput struct {
	Changed    []string       // elementi con commit nella finestra
	Files      map[string]int // file cambiati nella finestra
	Dependents []DependentApp
}

// RegressionCandidate è un caso candidato.
type RegressionCandidate struct {
	CaseID  string       `json:"case_id"`
	CaseKey string       `json:"case_key"`
	Title   string       `json:"case_title"`
	Score   int          `json:"score"`
	Reasons []RiskReason `json:"reasons"`
}

type elemBrief struct{ id, key, title string }

// RegressionCandidates calcola i casi candidati per il ciclo, dal punteggio più alto; al massimo
// MaxRegression. Vede solo i casi e gli elementi che l'attore legge.
func (s *Service) RegressionCandidates(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycle *CycleView, in RegressionInput) ([]RegressionCandidate, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	cands := map[string]*RegressionCandidate{}
	get := func(id string) *RegressionCandidate {
		c := cands[id]
		if c == nil {
			c = &RegressionCandidate{CaseID: id, Reasons: []RiskReason{}}
			cands[id] = c
		}
		return c
	}
	readable := map[string]bool{}
	canRead := func(id string) (bool, error) {
		ok, seen := readable[id]
		if seen {
			return ok, nil
		}
		ok, err := s.eng.CanRead(ctx, tx, actor, id)
		readable[id] = ok
		return ok, err
	}

	// 1. Elementi cambiati (e i loro genitori): i casi che li verificano.
	changed := map[string]bool{}
	for _, id := range in.Changed {
		changed[id] = true
	}
	if len(in.Changed) > 0 {
		hits, err := verifiers(ctx, tx, `select id from elements where id = any($1::uuid[]) and deleted_at is null
			union select parent_id from elements where id = any($1::uuid[]) and parent_id is not null and deleted_at is null`, in.Changed)
		if err != nil {
			return nil, err
		}
		for caseID, els := range hits {
			r := RiskReason{Kind: ReasonChanged, Points: riskChanged}
			for _, el := range els {
				if ok, err := canRead(el.id); err != nil {
					return nil, err
				} else if !ok {
					continue
				}
				if r.Ref == "" {
					r.Ref, r.Title = el.key, el.title
				} else {
					r.More++
				}
			}
			if r.Ref != "" {
				c := get(caseID)
				c.Reasons = append(c.Reasons, r)
			}
		}
	}

	// 2. File cambiati adesso toccati in passato dai commit di altri elementi.
	if len(in.Files) > 0 {
		paths := make([]string, 0, len(in.Files))
		for p := range in.Files {
			paths = append(paths, p)
		}
		rows, err := tx.Query(ctx, `select distinct c.element_id::text, f.path from element_commit_files f
			join element_commits c on c.tenant_id = f.tenant_id and c.service_id = f.service_id and c.sha = f.sha
			where f.path = any($1) and not (c.element_id = any($2::uuid[])) limit $3`, paths, nonNil(in.Changed), maxRegressionIDs)
		if err != nil {
			return nil, err
		}
		byElement := map[string][]string{}
		for rows.Next() {
			var id, p string
			if err := rows.Scan(&id, &p); err != nil {
				rows.Close()
				return nil, err
			}
			byElement[id] = append(byElement[id], p)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		ids := make([]string, 0, len(byElement))
		for id := range byElement {
			ids = append(ids, id)
		}
		hits, err := verifiers(ctx, tx, `select id from elements where id = any($1::uuid[]) and deleted_at is null`, ids)
		if err != nil {
			return nil, err
		}
		for caseID, els := range hits {
			files := map[string]bool{}
			for _, el := range els {
				for _, p := range byElement[el.id] {
					files[p] = true
				}
			}
			list := make([]string, 0, len(files))
			for p := range files {
				list = append(list, p)
			}
			// Prima il file cambiato da più commit adesso.
			sort.Slice(list, func(a, b int) bool {
				if in.Files[list[a]] != in.Files[list[b]] {
					return in.Files[list[a]] > in.Files[list[b]]
				}
				return list[a] < list[b]
			})
			if len(list) > 0 {
				c := get(caseID)
				c.Reasons = append(c.Reasons, RiskReason{Kind: ReasonFiles, Points: riskFiles, Path: list[0], More: len(list) - 1})
			}
		}
	}

	// 3. Casi dell'applicazione e delle dipendenti.
	apps := []string{}
	dep := map[string]DependentApp{}
	if cycle.Application != nil {
		apps = append(apps, cycle.Application.ID)
	}
	for _, d := range in.Dependents {
		apps = append(apps, d.ID)
		dep[d.ID] = d
	}
	if len(apps) > 0 {
		rows, err := tx.Query(ctx, `select element_id::text, application_id::text from ext_test_case where application_id = any($1::uuid[]) limit $2`, apps, maxRegressionIDs)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var caseID, app string
			if err := rows.Scan(&caseID, &app); err != nil {
				rows.Close()
				return nil, err
			}
			if d, ok := dep[app]; ok {
				pts := riskDependent
				if d.Level > 1 {
					pts = riskDependentFr
				}
				c := get(caseID)
				c.Reasons = append(c.Reasons, RiskReason{Kind: ReasonDependent, Points: pts, Ref: d.Key, Title: d.Name, Via: d.Via, Level: d.Level})
			} else {
				// Il caso dell'applicazione del ciclo entra fra i candidati, ma da solo questo
				// segnale non basta: resta se ha anche un fallimento, un bug o un altro segnale.
				c := get(caseID)
				c.Reasons = append(c.Reasons, RiskReason{Kind: ReasonApplication, Points: riskApplication, Ref: cycle.Application.Key, Title: cycle.Application.Title})
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	if len(cands) == 0 {
		return []RegressionCandidate{}, nil
	}

	// Solo casi vivi, non obsoleti, non già nel ciclo e leggibili.
	ids := make([]string, 0, len(cands))
	for id := range cands {
		ids = append(ids, id)
	}
	rows, err := tx.Query(ctx, `select e.id::text, sp.key || '-' || e.number, e.title from elements e
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = $3
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where e.id = any($1::uuid[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and coalesce(o.category, '') <> 'cancelled'
		and not exists (select 1 from test_set_items i where i.test_set_id = $2 and i.test_case_id = e.id)`, ids, cycle.ID, CaseType)
	if err != nil {
		return nil, err
	}
	live, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (elemBrief, error) {
		var b elemBrief
		err := r.Scan(&b.id, &b.key, &b.title)
		return b, err
	})
	if err != nil {
		return nil, err
	}
	var pool []string
	for _, b := range live {
		if ok, err := canRead(b.id); err != nil {
			return nil, err
		} else if ok {
			c := cands[b.id]
			c.CaseKey, c.Title = b.key, b.title
			pool = append(pool, b.id)
		}
	}

	// 4. Ultimo esito concluso, se fallito o bloccato di recente.
	since := s.now().Add(-failedLookback)
	frows, err := tx.Query(ctx, `select distinct on (r.test_case_id) r.test_case_id::text, r.status, coalesce(r.completed_at, r.executed_at)
		from test_runs r where r.test_case_id = any($1::uuid[]) and (r.completed_at is not null or r.origin <> 'native')
		order by r.test_case_id, coalesce(r.completed_at, r.executed_at) desc nulls last`, pool)
	if err != nil {
		return nil, err
	}
	for frows.Next() {
		var id, st string
		var at *time.Time
		if err := frows.Scan(&id, &st, &at); err != nil {
			frows.Close()
			return nil, err
		}
		if (st == "failed" || st == "blocked") && at != nil && at.After(since) {
			t := at.UTC()
			cands[id].Reasons = append(cands[id].Reasons, RiskReason{Kind: ReasonFailed, Points: riskFailed, At: &t})
		}
	}
	frows.Close()
	if err := frows.Err(); err != nil {
		return nil, err
	}

	// 5. Bug aperti verificati dal caso.
	brows, err := tx.Query(ctx, `select r.source_id::text, b.id::text, sp.key || '-' || b.number, b.title from relations r
		join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $2
		join elements b on b.tenant_id = r.tenant_id and b.id = r.target_id and b.deleted_at is null and (b.confidential_root_id is null or conf_viewer_ok(b.confidential_root_id))
		join element_types t on t.tenant_id = b.tenant_id and t.id = b.type_id and t.key = 'bug'
		join spaces sp on sp.tenant_id = b.tenant_id and sp.id = b.space_id
		left join options o on o.tenant_id = b.tenant_id and o.id = b.state_id
		where r.source_id = any($1::uuid[]) and coalesce(o.category, '') not in ('done', 'cancelled')
		order by b.created_at desc`, pool, RelVerifies)
	if err != nil {
		return nil, err
	}
	type bugHit struct{ caseID, id, key, title string }
	bugs, err := pgx.CollectRows(brows, func(r pgx.CollectableRow) (bugHit, error) {
		var h bugHit
		err := r.Scan(&h.caseID, &h.id, &h.key, &h.title)
		return h, err
	})
	if err != nil {
		return nil, err
	}
	bugReason := map[string]*RiskReason{}
	for _, h := range bugs {
		if ok, err := canRead(h.id); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		r := bugReason[h.caseID]
		if r == nil {
			r = &RiskReason{Kind: ReasonBugs, Points: riskBug, Ref: h.key, Title: h.title}
			bugReason[h.caseID] = r
			continue
		}
		r.More++
		r.Points = min(riskBugMax, r.Points+1)
	}
	for id, r := range bugReason {
		cands[id].Reasons = append(cands[id].Reasons, *r)
	}

	out := []RegressionCandidate{}
	for _, id := range pool {
		c := cands[id]
		strong := false
		for _, r := range c.Reasons {
			c.Score += r.Points
			strong = strong || r.Kind != ReasonApplication
		}
		if !strong {
			continue // essere dell'applicazione da solo non basta
		}
		sort.SliceStable(c.Reasons, func(a, b int) bool { return c.Reasons[a].Points > c.Reasons[b].Points })
		out = append(out, *c)
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Score != out[b].Score {
			return out[a].Score > out[b].Score
		}
		return out[a].CaseKey < out[b].CaseKey
	})
	if len(out) > MaxRegression {
		out = out[:MaxRegression]
	}
	return out, nil
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func nonNil(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// verifiers: per ogni caso di test, gli elementi (fra quelli della query, che riceve gli id in $1)
// che verifica.
func verifiers(ctx context.Context, tx pgx.Tx, targets string, ids []string) (map[string][]elemBrief, error) {
	out := map[string][]elemBrief{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `select r.source_id::text, e.id::text, sp.key || '-' || e.number, e.title from relations r
		join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $2
		join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = r.tenant_id and e.id = r.target_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where r.target_id in (`+targets+`) order by e.number limit $3`, ids, RelVerifies, maxRegressionIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var caseID string
		var b elemBrief
		if err := rows.Scan(&caseID, &b.id, &b.key, &b.title); err != nil {
			return nil, err
		}
		out[caseID] = append(out[caseID], b)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Proposte conservate

// RegressionProposal è un caso proposto per la regressione del ciclo.
type RegressionProposal struct {
	ID        string       `json:"id"`
	CaseID    string       `json:"case_id"`
	CaseKey   string       `json:"case_key"`
	CaseTitle string       `json:"case_title"`
	Score     int          `json:"score"`
	Reasons   []RiskReason `json:"reasons"`
	AI        bool         `json:"ai"`
	AIReason  string       `json:"ai_reason"`
	Status    string       `json:"status"`
	CreatedAt time.Time    `json:"created_at"`
}

// SaveRegression conserva le proposte, nell'ordine dato, e supera quelle ancora aperte della
// persona per il ciclo. aiReasons: caso → riga dell'AI (vuota senza AI).
func (s *Service) SaveRegression(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycleID string, cands []RegressionCandidate, ai bool, aiReasons map[string]string) ([]RegressionProposal, error) {
	if _, err := tx.Exec(ctx, `update test_regression_proposals set status = 'superseded', decided_at = now()
		where cycle_id = $1 and created_by = $2 and status = 'proposed'`, cycleID, actor.MemberID); err != nil {
		return nil, err
	}
	out := []RegressionProposal{}
	for i, c := range cands {
		reasons, _ := json.Marshal(c.Reasons)
		p := RegressionProposal{CaseID: c.CaseID, CaseKey: c.CaseKey, CaseTitle: c.Title, Score: c.Score, Reasons: c.Reasons, AI: ai, AIReason: aiReasons[c.CaseID]}
		if err := tx.QueryRow(ctx, `insert into test_regression_proposals (tenant_id, cycle_id, case_id, position, score, reasons, ai, ai_reason, created_by)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8) returning id::text, status, created_at`,
			cycleID, c.CaseID, i, c.Score, reasons, ai, p.AIReason, actor.MemberID).Scan(&p.ID, &p.Status, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// OpenRegression sono le proposte ancora aperte della persona per il ciclo (riaprendo la pagina
// non si ricalcola).
func (s *Service) OpenRegression(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycleID string) ([]RegressionProposal, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(cycleID) {
		return nil, engine.NotFound("cycle", "", "ciclo inesistente")
	}
	rows, err := tx.Query(ctx, `select p.id::text, p.case_id::text, coalesce(sp.key || '-' || e.number, ''), coalesce(e.title, ''), p.score, p.reasons, p.ai, p.ai_reason, p.status, p.created_at
		from test_regression_proposals p
		left join elements e on e.tenant_id = p.tenant_id and e.id = p.case_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where p.cycle_id = $1 and p.created_by = $2 and p.status = 'proposed' order by p.position`, cycleID, actor.MemberID)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (RegressionProposal, error) {
		var p RegressionProposal
		var raw []byte
		err := r.Scan(&p.ID, &p.CaseID, &p.CaseKey, &p.CaseTitle, &p.Score, &raw, &p.AI, &p.AIReason, &p.Status, &p.CreatedAt)
		_ = json.Unmarshal(raw, &p.Reasons)
		if p.Reasons == nil {
			p.Reasons = []RiskReason{}
		}
		return p, err
	})
	if err != nil {
		return nil, err
	}
	out := []RegressionProposal{}
	for _, p := range all {
		if p.CaseKey == "" {
			continue // caso cancellato nel frattempo
		}
		if ok, err := s.eng.CanRead(ctx, tx, actor, p.CaseID); err != nil {
			return nil, err
		} else if ok {
			out = append(out, p)
		}
	}
	return out, nil
}

// RegressionDecision è l'esito di una proposta.
type RegressionDecision struct {
	ID     string
	Status string // accepted, discarded o failed
	Error  string
}

// DecideRegression registra gli esiti delle proposte aperte della persona.
func (s *Service) DecideRegression(ctx context.Context, tx pgx.Tx, actor engine.Actor, ds []RegressionDecision) error {
	for _, d := range ds {
		var e any
		if d.Error != "" {
			e = clipText(d.Error, 1000)
		}
		if _, err := tx.Exec(ctx, `update test_regression_proposals set status = $2, error = $3, decided_at = now()
			where id::text = $1 and created_by = $4 and status = 'proposed'`, d.ID, d.Status, e, actor.MemberID); err != nil {
			return err
		}
	}
	return nil
}

func clipText(s string, n int) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > n {
		return string(r[:n])
	}
	return strings.TrimSpace(s)
}
