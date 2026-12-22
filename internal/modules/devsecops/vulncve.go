package devsecops

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/remedysql"
)

// Vista per CVE e orologio per fase (DevSecOps).
//
// Quando un problema tocca molto (una libreria usata ovunque, una CVE critica) si ragiona per CVE, non per
// finding: quante applicazioni, quante scadute, il triage è fatto? La vista raggruppa i finding
// per CVE; il dettaglio mostra ogni applicazione colpita e le dichiarazioni di triage.
//
// L'orologio per fase divide il tempo di una vulnerabilità in smistamento (dalla scoperta alla
// prima decisione), correzione, approvazione (attese di una firma) e rilascio (da «risolta» a
// quando sparisce dalla produzione): il confronto tra team non punisce chi aspetta la firma
// di un altro.

// CVERow è una CVE con i suoi finding.
type CVERow struct {
	CVE         string     `json:"cve"`
	Severity    string     `json:"severity"`
	KEV         bool       `json:"kev"`
	EPSS        *float64   `json:"epss"`
	Apps        int        `json:"applications"`
	Open        int        `json:"open"`
	Overdue     int        `json:"overdue"`
	NotAffected int        `json:"not_affected"`
	Exception   int        `json:"exception"`
	Closed      int        `json:"closed"`
	Total       int        `json:"total"`
	DueAt       *time.Time `json:"due_at"`
	FirstSeen   time.Time  `json:"first_seen"`
	Packages    []string   `json:"packages"`
	FixedIn     *string    `json:"fixed_in"`
	// Triage: not_affected (tutte le aperte coperte), affected (confermata), partial, none,
	// closed (niente di aperto: nessun triage da fare).
	Triage     string `json:"triage"`
	Statements int    `json:"statements"`
	// Ready: tra quelle aperte, quante sono già corrette in una versione pronta e aspettano solo il rilascio: la
	// pagina Vulnerabilità non le conta tra quelle da correggere, e nemmeno l'elenco.
	Ready int `json:"ready"`
}

// CVEList è una pagina della vista per CVE.
type CVEList struct {
	Items []CVERow `json:"items"`
	Total int      `json:"total"`
}

const cveAgg = `f.cve as cve,
	(array['info','low','medium','high','critical'])[max(array_position(array['info','low','medium','high','critical'], f.severity))] as severity,
	bool_or(f.kev) as kev, round(max(f.epss)::numeric, 4)::float8 as epss,
	count(distinct f.application_element_id) filter (where f.stage in ` + OpenStages + `)::int as apps,
	count(*) filter (where f.stage in ` + OpenStages + `)::int as open,
	count(*) filter (where f.stage in ` + OpenStages + ` and f.due_at < $1::timestamptz)::int as overdue,
	count(*) filter (where f.stage = 'not_affected')::int as not_affected,
	count(*) filter (where f.stage = 'exception')::int as exc,
	count(*) filter (where f.stage in ('resolved','closed','false_positive'))::int as closed,
	count(*)::int as total,
	min(f.due_at) filter (where f.stage in ` + OpenStages + `) as due_at,
	min(f.first_seen) as first_seen,
	(array_agg(distinct f.package order by f.package) filter (where f.package is not null))[1:5] as packages,
	max(f.fixed_in) as fixed_in,
	count(*) filter (where f.stage in ` + OpenStages + ` and vst.status = 'affected')::int as affected,
	(select count(*) from vuln_statements s2 where s2.cve = f.cve and s2.revoked_at is null and s2.until >= $2::date)::int as statements`

func scanCVE(row pgx.Row) (CVERow, error) {
	var c CVERow
	var affected int
	err := row.Scan(&c.CVE, &c.Severity, &c.KEV, &c.EPSS, &c.Apps, &c.Open, &c.Overdue, &c.NotAffected, &c.Exception, &c.Closed, &c.Total,
		&c.DueAt, &c.FirstSeen, &c.Packages, &c.FixedIn, &affected, &c.Statements)
	if c.Packages == nil {
		c.Packages = []string{}
	}
	switch {
	case c.Open == 0 && c.NotAffected > 0:
		c.Triage = "not_affected"
	case c.Open == 0:
		// Niente di aperto (chiusa, risolta, in eccezione): non c'è nessun triage da fare.
		c.Triage = "closed"
	case c.Open > 0 && affected == c.Open:
		c.Triage = "affected"
	case affected > 0 || c.NotAffected > 0:
		c.Triage = "partial"
	default:
		c.Triage = "none"
	}
	return c, err
}

// ListCVEs raggruppa per CVE. Senza stadio (o «open») mostra le CVE con qualcosa da fare o
// dichiarate «non ci riguarda»; «all» anche quelle chiuse. Ordine: sfruttate, scadute, gravità.
func (s *Service) ListCVEs(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl VulnFilter) (*CVEList, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	now := s.NowUTC()
	where, args := fl.Where(3, actor.MemberID, true, now, 0)
	having := "count(*) filter (where f.stage in " + OpenStages + " or f.stage = 'not_affected') > 0"
	switch fl.Stage {
	case "all":
		having = "true"
	case "untriaged":
		having = "count(*) filter (where f.stage in " + OpenStages + " and vst.id is null) > 0"
	}
	if fl.Due == "overdue" {
		having += " and count(*) filter (where f.stage in " + OpenStages + " and f.due_at < $1::timestamptz) > 0"
	}
	common := append([]any{now, s.Today()}, args...)
	base := " " + VulnFrom + " where $1::timestamptz is not null and $2::date is not null and " + where + " and f.cve is not null group by f.cve having " + having
	var total int
	// Testuale: il perimetro (base) e il suo ordinamento sono composti a runtime da VulnFilter, con i frammenti condivisi della vista delle vulnerabilità.
	if err := tx.QueryRow(ctx, "select count(*) from (select f.cve"+base+") q", common...).Scan(&total); err != nil {
		return nil, err
	}
	limit := fl.Limit
	if limit < 1 || limit > 200 {
		limit = 50
	}
	order := "q.kev desc, q.overdue desc, array_position(array['info','low','medium','high','critical'], q.severity) desc, q.open desc, q.cve"
	switch fl.Sort {
	case "applications":
		order = "q.apps desc, q.overdue desc, q.cve"
	case "age":
		order = "q.first_seen, q.cve"
	case "epss":
		order = "q.epss desc nulls last, q.cve"
	}
	// Testuale: stesso perimetro composto a runtime (base) e ordinamento scelto dal chiamante.
	rows, err := tx.Query(ctx, "select * from (select "+cveAgg+base+") q order by "+order+
		" limit "+strconv.Itoa(limit)+" offset "+strconv.Itoa(max(fl.Offset, 0)), common...)
	if err != nil {
		return nil, err
	}
	out := &CVEList{Items: []CVERow{}, Total: total}
	for rows.Next() {
		c, err := scanCVE(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out.Items = append(out.Items, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil || fl.Scoped || fl.Env != "" {
		return out, err
	}
	return out, s.readyCVEs(ctx, tx, actor, fl, out.Items)
}

// readyCVEs segna, per ogni CVE, quante delle aperte sono già corrette e aspettano il rilascio: le righe «ready» della
// pagina Vulnerabilità (interventions), così i due elenchi dicono la stessa cosa.
func (s *Service) readyCVEs(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl VulnFilter, items []CVERow) error {
	if len(items) == 0 {
		return nil
	}
	// Conta le stesse correzioni della vista operativa senza costruire
	// gli interventi di tutte le altre CVE a ogni cambio di pagina.
	codes := make([]string, 0, len(items))
	for _, item := range items {
		if item.Open > 0 {
			codes = append(codes, item.CVE)
		}
	}
	if len(codes) == 0 {
		return nil
	}
	vf := VulnFilter{Team: fl.Team, Application: fl.Application, Origin: fl.Origin}
	rows, _, err := s.RemedyRowsFor(ctx, tx, actor, vf, codes)
	if err != nil || len(rows) == 0 {
		return err
	}
	services := []string{}
	seen := map[string]bool{}
	for _, r := range rows {
		if !seen[r.ServiceID] {
			services = append(services, r.ServiceID)
			seen[r.ServiceID] = true
		}
	}
	board, _, err := s.LoadServiceBoard(ctx, tx, actor.MemberID, MatrixFilter{Team: fl.Team, Application: fl.Application, Origin: fl.Origin}, services)
	if err != nil {
		return err
	}
	by := make(map[string]*BoardService, len(board))
	for _, b := range board {
		by[b.ID] = b
	}
	fixedVersion, err := fixedVersionLookup(ctx, tx, by)
	if err != nil {
		return err
	}
	ready := map[string]int{}
	for _, row := range rows {
		if fixedVersion(row) != "" {
			ready[row.CVE]++
		}
	}
	for i := range items {
		items[i].Ready = min(ready[items[i].CVE], items[i].Open)
	}
	return nil
}

// CVEDetail è una CVE: ogni finding (tutti gli stadi), le dichiarazioni di triage e dove
// l'utente può dichiarare.
type CVEDetail struct {
	Page          *HistoryPage       `json:"page,omitempty"`
	StatementPage *HistoryPage       `json:"statement_page,omitempty"`
	Services      []string           `json:"services"`
	Advisory      string             `json:"advisory,omitempty"`
	URLs          []string           `json:"urls"`
	Handoffs      map[string]Handoff `json:"handoffs"`
	CanAssign     bool               `json:"can_assign"`
	CVERow
	Aliases    []string    `json:"aliases"`
	Items      []VulnItem  `json:"items"`
	Statements []Statement `json:"statements"`
	// CanDeclareAll: può dichiarare per tutte le applicazioni (chi fa sicurezza).
	CanDeclareAll bool `json:"can_declare_all"`
	// DeclarableApps: le applicazioni colpite su cui può dichiarare.
	DeclarableApps []IDName `json:"declarable_applications"`
	Justifications []string `json:"justifications"`
	MaxDays        int      `json:"max_days"`
	// Fixes: le correzioni che dichiarano di correggere questa CVE, in qualunque servizio.
	Fixes []FixItem `json:"fixes"`
	// Operations: le ultime richieste «Prepara la correzione» per questa CVE.
	Operations         []OpItem                     `json:"operations"`
	CampaignReferences map[string]CampaignReference `json:"campaign_references,omitempty"`
}

// ClosedBy scrive, per le vulnerabilità chiuse da sole, la versione in produzione al momento della
// chiusura e il change che l'ha portata («chiusa dalla versione 1.4.2, CHG-12»).
func (s *Service) ClosedBy(ctx context.Context, tx pgx.Tx, items []VulnItem) error {
	type chiave struct {
		svc string
		at  time.Time
	}
	visti := map[chiave][2]string{}
	for i := range items {
		v := &items[i]
		if v.Stage != "closed" || v.ClosedBy == nil || *v.ClosedBy != "auto" || v.ClosedAt == nil || v.ServiceID == nil {
			continue
		}
		k := chiave{*v.ServiceID, *v.ClosedAt}
		r, ok := visti[k]
		if !ok {
			dep, err := remedysql.New(tx).ClosingDeployment(ctx, remedysql.ClosingDeploymentParams{ServiceID: k.svc, At: k.at})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			ver, chg := dep.Version, dep.ChangeRef
			if ver == "" {
				if ver, err = TrackedVersion(ctx, tx, k.svc, k.at); err != nil {
					return err
				}
			}
			r = [2]string{ver, chg}
			visti[k] = r
		}
		v.ClosedVersion, v.ClosedChange = r[0], r[1]
	}
	return nil
}

// fixesOfCVE: le correzioni che dichiarano di correggere almeno una vulnerabilità di questa CVE.
func (s *Service) fixesOfCVE(ctx context.Context, tx pgx.Tx, cve string) ([]FixItem, error) {
	pol, _, err := LoadFixPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := remedysql.New(tx).FixesOfCVE(ctx, cve)
	if err != nil {
		return nil, err
	}
	out := make([]FixItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, fixItemFromRow(remedysql.FixByRefRow(r), pol))
	}
	return out, nil
}

// opsOfCVE: le ultime richieste «Prepara la correzione» per la CVE.
func (s *Service) opsOfCVE(ctx context.Context, tx pgx.Tx, cve string) ([]OpItem, error) {
	// Testuale: colonne e join delle richieste operative sono i frammenti opCols e opFrom di ops.go.
	rows, err := tx.Query(ctx, "select "+OpCols+OpFrom+" where r.kind = 'prepare_fix' and r.cve = $1 order by r.created_at desc limit 5", cve)
	if err != nil {
		return nil, err
	}
	out := []OpItem{}
	now := s.NowUTC()
	for rows.Next() {
		x, err := ScanOp(rows, now)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, x)
	}
	rows.Close()
	return out, rows.Err()
}

// CVEDetail legge una CVE.
func (s *Service) CVEDetail(ctx context.Context, tx pgx.Tx, actor engine.Actor, cve string, fl VulnFilter, page *HistoryPage, rowsOnly bool) (*CVEDetail, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	cve = strings.ToUpper(strings.TrimSpace(cve))
	now := s.NowUTC()
	fl.CVE = ""
	where, args := fl.Where(4, actor.MemberID, true, now, 0)
	common := append([]any{now, s.Today(), cve}, args...)
	// Il limite dei cinque pacchetti serve soltanto nell'elenco. Triage e
	// campagne hanno bisogno di tutti i pacchetti, anche oltre la pagina.
	detailAgg := strings.Replace(cveAgg, "[1:5] as packages", " as packages", 1)
	// Testuale: perimetro composto a runtime da VulnFilter (where) sui frammenti condivisi.
	row, err := scanCVE(tx.QueryRow(ctx, "select "+detailAgg+" "+VulnFrom+" where "+where+" and f.cve = $3 group by f.cve", common...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d := &CVEDetail{CVERow: row, Aliases: []string{}, Items: []VulnItem{}, Fixes: []FixItem{}, Operations: []OpItem{}, DeclarableApps: []IDName{}, Justifications: VEXJustifications,
		MaxDays: MaxStatementDays, CanDeclareAll: CanSecure(actor)}
	d.Page = page
	// Il filtro della tabella non restringe il perimetro di dichiarazioni,
	// assegnazioni o campagne. La ricerca è letterale, anche per % e _.
	scope := VulnFrom + ` where $1::timestamptz is not null and $2::date is not null and ` + where + ` and f.cve=$3`
	table := scope
	params := common
	if page != nil {
		page.Total = d.Total
		if page.Search != "" {
			params = append(params, StageNames, page.Search)
			table += ` and strpos(lower(concat_ws(' ',ae.title,ae.ref,sv.name,f.package,f.installed_version,$` + Itoa(len(params)-1) + `::jsonb->>f.stage)),lower($` + Itoa(len(params)) + `::text))>0`
			if err := page.Count(ctx, tx, table, params...); err != nil {
				return nil, err
			}
		}
	}
	const order = ` order by case when f.stage in ` + OpenStages + ` then 0 when f.stage = 'exception' then 1 when f.stage = 'not_affected' then 2 else 3 end,
  f.due_at nulls last, ae.title nulls last,f.id`
	// Testuale: tabella e ordine dipendono dal filtro e dalla pagina scelti dal chiamante.
	rows, err := tx.Query(ctx, "select "+VulnCols+table+order+page.Window(""), params...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		v, err := ScanVuln(rows, now)
		if err != nil {
			rows.Close()
			return nil, err
		}
		d.Items = append(d.Items, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	d.CanAssign = CanAct(actor)
	if d.Handoffs, err = Handoffs(ctx, tx, d.Items); err != nil {
		return nil, err
	}
	if err := FillVulnWhere(ctx, tx, d.Items); err != nil {
		return nil, err
	}
	if err := s.ClosedBy(ctx, tx, d.Items); err != nil {
		return nil, err
	}
	if rowsOnly {
		return d, nil
	}
	// Testuale: scoped riusa il perimetro composto a runtime (scope e order).
	if err = tx.QueryRow(ctx, `with scoped as (
   select f.aliases,f.summary,f.url,sv.name `+scope+order+`)
   select array(select distinct a from scoped,unnest(aliases) a where a is not null order by a),
    array(select distinct name from scoped where name is not null order by name),
    coalesce((select summary from scoped where btrim(summary)<>'' limit 1),''),
    array(select distinct btrim(url) from scoped where btrim(url)~*'^https?://' order by 1 limit 3)`, common...).Scan(&d.Aliases, &d.Services, &d.Advisory, &d.URLs); err != nil {
		return nil, err
	}
	// L'anteprima della campagna ha lo stesso perimetro dell'apertura, anche
	// quando la tabella mostra solo una pagina o un'applicazione.
	if CanSecure(actor) {
		finds, err := loadCampaignFindings(ctx, tx, cve, "", now)
		if err != nil {
			return nil, err
		}
		d.CampaignReferences = map[string]CampaignReference{"": campaignReference(finds, now)}
		byPackage := make(map[string][]campaignFinding)
		for _, f := range finds {
			key := strings.ToLower(f.pkg)
			byPackage[key] = append(byPackage[key], f)
		}
		for _, pkg := range d.Packages {
			if pkg != "" {
				d.CampaignReferences[pkg] = campaignReference(byPackage[strings.ToLower(pkg)], now)
			}
		}
	}
	if d.Fixes, err = s.fixesOfCVE(ctx, tx, cve); err != nil {
		return nil, err
	}
	if d.Operations, err = s.opsOfCVE(ctx, tx, cve); err != nil {
		return nil, err
	}
	if page != nil {
		d.StatementPage = &HistoryPage{Limit: 25}
	}
	if d.Statements, err = s.ListStatements(ctx, tx, actor, cve, "", d.StatementPage, true); err != nil {
		return nil, err
	}
	if CanAct(actor) {
		led, err := LedApps(ctx, tx, actor)
		if err != nil {
			return nil, err
		}
		// Testuale: usa il perimetro composto a runtime (scope).
		apps, err := tx.Query(ctx, `select distinct f.application_element_id::text, coalesce(ae.ref,''),coalesce(ae.title,'') `+scope+` and f.application_element_id is not null`, common...)
		if err != nil {
			return nil, err
		}
		all, err := pgx.CollectRows(apps, pgx.RowToStructByPos[IDName])
		if err != nil {
			return nil, err
		}
		for _, app := range all {
			if d.CanDeclareAll || slices.Contains(led, app.ID) {
				d.DeclarableApps = append(d.DeclarableApps, app)
			}
		}
		sort.Slice(d.DeclarableApps, func(i, j int) bool { return d.DeclarableApps[i].Name < d.DeclarableApps[j].Name })
	}
	return d, nil
}

// ---------------------------------------------------------------------------
// Orologio per fase

// Phases è il tempo di una vulnerabilità diviso per fase, in ore.
type Phases struct {
	Triage   float64 `json:"triage_hours"`
	Fix      float64 `json:"fix_hours"`
	Approval float64 `json:"approval_hours"`
	Release  float64 `json:"release_hours"`
	// Current: triage, fix, approval, exception (rischio accettato: l'orologio è fermo),
	// release o done.
	Current string `json:"current"`
}

// phaseCols legge, per un finding f, gli istanti da cui si ricavano le fasi.
const phaseCols = `f.first_seen, f.stage, f.taken_at, f.closed_at,
	(select min(e.at) from vuln_events e where e.tenant_id = f.tenant_id and e.finding_id = f.id and e.actor_id is not null),
	(select min(e.at) from vuln_events e where e.tenant_id = f.tenant_id and e.finding_id = f.id and e.to_stage = 'resolved'),
	(select max(e.at) from vuln_events e where e.tenant_id = f.tenant_id and e.finding_id = f.id and e.kind = 'closed_auto'),
	coalesce((select sum(extract(epoch from (coalesce(x2.decided_at, $1::timestamptz) - x2.requested_at)))
	  from vuln_exception_findings xf join vuln_exceptions x2 on x2.tenant_id = xf.tenant_id and x2.id = xf.exception_id
	  where xf.tenant_id = f.tenant_id and xf.finding_id = f.id), 0)::float8
	+ coalesce((select sum(extract(epoch from (coalesce(fa.approval_decided_at, $1::timestamptz) - fa.approval_asked_at)))
	  from fix_attempt_findings ff join fix_attempts fa on fa.tenant_id = ff.tenant_id and fa.id = ff.attempt_id
	  where ff.tenant_id = f.tenant_id and ff.finding_id = f.id and fa.approval_asked_at is not null), 0)::float8,
	exists (select 1 from vuln_exception_findings xf join vuln_exceptions x2 on x2.tenant_id = xf.tenant_id and x2.id = xf.exception_id
	  where xf.tenant_id = f.tenant_id and xf.finding_id = f.id and x2.status = 'pending')
	or exists (select 1 from fix_attempt_findings ff join fix_attempts fa on fa.tenant_id = ff.tenant_id and fa.id = ff.attempt_id
	  where ff.tenant_id = f.tenant_id and ff.finding_id = f.id and fa.approval_asked_at is not null and fa.approval_decided_at is null
	    and fa.status not in ('failed','abandoned','withdrawn'))`

type phaseRaw struct {
	firstSeen                      time.Time
	stage                          string
	taken, closed, human, resolved *time.Time
	closedAuto                     *time.Time
	approvalSecs                   float64
	pending                        bool
}

func (p *phaseRaw) dest() []any {
	return []any{&p.firstSeen, &p.stage, &p.taken, &p.closed, &p.human, &p.resolved, &p.closedAuto, &p.approvalSecs, &p.pending}
}

func earliest(ts ...*time.Time) *time.Time {
	var out *time.Time
	for _, t := range ts {
		if t != nil && (out == nil || t.Before(*out)) {
			out = t
		}
	}
	return out
}

func hours(d time.Duration) float64 {
	if d < 0 {
		return 0
	}
	return float64(int64(d.Hours()*10+0.5)) / 10
}

// compute divide il tempo in fasi. Smistamento: dalla scoperta alla prima decisione di una
// persona (presa in carico, assegnazione, triage, eccezione). Correzione: da lì a «risolta»
// (o alla chiusura automatica), tolte le attese di approvazione. Rilascio: da «risolta» a quando
// sparisce dai report della produzione.
func (p phaseRaw) compute(now time.Time) Phases {
	var ph Phases
	open := slices.Contains([]string{"open", "taken", "in_progress"}, p.stage)
	end := now
	if !open && p.stage != "exception" && p.stage != "resolved" && p.closed != nil {
		end = *p.closed
		if p.stage == "closed" && p.closedAuto != nil {
			end = *p.closedAuto
		}
	}
	decided := earliest(p.taken, p.human)
	if decided == nil && (p.stage == "not_affected" || p.stage == "false_positive") {
		decided = p.closed
	}
	if decided == nil && p.stage == "closed" {
		// Sparita da sola prima che qualcuno se ne occupasse: tutto smistamento.
		ph.Triage = hours(end.Sub(p.firstSeen))
		ph.Current = "done"
		return ph
	}
	if decided == nil {
		ph.Triage = hours(end.Sub(p.firstSeen))
		ph.Current = "triage"
		if p.pending {
			ph.Current = "approval"
		}
		return ph
	}
	ph.Triage = hours(decided.Sub(p.firstSeen))
	ph.Approval = hours(time.Duration(p.approvalSecs * float64(time.Second)))
	switch p.stage {
	case "not_affected", "false_positive":
		ph.Current = "done"
		return ph
	}
	fixEnd := end
	if p.resolved != nil {
		fixEnd = *p.resolved
	}
	ph.Fix = max(0, hours(fixEnd.Sub(*decided))-ph.Approval)
	if p.resolved != nil {
		relEnd := now
		if p.stage == "closed" {
			relEnd = end
		}
		ph.Release = hours(relEnd.Sub(*p.resolved))
	}
	switch {
	case p.stage == "closed":
		ph.Current = "done"
	case p.stage == "resolved":
		ph.Current = "release"
	case p.stage == "exception":
		ph.Current = "exception"
	case p.pending:
		ph.Current = "approval"
	default:
		ph.Current = "fix"
	}
	return ph
}

// FindingPhases calcola le fasi di un finding.
func (s *Service) FindingPhases(ctx context.Context, tx pgx.Tx, id string) (Phases, error) {
	now := s.NowUTC()
	r, err := remedysql.New(tx).FindingPhaseInstants(ctx, remedysql.FindingPhaseInstantsParams{Now: now, ID: id})
	if err != nil {
		return Phases{}, err
	}
	p := phaseRaw{firstSeen: r.FirstSeen, stage: r.Stage, taken: r.TakenAt, closed: r.ClosedAt, human: r.HumanAt, resolved: r.ResolvedAt, closedAuto: r.ClosedAutoAt,
		approvalSecs: r.ApprovalSecs, pending: r.Pending}
	return p.compute(now), nil
}

// PhaseStats sono le mediane delle fasi (ore) delle vulnerabilità chiuse di recente.
type PhaseStats struct {
	ID       string   `json:"id,omitempty"`
	Name     string   `json:"name,omitempty"`
	Count    int      `json:"count"`
	Triage   *float64 `json:"triage_hours"`
	Fix      *float64 `json:"fix_hours"`
	Approval *float64 `json:"approval_hours"` // solo tra quelle che hanno aspettato una firma
	Release  *float64 `json:"release_hours"`
	// Within48h: critiche chiuse entro 48 ore dalla scoperta, sul totale delle critiche chiuse.
	Critical         int `json:"critical"`
	CriticalWithin48 int `json:"critical_within_48h"`
}

// PhaseDays: la finestra delle mediane per fase.
const PhaseDays = 90

func medianHours(v []float64) *float64 {
	if len(v) == 0 {
		return nil
	}
	sort.Float64s(v)
	m := v[len(v)/2]
	if len(v)%2 == 0 {
		m = (v[len(v)/2-1] + v[len(v)/2]) / 2
	}
	m = float64(int64(m*10+0.5)) / 10
	return &m
}

// PhaseStats calcola le mediane, in tutto e per team, sulle vulnerabilità risolte o chiuse
// negli ultimi PhaseDays giorni (con i filtri del cruscotto).
func (s *Service) PhaseStats(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl VulnFilter) (PhaseStats, []PhaseStats, error) {
	now := s.NowUTC()
	where, args := fl.Where(2, actor.MemberID, true, now, 0)
	// Testuale: i filtri del cruscotto sono composti a runtime da VulnFilter.where.
	rows, err := tx.Query(ctx, "select "+phaseCols+`, f.team_id::text, coalesce(t.name, ''), f.severity `+VulnFrom+` where `+where+`
		and f.stage in ('resolved','closed') and f.closed_at >= $1::timestamptz - interval '`+strconv.Itoa(PhaseDays)+` days'
		order by f.closed_at desc,f.id`, append([]any{now}, args...)...)
	if err != nil {
		return PhaseStats{}, nil, err
	}
	type acc struct {
		name                       string
		tri, fix, appr, rel        []float64
		count, critical, critical2 int
	}
	all := &acc{}
	byTeam := map[string]*acc{}
	var order []string
	add := func(a *acc, ph Phases, sev string, total float64) {
		a.count++
		a.tri = append(a.tri, ph.Triage)
		a.fix = append(a.fix, ph.Fix)
		if ph.Approval > 0 {
			a.appr = append(a.appr, ph.Approval)
		}
		if ph.Release > 0 {
			a.rel = append(a.rel, ph.Release)
		}
		if sev == "critical" {
			a.critical++
			if total <= 48 {
				a.critical2++
			}
		}
	}
	for rows.Next() {
		var p phaseRaw
		var team *string
		var name, sev string
		if err := rows.Scan(append(p.dest(), &team, &name, &sev)...); err != nil {
			rows.Close()
			return PhaseStats{}, nil, err
		}
		ph := p.compute(now)
		// Il confronto usa gli istanti reali. La somma delle fasi arrotondate
		// classificherebbe una chiusura a 48 ore e 1 minuto come puntuale.
		total := p.closed.Sub(p.firstSeen).Hours()
		add(all, ph, sev, total)
		key := ""
		if team != nil {
			key = *team
		}
		a, ok := byTeam[key]
		if !ok {
			a = &acc{name: name}
			byTeam[key] = a
			order = append(order, key)
		}
		add(a, ph, sev, total)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return PhaseStats{}, nil, err
	}
	stats := func(id string, a *acc) PhaseStats {
		return PhaseStats{ID: id, Name: a.name, Count: a.count, Triage: medianHours(a.tri), Fix: medianHours(a.fix), Approval: medianHours(a.appr),
			Release: medianHours(a.rel), Critical: a.critical, CriticalWithin48: a.critical2}
	}
	teams := []PhaseStats{}
	for _, k := range order {
		teams = append(teams, stats(k, byTeam[k]))
	}
	sort.SliceStable(teams, func(i, j int) bool { return teams[i].Count > teams[j].Count })
	return stats("", all), teams, nil
}
