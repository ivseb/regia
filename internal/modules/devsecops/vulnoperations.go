package devsecops

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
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

type CVEReport struct {
	Scanner  string    `json:"scanner"`
	At       time.Time `json:"at"`
	Received time.Time `json:"received"`
	Findings int       `json:"findings"`
}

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

func (s *Service) cveOperations(ctx context.Context, tx pgx.Tx, board []*boardService) (*CVEOperations, error) {
	now := s.now()
	result := &CVEOperations{AsOf: now, Days: PhaseDays, ScanDays: scanFreshDays, Installs: []CVEInstall{}, Cases: []CriticalCase{}}
	if len(board) == 0 {
		return result, nil
	}
	ids := make([]string, 0, len(board))
	by := make(map[string]*boardService, len(board))
	for _, b := range board {
		ids = append(ids, b.ID)
		by[b.ID] = b
	}
	// Una riga per installazione e fonte. Una scansione nuova su un altro
	// ambiente o di un altro scanner non rinnova la prova.
	rows, err := tx.Query(ctx, `with installed as (`+envRunningSQL("d.service_id = any($1::uuid[]) and d.status='succeeded'")+`)
  select i.service_id::text, i.name, i.is_production, i.version, i.started_at,
   exists(select 1 from vuln_reports v where v.service_id=i.service_id),
   r.scanner,r.scanned_at,r.received_at,r.total
  from installed i left join lateral (
   select distinct on (v.scanner) v.scanner,v.scanned_at,v.received_at,v.total from vuln_reports v
   where v.service_id=i.service_id and lower(v.version)=lower(i.version)
   order by v.scanner,v.scanned_at desc,v.received_at desc,v.id desc
  ) r on true order by i.is_production desc,i.ordinal,i.name,i.service_id,r.scanner`, ids)
	if err != nil {
		return nil, err
	}
	var install CVEInstall
	var scanner *string
	var at, received *time.Time
	var count *int
	_, err = pgx.ForEachRow(rows, []any{&install.ServiceID, &install.Environment, &install.Production, &install.Version, &install.Since, &install.HasSource, &scanner, &at, &received, &count}, func() error {
		n := len(result.Installs)
		if n == 0 || result.Installs[n-1].ServiceID != install.ServiceID || result.Installs[n-1].Environment != install.Environment {
			b := by[install.ServiceID]
			install.Service, install.Application, install.AppRef = b.Name, b.App, b.AppRef
			install.Reports = []CVEReport{}
			result.Installs = append(result.Installs, install)
			n++
		}
		if scanner != nil {
			i := &result.Installs[n-1]
			i.Reports = append(i.Reports, CVEReport{Scanner: *scanner, At: *at, Received: *received, Findings: *count})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Le prove sono correnti. Una chiusura storica è misurata sul suo timestamp
	// esatto e rimane distinta dalla copertura e dalla presenza odierne.
	const limit = 5000
	rows, err = tx.Query(ctx, `with prod as (`+envRunningSQL("d.service_id=any($1::uuid[]) and e.is_production and d.status='succeeded'")+`),
 rep as (select distinct on (p.service_id,p.environment_id,r.scanner)
    p.service_id,p.environment_id,r.scanner,r.id,r.scanned_at
    from prod p left join vuln_reports r on r.service_id=p.service_id and lower(r.version)=lower(p.version)
    order by p.service_id,p.environment_id,r.scanner,r.scanned_at desc,r.received_at desc,r.id desc),
 selected as (select f.tenant_id,f.id,f.service_id,f.source,f.cve,coalesce(f.package,'') as pkg,f.stage,f.first_seen,f.due_at,f.closed_at,
    f.assignee_id,f.team_id,f.exception_id
    from findings f where f.service_id=any($1::uuid[]) and f.category='vulnerability' and f.severity='critical'
    and (f.stage in ('open','taken','in_progress','exception') or (f.stage in ('resolved','closed') and f.closed_at between $2 and $3))
    order by (f.stage in ('closed','resolved')),f.first_seen,f.id limit $5)
 select f.id::text,f.service_id::text,f.cve,f.pkg,f.stage,f.first_seen,f.due_at,f.closed_at,
    m.display_name,t.name,to_char(x.until,'YYYY-MM-DD'),
    count(distinct r.environment_id),count(distinct r.environment_id) filter (where r.scanner=f.source and r.scanned_at between $4 and $3),
    count(distinct r.environment_id) filter (where l.finding_id is not null)
 from selected f left join rep r on r.service_id=f.service_id
 left join vuln_report_findings l on l.report_id=r.id and l.finding_id=f.id
 left join members m on m.tenant_id=f.tenant_id and m.id=f.assignee_id left join teams t on t.tenant_id=f.tenant_id and t.id=f.team_id
 left join vuln_exceptions x on x.tenant_id=f.tenant_id and x.id=f.exception_id
 group by f.id,f.service_id,f.cve,f.pkg,f.stage,f.first_seen,f.due_at,f.closed_at,m.display_name,t.name,x.until
 order by (f.stage in ('closed','resolved')),f.first_seen,f.id`, ids, now.Add(-PhaseDays*24*time.Hour), now, now.Add(-scanFreshDays*24*time.Hour), limit+1)
	if err != nil {
		return nil, err
	}
	var c CriticalCase
	var id string
	_, err = pgx.ForEachRow(rows, []any{&c.ID, &id, &c.CVE, &c.Package, &c.Stage, &c.First, &c.Due, &c.Closed, &c.Assignee, &c.Team, &c.Until, &c.Production, &c.Evidence, &c.Exposed}, func() error {
		b := by[id]
		c.Service, c.Application, c.AppRef = b.Name, b.App, b.AppRef
		if len(result.Cases) < limit {
			result.Cases = append(result.Cases, c)
		} else {
			result.Truncated = true
		}
		return nil
	})
	return result, err
}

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
	rows, err := tx.Query(ctx, `select k.ord,coalesce(p.environment,''),m.display_name,coalesce(b.display_name,'')
 from unnest($1::uuid[],$2::text[]) with ordinality as k(sid,version,ord)
 join release_plans p on p.service_id=k.sid and lower(p.version)=lower(k.version) and p.status='planned'
 join release_duties d on d.plan_id=p.id and d.tenant_id=p.tenant_id and d.duty='executor'
 join members m on m.id=d.member_id and m.tenant_id=d.tenant_id
 left join members b on b.id=d.substitute_id and b.tenant_id=d.tenant_id
 order by k.ord,p.planned_for,p.id`, ids, versions)
	if err != nil {
		return err
	}
	var n int
	var owner CVEReleaseOwner
	_, err = pgx.ForEachRow(rows, []any{&n, &owner.Environment, &owner.Executor, &owner.Substitute}, func() error {
		it := &items[idx[n-1]]
		if !slices.Contains(it.ReleaseOwners, owner) {
			it.ReleaseOwners = append(it.ReleaseOwners, owner)
		}
		return nil
	})
	return err
}
