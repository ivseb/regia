package metrics

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/metricssql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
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
	Critical int        `json:"critical"`
	High     int        `json:"high"`
	Medium   int        `json:"medium"`
	Low      int        `json:"low"`
	KEV      int        `json:"kev"`
	Fixable  int        `json:"fixable"` // critiche e alte con una correzione
	Image    vulns.Pair `json:"image"`
	App      vulns.Pair `json:"app"`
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
	Checks   string              `json:"checks"`
	Runtimes []vulns.RuntimeView `json:"runtimes"`
	Waiting  string              `json:"waiting"` // la versione approvata e non ancora installata qui

	// Today è nil se la versione che gira non è mai stata analizzata: non vuol dire pulita.
	Today     *Severities `json:"today"`
	ScannedAt *time.Time  `json:"scanned_at"`
	// OldScan: la più vecchia fra le ultime analisi per fonte ha più di scanFreshDays giorni, quindi le CVE uscite dopo non si vedono.
	OldScan bool `json:"old_scan"`
	// AtRelease: com'era la stessa versione quando è arrivata: dichiarato dalla pipeline, o l'ultima analisi di prima
	// dell'arrivo, o la prima di dopo.
	AtRelease *vulns.Pair `json:"at_release"`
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
	Points    []time.Time             `json:"points"`
	Envs      []devboard.EnvColumn    `json:"environments"`
	Assets    []devboard.MatrixAppRef `json:"assets"`
	Installs  []*DashInstall          `json:"installs"`
	Releases  []DashRelease           `json:"releases"`
	StaleDays int                     `json:"stale_days"`
	ScanDays  int                     `json:"scan_days"`
	Truncated bool                    `json:"truncated"`
}

const (
	// ScanFreshDays: la pipeline analizza almeno una volta alla settimana; un giorno di margine.
	ScanFreshDays   = 8
	dashPoints      = 30
	maxDashReleases = 1000
)

// DashboardPeriods sono i periodi dell'andamento, in giorni.
var DashboardPeriods = []int{30, 90, 360}

// ServiceDashboardOf compone il cruscotto degli ultimi days giorni.
func (s *Service) ServiceDashboardOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl devboard.MatrixFilter, days int) (*ServiceDashboard, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	if days == 0 {
		days = DashboardPeriods[0]
	}
	if !slices.Contains(DashboardPeriods, days) {
		return nil, engine.InvalidValue("days", "il periodo è 30, 90 o 360 giorni")
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	board, truncated, err := s.LoadBoard(ctx, tx, actor.MemberID, fl)
	if err != nil {
		return nil, err
	}
	now := s.NowUTC()
	out := &ServiceDashboard{Envs: []devboard.EnvColumn{}, Assets: []devboard.MatrixAppRef{}, Installs: []*DashInstall{}, Releases: []DashRelease{}, StaleDays: st.StaleDays, ScanDays: ScanFreshDays, Truncated: truncated}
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
				out.Envs = append(out.Envs, devboard.EnvColumn{Name: r.Env, Production: r.Production})
			}
			out.Installs = append(out.Installs, dashInstallOf(b, r))
		}
	}
	slices.SortStableFunc(out.Envs, func(a, b devboard.EnvColumn) int {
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

func dashInstallOf(b *devboard.BoardService, r devboard.BoardRun) *DashInstall {
	x := &DashInstall{ServiceID: b.ID, Service: b.Name, AppRef: b.AppRef, App: b.App, Origin: b.Origin, TeamID: b.TeamID, Team: b.Team, Assets: []string{},
		EnvID: r.EnvID, Environment: r.Env, Production: r.Production, Version: r.Version, Commit: r.Commit, Since: r.Since.UTC(), Checks: "none", Runtimes: []vulns.RuntimeView{}}
	for _, w := range b.Waiting {
		if w.EnvID == r.EnvID {
			x.Waiting = w.Version
		}
	}
	if p := b.Prod(); p != nil && !r.Production {
		x.Versus = &DashVersus{Version: p.Version, Same: strings.EqualFold(p.Version, r.Version)}
		if here, there := b.Scan(r.Version), b.Scan(p.Version); here != nil && there != nil {
			x.Versus.Known = true
			x.Versus.Added, x.Versus.Fixed = here.Diff(there)
		}
	}
	return x
}

// dashAssets: gli asset logici che comprendono le applicazioni, tra quelli che chi guarda può vedere.
func dashAssets(ctx context.Context, tx pgx.Tx, out *ServiceDashboard, board []*devboard.BoardService, apps []string) error {
	links, err := metricssql.New(tx).DashAssets(ctx, metricssql.DashAssetsParams{ComposedOf: architecture.RelComposedOf, Uses: architecture.RelUses, Applications: apps})
	if err != nil {
		return err
	}
	of := map[string][]string{}
	for _, l := range links {
		ref, title := l.Ref, l.Title
		of[l.ApplicationID] = append(of[l.ApplicationID], ref)
		if !slices.ContainsFunc(out.Assets, func(a devboard.MatrixAppRef) bool { return a.Ref == ref }) {
			out.Assets = append(out.Assets, devboard.MatrixAppRef{Ref: ref, Title: title})
		}
	}
	appOf := map[string]string{}
	for _, b := range board {
		appOf[b.ID] = sqlval.Deref(b.AppID)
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
	scanSets, err := metricssql.New(tx).DashScanSets(ctx, metricssql.DashScanSetsParams{Services: svcs, Environments: envs, Since: dashPgTimes(since),
		Points: dashPgTimes(points), LastPoint: int64(week - 1)})
	if err != nil {
		return err
	}
	type use struct{ inst, point, set int }
	var uses []use
	var setOf, reports []string // in parallelo: il gruppo (come testo) e una sua analisi
	sets := map[string]int{}
	for _, r := range scanSets {
		n, k, rids, at := int(r.Installation), int(r.Point), r.Reports, r.ScannedAt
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
			out.Installs[n].ScannedAt, out.Installs[n].OldScan = &t, now.Sub(t) > ScanFreshDays*24*time.Hour
		}
	}
	// Testuale: i conteggi usano countSev, countVulns e envOpenCond, composti a runtime.
	rows, err := tx.Query(ctx, `
		with s as (select * from unnest($1::text[], $2::uuid[]) as s(g, rid))
		select s.g, `+vulns.CountSev("critical", "")+`, `+vulns.CountSev("high", "")+`, `+vulns.CountSev("medium", "")+`, `+vulns.CountSev("low", "")+`, `+vulns.CountVulns("f.kev")+`,
			`+vulns.CountVulns("coalesce(f.fixed_in, '') <> '' and f.severity in ('critical', 'high')")+`,
			`+vulns.CountSev("critical", "f.layer = 'image'")+`, `+vulns.CountSev("high", "f.layer = 'image'")+`,
			`+vulns.CountSev("critical", "f.layer is distinct from 'image'")+`, `+vulns.CountSev("high", "f.layer is distinct from 'image'")+`
		from s join vuln_report_findings l on l.report_id = s.rid join findings f on f.id = l.finding_id and `+vulns.EnvOpenCond+` group by 1`, setOf, reports)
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
			x.AtRelease = &vulns.Pair{Critical: c.Critical, High: c.High}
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
	rels, err := vulns.LoadReleases(ctx, tx, `r.withdrawn_at is null and exists (select 1 from unnest($1::uuid[], $2::text[]) as w(sid, v) where w.sid = r.service_id and w.v = lower(r.version))
		order by r.released_at, r.id`, svcs, vers)
	if err != nil {
		return err
	}
	// Il rilascio dichiarato in quell'ambiente, poi quello senza ambiente, poi qualunque altro della stessa versione.
	rank := func(r *vulns.ReleaseView, x *DashInstall) int {
		switch r.Environment {
		case x.Environment:
			return 2
		case "":
			return 1
		}
		return 0
	}
	for _, x := range out.Installs {
		var best *vulns.ReleaseView
		for i := range rels {
			r := &rels[i]
			if r.ServiceID == x.ServiceID && strings.EqualFold(r.Version, x.Version) && (best == nil || rank(r, x) >= rank(best, x)) {
				best = r
			}
		}
		if best == nil {
			continue
		}
		x.ReleaseID, x.RequestedBy, x.ApprovedBy, x.Checks, x.Change = best.ID, sqlval.Deref(best.RequestedBy), sqlval.Deref(best.ApprovedBy), best.ChecksStatus, sqlval.Deref(best.ChangeNumber)
		if best.Change != nil {
			x.Change, x.ChangeTitle = best.Change.Number, best.Change.Title
		}
		if d := best.CVEsDeclared; d != nil {
			x.AtRelease = &vulns.Pair{Critical: d.Critical, High: d.High}
		}
	}
	return nil
}

// dashStates: ciò che il pannello dell'applicazione dice della produzione (servizi fermi, controlli, runtime), oggi e
// sette giorni fa, con le stesse definizioni.
func dashStates(ctx context.Context, tx pgx.Tx, out *ServiceDashboard, ids []string, now time.Time, st core.Settings) error {
	today, err := vulns.StatesAt(ctx, tx, ids, now.Add(time.Minute), true)
	if err != nil {
		return err
	}
	before := now.AddDate(0, 0, -7)
	week, err := vulns.StatesAt(ctx, tx, ids, before, false)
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
			x.Days, x.Stale = devboard.DaysSince(now, *t.LastProdRelease), vulns.Stale(t, now, st.StaleDays)
		} else {
			x.Days = devboard.DaysSince(now, x.Since)
		}
		if w := week[x.ServiceID]; w != nil {
			x.Week.Blocking, x.Week.Stale = vulns.Blocking(w.Checks), vulns.Stale(w, before, st.StaleDays)
		}
	}
	// runtimes lavora per servizio: un ambiente alla volta, perché lo stesso servizio può avere versioni diverse.
	for _, list := range byVersion {
		svcs, vers := make([]string, len(list)), make([]string, len(list))
		for i, x := range list {
			svcs[i], vers[i] = x.ServiceID, x.Version
		}
		rts, err := vulns.Runtimes(ctx, tx, svcs, vers, st, now)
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
	maxReleases := int64(maxDashReleases)
	rows, err := metricssql.New(tx).DashArrivals(ctx, metricssql.DashArrivalsParams{Services: ids, Since: &from, MaxReleases: &maxReleases})
	if err != nil {
		return err
	}
	for _, r := range rows {
		out.Releases = append(out.Releases, DashRelease{ServiceID: r.ServiceID, Environment: r.Environment, Version: r.Version, ReleaseID: r.ReleaseID,
			At: r.At.UTC(), Change: r.ChangeNumber, ChangeTitle: r.ChangeTitle})
	}
	return nil
}

// dashPgTimes prepara gli istanti del cruscotto come elenco di parametri timestamptz.
func dashPgTimes(in []time.Time) []pgtype.Timestamptz {
	out := make([]pgtype.Timestamptz, len(in))
	for i, t := range in {
		out[i] = pgtype.Timestamptz{Time: t, Valid: true}
	}
	return out
}
