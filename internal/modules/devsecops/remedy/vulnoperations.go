package remedy

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/metrics"
	"regia/internal/modules/devsecops/vulns"
)

// CVEOperations rende esplicite tre unità diverse. Il pannello raggruppa il
// lavoro, le installazioni documentano le versioni e ogni scadenza appartiene
// a un singolo rilievo, anche quando compare in più ambienti.
type CVEOperations struct {
	AsOf      time.Time      `json:"as_of"`
	Days      int            `json:"days"`
	ScanDays  int            `json:"scan_days"`
	Installs  []CVEInstall   `json:"installs"`
	Cases     []CriticalCase `json:"cases"`
	Truncated bool           `json:"truncated"`
}

// CVEInstall è una versione installata di un servizio in un ambiente, con i rapporti di scansione
// ricevuti per quell'installazione: ne prova la copertura.
type CVEInstall struct {
	ServiceID   string      `json:"service_id"`
	Service     string      `json:"service"`
	Application *string     `json:"application"`
	AppRef      *string     `json:"application_ref"`
	Environment string      `json:"environment"`
	Version     string      `json:"version"`
	Production  bool        `json:"production"`
	Since       time.Time   `json:"since"`
	HasSource   bool        `json:"has_source"`
	Reports     []CVEReport `json:"reports"`
}

// CVEReport è l'ultimo esito di uno scanner su un'installazione: quando è stato eseguito, quando è
// arrivato a Regia e quanti rilievi conteneva.
type CVEReport struct {
	Scanner  string    `json:"scanner"`
	At       time.Time `json:"at"`
	Received time.Time `json:"received"`
	Findings int       `json:"findings"`
}

// CriticalCase è un rilievo critico di un servizio, aperto o chiuso nella finestra di osservazione,
// con scadenza, assegnatario ed eventuale deroga. Production conta le installazioni in produzione ed
// Exposed quelle in cui l'ultimo rapporto della versione installata riporta ancora il rilievo.
type CriticalCase struct {
	ID          string     `json:"id"`
	Service     string     `json:"service"`
	AppRef      *string    `json:"application_ref"`
	Application *string    `json:"application"`
	CVE         string     `json:"cve"`
	Package     string     `json:"package"`
	Stage       string     `json:"stage"`
	First       time.Time  `json:"first_seen"`
	Due         *time.Time `json:"due_at"`
	Closed      *time.Time `json:"closed_at"`
	Assignee    *string    `json:"assignee"`
	Team        *string    `json:"team"`
	Until       *string    `json:"exception_until"`
	// Evidence: installazioni produttive osservate con una scansione recente
	// dello scanner che ha originato il rilievo.
	Production int `json:"production"`
	Evidence   int `json:"evidence"`
	Exposed    int `json:"exposed"`
}

func (s *Service) cveOperations(ctx context.Context, tx pgx.Tx, board []*devboard.BoardService) (*CVEOperations, error) {
	now := s.NowUTC()
	result := &CVEOperations{AsOf: now, Days: vulns.PhaseDays, ScanDays: metrics.ScanFreshDays, Installs: []CVEInstall{}, Cases: []CriticalCase{}}
	if len(board) == 0 {
		return result, nil
	}
	ids := make([]string, 0, len(board))
	by := make(map[string]*devboard.BoardService, len(board))
	for _, b := range board {
		ids = append(ids, b.ID)
		by[b.ID] = b
	}
	// Una riga per installazione e fonte. Una scansione nuova su un altro
	// ambiente o di un altro scanner non rinnova la prova.
	q := remedysql.New(tx)
	installs, err := q.CveInstallations(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range installs {
		n := len(result.Installs)
		if n == 0 || result.Installs[n-1].ServiceID != r.ServiceID || result.Installs[n-1].Environment != r.Name {
			b := by[r.ServiceID]
			result.Installs = append(result.Installs, CVEInstall{ServiceID: r.ServiceID, Environment: r.Name, Production: r.IsProduction, Version: r.Version, Since: r.StartedAt,
				HasSource: r.HasSource, Service: b.Name, Application: b.App, AppRef: b.AppRef, Reports: []CVEReport{}})
			n++
		}
		if r.Scanner != nil {
			i := &result.Installs[n-1]
			i.Reports = append(i.Reports, CVEReport{Scanner: *r.Scanner, At: *r.ScannedAt, Received: *r.ReceivedAt, Findings: int(*r.Total)})
		}
	}

	// Le prove sono correnti. Una chiusura storica è misurata sul suo timestamp
	// esatto e rimane distinta dalla copertura e dalla presenza odierne.
	cases, err := q.CriticalCases(ctx, remedysql.CriticalCasesParams{ServiceIds: ids, ClosedFrom: now.Add(-vulns.PhaseDays * 24 * time.Hour), ClosedTo: now,
		FreshFrom: now.Add(-metrics.ScanFreshDays * 24 * time.Hour)})
	if err != nil {
		return nil, err
	}
	for _, r := range cases {
		b := by[r.ServiceID]
		result.Cases = append(result.Cases, CriticalCase{ID: r.ID, Service: b.Name, Application: b.App, AppRef: b.AppRef, CVE: r.Cve, Package: r.Package, Stage: r.Stage,
			First: r.FirstSeen, Due: r.DueAt, Closed: r.ClosedAt, Assignee: r.Assignee, Team: r.Team, Until: r.Until, Production: int(r.Production),
			Evidence: int(r.Evidence), Exposed: int(r.Exposed)})
	}
	return result, nil
}

// CVEReleaseOwner è chi esegue, ed eventualmente sostituisce, il rilascio della correzione in un
// ambiente, secondo i piani di rilascio della stessa versione dello stesso servizio.
type CVEReleaseOwner struct {
	Environment string `json:"environment"`
	Executor    string `json:"executor"`
	Substitute  string `json:"substitute"`
}

// Gli esecutori e i sostituti provengono dai piani della stessa versione
// e dello stesso servizio, mai da una versione omonima di un altro servizio.
func attachReleaseOwners(ctx context.Context, tx pgx.Tx, items []Intervention) error {
	var ids, versions []string
	var idx []int
	for i, it := range items {
		if it.State == InterventionReady {
			ids = append(ids, it.ServiceID)
			versions = append(versions, it.Target)
			idx = append(idx, i)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := remedysql.New(tx).ReleaseExecutors(ctx, remedysql.ReleaseExecutorsParams{ServiceIds: ids, Versions: versions})
	if err != nil {
		return err
	}
	for _, r := range rows {
		owner := CVEReleaseOwner{Environment: r.Environment, Executor: r.Executor, Substitute: r.Substitute}
		it := &items[idx[*r.Ord-1]]
		if !slices.Contains(it.ReleaseOwners, owner) {
			it.ReleaseOwners = append(it.ReleaseOwners, owner)
		}
	}
	return nil
}
