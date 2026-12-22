package remedy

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
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/metrics"
	"regia/internal/modules/devsecops/ops"
	"regia/internal/modules/devsecops/vulns"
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
	count(distinct f.application_element_id) filter (where f.stage in ` + vulns.OpenStages + `)::int as apps,
	count(*) filter (where f.stage in ` + vulns.OpenStages + `)::int as open,
	count(*) filter (where f.stage in ` + vulns.OpenStages + ` and f.due_at < $1::timestamptz)::int as overdue,
	count(*) filter (where f.stage = 'not_affected')::int as not_affected,
	count(*) filter (where f.stage = 'exception')::int as exc,
	count(*) filter (where f.stage in ('resolved','closed','false_positive'))::int as closed,
	count(*)::int as total,
	min(f.due_at) filter (where f.stage in ` + vulns.OpenStages + `) as due_at,
	min(f.first_seen) as first_seen,
	(array_agg(distinct f.package order by f.package) filter (where f.package is not null))[1:5] as packages,
	max(f.fixed_in) as fixed_in,
	count(*) filter (where f.stage in ` + vulns.OpenStages + ` and vst.status = 'affected')::int as affected,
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
func (s *Service) ListCVEs(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl vulns.VulnFilter) (*CVEList, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	now := s.NowUTC()
	where, args := fl.Where(3, actor.MemberID, true, now, 0)
	having := "count(*) filter (where f.stage in " + vulns.OpenStages + " or f.stage = 'not_affected') > 0"
	switch fl.Stage {
	case "all":
		having = "true"
	case "untriaged":
		having = "count(*) filter (where f.stage in " + vulns.OpenStages + " and vst.id is null) > 0"
	}
	if fl.Due == "overdue" {
		having += " and count(*) filter (where f.stage in " + vulns.OpenStages + " and f.due_at < $1::timestamptz) > 0"
	}
	common := append([]any{now, s.Today()}, args...)
	base := " " + vulns.VulnFrom + " where $1::timestamptz is not null and $2::date is not null and " + where + " and f.cve is not null group by f.cve having " + having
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
func (s *Service) readyCVEs(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl vulns.VulnFilter, items []CVERow) error {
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
	vf := vulns.VulnFilter{Team: fl.Team, Application: fl.Application, Origin: fl.Origin}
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
	board, _, err := s.LoadServiceBoard(ctx, tx, actor.MemberID, devboard.MatrixFilter{Team: fl.Team, Application: fl.Application, Origin: fl.Origin}, services)
	if err != nil {
		return err
	}
	by := make(map[string]*devboard.BoardService, len(board))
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
	Page          *core.HistoryPage        `json:"page,omitempty"`
	StatementPage *core.HistoryPage        `json:"statement_page,omitempty"`
	Services      []string                 `json:"services"`
	Advisory      string                   `json:"advisory,omitempty"`
	URLs          []string                 `json:"urls"`
	Handoffs      map[string]vulns.Handoff `json:"handoffs"`
	CanAssign     bool                     `json:"can_assign"`
	CVERow
	Aliases    []string          `json:"aliases"`
	Items      []vulns.VulnItem  `json:"items"`
	Statements []vulns.Statement `json:"statements"`
	// CanDeclareAll: può dichiarare per tutte le applicazioni (chi fa sicurezza).
	CanDeclareAll bool `json:"can_declare_all"`
	// DeclarableApps: le applicazioni colpite su cui può dichiarare.
	DeclarableApps []vulns.IDName `json:"declarable_applications"`
	Justifications []string       `json:"justifications"`
	MaxDays        int            `json:"max_days"`
	// Fixes: le correzioni che dichiarano di correggere questa CVE, in qualunque servizio.
	Fixes []vulns.FixItem `json:"fixes"`
	// Operations: le ultime richieste «Prepara la correzione» per questa CVE.
	Operations         []ops.OpItem                 `json:"operations"`
	CampaignReferences map[string]CampaignReference `json:"campaign_references,omitempty"`
}

// ClosedBy scrive, per le vulnerabilità chiuse da sole, la versione in produzione al momento della
// chiusura e il change che l'ha portata («chiusa dalla versione 1.4.2, CHG-12»).
func (s *Service) ClosedBy(ctx context.Context, tx pgx.Tx, items []vulns.VulnItem) error {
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
				if ver, err = deploy.TrackedVersion(ctx, tx, k.svc, k.at); err != nil {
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
func (s *Service) fixesOfCVE(ctx context.Context, tx pgx.Tx, cve string) ([]vulns.FixItem, error) {
	pol, _, err := metrics.LoadFixPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := remedysql.New(tx).FixesOfCVE(ctx, cve)
	if err != nil {
		return nil, err
	}
	out := make([]vulns.FixItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, fixItemFromRow(remedysql.FixByRefRow(r), pol))
	}
	return out, nil
}

// opsOfCVE: le ultime richieste «Prepara la correzione» per la CVE.
func (s *Service) opsOfCVE(ctx context.Context, tx pgx.Tx, cve string) ([]ops.OpItem, error) {
	// Testuale: colonne e join delle richieste operative sono i frammenti opCols e opFrom di ops.go.
	rows, err := tx.Query(ctx, "select "+ops.OpCols+ops.OpFrom+" where r.kind = 'prepare_fix' and r.cve = $1 order by r.created_at desc limit 5", cve)
	if err != nil {
		return nil, err
	}
	out := []ops.OpItem{}
	now := s.NowUTC()
	for rows.Next() {
		x, err := ops.ScanOp(rows, now)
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
func (s *Service) CVEDetail(ctx context.Context, tx pgx.Tx, actor engine.Actor, cve string, fl vulns.VulnFilter, page *core.HistoryPage, rowsOnly bool) (*CVEDetail, error) {
	if !actor.Has(core.PermRead) {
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
	row, err := scanCVE(tx.QueryRow(ctx, "select "+detailAgg+" "+vulns.VulnFrom+" where "+where+" and f.cve = $3 group by f.cve", common...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d := &CVEDetail{CVERow: row, Aliases: []string{}, Items: []vulns.VulnItem{}, Fixes: []vulns.FixItem{}, Operations: []ops.OpItem{}, DeclarableApps: []vulns.IDName{}, Justifications: vulns.VEXJustifications,
		MaxDays: vulns.MaxStatementDays, CanDeclareAll: vulns.CanSecure(actor)}
	d.Page = page
	// Il filtro della tabella non restringe il perimetro di dichiarazioni,
	// assegnazioni o campagne. La ricerca è letterale, anche per % e _.
	scope := vulns.VulnFrom + ` where $1::timestamptz is not null and $2::date is not null and ` + where + ` and f.cve=$3`
	if err := d.loadItems(ctx, tx, page, scope, common, now); err != nil {
		return nil, err
	}
	d.CanAssign = vulns.CanAct(actor)
	if d.Handoffs, err = vulns.Handoffs(ctx, tx, d.Items); err != nil {
		return nil, err
	}
	if err := vulns.FillVulnWhere(ctx, tx, d.Items); err != nil {
		return nil, err
	}
	if err := s.ClosedBy(ctx, tx, d.Items); err != nil {
		return nil, err
	}
	if rowsOnly {
		return d, nil
	}
	if err = d.loadSummary(ctx, tx, scope, common); err != nil {
		return nil, err
	}
	// L'anteprima della campagna ha lo stesso perimetro dell'apertura, anche
	// quando la tabella mostra solo una pagina o un'applicazione.
	if vulns.CanSecure(actor) {
		if err := d.loadCampaignReferences(ctx, tx, cve, now); err != nil {
			return nil, err
		}
	}
	if d.Fixes, err = s.fixesOfCVE(ctx, tx, cve); err != nil {
		return nil, err
	}
	if d.Operations, err = s.opsOfCVE(ctx, tx, cve); err != nil {
		return nil, err
	}
	if page != nil {
		d.StatementPage = &core.HistoryPage{Limit: 25}
	}
	if d.Statements, err = s.ListStatements(ctx, tx, actor, cve, "", d.StatementPage, true); err != nil {
		return nil, err
	}
	if vulns.CanAct(actor) {
		if err := d.loadDeclarableApps(ctx, tx, actor, scope, common); err != nil {
			return nil, err
		}
	}
	return d, nil
}

const cveItemsOrder = ` order by case when f.stage in ` + vulns.OpenStages + ` then 0 when f.stage = 'exception' then 1 when f.stage = 'not_affected' then 2 else 3 end,
  f.due_at nulls last, ae.title nulls last,f.id`

// loadItems legge le righe della tabella della CVE: la pagina scelta e, con la ricerca, il totale.
func (d *CVEDetail) loadItems(ctx context.Context, tx pgx.Tx, page *core.HistoryPage, scope string, common []any, now time.Time) error {
	table := scope
	params := common
	if page != nil {
		page.Total = d.Total
		if page.Search != "" {
			params = append(params, vulns.StageNames, page.Search)
			table += ` and strpos(lower(concat_ws(' ',ae.title,ae.ref,sv.name,f.package,f.installed_version,$` + core.Itoa(len(params)-1) + `::jsonb->>f.stage)),lower($` + core.Itoa(len(params)) + `::text))>0`
			if err := page.Count(ctx, tx, table, params...); err != nil {
				return err
			}
		}
	}
	const order = cveItemsOrder
	// Testuale: tabella e ordine dipendono dal filtro e dalla pagina scelti dal chiamante.
	rows, err := tx.Query(ctx, "select "+vulns.VulnCols+table+order+page.Window(""), params...)
	if err != nil {
		return err
	}
	for rows.Next() {
		v, err := vulns.ScanVuln(rows, now)
		if err != nil {
			rows.Close()
			return err
		}
		d.Items = append(d.Items, v)
	}
	rows.Close()
	return rows.Err()
}

// loadSummary legge alias, servizi, avviso e indirizzi della CVE sul perimetro completo.
func (d *CVEDetail) loadSummary(ctx context.Context, tx pgx.Tx, scope string, common []any) error {
	const order = cveItemsOrder
	// Testuale: scoped riusa il perimetro composto a runtime (scope e order).
	return tx.QueryRow(ctx, `with scoped as (
   select f.aliases,f.summary,f.url,sv.name `+scope+order+`)
   select array(select distinct a from scoped,unnest(aliases) a where a is not null order by a),
    array(select distinct name from scoped where name is not null order by name),
    coalesce((select summary from scoped where btrim(summary)<>'' limit 1),''),
    array(select distinct btrim(url) from scoped where btrim(url)~*'^https?://' order by 1 limit 3)`, common...).Scan(&d.Aliases, &d.Services, &d.Advisory, &d.URLs)
}

// loadCampaignReferences calcola l'anteprima della campagna per la CVE e per ogni pacchetto.
func (d *CVEDetail) loadCampaignReferences(ctx context.Context, tx pgx.Tx, cve string, now time.Time) error {
	finds, err := loadCampaignFindings(ctx, tx, cve, "", now)
	if err != nil {
		return err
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
	return nil
}

// loadDeclarableApps elenca le applicazioni per cui l'utente può dichiarare.
func (d *CVEDetail) loadDeclarableApps(ctx context.Context, tx pgx.Tx, actor engine.Actor, scope string, common []any) error {
	led, err := vulns.LedApps(ctx, tx, actor)
	if err != nil {
		return err
	}
	// Testuale: usa il perimetro composto a runtime (scope).
	apps, err := tx.Query(ctx, `select distinct f.application_element_id::text, coalesce(ae.ref,''),coalesce(ae.title,'') `+scope+` and f.application_element_id is not null`, common...)
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(apps, pgx.RowToStructByPos[vulns.IDName])
	if err != nil {
		return err
	}
	for _, app := range all {
		if d.CanDeclareAll || slices.Contains(led, app.ID) {
			d.DeclarableApps = append(d.DeclarableApps, app)
		}
	}
	sort.Slice(d.DeclarableApps, func(i, j int) bool { return d.DeclarableApps[i].Name < d.DeclarableApps[j].Name })
	return nil
}
