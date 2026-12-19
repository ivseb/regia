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
	"regia/internal/platform/sqlval"
)

// La fotografia dei servizi da cui nascono i pannelli Da decidere, Sviluppo, Rilasci e certificazioni e il
// percorso di un'applicazione. Una lettura sola, così le stesse cose hanno gli stessi numeri ovunque.
//
// Le vulnerabilità si confrontano per CVE e pacchetto, e contano le critiche e le alte non ancora decise.

// boardService è un servizio con tutto ciò che Regia sa di lui adesso.
type boardService struct {
	ID, Name             string
	Provider, Repository string
	AppID, AppRef, App   *string
	Origin               string // internal | third_party
	TeamID, Team         *string
	Supplier             *string
	Stages               []contract.Stage

	Running    []boardRun     // per ambiente, nell'ordine del percorso; senza ignorati e temporanei
	Waiting    []boardWaiting // approvate e non ancora installate
	Candidates []boardVersion // proposte o approvate, non ancora pubblicate
	Releases   []boardVersion // pubblicate, dalla più recente (al massimo maxBoardReleases)
	Branches   []boardBranch
	Updates    []DependencyUpdate

	scans       map[string]*boardScan // per versione minuscola
	branchScans map[string]*boardScan // per ramo
	lastScanned string                // l'ultima versione analizzata senza dire il ramo
	anyRun      bool                  // almeno un controllo ricevuto negli ultimi 90 giorni
	Unreleased  int                   // commit del ramo principale dopo l'ultima versione pubblicata
	Pending     int                   // come Unreleased, ma conta come uscito anche ciò che si installa senza pubblicarlo
	LastCommit  *time.Time
}

type boardRun struct {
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

// boardVersion è una versione candidata o pubblicata.
type boardVersion struct {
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

type boardScan struct {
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

// prod è l'installazione di produzione da usare come riferimento: quella più indietro tra le produzioni, cioè
// la più vecchia, perché è lì che un problema resta più a lungo.
func (b *boardService) prod() *boardRun {
	var out *boardRun
	for i := range b.Running {
		r := &b.Running[i]
		if r.Production && (out == nil || r.Since.Before(out.Since)) {
			out = r
		}
	}
	return out
}

func (b *boardService) scan(version string) *boardScan { return b.scans[strings.ToLower(version)] }

// lastRelease è l'ultima versione pubblicata, se c'è.
func (b *boardService) lastRelease() *boardVersion {
	if len(b.Releases) == 0 {
		return nil
	}
	return &b.Releases[0]
}

// reference è la versione con cui si confronta il ramo principale: quella in produzione, altrimenti la più
// avanti che gira, altrimenti l'ultima pubblicata.
func (b *boardService) reference() (kind, version string) {
	if p := b.prod(); p != nil {
		return "production", p.Version
	}
	if n := len(b.Running); n > 0 {
		return "environment", b.Running[n-1].Version
	}
	if r := b.lastRelease(); r != nil {
		return "published", r.Version
	}
	return "", ""
}

func (b *boardService) defaultBranch() *boardBranch {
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

// unmerged è il ramo, diverso dal principale, da cui viene un commit uscito e che al principale non è mai
// tornato: di solito una correzione urgente. Non vale per i rami che alimentano un ambiente.
func (b *boardService) unmerged(commit string) *boardBranch {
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
func (b *boardService) onTrial(version string) bool {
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

// diff conta le vulnerabilità che a ha e b no, e viceversa.
func (a *boardScan) diff(b *boardScan) (added, fixed int) {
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

// loadBoard legge i servizi del filtro, con gli stessi permessi della matrice degli ambienti.
func (s *Service) loadBoard(ctx context.Context, tx pgx.Tx, member string, fl MatrixFilter) ([]*boardService, bool, error) {
	return s.loadServiceBoard(ctx, tx, member, fl, nil)
}

func (s *Service) loadServiceBoard(ctx context.Context, tx pgx.Tx, member string, fl MatrixFilter, services []string) ([]*boardService, bool, error) {
	var args []any
	scope := envServiceScope(fl.Team, fl.Application, fl.Origin, fl.Mine, member, fl.Q, &args)
	if fl.applicationReleases {
		scope += " and sv.id in (select id from application_release_services)"
	}
	if services != nil {
		args = append(args, services)
		scope = "(" + scope + ") and sv.id=any($" + itoa(len(args)) + "::uuid[])"
	}
	rows, err := tx.Query(ctx, `select sv.id::text, sv.name, coalesce(sv.provider, ''), coalesce(sv.repository, ''), ae.id::text, ae.ref, ae.title, coalesce(a.origin, 'internal'),
			t.id::text, t.name, (select sp.name from supplier_assignments sa join suppliers sp on sp.tenant_id = sa.tenant_id and sp.id = sa.supplier_id
				where sa.tenant_id = ae.tenant_id and sa.application_element_id = ae.id and sa.revoked_at is null and current_date between sa.starts_on and sa.ends_on
				  and sp.archived_at is null order by sa.starts_on desc limit 1), sv.stages`+envServiceFrom+`
		where `+scope+` order by lower(ae.title) nulls last, lower(sv.name),sv.id`, args...)
	if err != nil {
		return nil, false, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*boardService, error) {
		b := &boardService{scans: map[string]*boardScan{}, branchScans: map[string]*boardScan{}}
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

func (s *Service) hydrateBoard(ctx context.Context, tx pgx.Tx, out []*boardService) error {
	by := make(map[string]*boardService, len(out))
	ids := make([]string, len(out))
	for i, b := range out {
		by[b.ID], ids[i] = b, b.ID
	}
	for _, f := range []func(context.Context, pgx.Tx, map[string]*boardService, []string) error{
		boardRunning, boardWaitingRows, boardCandidates, boardReleases, boardBranches, s.boardPipelines, boardCommits, boardScans,
	} {
		if err := f(ctx, tx, by, ids); err != nil {
			return err
		}
	}
	ups, err := s.openUpdates(ctx, tx, ids)
	if err != nil {
		return err
	}
	for _, u := range ups {
		by[u.ServiceID].Updates = append(by[u.ServiceID].Updates, u)
	}
	return nil
}

func boardRunning(ctx context.Context, tx pgx.Tx, by map[string]*boardService, ids []string) error {
	rows, err := tx.Query(ctx, `select run.service_id::text, run.environment_id::text, run.name, run.is_production, run.ordinal, run.version, run.started_at,
			coalesce(r.commit,''), coalesce(r.id::text,''), coalesce(nullif(run.digest,''),r.digest,'')
 from (select distinct on (d.service_id,d.environment_id) d.service_id,d.environment_id,e.name,e.ordinal,e.is_production,
         d.version,d.started_at,d.release_id,d.digest
       from deployments_live d join environments e on e.tenant_id=d.tenant_id and e.id=d.environment_id
       where d.service_id=any($1::uuid[]) and d.status='succeeded' and not e.ignored and not e.temporary
       order by d.service_id,d.environment_id,d.started_at desc,d.id desc) run
 left join lateral (select r.id,r.commit,r.digest from releases r where r.service_id=run.service_id and r.version=run.version
    and (run.release_id=r.id or (run.release_id is null and r.withdrawn_at is null and (r.environment_id=run.environment_id or r.environment_id is null)
      and (coalesce(run.digest,'')='' or r.digest=run.digest) and r.released_at<=run.started_at))
    order by r.released_at desc,r.id desc limit 1) r on true
 order by run.ordinal, run.name`, ids)
	if err != nil {
		return err
	}
	var sid string
	var r boardRun
	_, err = pgx.ForEachRow(rows, []any{&sid, &r.EnvID, &r.Env, &r.Production, &r.Ordinal, &r.Version, &r.Since, &r.Commit, &r.ReleaseID, &r.Digest}, func() error {
		by[sid].Running = append(by[sid].Running, r)
		return nil
	})
	return err
}

func boardWaitingRows(ctx context.Context, tx pgx.Tx, by map[string]*boardService, ids []string) error {
	rows, err := tx.Query(ctx, `select w.service_id::text, e.id::text, e.name, e.is_production, w.version, w.at, w.approved_at, w.note, coalesce(w.change_id::text, ''), w.external_ref
		from deployments_waiting w join environments e on e.tenant_id = w.tenant_id and e.id = w.environment_id
		where w.service_id = any($1::uuid[]) and not e.ignored and not e.temporary order by e.ordinal, e.name`, ids)
	if err != nil {
		return err
	}
	var sid string
	var w boardWaiting
	_, err = pgx.ForEachRow(rows, []any{&sid, &w.EnvID, &w.Env, &w.Production, &w.Version, &w.At, &w.ApprovedAt, &w.Note, &w.ChangeID, &w.ExternalRef}, func() error {
		by[sid].Waiting = append(by[sid].Waiting, w)
		return nil
	})
	return err
}

func boardCandidates(ctx context.Context, tx pgx.Tx, by map[string]*boardService, ids []string) error {
	rows, err := tx.Query(ctx, `select rc.service_id::text, rc.version, rc.state, rc.commit, coalesce(rc.change_id::text, ''), coalesce(rc.approved_by, ''), rc.approved_at,
			coalesce(rc.pull_request, ''), coalesce(rc.url, ''), case when rc.checks = '[]'::jsonb then coalesce(cr.checks, '[]'::jsonb) else rc.checks end, rc.planned_for, rc.at
		from release_candidates rc
		left join lateral (select c.checks from check_runs c where c.service_id = rc.service_id and rc.commit <> '' and c.commit = rc.commit order by c.at desc limit 1) cr on true
		where rc.service_id = any($1::uuid[]) and rc.state <> 'withdrawn' order by rc.at desc`, ids)
	if err != nil {
		return err
	}
	var sid string
	var v boardVersion
	var checks []byte
	_, err = pgx.ForEachRow(rows, []any{&sid, &v.Version, &v.State, &v.Commit, &v.ChangeID, &v.ApprovedBy, &v.ApprovedAt, &v.PullReq, &v.URL, &checks, &v.PlannedFor, &v.At}, func() error {
		x := v
		x.Checks = nil
		_ = json.Unmarshal(checks, &x.Checks)
		by[sid].Candidates = append(by[sid].Candidates, x)
		return nil
	})
	return err
}

// boardReleases legge le ultime versioni pubblicate: una riga per versione anche se il rilascio è stato
// dichiarato in più ambienti, con l'arrivo in produzione e ciò che c'era prima.
func boardReleases(ctx context.Context, tx pgx.Tx, by map[string]*boardService, ids []string) error {
	rows, err := tx.Query(ctx, `with v as (
			select distinct on (r.service_id, lower(r.version)) r.* from releases r
			where r.service_id = any($1::uuid[]) and r.withdrawn_at is null order by r.service_id, lower(r.version), r.released_at, r.id
		), ranked as (select v.*, row_number() over (partition by v.service_id order by v.released_at desc, v.id desc) as n from v)
		select v.service_id::text, v.id::text, v.version, coalesce(v.commit, ''),
			coalesce(v.change_id, (select rc.change_id from release_changes rc where rc.release_id = v.id order by rc.change_id limit 1))::text,
			coalesce(v.approved_by, ap.approved_by, ''), coalesce(v.approved_at, ap.approved_at), coalesce(v.pull_request, ''), coalesce(v.release_url, ''), v.checks, v.planned_for, v.released_at,
			arr.at, coalesce(arr.envs, '{}'), coalesce(prev.version, ''), coalesce(arr.recorded, '{}'), coalesce(v.digest,'')
		from ranked v
		left join lateral (select x.approved_by, x.approved_at from release_approvals x where x.release_id = v.id order by x.approved_at limit 1) ap on true
		left join lateral (select min(d.started_at) as at, array_agg(distinct e.name) as envs,
            array_agg(distinct e.name) filter (where d.status='succeeded' and d.version=v.version and (coalesce(d.digest,'')='' or coalesce(v.digest,'')='' or d.digest=v.digest) and (d.change_id is null or v.change_id is null or d.change_id=v.change_id)) as recorded from deployments d
			join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id and e.is_production and not e.ignored
			where d.service_id = v.service_id and lower(d.version) = lower(v.version) and d.status in ('succeeded', 'running')) arr on true
		left join lateral (select d.version from deployments d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id and e.is_production and not e.ignored
			where d.service_id = v.service_id and d.status in ('succeeded', 'running') and lower(d.version) <> lower(v.version) and d.started_at < arr.at
			order by d.started_at desc limit 1) prev on true
		where v.n <= $2 order by v.service_id, v.released_at desc, v.id desc`, ids, maxBoardReleases)
	if err != nil {
		return err
	}
	var sid string
	var change *string
	var v boardVersion
	var checks []byte
	_, err = pgx.ForEachRow(rows, []any{&sid, &v.ID, &v.Version, &v.Commit, &change, &v.ApprovedBy, &v.ApprovedAt, &v.PullReq, &v.URL, &checks, &v.PlannedFor, &v.At,
		&v.Arrived, &v.ArrivedEnvs, &v.Previous, &v.RecordedEnvs, &v.Digest}, func() error {
		x := v
		x.RecordedEnvs = slices.Clone(v.RecordedEnvs)
		x.State, x.ChangeID, x.Checks, x.ArrivedEnvs = "published", sqlval.Deref(change), nil, slices.Clone(v.ArrivedEnvs)
		_ = json.Unmarshal(checks, &x.Checks)
		by[sid].Releases = append(by[sid].Releases, x)
		return nil
	})
	return err
}

func boardBranches(ctx context.Context, tx pgx.Tx, by map[string]*boardService, ids []string) error {
	durable, err := durableBranches(ctx, tx)
	if err != nil {
		return err
	}
	// Il ramo principale lo dice l'evento o il connettore; i rami chiusi servono solo a contarli.
	rows, err := tx.Query(ctx, `select b.service_id::text, b.id::text, b.ref, b.kind, coalesce(b.number, 0), b.title, b.target, b.state, b.origin, b.commit, b.ahead, b.behind,
			b.is_default or exists (select 1 from connector_repositories cr where cr.tenant_id = b.tenant_id and cr.mapping_status = 'confirmed' and cr.default_branch = b.ref
				and (lower(cr.service_name) = lower(sv.name) or lower(cr.full_name) = lower(coalesce(sv.repository, '')))),
			b.environment, b.url, b.opened_at, b.last_at, b.source
		from branches b join services sv on sv.tenant_id = b.tenant_id and sv.id = b.service_id
		where b.service_id = any($1::uuid[]) and b.last_at > now() - interval '400 days' order by b.last_at desc`, ids)
	if err != nil {
		return err
	}
	var sid string
	var b boardBranch
	_, err = pgx.ForEachRow(rows, []any{&sid, &b.ID, &b.Ref, &b.Kind, &b.Number, &b.Title, &b.Target, &b.State, &b.Origin, &b.Commit, &b.Ahead, &b.Behind, &b.Default,
		&b.Environment, &b.URL, &b.OpenedAt, &b.LastAt, &b.Source}, func() error {
		b.Durable = branchIsDurable(durable, b.Ref)
		b.Pipeline = Pipeline{State: PipelineNone, Stages: []PipelineStage{}}
		by[sid].Branches = append(by[sid].Branches, b)
		return nil
	})
	if err != nil {
		return err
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
func (s *Service) boardPipelines(ctx context.Context, tx pgx.Tx, by map[string]*boardService, ids []string) error {
	rows, err := tx.Query(ctx, `with last as (
			select distinct on (c.service_id, regexp_replace(coalesce(c.ref, ''), '^refs/heads/', '')) c.service_id, regexp_replace(coalesce(c.ref, ''), '^refs/heads/', '') as ref, c.commit, c.at
			from check_runs c where c.service_id = any($1::uuid[]) and coalesce(c.ref, '') <> '' and c.at > now() - interval '400 days'
			order by c.service_id, regexp_replace(coalesce(c.ref, ''), '^refs/heads/', ''), c.at desc
		)
		select l.service_id::text, l.ref, l.at, bool_or(c.verdict = 'failed'), jsonb_agg(c.checks order by c.at), (array_agg(coalesce(c.url, '') order by (c.verdict = 'failed') desc, c.at desc))[1]
		from last l join check_runs c on c.service_id = l.service_id and c.commit = l.commit and regexp_replace(coalesce(c.ref, ''), '^refs/heads/', '') = l.ref
		group by 1, 2, 3`, ids)
	if err != nil {
		return err
	}
	var sid, ref, url string
	var at time.Time
	var failed bool
	var raw []byte
	runs := map[string]Pipeline{}
	if _, err := pgx.ForEachRow(rows, []any{&sid, &ref, &at, &failed, &raw, &url}, func() error {
		var groups [][]contract.CheckResult
		_ = json.Unmarshal(raw, &groups)
		by[sid].anyRun = true
		state := PipelinePassed
		if failed {
			state = PipelineFailed
		}
		runs[sid+"|"+ref] = pipelineOf(state, slices.Concat(groups...), at.UTC(), url)
		return nil
	}); err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `select distinct on (service_id, ref) service_id::text, ref, at, status, checks, coalesce(url, '') from check_runs_active
		where service_id = any($1::uuid[]) and ref <> '' and at > $2 order by service_id, ref, at desc`, ids, s.now().Add(-activeRunHours*time.Hour))
	if err != nil {
		return err
	}
	var status string
	if _, err := pgx.ForEachRow(rows, []any{&sid, &ref, &at, &status, &raw, &url}, func() error {
		by[sid].anyRun = true
		if old, ok := runs[sid+"|"+ref]; ok && old.At.After(at) {
			return nil
		}
		var checks []contract.CheckResult
		_ = json.Unmarshal(raw, &checks)
		runs[sid+"|"+ref] = pipelineOf(status, checks, at.UTC(), url)
		return nil
	}); err != nil {
		return err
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
func boardCommits(ctx context.Context, tx pgx.Tx, by map[string]*boardService, ids []string) error {
	rows, err := tx.Query(ctx, `select c.service_id::text, max(c.committed_at), count(*) filter (where c.committed_at > l.at)::int, count(*) filter (where c.committed_at > greatest(l.at, i.at))::int
		from service_commits c
		left join (select service_id, max(released_at) as at from releases where service_id = any($1::uuid[]) and withdrawn_at is null group by 1) l on l.service_id = c.service_id
		left join (select d.service_id, max(d.started_at) as at from deployments d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id and not e.temporary
			where d.service_id = any($1::uuid[]) and d.status = 'succeeded'
			  and not exists (select 1 from releases r where r.tenant_id = d.tenant_id and r.service_id = d.service_id and lower(r.version) = lower(d.version))
			group by 1) i on i.service_id = c.service_id
		where c.service_id = any($1::uuid[]) group by 1`, ids)
	if err != nil {
		return err
	}
	var sid string
	var last *time.Time
	var n, pending int
	_, err = pgx.ForEachRow(rows, []any{&sid, &last, &n, &pending}, func() error {
		at := *last
		by[sid].Unreleased, by[sid].Pending, by[sid].LastCommit = n, pending, &at
		return nil
	})
	return err
}

var scanAgg = `max(rep.scanned_at), ` + countSev("critical", "") + `, ` + countSev("high", "") + `, ` + countVulns("f.kev") + `,
	coalesce(array_agg(distinct ` + vulnKey + `) filter (where f.severity in ('critical', 'high')), '{}')`

const scanJoin = ` from rep left join vuln_report_findings l on l.report_id = rep.id left join findings f on f.id = l.finding_id and ` + envOpenCond

// boardScans legge le vulnerabilità delle versioni che contano (quelle che girano, che aspettano e le ultime
// pubblicate) e dei rami aperti.
func boardScans(ctx context.Context, tx pgx.Tx, by map[string]*boardService, ids []string) error {
	var svcs, vers, bsvcs, refs []string
	// Molte pipeline analizzano la versione e non dicono il ramo: serve per il ramo principale.
	lastCommit := map[string]string{}
	rows, err := tx.Query(ctx, `select distinct on (service_id) service_id::text, version, commit from vuln_reports
		where service_id = any($1::uuid[]) and branch = '' order by service_id, scanned_at desc`, ids)
	if err != nil {
		return err
	}
	var id, version, commit string
	if _, err := pgx.ForEachRow(rows, []any{&id, &version, &commit}, func() error {
		by[id].lastScanned, lastCommit[id] = version, commit
		return nil
	}); err != nil {
		return err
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
	read := func(q string, a, b []string, put func(sid, key string, sc *boardScan)) error {
		rows, err := tx.Query(ctx, q, a, b)
		if err != nil {
			return err
		}
		var sid, key string
		var sc boardScan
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
		select rep.sid::text, rep.v, `+scanAgg+scanJoin+` group by 1, 2`, svcs, vers, func(sid, v string, sc *boardScan) { by[sid].scans[v] = sc }); err != nil {
		return err
	}
	if err := read(`with want as (select * from unnest($1::uuid[], $2::text[]) as w(sid, v)),
		rep as (select distinct on (w.sid, w.v, r.scanner) w.sid, w.v, r.id, r.scanned_at from want w
			join vuln_reports r on r.service_id = w.sid and regexp_replace(r.branch, '^refs/heads/', '') = w.v
			order by w.sid, w.v, r.scanner, r.scanned_at desc)
		select rep.sid::text, rep.v, `+scanAgg+scanJoin+` group by 1, 2`, bsvcs, refs, func(sid, v string, sc *boardScan) { by[sid].branchScans[v] = sc }); err != nil {
		return err
	}
	// Se l'ultima versione analizzata è proprio il commit del ramo principale, è l'analisi del ramo.
	for id, b := range by {
		d, sc := b.defaultBranch(), b.scan(b.lastScanned)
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
func (b *boardService) commitOf(version, reported string) string {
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
