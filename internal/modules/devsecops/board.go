package devsecops

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/internal/devboardsql"
	"regia/internal/platform/sqlval"
)

// La fotografia dei servizi da cui nascono i pannelli Da decidere, Sviluppo, Rilasci e certificazioni e il
// percorso di un'applicazione. Una lettura sola, così le stesse cose hanno gli stessi numeri ovunque.
//
// Le vulnerabilità si confrontano per CVE e pacchetto, e contano le critiche e le alte non ancora decise.

// BoardService è un servizio con tutto ciò che Regia sa di lui adesso.
type BoardService struct {
	ID, Name             string
	Provider, Repository string
	AppID, AppRef, App   *string
	Origin               string // internal | third_party
	TeamID, Team         *string
	Supplier             *string
	Stages               []contract.Stage

	Running    []BoardRun     // per ambiente, nell'ordine del percorso; senza ignorati e temporanei
	Waiting    []boardWaiting // approvate e non ancora installate
	Candidates []BoardVersion // proposte o approvate, non ancora pubblicate
	Releases   []BoardVersion // pubblicate, dalla più recente (al massimo maxBoardReleases)
	Branches   []boardBranch
	Updates    []DependencyUpdate

	scans       map[string]*BoardScan // per versione minuscola
	branchScans map[string]*BoardScan // per ramo
	lastScanned string                // l'ultima versione analizzata senza dire il ramo
	anyRun      bool                  // almeno un controllo ricevuto negli ultimi 90 giorni
	Unreleased  int                   // commit del ramo principale dopo l'ultima versione pubblicata
	Pending     int                   // come Unreleased, ma conta come uscito anche ciò che si installa senza pubblicarlo
	LastCommit  *time.Time
}

type BoardRun struct {
	Digest     string
	ReleaseID  string
	EnvID, Env string
	Production bool
	Ordinal    int
	Version    string
	Since      time.Time
	Commit     string
}

type boardWaiting struct {
	EnvID, Env  string
	Production  bool
	Version     string
	At          time.Time
	ApprovedAt  *time.Time
	Note        string
	ChangeID    string
	ExternalRef string
}

// BoardVersion è una versione candidata o pubblicata.
type BoardVersion struct {
	Digest     string
	ID         string // id del rilascio; vuoto per una candidata
	Version    string
	State      string // candidate | approved | published
	Commit     string
	ChangeID   string
	ApprovedBy string
	ApprovedAt *time.Time
	PullReq    string
	URL        string
	Checks     []contract.CheckResult
	PlannedFor *time.Time
	At         time.Time
	// Production: dove e quando è arrivata in produzione (Arrived: la prima volta).
	Arrived      *time.Time
	ArrivedEnvs  []string
	RecordedEnvs []string
	Previous     string // la versione che c'era in produzione prima
}

type BoardScan struct {
	At             time.Time
	Critical, High int
	KEV            int
	keys           map[int64]bool
}

type boardBranch struct {
	ID, Ref, Kind, Title, Target, State, Origin, Commit, Environment string
	Number                                                           int
	Ahead, Behind                                                    *int
	Default, Durable                                                 bool
	URL                                                              *string
	OpenedAt                                                         *time.Time
	LastAt                                                           time.Time
	Source                                                           string
	Pipeline                                                         Pipeline
}

const (
	boardBatch       = 300
	maxBoardReleases = 8
	activeRunHours   = 6 // dopo, una pipeline mai conclusa non è più «in corso»
)

// Prod è l'installazione di produzione da usare come riferimento: quella più indietro tra le produzioni, cioè
// la più vecchia, perché è lì che un problema resta più a lungo.
func (b *BoardService) Prod() *BoardRun {
	var out *BoardRun
	for i := range b.Running {
		r := &b.Running[i]
		if r.Production && (out == nil || r.Since.Before(out.Since)) {
			out = r
		}
	}
	return out
}

func (b *BoardService) Scan(version string) *BoardScan { return b.scans[strings.ToLower(version)] }

// LastRelease è l'ultima versione pubblicata, se c'è.
func (b *BoardService) LastRelease() *BoardVersion {
	if len(b.Releases) == 0 {
		return nil
	}
	return &b.Releases[0]
}

// Reference è la versione con cui si confronta il ramo principale: quella in produzione, altrimenti la più
// avanti che gira, altrimenti l'ultima pubblicata.
func (b *BoardService) Reference() (kind, version string) {
	if p := b.Prod(); p != nil {
		return "production", p.Version
	}
	if n := len(b.Running); n > 0 {
		return "environment", b.Running[n-1].Version
	}
	if r := b.LastRelease(); r != nil {
		return "published", r.Version
	}
	return "", ""
}

func (b *BoardService) defaultBranch() *boardBranch {
	for i := range b.Branches {
		if b.Branches[i].Default {
			return &b.Branches[i]
		}
	}
	for _, n := range []string{"main", "master", "trunk"} {
		for i := range b.Branches {
			if strings.EqualFold(b.Branches[i].Ref, n) {
				return &b.Branches[i]
			}
		}
	}
	return nil
}

// Unmerged è il ramo, diverso dal principale, da cui viene un commit uscito e che al principale non è mai
// tornato: di solito una correzione urgente. Non vale per i rami che alimentano un ambiente.
func (b *BoardService) Unmerged(commit string) *boardBranch {
	if len(commit) < 7 {
		return nil
	}
	def := b.defaultBranch()
	for i := range b.Branches {
		x := &b.Branches[i]
		if x.State != "open" && x.State != "draft" || x == def || x.Environment != "" || !sameCommit(x.Commit, commit) {
			continue
		}
		if def != nil && sameCommit(def.Commit, commit) || x.Ahead != nil && *x.Ahead == 0 || strings.EqualFold(x.Ref, "main") || strings.EqualFold(x.Ref, "master") {
			continue
		}
		return x
	}
	return nil
}

// onTrial: la versione gira solo fuori dalla produzione. Provare un ramo prima di unirlo è il giro normale.
func (b *BoardService) onTrial(version string) bool {
	trial := false
	for _, r := range b.Running {
		if strings.EqualFold(r.Version, version) {
			if r.Production {
				return false
			}
			trial = true
		}
	}
	return trial
}

func sameCommit(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	n := min(len(a), len(b))
	return n >= 7 && a[:n] == b[:n]
}

// Diff conta le vulnerabilità che a ha e b no, e viceversa.
func (a *BoardScan) Diff(b *BoardScan) (added, fixed int) {
	for k := range a.keys {
		if !b.keys[k] {
			added++
		}
	}
	for k := range b.keys {
		if !a.keys[k] {
			fixed++
		}
	}
	return added, fixed
}

// LoadBoard legge i servizi del filtro, con gli stessi permessi della matrice degli ambienti.
func (s *Service) LoadBoard(ctx context.Context, tx pgx.Tx, member string, fl MatrixFilter) ([]*BoardService, bool, error) {
	return s.LoadServiceBoard(ctx, tx, member, fl, nil)
}

func (s *Service) LoadServiceBoard(ctx context.Context, tx pgx.Tx, member string, fl MatrixFilter, services []string) ([]*BoardService, bool, error) {
	var args []any
	scope := EnvServiceScope(fl.Team, fl.Application, fl.Origin, fl.Mine, member, fl.Q, &args)
	if fl.ApplicationReleases {
		scope += " and sv.id in (select id from application_release_services)"
	}
	if services != nil {
		args = append(args, services)
		scope = "(" + scope + ") and sv.id=any($" + Itoa(len(args)) + "::uuid[])"
	}
	// Testuale: il filtro dei servizi (envServiceScope, envServiceFrom) si compone a runtime.
	rows, err := tx.Query(ctx, `select sv.id::text, sv.name, coalesce(sv.provider, ''), coalesce(sv.repository, ''), ae.id::text, ae.ref, ae.title, coalesce(a.origin, 'internal'),
			t.id::text, t.name, (select sp.name from app_suppliers(ae.id) sp order by sp.valid_from desc limit 1), sv.stages`+EnvServiceFrom+`
		where `+scope+` order by lower(ae.title) nulls last, lower(sv.name),sv.id`, args...)
	if err != nil {
		return nil, false, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*BoardService, error) {
		b := &BoardService{scans: map[string]*BoardScan{}, branchScans: map[string]*BoardScan{}}
		var stages []byte
		err := r.Scan(&b.ID, &b.Name, &b.Provider, &b.Repository, &b.AppID, &b.AppRef, &b.App, &b.Origin, &b.TeamID, &b.Team, &b.Supplier, &stages)
		_ = json.Unmarshal(stages, &b.Stages)
		return b, err
	})
	if err != nil {
		return nil, false, err
	}
	if len(out) == 0 {
		return out, false, nil
	}
	// I limiti dei lotti non devono escludere un servizio dal riepilogo.
	for batch := range slices.Chunk(out, boardBatch) {
		if err := s.hydrateBoard(ctx, tx, batch); err != nil {
			return nil, false, err
		}
	}
	return out, false, nil
}

func (s *Service) hydrateBoard(ctx context.Context, tx pgx.Tx, out []*BoardService) error {
	by := make(map[string]*BoardService, len(out))
	ids := make([]string, len(out))
	for i, b := range out {
		by[b.ID], ids[i] = b, b.ID
	}
	for _, f := range []func(context.Context, pgx.Tx, map[string]*BoardService, []string) error{
		boardRunning, boardWaitingRows, boardCandidates, boardReleases, boardBranches, s.boardPipelines, boardCommits, boardScans,
	} {
		if err := f(ctx, tx, by, ids); err != nil {
			return err
		}
	}
	ups, err := s.OpenUpdates(ctx, tx, ids)
	if err != nil {
		return err
	}
	for _, u := range ups {
		by[u.ServiceID].Updates = append(by[u.ServiceID].Updates, u)
	}
	return nil
}

func boardRunning(ctx context.Context, tx pgx.Tx, by map[string]*BoardService, ids []string) error {
	rows, err := devboardsql.New(tx).BoardRunning(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		sid := sqlval.Deref(r.ServiceID)
		by[sid].Running = append(by[sid].Running, boardRunOf(r))
	}
	return nil
}

func boardWaitingRows(ctx context.Context, tx pgx.Tx, by map[string]*BoardService, ids []string) error {
	rows, err := devboardsql.New(tx).BoardWaiting(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		by[r.ServiceID].Waiting = append(by[r.ServiceID].Waiting, boardWaitingOf(r))
	}
	return nil
}

func boardCandidates(ctx context.Context, tx pgx.Tx, by map[string]*BoardService, ids []string) error {
	rows, err := devboardsql.New(tx).BoardCandidates(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		by[r.ServiceID].Candidates = append(by[r.ServiceID].Candidates, boardCandidateOf(r))
	}
	return nil
}

// boardReleases legge le ultime versioni pubblicate: una riga per versione anche se il rilascio è stato
// dichiarato in più ambienti, con l'arrivo in produzione e ciò che c'era prima.
func boardReleases(ctx context.Context, tx pgx.Tx, by map[string]*BoardService, ids []string) error {
	rows, err := devboardsql.New(tx).BoardReleases(ctx, devboardsql.BoardReleasesParams{Services: ids, MaxReleases: maxBoardReleases})
	if err != nil {
		return err
	}
	for _, r := range rows {
		by[r.ServiceID].Releases = append(by[r.ServiceID].Releases, boardReleaseOf(r))
	}
	return nil
}

func boardBranches(ctx context.Context, tx pgx.Tx, by map[string]*BoardService, ids []string) error {
	durable, err := DurableBranches(ctx, tx)
	if err != nil {
		return err
	}
	// Il ramo principale lo dice l'evento o il connettore; i rami chiusi servono solo a contarli.
	rows, err := devboardsql.New(tx).BoardBranches(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		b := boardBranchOf(r)
		b.Durable = BranchIsDurable(durable, b.Ref)
		b.Pipeline = Pipeline{State: PipelineNone, Stages: []PipelineStage{}}
		by[r.ServiceID].Branches = append(by[r.ServiceID].Branches, b)
	}
	for _, s := range by {
		if d := s.defaultBranch(); d != nil {
			d.Default = true
		}
	}
	return nil
}

// Pipeline è l'ultima esecuzione su un ramo. Le fasi sono quelle che la pipeline racconta, con i suoi nomi.
type Pipeline struct {
	State  string          `json:"state"` // none | queued | running | passed | failed
	Stages []PipelineStage `json:"stages"`
	// Step e Total: a che fase è, o quale si è fermata. Zero se è riuscita o non si sa.
	Step  int        `json:"step"`
	Total int        `json:"total"`
	Stage string     `json:"stage"`
	At    *time.Time `json:"at"`
	URL   string     `json:"url"`
}

// PipelineStage è una fase: passed, failed, running, not_run.
type PipelineStage struct {
	Name    string `json:"name"`
	Outcome string `json:"outcome"`
	URL     string `json:"url,omitempty"`
}

// Stati di una pipeline.
const (
	PipelineNone    = "none"
	PipelineQueued  = "queued"
	PipelineRunning = "running"
	PipelinePassed  = "passed"
	PipelineFailed  = "failed"
)

// pipelineOf riassume i controlli di un'esecuzione: una riga per fase, nell'ordine in cui arrivano.
func pipelineOf(state string, checks []contract.CheckResult, at time.Time, url string) Pipeline {
	p := Pipeline{State: state, Stages: []PipelineStage{}, At: &at, URL: url}
	rank := map[string]int{"not_run": 0, "passed": 1, "running": 2, "failed": 3}
	pos := map[string]int{}
	for _, c := range checks {
		name := c.Stage
		if name == "" {
			name = c.Name
		}
		out := c.Outcome
		if out == "skipped" || out == "failed" && state == PipelinePassed { // un avviso non ferma la pipeline
			out = "passed"
		}
		if _, ok := rank[out]; !ok {
			out = "not_run"
		}
		i, ok := pos[name]
		if !ok {
			pos[name] = len(p.Stages)
			p.Stages = append(p.Stages, PipelineStage{Name: name, Outcome: out, URL: c.URL})
			continue
		}
		if rank[out] > rank[p.Stages[i].Outcome] || p.Stages[i].Outcome == "passed" && out == "not_run" && state == PipelineRunning {
			p.Stages[i].Outcome, p.Stages[i].URL = out, c.URL
		}
	}
	p.Total = len(p.Stages)
	want := map[string]string{PipelineFailed: "failed", PipelineRunning: "running"}[state]
	for i, st := range p.Stages {
		if st.Outcome == want && want != "" {
			p.Step, p.Stage = i+1, st.Name
			break
		}
	}
	if state == PipelineRunning && p.Step == 0 { // la fase in corso è la prima non ancora conclusa
		for i, st := range p.Stages {
			if st.Outcome == "not_run" {
				p.Step, p.Stage = i+1, st.Name
				p.Stages[i].Outcome = "running"
				break
			}
		}
	}
	return p
}

// boardPipelines assegna a ogni ramo l'ultima esecuzione: le esecuzioni diverse sullo stesso commit si sommano.
func (s *Service) boardPipelines(ctx context.Context, tx pgx.Tx, by map[string]*BoardService, ids []string) error {
	q := devboardsql.New(tx)
	last, err := q.BoardLastRuns(ctx, ids)
	if err != nil {
		return err
	}
	runs := map[string]Pipeline{}
	for _, r := range last {
		var groups [][]contract.CheckResult
		_ = json.Unmarshal(r.Checks, &groups)
		by[r.ServiceID].anyRun = true
		state := PipelinePassed
		if r.Failed {
			state = PipelineFailed
		}
		runs[r.ServiceID+"|"+r.Ref] = pipelineOf(state, slices.Concat(groups...), r.At.UTC(), r.Url)
	}
	active, err := q.BoardActiveRuns(ctx, devboardsql.BoardActiveRunsParams{Services: ids, Since: s.NowUTC().Add(-activeRunHours * time.Hour)})
	if err != nil {
		return err
	}
	for _, r := range active {
		by[r.ServiceID].anyRun = true
		if old, ok := runs[r.ServiceID+"|"+r.Ref]; ok && old.At.After(r.At) {
			continue
		}
		runs[r.ServiceID+"|"+r.Ref] = pipelineOf(r.Status, boardChecks(r.Checks), r.At.UTC(), r.Url)
	}
	for _, b := range by {
		for i := range b.Branches {
			if p, ok := runs[b.ID+"|"+b.Branches[i].Ref]; ok {
				b.Branches[i].Pipeline = p
			}
		}
	}
	return nil
}

// boardCommits conta i commit del ramo principale dopo l'ultima versione pubblicata, e dopo l'ultima uscita: chi
// installa a ogni commit spesso non pubblica rilasci, e i suoi commit sono usciti lo stesso.
func boardCommits(ctx context.Context, tx pgx.Tx, by map[string]*BoardService, ids []string) error {
	rows, err := devboardsql.New(tx).BoardCommitCounts(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		at := *r.LastCommit
		by[r.ServiceID].Unreleased, by[r.ServiceID].Pending, by[r.ServiceID].LastCommit = int(r.Unreleased), int(r.Pending), &at
	}
	return nil
}

var scanAgg = `max(rep.scanned_at), ` + CountSev("critical", "") + `, ` + CountSev("high", "") + `, ` + CountVulns("f.kev") + `,
	coalesce(array_agg(distinct ` + VulnKey + `) filter (where f.severity in ('critical', 'high')), '{}')`

const scanJoin = ` from rep left join vuln_report_findings l on l.report_id = rep.id left join findings f on f.id = l.finding_id and ` + EnvOpenCond

// boardScans legge le vulnerabilità delle versioni che contano (quelle che girano, che aspettano e le ultime
// pubblicate) e dei rami aperti.
func boardScans(ctx context.Context, tx pgx.Tx, by map[string]*BoardService, ids []string) error {
	var svcs, vers, bsvcs, refs []string
	// Molte pipeline analizzano la versione e non dicono il ramo: serve per il ramo principale.
	lastCommit := map[string]string{}
	scanned, err := devboardsql.New(tx).BoardLastScanned(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range scanned {
		by[r.ServiceID].lastScanned, lastCommit[r.ServiceID] = r.Version, r.Commit
	}
	for id, b := range by {
		seen := map[string]bool{}
		add := func(v string) {
			if v = strings.ToLower(v); v != "" && !seen[v] {
				seen[v] = true
				svcs, vers = append(svcs, id), append(vers, v)
			}
		}
		for _, r := range b.Running {
			add(r.Version)
		}
		for _, w := range b.Waiting {
			add(w.Version)
		}
		for _, v := range b.Candidates {
			add(v.Version)
		}
		for _, v := range b.Releases {
			add(v.Version)
			add(v.Previous)
		}
		add(b.lastScanned)
		for _, x := range b.Branches {
			if x.State == "open" || x.State == "draft" {
				bsvcs, refs = append(bsvcs, id), append(refs, x.Ref)
			}
		}
	}
	// Testuale: le colonne di conteggio (scanAgg, scanJoin) usano countSev, countVulns e envOpenCond, composti a runtime.
	read := func(q string, a, b []string, put func(sid, key string, sc *BoardScan)) error {
		rows, err := tx.Query(ctx, q, a, b)
		if err != nil {
			return err
		}
		var sid, key string
		var sc BoardScan
		var keys []int64
		_, err = pgx.ForEachRow(rows, []any{&sid, &key, &sc.At, &sc.Critical, &sc.High, &sc.KEV, &keys}, func() error {
			x := sc
			x.keys = make(map[int64]bool, len(keys))
			for _, k := range keys {
				x.keys[k] = true
			}
			put(sid, key, &x)
			return nil
		})
		return err
	}
	if err := read(`with want as (select * from unnest($1::uuid[], $2::text[]) as w(sid, v)),
		rep as (select distinct on (w.sid, w.v, r.scanner) w.sid, w.v, r.id, r.scanned_at from want w join vuln_reports r on r.service_id = w.sid and lower(r.version) = w.v
			order by w.sid, w.v, r.scanner, r.scanned_at desc)
		select rep.sid::text, rep.v, `+scanAgg+scanJoin+` group by 1, 2`, svcs, vers, func(sid, v string, sc *BoardScan) { by[sid].scans[v] = sc }); err != nil {
		return err
	}
	if err := read(`with want as (select * from unnest($1::uuid[], $2::text[]) as w(sid, v)),
		rep as (select distinct on (w.sid, w.v, r.scanner) w.sid, w.v, r.id, r.scanned_at from want w
			join vuln_reports r on r.service_id = w.sid and regexp_replace(r.branch, '^refs/heads/', '') = w.v
			order by w.sid, w.v, r.scanner, r.scanned_at desc)
		select rep.sid::text, rep.v, `+scanAgg+scanJoin+` group by 1, 2`, bsvcs, refs, func(sid, v string, sc *BoardScan) { by[sid].branchScans[v] = sc }); err != nil {
		return err
	}
	// Se l'ultima versione analizzata è proprio il commit del ramo principale, è l'analisi del ramo.
	for id, b := range by {
		d, sc := b.defaultBranch(), b.Scan(b.lastScanned)
		if d == nil || sc == nil || !sameCommit(d.Commit, b.commitOf(b.lastScanned, lastCommit[id])) {
			continue
		}
		if own := b.branchScans[d.Ref]; own == nil || own.At.Before(sc.At) {
			b.branchScans[d.Ref] = sc
		}
	}
	return nil
}

// versionCommit è il commit scritto nel nome della versione: git-1a2b3c4, 1.4.0-12-g1a2b3c4.
var versionCommit = regexp.MustCompile(`(?i)(?:^git-|-g)([0-9a-f]{7,40})$`)

// commitOf è il commit di una versione: detto dall'analisi, scritto nel nome, o quello del rilascio.
func (b *BoardService) commitOf(version, reported string) string {
	if reported != "" {
		return reported
	}
	if m := versionCommit.FindStringSubmatch(version); m != nil {
		return m[1]
	}
	for _, r := range b.Releases {
		if strings.EqualFold(r.Version, version) {
			return r.Commit
		}
	}
	return ""
}

// boardChecks legge i controlli salvati con una versione; un JSON illeggibile vale «nessun controllo».
func boardChecks(raw []byte) []contract.CheckResult {
	var out []contract.CheckResult
	_ = json.Unmarshal(raw, &out)
	return out
}

func boardRunOf(r devboardsql.BoardRunningRow) BoardRun {
	return BoardRun{EnvID: r.EnvironmentID, Env: r.Name, Production: r.IsProduction, Ordinal: r.Ordinal, Version: r.Version, Since: r.StartedAt,
		Commit: r.Commit, ReleaseID: r.ReleaseID, Digest: r.Digest}
}

func boardWaitingOf(r devboardsql.BoardWaitingRow) boardWaiting {
	return boardWaiting{EnvID: r.EnvironmentID, Env: r.Name, Production: r.IsProduction, Version: r.Version, At: r.At, ApprovedAt: r.ApprovedAt,
		Note: r.Note, ChangeID: r.ChangeID, ExternalRef: r.ExternalRef}
}

func boardCandidateOf(r devboardsql.BoardCandidatesRow) BoardVersion {
	return BoardVersion{Version: r.Version, State: r.State, Commit: r.Commit, ChangeID: r.ChangeID, ApprovedBy: r.ApprovedBy, ApprovedAt: r.ApprovedAt,
		PullReq: r.PullRequest, URL: r.Url, Checks: boardChecks(r.Checks), PlannedFor: r.PlannedFor, At: r.At}
}

func boardReleaseOf(r devboardsql.BoardReleasesRow) BoardVersion {
	return BoardVersion{ID: r.ID, Version: r.Version, State: "published", Commit: r.Commit, ChangeID: sqlval.Deref(r.ChangeID), ApprovedBy: r.ApprovedBy,
		ApprovedAt: r.ApprovedAt, PullReq: r.PullRequest, URL: r.ReleaseUrl, Checks: boardChecks(r.Checks), PlannedFor: r.PlannedFor, At: r.ReleasedAt,
		Arrived: r.ArrivedAt, ArrivedEnvs: r.ArrivedEnvs, Previous: r.Previous, RecordedEnvs: r.RecordedEnvs, Digest: r.Digest}
}

// boardCount porta in un intero i contatori nulli di un ramo (avanti e indietro rispetto al principale).
func boardCount(n *int32) *int {
	if n == nil {
		return nil
	}
	v := int(*n)
	return &v
}

func boardBranchOf(r devboardsql.BoardBranchesRow) boardBranch {
	return boardBranch{ID: r.ID, Ref: r.Ref, Kind: r.Kind, Title: r.Title, Target: r.Target, State: r.State, Origin: r.Origin, Commit: r.Commit,
		Environment: r.Environment, Number: int(r.Number), Ahead: boardCount(r.Ahead), Behind: boardCount(r.Behind), Default: r.IsDefault, URL: r.Url,
		OpenedAt: r.OpenedAt, LastAt: r.LastAt, Source: r.Source}
}
