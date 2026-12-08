package devsecops

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
)

// Il cruscotto: ogni installazione con le vulnerabilità di oggi, quelle al rilascio e l'andamento nel tempo.
// Il server manda una riga per installazione; filtri, somme e grafici li fa la pagina, così un clic su un grafico
// aggiorna tutti gli altri senza chiedere niente. La scheda di un'applicazione usa le stesse righe.
//
// Si calcola dalla storia delle analisi e delle installazioni. Non contano le vulnerabilità su cui c'è già una
// decisione (accettate, falsi positivi, non ci riguarda): lo stadio è quello di oggi anche per i giorni passati,
// come nella matrice degli ambienti, quindi l'ultimo punto dell'andamento coincide con i numeri di oggi.

// Severities conta le vulnerabilità di una versione.
type Severities struct {
	Critical int  `json:"critical"`
	High     int  `json:"high"`
	Medium   int  `json:"medium"`
	Low      int  `json:"low"`
	KEV      int  `json:"kev"`
	Fixable  int  `json:"fixable"` // critiche e alte con una correzione
	Image    Pair `json:"image"`
	App      Pair `json:"app"`
}

// DashInstall è un servizio in un ambiente.
type DashInstall struct {
	ServiceID   string   `json:"service_id"`
	Service     string   `json:"service"`
	AppRef      *string  `json:"application_ref"`
	App         *string  `json:"application"`
	Origin      string   `json:"origin"`
	TeamID      *string  `json:"team_id"`
	Team        *string  `json:"team"`
	Assets      []string `json:"assets"` // i ref degli asset logici che comprendono l'applicazione
	EnvID       string   `json:"environment_id"`
	Environment string   `json:"environment"`
	Production  bool     `json:"production"`

	Version     string    `json:"version"`
	Commit      string    `json:"commit"`
	Since       time.Time `json:"since"`
	ReleaseID   string    `json:"release_id"`
	Change      string    `json:"change"`
	ChangeTitle string    `json:"change_title"`
	RequestedBy string    `json:"requested_by"`
	ApprovedBy  string    `json:"approved_by"`
	// Checks: ok, warn, exception, failed; none se il rilascio non porta nessun esito.
	Checks   string        `json:"checks"`
	Runtimes []RuntimeView `json:"runtimes"`
	Waiting  string        `json:"waiting"` // la versione approvata e non ancora installata qui

	// Today è nil se la versione che gira non è mai stata analizzata: non vuol dire pulita.
	Today     *Severities `json:"today"`
	ScannedAt *time.Time  `json:"scanned_at"`
	// OldScan: l'ultima analisi ha più di scanFreshDays giorni, quindi le CVE uscite dopo non si vedono.
	OldScan bool `json:"old_scan"`
	// AtRelease: com'era la stessa versione quando è arrivata: dichiarato dalla pipeline, o l'ultima analisi di prima
	// dell'arrivo, o la prima di dopo.
	AtRelease *Pair `json:"at_release"`
	// Days è da quanti giorni gira in produzione senza un rilascio nuovo; Stale: oltre la soglia configurata.
	Days  int  `json:"days"`
	Stale bool `json:"stale"`
	// Versus confronta con la produzione dello stesso servizio; nil in produzione, o se lì non gira.
	Versus *DashVersus `json:"versus"`

	// Series: critiche e alte a ogni istante di Dashboard.Points; null quando non gira o non era analizzata.
	Series []*[2]int `json:"series"`
	Week   DashWeek  `json:"week"`
}

// DashVersus: in che cosa questa installazione è diversa dalla produzione.
type DashVersus struct {
	Version string `json:"version"`
	Same    bool   `json:"same"`
	Known   bool   `json:"known"` // falso se una delle due versioni non è mai stata analizzata
	Added   int    `json:"added"`
	Fixed   int    `json:"fixed"`
}

// DashWeek è la stessa installazione sette giorni fa. Known falso: non girava o non era analizzata.
type DashWeek struct {
	Known    bool `json:"known"`
	Critical int  `json:"critical"`
	High     int  `json:"high"`
	Blocking bool `json:"blocking"`
	Stale    bool `json:"stale"`
}

// DashRelease è l'arrivo di una versione in un ambiente, nel periodo.
type DashRelease struct {
	ServiceID   string    `json:"service_id"`
	Environment string    `json:"environment"`
	Version     string    `json:"version"`
	ReleaseID   string    `json:"release_id"` // vuoto: la pipeline ha detto solo che l'ha installata
	At          time.Time `json:"at"`
	Change      string    `json:"change"`
	ChangeTitle string    `json:"change_title"`
}

// ServiceDashboard è il cruscotto.
type ServiceDashboard struct {
	Points    []time.Time    `json:"points"`
	Envs      []EnvColumn    `json:"environments"`
	Assets    []MatrixAppRef `json:"assets"`
	Installs  []*DashInstall `json:"installs"`
	Releases  []DashRelease  `json:"releases"`
	StaleDays int            `json:"stale_days"`
	ScanDays  int            `json:"scan_days"`
	Truncated bool           `json:"truncated"`
}

const (
	// scanFreshDays: la pipeline analizza almeno una volta alla settimana; un giorno di margine.
	scanFreshDays   = 8
	dashPoints      = 30
	maxDashReleases = 1000
)

// DashboardPeriods sono i periodi dell'andamento, in giorni.
var DashboardPeriods = []int{30, 90, 360}

// ServiceDashboardOf compone il cruscotto degli ultimi days giorni.
func (s *Service) ServiceDashboardOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl MatrixFilter, days int) (*ServiceDashboard, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	if days == 0 {
		days = DashboardPeriods[0]
	}
	if !slices.Contains(DashboardPeriods, days) {
		return nil, engine.InvalidValue("days", "il periodo è 30, 90 o 360 giorni")
	}
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	board, truncated, err := s.loadBoard(ctx, tx, actor.MemberID, fl)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := &ServiceDashboard{Envs: []EnvColumn{}, Assets: []MatrixAppRef{}, Installs: []*DashInstall{}, Releases: []DashRelease{}, StaleDays: st.StaleDays, ScanDays: scanFreshDays, Truncated: truncated}
	step := time.Duration(days) * 24 * time.Hour / dashPoints
	for i := dashPoints; i >= 0; i-- {
		out.Points = append(out.Points, now.Add(-time.Duration(i)*step).UTC())
	}

	var ids, apps []string
	ordinal := map[string]int{}
	for _, b := range board {
		if len(b.Running) == 0 {
			continue
		}
		ids = append(ids, b.ID)
		if b.AppID != nil && !slices.Contains(apps, *b.AppID) {
			apps = append(apps, *b.AppID)
		}
		for _, r := range b.Running {
			if _, ok := ordinal[r.Env]; !ok {
				ordinal[r.Env] = r.Ordinal
				out.Envs = append(out.Envs, EnvColumn{Name: r.Env, Production: r.Production})
			}
			out.Installs = append(out.Installs, b.dashInstall(r))
		}
	}
	slices.SortStableFunc(out.Envs, func(a, b EnvColumn) int {
		if d := ordinal[a.Name] - ordinal[b.Name]; d != 0 {
			return d
		}
		return strings.Compare(a.Name, b.Name)
	})
	if len(ids) == 0 {
		return out, nil
	}
	for _, f := range []func() error{
		func() error { return dashAssets(ctx, tx, out, board, apps) },
		func() error { return dashScans(ctx, tx, out, now) },
		func() error { return dashReleaseFacts(ctx, tx, out) },
		func() error { return dashStates(ctx, tx, out, ids, now, st) },
		func() error { return dashArrivals(ctx, tx, out, ids, now.AddDate(0, 0, -days)) },
	} {
		if err := f(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (b *boardService) dashInstall(r boardRun) *DashInstall {
	x := &DashInstall{ServiceID: b.ID, Service: b.Name, AppRef: b.AppRef, App: b.App, Origin: b.Origin, TeamID: b.TeamID, Team: b.Team, Assets: []string{},
		EnvID: r.EnvID, Environment: r.Env, Production: r.Production, Version: r.Version, Commit: r.Commit, Since: r.Since.UTC(), Checks: "none", Runtimes: []RuntimeView{}}
	for _, w := range b.Waiting {
		if w.EnvID == r.EnvID {
			x.Waiting = w.Version
		}
	}
	if p := b.prod(); p != nil && !r.Production {
		x.Versus = &DashVersus{Version: p.Version, Same: strings.EqualFold(p.Version, r.Version)}
		if here, there := b.scan(r.Version), b.scan(p.Version); here != nil && there != nil {
			x.Versus.Known = true
			x.Versus.Added, x.Versus.Fixed = here.diff(there)
		}
	}
	return x
}

// dashAssets: gli asset logici che comprendono le applicazioni, tra quelli che chi guarda può vedere.
func dashAssets(ctx context.Context, tx pgx.Tx, out *ServiceDashboard, board []*boardService, apps []string) error {
	rows, err := tx.Query(ctx, `select distinct r.target_id::text, e.ref, e.title from relations r
		join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key in ('`+architecture.RelComposedOf+`', '`+architecture.RelUses+`')
		join ext_logical_asset x on x.tenant_id = r.tenant_id and x.element_id = r.source_id
		join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		where r.target_id = any($1::uuid[]) order by 3, 2`, apps)
	if err != nil {
		return err
	}
	of := map[string][]string{}
	var app, ref, title string
	if _, err := pgx.ForEachRow(rows, []any{&app, &ref, &title}, func() error {
		of[app] = append(of[app], ref)
		if !slices.ContainsFunc(out.Assets, func(a MatrixAppRef) bool { return a.Ref == ref }) {
			out.Assets = append(out.Assets, MatrixAppRef{Ref: ref, Title: title})
		}
		return nil
	}); err != nil {
		return err
	}
	appOf := map[string]string{}
	for _, b := range board {
		appOf[b.ID] = deref(b.AppID)
	}
	for _, x := range out.Installs {
		if a := of[appOf[x.ServiceID]]; a != nil {
			x.Assets = a
		}
	}
	return nil
}

// dashScans riempie Today, AtRelease, Week e Series. Prima sceglie quali analisi valgono in ogni istante (l'ultima di
// ogni scanner sulla versione che girava allora), poi conta una volta sola ogni gruppo di analisi diverso: tra un
// rilascio e l'altro sono quasi sempre le stesse.
func dashScans(ctx context.Context, tx pgx.Tx, out *ServiceDashboard, now time.Time) error {
	svcs, envs, since := make([]string, len(out.Installs)), make([]string, len(out.Installs)), make([]time.Time, len(out.Installs))
	for i, x := range out.Installs {
		svcs[i], envs[i], since[i] = x.ServiceID, x.EnvID, x.Since
	}
	// Gli istanti: quelli dell'andamento, poi sette giorni fa.
	points := append(slices.Clone(out.Points), now.AddDate(0, 0, -7))
	week := len(points) - 1
	points[week-1] = now.Add(time.Minute) // l'ultimo punto è adesso, con ciò che è appena arrivato
	rows, err := tx.Query(ctx, `
		with inst as (select * from unnest($1::uuid[], $2::uuid[], $5::timestamptz[]) with ordinality as i(sid, eid, since, n)),
		run as (
			select i.n, i.sid, i.since, p.k, p.t, v.version from inst i cross join unnest($3::timestamptz[]) with ordinality as p(t, k)
			cross join lateral (select d.version from deployments d where d.service_id = i.sid and d.environment_id = i.eid
				and d.status in ('succeeded', 'running') and d.started_at <= p.t order by d.started_at desc limit 1) v
		),
		vers as (select distinct sid, lower(version) as v from run),
		rep as (select vers.sid, vers.v, r.id, r.scanner, r.scanned_at from vers join vuln_reports r on r.service_id = vers.sid and lower(r.version) = vers.v),
		valid as (
			select distinct on (run.n, run.k, rep.scanner) run.n, run.k, rep.id, rep.scanned_at from run
			join rep on rep.sid = run.sid and rep.v = lower(run.version) and rep.scanned_at <= run.t
			order by run.n, run.k, rep.scanner, rep.scanned_at desc
		)
		select n::int - 1, k::int - 1, array_agg(id::text order by id), max(scanned_at) from valid group by 1, 2
		union all
		-- la versione che gira adesso com'era al suo arrivo: per ogni scanner l'ultima analisi di prima, o la prima di dopo
		select n::int - 1, -1, array_agg(id::text order by id), max(scanned_at) from (
			select distinct on (run.n, rep.scanner) run.n, rep.id, rep.scanned_at, rep.scanner from run
			join rep on rep.sid = run.sid and rep.v = lower(run.version) where run.k = $4 + 1
			order by run.n, rep.scanner, rep.scanned_at > run.since, abs(extract(epoch from rep.scanned_at - run.since))) x group by 1`,
		svcs, envs, points, week-1, since)
	if err != nil {
		return err
	}
	type use struct{ inst, point, set int }
	var uses []use
	var setOf, reports []string // in parallelo: il gruppo (come testo) e una sua analisi
	sets := map[string]int{}
	var n, k int
	var rids []string
	var at time.Time
	if _, err := pgx.ForEachRow(rows, []any{&n, &k, &rids, &at}, func() error {
		key := strings.Join(rids, ",")
		i, ok := sets[key]
		if !ok {
			i = len(sets)
			sets[key] = i
			for _, r := range rids {
				setOf, reports = append(setOf, strconv.Itoa(i)), append(reports, r)
			}
		}
		uses = append(uses, use{n, k, i})
		if k == week-1 {
			t := at.UTC()
			out.Installs[n].ScannedAt, out.Installs[n].OldScan = &t, now.Sub(t) > scanFreshDays*24*time.Hour
		}
		return nil
	}); err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `
		with s as (select * from unnest($1::text[], $2::uuid[]) as s(g, rid)),
		f as (select distinct s.g, f.id, f.severity, f.kev, coalesce(f.layer, 'app') as layer, coalesce(f.fixed_in, '') <> '' as fixable
			from s join vuln_report_findings l on l.report_id = s.rid join findings f on f.id = l.finding_id and `+envOpenCond+`)
		select g, count(*) filter (where severity = 'critical')::int, count(*) filter (where severity = 'high')::int,
			count(*) filter (where severity = 'medium')::int, count(*) filter (where severity = 'low')::int, count(*) filter (where kev)::int,
			count(*) filter (where fixable and severity in ('critical', 'high'))::int,
			count(*) filter (where severity = 'critical' and layer = 'image')::int, count(*) filter (where severity = 'high' and layer = 'image')::int,
			count(*) filter (where severity = 'critical' and layer <> 'image')::int, count(*) filter (where severity = 'high' and layer <> 'image')::int
		from f group by g`, setOf, reports)
	if err != nil {
		return err
	}
	counts := make([]Severities, len(sets)) // un gruppo senza righe è stato analizzato ed è a zero
	var g string
	var c Severities
	if _, err := pgx.ForEachRow(rows, []any{&g, &c.Critical, &c.High, &c.Medium, &c.Low, &c.KEV, &c.Fixable, &c.Image.Critical, &c.Image.High, &c.App.Critical, &c.App.High}, func() error {
		i, err := strconv.Atoi(g)
		counts[i] = c
		return err
	}); err != nil {
		return err
	}
	for _, x := range out.Installs {
		x.Series = make([]*[2]int, len(out.Points))
	}
	for _, u := range uses {
		x, c := out.Installs[u.inst], counts[u.set]
		switch u.point {
		case -1:
			x.AtRelease = &Pair{Critical: c.Critical, High: c.High}
		case week:
			x.Week.Known, x.Week.Critical, x.Week.High = true, c.Critical, c.High
		default:
			x.Series[u.point] = &[2]int{c.Critical, c.High}
			if u.point == week-1 {
				x.Today = &c
			}
		}
	}
	return nil
}

// dashReleaseFacts: il rilascio di ogni versione installata (change, approvazione, controlli, CVE dichiarate).
func dashReleaseFacts(ctx context.Context, tx pgx.Tx, out *ServiceDashboard) error {
	svcs, vers := make([]string, len(out.Installs)), make([]string, len(out.Installs))
	for i, x := range out.Installs {
		svcs[i], vers[i] = x.ServiceID, strings.ToLower(x.Version)
	}
	rels, err := loadReleases(ctx, tx, `r.withdrawn_at is null and exists (select 1 from unnest($1::uuid[], $2::text[]) as w(sid, v) where w.sid = r.service_id and w.v = lower(r.version))
		order by r.released_at, r.id`, svcs, vers)
	if err != nil {
		return err
	}
	// Il rilascio dichiarato in quell'ambiente, poi quello senza ambiente, poi qualunque altro della stessa versione.
	rank := func(r *ReleaseView, x *DashInstall) int {
		switch r.Environment {
		case x.Environment:
			return 2
		case "":
			return 1
		}
		return 0
	}
	for _, x := range out.Installs {
		var best *ReleaseView
		for i := range rels {
			r := &rels[i]
			if r.ServiceID == x.ServiceID && strings.EqualFold(r.Version, x.Version) && (best == nil || rank(r, x) >= rank(best, x)) {
				best = r
			}
		}
		if best == nil {
			continue
		}
		x.ReleaseID, x.RequestedBy, x.ApprovedBy, x.Checks, x.Change = best.ID, deref(best.RequestedBy), deref(best.ApprovedBy), best.ChecksStatus, deref(best.ChangeNumber)
		if best.Change != nil {
			x.Change, x.ChangeTitle = best.Change.Number, best.Change.Title
		}
		if d := best.CVEsDeclared; d != nil {
			x.AtRelease = &Pair{Critical: d.Critical, High: d.High}
		}
	}
	return nil
}

// dashStates: ciò che il pannello dell'applicazione dice della produzione (servizi fermi, controlli, runtime), oggi e
// sette giorni fa, con le stesse definizioni.
func dashStates(ctx context.Context, tx pgx.Tx, out *ServiceDashboard, ids []string, now time.Time, st Settings) error {
	today, err := statesAt(ctx, tx, ids, now.Add(time.Minute), true)
	if err != nil {
		return err
	}
	before := now.AddDate(0, 0, -7)
	week, err := statesAt(ctx, tx, ids, before, false)
	if err != nil {
		return err
	}
	byVersion := map[string][]*DashInstall{}
	for _, x := range out.Installs {
		byVersion[x.Environment] = append(byVersion[x.Environment], x)
		if !x.Production {
			continue
		}
		if t := today[x.ServiceID]; t != nil && t.LastProdRelease != nil {
			x.Days, x.Stale = daysSince(now, *t.LastProdRelease), stale(t, now, st.StaleDays)
		} else {
			x.Days = daysSince(now, x.Since)
		}
		if w := week[x.ServiceID]; w != nil {
			x.Week.Blocking, x.Week.Stale = blocking(w.Checks), stale(w, before, st.StaleDays)
		}
	}
	// runtimes lavora per servizio: un ambiente alla volta, perché lo stesso servizio può avere versioni diverse.
	for _, list := range byVersion {
		svcs, vers := make([]string, len(list)), make([]string, len(list))
		for i, x := range list {
			svcs[i], vers[i] = x.ServiceID, x.Version
		}
		rts, err := runtimes(ctx, tx, svcs, vers, st, now)
		if err != nil {
			return err
		}
		for _, x := range list {
			if r := rts[x.ServiceID]; r != nil {
				x.Runtimes = r
			}
		}
	}
	return nil
}

// dashArrivals: quali versioni sono arrivate in quali ambienti nel periodo, dalla più recente.
func dashArrivals(ctx context.Context, tx pgx.Tx, out *ServiceDashboard, ids []string, from time.Time) error {
	// La stessa versione può avere un rilascio con l'ambiente e uno senza: è un arrivo solo.
	rows, err := tx.Query(ctx, `select * from (select distinct on (a.service_id, a.environment_id, lower(a.version)) a.service_id::text, e.name, a.version, coalesce(a.release_id::text, ''), a.arrived_at as at, coalesce(c.number, r.change_number, ''), coalesce(c.title, '')
		from (select tenant_id, release_id, service_id, version, environment_id, arrived_at from release_arrivals
			union all
			select d.tenant_id, null, d.service_id, min(d.version), d.environment_id, min(d.started_at) from deployments d
			where d.service_id = any($1::uuid[]) and d.status = 'succeeded'
			  and not exists (select 1 from releases r where r.tenant_id = d.tenant_id and r.service_id = d.service_id and lower(r.version) = lower(d.version) and r.withdrawn_at is null)
			group by d.tenant_id, d.service_id, lower(d.version), d.environment_id) a join environments e on e.tenant_id = a.tenant_id and e.id = a.environment_id and not e.ignored and not e.temporary
		left join releases r on r.tenant_id = a.tenant_id and r.id = a.release_id
		left join changes c on c.tenant_id = r.tenant_id and c.kind <> 'version' and c.id = coalesce(r.change_id, (select rc.change_id from release_changes rc
			join changes c2 on c2.tenant_id = rc.tenant_id and c2.id = rc.change_id and c2.kind <> 'version' where rc.release_id = r.id order by c2.created_at desc limit 1))
		where a.service_id = any($1::uuid[]) and a.arrived_at >= $2 and r.withdrawn_at is null
		order by a.service_id, a.environment_id, lower(a.version), a.arrived_at, c.id nulls last) x order by at desc, 4 limit $3`, ids, from, maxDashReleases)
	if err != nil {
		return err
	}
	var r DashRelease
	_, err = pgx.ForEachRow(rows, []any{&r.ServiceID, &r.Environment, &r.Version, &r.ReleaseID, &r.At, &r.Change, &r.ChangeTitle}, func() error {
		x := r
		x.At = r.At.UTC()
		out.Releases = append(out.Releases, x)
		return nil
	})
	return err
}
