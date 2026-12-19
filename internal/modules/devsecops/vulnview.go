package devsecops

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Elenco, dettaglio e cruscotto delle vulnerabilità governate.

// VulnFilter sono i filtri dell'elenco e del cruscotto. Stage: open (da correggere), un
// singolo stadio, closed (risolte, chiuse, falsi positivi) o all. Due: overdue, soon, nosla.
type VulnFilter struct {
	Team        string
	Application string
	Severity    string // elenco separato da virgole
	Stage       string
	Due         string
	Q           string
	Mine        bool
	// Followed: solo le vulnerabilità che la persona segue, cioè quelle assegnate a lei e quelle dei team di cui
	// è referente (anche senza assegnatario). È il perimetro di chi non legge le vulnerabilità (rbac/reads.go).
	Followed bool
	Sort     string
	Limit    int
	Offset   int
	// Scoped limita alle applicazioni Apps (il perimetro di un fornitore): vuoto = nessuna.
	Scoped bool
	Apps   []string
	// KEV: solo le vulnerabilità usate in attacchi nel mondo. CVE: solo questa CVE (anche come alias).
	KEV bool
	CVE string
	// Env: solo le vulnerabilità presenti nella versione che gira in questo ambiente; «*» tutti
	// gli ambienti. Con un ambiente, «da correggere» comprende anche quelle corrette in
	// produzione che lì girano ancora (envOpenCond).
	Env string
	// Origin: solo le applicazioni di terze parti (third_party) o solo quelle sviluppate da noi
	// (internal, comprese le vulnerabilità senza applicazione); vuoto = tutte.
	Origin string
	// Category: vuoto = le vulnerabilità delle librerie e delle immagini; code = segreti, errori nel codice e
	// nella configurazione, licenze; una categoria precisa; all = tutto.
	Category string
}

// originCond è la condizione sull'origine dell'applicazione (col: la colonna, può essere nulla se
// non c'è l'applicazione: allora vale «sviluppata da noi»). Vuota se l'origine non filtra.
func originCond(origin, col string) string {
	switch strings.TrimSpace(origin) {
	case "third_party":
		return col + " = 'third_party'"
	case "internal":
		return "coalesce(" + col + ", 'internal') = 'internal'"
	}
	return ""
}

// openCond è la condizione «da correggere»: senza ambiente, gli stadi aperti; con un ambiente
// envOpenCond, perché lo stadio segue la produzione e in pre o in int la CVE può esserci ancora.
func (fl VulnFilter) openCond() string {
	switch strings.TrimSpace(fl.Env) {
	case "":
		return "f.stage in " + openStages
	case "*":
		// Tutti gli ambienti: le aperte di sempre più quelle che girano ancora da qualche parte.
		return "(f.stage in " + openStages + " or (" + envOpenCond + " and f.id in (select l.finding_id from vuln_report_findings l where l.report_id in (select er.report_id from (" +
			envReportsSQL("") + ") er))))"
	}
	return envOpenCond
}

// envOpenCond: da correggere in un ambiente. Oltre agli stadi aperti, le CVE chiuse da sole
// perché non sono più nella versione in produzione (closed_reason auto) e quelle segnate come
// risolte: altrove possono girare ancora. Eccezioni, falsi positivi, «non ci riguarda» e
// chiusure a mano sono decisioni sul finding e valgono ovunque.
const envOpenCond = `(f.stage in ('open','taken','in_progress','resolved') or (f.stage = 'closed' and f.closed_reason = 'auto'))`

// envRunningSQL: per ogni servizio e ambiente, la versione che gira (l'ultimo deploy riuscito o
// in corso, se l'installazione non è dismessa). cond restringe i deploy (per esempio ai servizi della pagina).
func envRunningSQL(cond string) string {
	if cond != "" {
		cond = " and " + cond
	}
	return `select distinct on (d.service_id, d.environment_id) d.service_id, d.environment_id, e.name, e.ordinal, e.is_production,
			d.version, d.started_at, d.release_id
		from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
		where d.service_id is not null and d.status in ('succeeded', 'running') and not e.ignored and not e.temporary` + cond + `
		order by d.service_id, d.environment_id, d.started_at desc`
}

// envReportsSQL: l'ultima analisi per scanner della versione che gira in ogni ambiente, con
// l'ambiente. Una vulnerabilità è presente in un ambiente se una di queste analisi la contiene.
func envReportsSQL(cond string) string {
	return `select distinct on (run.service_id, run.environment_id, r.scanner) r.id as report_id, r.scanned_at, run.service_id,
			run.environment_id, run.name, run.ordinal, run.is_production, run.version
		from (` + envRunningSQL(cond) + `) run
		join vuln_reports r on r.service_id = run.service_id and lower(r.version) = lower(run.version)
		order by run.service_id, run.environment_id, r.scanner, r.scanned_at desc, r.received_at desc, r.id desc`
}

// where costruisce la clausola con i parametri numerati da first. forDashboard ignora stadio
// e scadenza: il cruscotto li definisce da sé.
func (fl VulnFilter) where(first int, member string, forDashboard bool, now time.Time, soon int) (string, []any) {
	var cond []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(first+len(args)-1)
	}
	cond = append(cond, "f.severity <> 'info'")
	switch fl.Category {
	case "":
		cond = append(cond, "f.category = 'vulnerability'")
	case "all":
	case "code":
		cond = append(cond, "f.category <> 'vulnerability'")
	default:
		cond = append(cond, "f.category = "+arg(fl.Category))
	}
	cond = append(cond, "(sv.id is null or sv.archived_at is null)") // i servizi archiviati non contano più
	if fl.Scoped {
		apps := fl.Apps
		if apps == nil {
			apps = []string{}
		}
		cond = append(cond, "f.application_element_id = any("+arg(apps)+"::uuid[])")
	}
	if c := originCond(fl.Origin, "a.origin"); c != "" {
		cond = append(cond, c)
	}
	if fl.Team == "none" {
		cond = append(cond, "f.team_id is null")
	} else if fl.Team != "" {
		cond = append(cond, "f.team_id::text = "+arg(fl.Team))
	}
	if engine.IsUUID(fl.Application) {
		cond = append(cond, "f.application_element_id = "+arg(fl.Application)+"::uuid")
	} else if fl.Application != "" {
		cond = append(cond, "ae.id = (select element_ref_id("+arg(fl.Application)+"))")
	}
	if sev := splitList(fl.Severity); len(sev) > 0 {
		cond = append(cond, "f.severity = any("+arg(sev)+"::text[])")
	}
	if q := strings.TrimSpace(fl.Q); q != "" {
		p := arg("%" + strings.ToLower(q) + "%")
		cond = append(cond, "(lower(f.cve) like "+p+" or lower(coalesce(f.package, '')) like "+p+" or lower(sv.name) like "+p+" or lower(coalesce(ae.title, '')) like "+p+")")
	}
	if fl.KEV {
		cond = append(cond, "f.kev")
	}
	if c := strings.ToUpper(strings.TrimSpace(fl.CVE)); c != "" {
		p := arg(c)
		cond = append(cond, "(f.cve = "+p+" or "+p+" = any(f.aliases))")
	}
	if fl.Mine && member != "" {
		cond = append(cond, "f.assignee_id::text = "+arg(member))
	}
	if fl.Followed {
		// Senza membro (un token di servizio) non segue nulla.
		cond = append(cond, FollowedSQL("f", arg(member)))
	}
	env := strings.TrimSpace(fl.Env)
	switch env {
	case "":
	case "*":
		// Tutti gli ambienti: la condizione sta in openCond.
	default:
		// I rilievi a mano non hanno una versione: valgono in ogni ambiente.
		cond = append(cond, "(f.source like 'manual:%' or f.category <> 'vulnerability' or f.id in (select l.finding_id from vuln_report_findings l where l.report_id in (select er.report_id from ("+
			envReportsSQL("lower(e.name) = lower("+arg(env)+")")+") er)))")
	}
	if !forDashboard {
		open := fl.openCond()
		switch fl.Stage {
		case "", "open":
			cond = append(cond, open)
		case "closed":
			switch env {
			case "":
				cond = append(cond, "f.stage in ('resolved','closed','false_positive','not_affected')")
			case "*":
				// Tutti gli ambienti: chiuse sono quelle che non stanno tra le «da correggere». Una
				// segnata come risolta che non gira più da nessuna parte resta qui, invece di sparire
				// da tutti e due gli elenchi.
				cond = append(cond, "f.stage in ('resolved','closed','false_positive','not_affected') and not "+open)
			default:
				cond = append(cond, "f.stage in ('closed','false_positive','not_affected') and f.closed_reason is distinct from 'auto'")
			}
		case "all":
		default:
			cond = append(cond, "f.stage = "+arg(fl.Stage))
		}
		switch fl.Due {
		case "overdue":
			cond = append(cond, open+" and f.due_at < "+arg(now))
		case "soon":
			cond = append(cond, open+" and f.due_at >= "+arg(now)+" and f.due_at < "+arg(now)+"::timestamptz + "+arg(soon)+"::int * interval '1 day'")
		case "nosla":
			cond = append(cond, open+" and f.due_at is null")
		}
	}
	return strings.Join(cond, " and "), args
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// findingNotArchived esclude le vulnerabilità di un servizio archiviato (alias f), per i contatori
// che non passano da vulnFrom.
const findingNotArchived = ` and not exists (select 1 from services sa where sa.tenant_id = f.tenant_id and sa.id = f.service_id and sa.archived_at is not null)`

const vulnFrom = `
	from findings f
	left join elements ae on ae.tenant_id = f.tenant_id and ae.id = f.application_element_id
	left join spaces asp on asp.tenant_id = ae.tenant_id and asp.id = ae.space_id
	left join ext_application a on a.tenant_id = ae.tenant_id and a.element_id = ae.id
	left join org_units t on t.tenant_id = f.tenant_id and t.id = f.team_id
	left join services sv on sv.tenant_id = f.tenant_id and sv.id = f.service_id
	left join members am on am.tenant_id = f.tenant_id and am.id = f.assignee_id
	left join vuln_exceptions x on x.tenant_id = f.tenant_id and x.id = f.exception_id
	left join vuln_statements vst on vst.tenant_id = f.tenant_id and vst.id = f.statement_id`

// VulnItem è una vulnerabilità nell'elenco.
type VulnItem struct {
	ID       string  `json:"id"`
	CVE      string  `json:"cve"`
	Severity string  `json:"severity"`
	Package  *string `json:"package"`
	Version  *string `json:"version"`
	FixedIn  *string `json:"fixed_in"`
	Layer    *string `json:"layer"`
	URL      *string `json:"url"`
	// Description: il titolo o il riassunto dell'avviso, se lo scanner lo ha riportato.
	Description *string    `json:"description"`
	Stage       string     `json:"stage"`
	StageName   string     `json:"stage_name"`
	FirstSeen   time.Time  `json:"first_seen"`
	DueAt       *time.Time `json:"due_at"`
	SLADays     *int       `json:"sla_days"`
	DaysLeft    *int       `json:"days_left"`
	Overdue     bool       `json:"overdue"`
	ServiceID   *string    `json:"service_id"`
	Service     *string    `json:"service"`
	AppID       *string    `json:"application_id"`
	AppKey      *string    `json:"application_key"`
	App         *string    `json:"application"`
	AppOrigin   string     `json:"application_origin"` // internal | third_party

	Criticality *string    `json:"criticality"`
	DORA        bool       `json:"dora"`
	TeamID      *string    `json:"team_id"`
	Team        *string    `json:"team"`
	TeamManual  bool       `json:"team_manual"`
	AssigneeID  *string    `json:"assignee_id"`
	Assignee    *string    `json:"assignee"`
	Exception   *string    `json:"exception"`
	ExcStatus   *string    `json:"exception_status"`
	ExcUntil    *string    `json:"exception_until"`
	ClosedAt    *time.Time `json:"closed_at"`
	ClosedBy    *string    `json:"closed_reason"`
	// KEV: nel catalogo delle vulnerabilità usate in attacchi nel mondo. EPSS: probabilità di sfruttamento (0-1).
	KEV  bool     `json:"kev"`
	EPSS *float64 `json:"epss"`
	// Triage: la dichiarazione che la riguarda (VEX-n), «not_affected» o «affected».
	Statement       *string `json:"statement"`
	StatementStatus *string `json:"statement_status"`
	// Where: gli ambienti in cui gira adesso una versione del servizio che la contiene (l'ultimo
	// report per scanner di quella versione), in ordine. Vuoto: nessuna versione in esercizio
	// la contiene. Solo nell'elenco.
	Where []VulnWhere `json:"where,omitempty"`
	// Updates: gli aggiornamenti delle dipendenze aperti (pull request del robot) che portano
	// avanti il pacchetto della vulnerabilità: «c'è una PR che la chiude».
	Updates []VulnUpdate `json:"updates,omitempty"`
	// Category: vulnerability, oppure secret, code, config, license. File e Line: dove sta un rilievo del codice.
	Category string `json:"category"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	// ClosedVersion e ClosedChange: per le chiuse da sole, la versione in produzione quando si sono
	// chiuse e il change che l'ha portata (solo nei dettagli).
	ClosedVersion string `json:"closed_version,omitempty"`
	ClosedChange  string `json:"closed_change,omitempty"`
}

// VulnUpdate è una pull request aperta che aggiorna il pacchetto della vulnerabilità.
type VulnUpdate struct {
	Ref   string  `json:"ref"`
	Title string  `json:"title"`
	URL   *string `json:"url"`
	To    string  `json:"to"`
}

// VulnWhere è un ambiente in cui la vulnerabilità gira, con la versione del servizio.
type VulnWhere struct {
	Environment string `json:"environment"`
	Version     string `json:"version"`
	Production  bool   `json:"production"`
}

const vulnCols = `f.id::text, f.cve, f.severity, f.package, f.installed_version, f.fixed_in, f.layer, f.url, f.stage, f.first_seen, f.due_at, f.sla_days,
	f.service_id::text, sv.name, f.application_element_id::text, ae.ref, ae.title, a.criticality, coalesce(a.supports_critical_function, false),
	f.team_id::text, t.name, f.team_manual, f.assignee_id::text, am.display_name,
	case when x.id is null then null else 'EV-' || x.number end, x.status, to_char(x.until, 'YYYY-MM-DD'), f.closed_at, f.closed_reason,
	f.kev, round(f.epss::numeric, 4)::float8, case when vst.id is null then null else 'VEX-' || vst.number end, vst.status, f.summary,
	coalesce(a.origin, 'internal'), f.category, case when f.category = 'vulnerability' then '' else coalesce(f.details ->> 'file', '') end,
	case when f.category = 'vulnerability' then 0 else coalesce((f.details ->> 'line')::int, 0) end`

func scanVuln(row pgx.Row, now time.Time) (VulnItem, error) {
	var v VulnItem
	err := row.Scan(&v.ID, &v.CVE, &v.Severity, &v.Package, &v.Version, &v.FixedIn, &v.Layer, &v.URL, &v.Stage, &v.FirstSeen, &v.DueAt, &v.SLADays,
		&v.ServiceID, &v.Service, &v.AppID, &v.AppKey, &v.App, &v.Criticality, &v.DORA, &v.TeamID, &v.Team, &v.TeamManual, &v.AssigneeID, &v.Assignee,
		&v.Exception, &v.ExcStatus, &v.ExcUntil, &v.ClosedAt, &v.ClosedBy, &v.KEV, &v.EPSS, &v.Statement, &v.StatementStatus, &v.Description, &v.AppOrigin, &v.Category, &v.File, &v.Line)
	v.StageName = StageNames[v.Stage]
	if v.DueAt != nil && (v.Stage == "open" || v.Stage == "taken" || v.Stage == "in_progress") {
		d := int(v.DueAt.Sub(now).Hours() / 24)
		if v.DueAt.After(now) && v.DueAt.Sub(now) < 24*time.Hour {
			d = 0
		} else if v.DueAt.Before(now) {
			d = -int(now.Sub(*v.DueAt).Hours()/24) - 1
			v.Overdue = true
		}
		v.DaysLeft = &d
	}
	return v, err
}

// VulnList è una pagina dell'elenco.
type VulnList struct {
	Items []VulnItem `json:"items"`
	Total int        `json:"total"`
	// Distinct: le vulnerabilità diverse. Total è più alto quando una CVE sta in più pacchetti.
	Distinct int `json:"distinct"`
}

// ListVulns elenca le vulnerabilità filtrate, le più urgenti prima.
func (s *Service) ListVulns(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl VulnFilter) (*VulnList, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	pol, err := loadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	where, args := fl.where(1, actor.MemberID, false, now, pol.SoonDays)
	var total, distinct int
	if err := tx.QueryRow(ctx, "select count(*), "+countVulns("")+" "+vulnFrom+" where "+where, args...).Scan(&total, &distinct); err != nil {
		return nil, err
	}
	limit := fl.Limit
	if limit < 1 || limit > 200 {
		limit = 50
	}
	order := "f.due_at nulls last, case f.severity when 'critical' then 4 when 'high' then 3 when 'medium' then 2 else 1 end desc, f.first_seen, f.cve, f.service_id::text, f.package"
	switch fl.Sort {
	case "severity":
		order = "case f.severity when 'critical' then 4 when 'high' then 3 when 'medium' then 2 else 1 end desc, f.due_at nulls last, f.first_seen, f.cve, f.service_id::text, f.package"
	case "age":
		order = "f.first_seen, f.cve"
	case "application":
		order = "ae.title nulls last, f.due_at nulls last"
	}
	rows, err := tx.Query(ctx, "select "+vulnCols+vulnFrom+" where "+where+" order by "+order+", f.id limit "+strconv.Itoa(limit)+" offset "+strconv.Itoa(max(fl.Offset, 0)), args...)
	if err != nil {
		return nil, err
	}
	out := &VulnList{Items: []VulnItem{}, Total: total, Distinct: distinct}
	for rows.Next() {
		v, err := scanVuln(rows, now)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out.Items = append(out.Items, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := vulnWhere(ctx, tx, out.Items); err != nil {
		return nil, err
	}
	return out, vulnUpdates(ctx, tx, out.Items)
}

// vulnUpdates riempie Updates: per ogni vulnerabilità della pagina con un pacchetto, gli
// aggiornamenti aperti dello stesso servizio che toccano quel pacchetto.
func vulnUpdates(ctx context.Context, tx pgx.Tx, items []VulnItem) error {
	svcs := []string{}
	for _, it := range items {
		if it.ServiceID != nil && it.Package != nil && *it.Package != "" && !slices.Contains(svcs, *it.ServiceID) {
			svcs = append(svcs, *it.ServiceID)
		}
	}
	if len(svcs) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `select u.service_id::text, lower(p->>'name'), u.ref, u.title, u.url, coalesce(p->>'to', '')
		from dependency_updates u cross join lateral jsonb_array_elements(u.packages) p
		where u.closed_at is null and u.service_id = any($1::uuid[]) and coalesce(p->>'name', '') <> ''
		order by u.opened_at desc`, svcs)
	if err != nil {
		return err
	}
	byKey := map[string][]VulnUpdate{}
	var sid, pkg string
	var u VulnUpdate
	_, err = pgx.ForEachRow(rows, []any{&sid, &pkg, &u.Ref, &u.Title, &u.URL, &u.To}, func() error {
		k := sid + "|" + pkg
		if len(byKey[k]) < 3 {
			byKey[k] = append(byKey[k], u)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for i, it := range items {
		if it.ServiceID != nil && it.Package != nil {
			items[i].Updates = byKey[*it.ServiceID+"|"+strings.ToLower(*it.Package)]
		}
	}
	return nil
}

// vulnWhere riempie Where per le vulnerabilità della pagina: per ogni servizio, la versione che
// gira in ogni ambiente (l'ultimo deploy riuscito) e l'ultimo report per scanner di
// quella versione; la vulnerabilità gira dove quel report la contiene.
func vulnWhere(ctx context.Context, tx pgx.Tx, items []VulnItem) error {
	ids, svcs := make([]string, 0, len(items)), []string{}
	at := map[string]int{}
	for i, it := range items {
		ids = append(ids, it.ID)
		at[it.ID] = i
		if it.ServiceID != nil && !slices.Contains(svcs, *it.ServiceID) {
			svcs = append(svcs, *it.ServiceID)
		}
	}
	if len(svcs) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `
		with rep as (`+envReportsSQL("d.service_id = any($1::uuid[]) and d.status='succeeded'")+`)
		select distinct l.finding_id::text, rep.name, rep.version, rep.is_production, rep.ordinal
		from rep join vuln_report_findings l on l.report_id = rep.report_id
		where l.finding_id = any($2::uuid[])
		order by rep.ordinal, rep.name`, svcs, ids)
	if err != nil {
		return err
	}
	var id string
	var w VulnWhere
	var ord int
	_, err = pgx.ForEachRow(rows, []any{&id, &w.Environment, &w.Version, &w.Production, &ord}, func() error {
		it := &items[at[id]]
		if !slices.ContainsFunc(it.Where, func(x VulnWhere) bool { return strings.EqualFold(x.Environment, w.Environment) }) {
			it.Where = append(it.Where, w)
		}
		return nil
	})
	return err
}

// VulnEvent è un passaggio nella storia di una vulnerabilità.
type VulnEvent struct {
	At    time.Time `json:"at"`
	Kind  string    `json:"kind"`
	From  *string   `json:"from"`
	To    *string   `json:"to"`
	Note  string    `json:"note"`
	Actor *string   `json:"actor"`
}

// VulnDetail è una vulnerabilità con la storia e le altre applicazioni colpite.
type VulnDetail struct {
	EventPage *HistoryPage `json:"event_page,omitempty"`
	VulnItem
	Aliases    []string        `json:"aliases"`
	Events     []VulnEvent     `json:"events"`
	Exceptions []ExceptionView `json:"exceptions"`
	Others     []VulnItem      `json:"others"`
	// Phases: il tempo passato in ogni fase (smistamento, correzione, approvazione, rilascio).
	Phases Phases `json:"phases"`
	// Fixes: le correzioni che dichiarano di correggerla.
	Fixes []FixItem `json:"fixes"`
	// Manual: presente solo per i rilievi inseriti a mano (penetration test, audit).
	Manual *ManualInfo `json:"manual,omitempty"`
	// Path: come il pacchetto arriva nel servizio (diretta, transitiva o non disponibile), dallo SBOM.
	// Vuoto per i pacchetti dell'immagine e per le vulnerabilità senza servizio.
	Path *DepPath `json:"path"`
}

// FollowedSQL è la condizione «il membro segue la vulnerabilità con alias f»: gli è assegnata, o è di un team
// di cui è referente. member è un segnaposto di tipo testo; vuoto non segue nulla.
func FollowedSQL(f, member string) string {
	return "(nullif(" + member + ", '') is not null and (" + f + ".assignee_id::text = " + member +
		" or exists (select 1 from org_units lt where lt.tenant_id = " + f + ".tenant_id and lt.id = " + f + ".team_id and lt.manager_id::text = " + member + ")))"
}

// Follows dice se il membro segue la vulnerabilità (FollowedSQL): chi non legge le vulnerabilità apre solo queste.
func Follows(ctx context.Context, tx pgx.Tx, memberID, findingID string) (bool, error) {
	if memberID == "" {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, "select exists (select 1 from findings f where f.id::text = $2 and "+FollowedSQL("f", "$1")+")", memberID, findingID).Scan(&ok)
	return ok, err
}

// VulnDetail legge una vulnerabilità.
func (s *Service) VulnDetail(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*VulnDetail, error) {
	return s.VulnDetailPage(ctx, tx, actor, id, nil)
}

func (s *Service) VulnDetailPage(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, page *HistoryPage) (*VulnDetail, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	now := s.now()
	v, err := scanVuln(tx.QueryRow(ctx, "select "+vulnCols+vulnFrom+" where f.id::text = $1", id), now)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	one := []VulnItem{v}
	if err := s.closedBy(ctx, tx, one); err != nil {
		return nil, err
	}
	v = one[0]
	d := &VulnDetail{VulnItem: v, Aliases: []string{}, Events: []VulnEvent{}, Exceptions: []ExceptionView{}, Others: []VulnItem{}}
	if err := tx.QueryRow(ctx, "select aliases from findings where id = $1", id).Scan(&d.Aliases); err != nil {
		return nil, err
	}
	if d.Phases, err = s.findingPhases(ctx, tx, id); err != nil {
		return nil, err
	}
	if d.Fixes, err = s.fixesOfFinding(ctx, tx, id); err != nil {
		return nil, err
	}
	if d.Manual, err = manualInfo(ctx, tx, id); err != nil {
		return nil, err
	}
	if d.Path, err = findingPath(ctx, tx, d.VulnItem); err != nil {
		return nil, err
	}
	d.EventPage = page
	if err := page.count(ctx, tx, "from vuln_events where finding_id=$1", id); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select e.at, e.kind, e.from_stage, e.to_stage, e.note, m.display_name
		from vuln_events e left join members m on m.tenant_id = e.tenant_id and m.id = e.actor_id
		where e.finding_id = $1 order by e.at desc, e.id`+page.window(" limit 60"), id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var e VulnEvent
		if err := rows.Scan(&e.At, &e.Kind, &e.From, &e.To, &e.Note, &e.Actor); err != nil {
			rows.Close()
			return nil, err
		}
		d.Events = append(d.Events, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	d.Exceptions, err = s.scanExceptions(ctx, tx, "where x.id in (select exception_id from vuln_exception_findings where finding_id = $1)", "order by x.number desc", id)
	if err != nil {
		return nil, err
	}
	orows, err := tx.Query(ctx, "select "+vulnCols+vulnFrom+" where f.cve = $1 and f.id <> $2 and f.stage in "+openStages+" order by f.due_at nulls last limit 12", d.CVE, id)
	if err != nil {
		return nil, err
	}
	for orows.Next() {
		o, err := scanVuln(orows, now)
		if err != nil {
			orows.Close()
			return nil, err
		}
		d.Others = append(d.Others, o)
	}
	orows.Close()
	return d, orows.Err()
}

// ---------------------------------------------------------------------------
// Cruscotto

// VulnKPIs sono i numeri in alto.
type VulnKPIs struct {
	Open         int      `json:"open"`
	Overdue      int      `json:"overdue"`
	Soon         int      `json:"soon"`
	NoSLA        int      `json:"no_sla"`
	Exceptions   int      `json:"exceptions"`
	Pending      int      `json:"exceptions_pending"`
	Resolved30   int      `json:"resolved_30d"`
	MTTRDays     *float64 `json:"mttr_days"`
	AvgAgeDays   *float64 `json:"avg_age_days"`
	SoonDays     int      `json:"soon_days"`
	CriticalOpen int      `json:"critical_open"` // tutte le critiche da correggere
	CriticalProd int      `json:"critical_prod"` // quelle sulla versione in produzione: lo stesso numero del pannello DevSecOps
	// KEVOpen: da correggere e usate in attacchi nel mondo (catalogo KEV).
	KEVOpen int `json:"kev_open"`
	// Ownerless: da correggere senza un team che se ne occupi (l'applicazione non ha un team owner).
	Ownerless int `json:"ownerless"`
	// Untriaged: da correggere senza una dichiarazione di triage.
	Untriaged int `json:"untriaged"`
	// NotAffected: dichiarate «non ci riguarda» e ancora presenti nei report.
	NotAffected int `json:"not_affected"`
}

// ThirdPartyKPIs: le vulnerabilità da correggere in software di terze parti, contate con tutti i
// filtri tranne quello di origine (servono a dire «e ce ne sono anche altrove» a chi guarda solo
// le applicazioni sviluppate da noi).
type ThirdPartyKPIs struct {
	Open     int `json:"open"`
	Critical int `json:"critical"`
	High     int `json:"high"`
}

// AgingRow: vulnerabilità da correggere di una gravità per età.
type AgingRow struct {
	Severity string `json:"severity"`
	Buckets  [4]int `json:"buckets"` // 0-7, 8-30, 31-90, oltre 90 giorni
	Overdue  int    `json:"overdue"`
	Total    int    `json:"total"`
}

// GroupRow è una riga per team o per applicazione.
type GroupRow struct {
	ID          string  `json:"id"`
	Key         string  `json:"key,omitempty"`
	Name        string  `json:"name"`
	Team        *string `json:"team,omitempty"`
	Criticality *string `json:"criticality,omitempty"`
	DORA        bool    `json:"dora,omitempty"`
	Open        int     `json:"open"`
	Overdue     int     `json:"overdue"`
	Soon        int     `json:"soon"`
	Critical    int     `json:"critical"`
	Exceptions  int     `json:"exceptions"`
	OldestDays  int     `json:"oldest_overdue_days"`
	// Origin: internal o third_party (solo per le applicazioni).
	Origin string `json:"origin,omitempty"`
}

// TrendPoint è una settimana: aperte a fine settimana, scadute, nuove e chiuse nella settimana.
type TrendPoint struct {
	At      time.Time `json:"at"`
	Open    int       `json:"open"`
	Overdue int       `json:"overdue"`
	Opened  int       `json:"opened"`
	Closed  int       `json:"closed"`
}

// VulnDashboard è il cruscotto.
type VulnDashboard struct {
	KPIs VulnKPIs `json:"kpis"`
	// ThirdParty: il software di terze parti, a prescindere dal filtro di origine.
	ThirdParty ThirdPartyKPIs `json:"third_party"`
	Aging      []AgingRow     `json:"aging"`
	Teams      []GroupRow     `json:"teams"`
	Apps       []GroupRow     `json:"applications"`
	Trend      []TrendPoint   `json:"trend"`
	// Ownerless: le applicazioni con vulnerabilità da correggere e nessun team owner (la coda di
	// chi fa sicurezza: va trovato un padrone).
	Ownerless []GroupRow `json:"ownerless"`
	// Phases: mediane per fase delle vulnerabilità chiuse negli ultimi PhaseDays giorni.
	// Fixes: le correzioni degli ultimi PhaseDays giorni, le ritirate, quelle da firmare.
	Fixes      FixStats     `json:"fixes"`
	Phases     PhaseStats   `json:"phases"`
	PhaseTeams []PhaseStats `json:"phase_teams"`
	PhaseDays  int          `json:"phase_days"`
	Filter     struct {
		Teams []IDName `json:"teams"`
		Apps  []IDName `json:"applications"`
	} `json:"filters"`
	CanAct       bool `json:"can_act"`
	CanConfigure bool `json:"can_configure"`
	// CanSecure: chiude le critiche e segna i falsi positivi su ogni applicazione (devsecops.vuln).
	CanSecure bool `json:"can_secure"`
}

// IDName è una voce di elenco.
type IDName struct {
	ID   string `json:"id"`
	Key  string `json:"key,omitempty"`
	Name string `json:"name"`
}

// VulnDashboard calcola il cruscotto. I filtri su team, applicazione, gravità e testo valgono per
// tutto; stadio e scadenza no (il cruscotto fissa da sé cosa conta).
func (s *Service) VulnDashboard(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl VulnFilter) (*VulnDashboard, error) {
	return s.vulnDashboard(ctx, tx, actor, fl, false)
}

// ApplicationKPIs usa gli stessi conteggi e lo stesso perimetro del cruscotto,
// senza costruire trend, classifiche e distribuzioni per la scheda applicazione.
func (s *Service) ApplicationKPIs(ctx context.Context, tx pgx.Tx, actor engine.Actor, app string) (VulnKPIs, error) {
	dash, err := s.vulnDashboard(ctx, tx, actor, VulnFilter{Application: app}, true)
	if err != nil {
		return VulnKPIs{}, err
	}
	return dash.KPIs, nil
}

func (s *Service) vulnDashboard(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl VulnFilter, kpiOnly bool) (*VulnDashboard, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	pol, err := loadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	where, args := fl.where(3, actor.MemberID, true, now, pol.SoonDays)
	d := &VulnDashboard{Aging: []AgingRow{}, Teams: []GroupRow{}, Apps: []GroupRow{}, Trend: []TrendPoint{}, Ownerless: []GroupRow{}, PhaseTeams: []PhaseStats{}, CanAct: canAct(actor), CanConfigure: CanConfigure(actor), CanSecure: canSecure(actor)}
	d.KPIs.SoonDays = pol.SoonDays
	prodIDs, err := s.prodCriticalIDs(ctx, tx)
	if err != nil {
		return nil, err
	}
	common := append([]any{now, pol.SoonDays}, args...)
	prodArg := "$" + strconv.Itoa(len(common)+1)
	openish := fl.openCond()

	err = tx.QueryRow(ctx, `select `+countVulns(openish)+`,
		`+countVulns(openish+` and f.due_at < $1::timestamptz`)+`,
		`+countVulns(openish+` and f.due_at >= $1::timestamptz and f.due_at < $1::timestamptz + $2::int * interval '1 day'`)+`,
		`+countVulns(openish+` and f.due_at is null`)+`,
		`+countVulns(openish+` and f.severity = 'critical'`)+`,
		`+countVulns(openish+` and f.severity = 'critical' and f.id::text = any(`+prodArg+`::text[])`)+`,
		`+countVulns(`f.stage in ('resolved','closed') and f.closed_at >= $1::timestamptz - interval '30 days'`)+`,
		avg(extract(epoch from (f.closed_at - f.first_seen)) / 86400) filter (where f.stage in ('resolved','closed') and f.closed_at >= $1::timestamptz - interval '90 days'),
		avg(extract(epoch from ($1::timestamptz - f.first_seen)) / 86400) filter (where `+openish+`),
		`+countVulns(openish+` and f.kev`)+`,
		`+countVulns(openish+` and f.application_element_id is not null and a.owner_team_id is null`)+`,
		`+countVulns(openish+` and f.statement_id is null`)+`,
		`+countVulns(`f.stage = 'not_affected'`)+`
		`+vulnFrom+` where `+where, append(slices.Clone(common), prodIDs)...).
		Scan(&d.KPIs.Open, &d.KPIs.Overdue, &d.KPIs.Soon, &d.KPIs.NoSLA, &d.KPIs.CriticalOpen, &d.KPIs.CriticalProd, &d.KPIs.Resolved30, &d.KPIs.MTTRDays, &d.KPIs.AvgAgeDays,
			&d.KPIs.KEVOpen, &d.KPIs.Ownerless, &d.KPIs.Untriaged, &d.KPIs.NotAffected)
	if err != nil {
		return nil, err
	}
	// Eccezioni: in vigore e in attesa, per le applicazioni del filtro.
	exWhere, exArgs := "", []any{s.today()}
	if fl.Application != "" {
		exWhere = ` and (x.application_id::text = $2 or xe.id = (select element_ref_id($2)))`
		exArgs = append(exArgs, fl.Application)
	}
	if err := tx.QueryRow(ctx, `select count(*) filter (where x.status = 'approved' and x.until >= $1), count(*) filter (where x.status = 'pending')
		from vuln_exceptions x join elements xe on xe.tenant_id = x.tenant_id and xe.id = x.application_id
		join spaces xs on xs.tenant_id = xe.tenant_id and xs.id = xe.space_id where true`+exWhere, exArgs...).Scan(&d.KPIs.Exceptions, &d.KPIs.Pending); err != nil {
		return nil, err
	}

	if kpiOnly {
		return d, nil
	}
	// Le terze parti, senza il filtro di origine: gli altri filtri restano.
	flTP := fl
	flTP.Origin = "third_party"
	whereTP, argsTP := flTP.where(3, actor.MemberID, true, now, pol.SoonDays)
	if err := tx.QueryRow(ctx, `select `+countVulns(openish)+`,
		`+countVulns(openish+` and f.severity = 'critical'`)+`,
		`+countVulns(openish+` and f.severity = 'high'`)+`
		`+vulnFrom+` where `+whereTP+` and $1::timestamptz is not null and $2::int is not null`, append([]any{now, pol.SoonDays}, argsTP...)...).
		Scan(&d.ThirdParty.Open, &d.ThirdParty.Critical, &d.ThirdParty.High); err != nil {
		return nil, err
	}
	// Età delle vulnerabilità da correggere per gravità.
	rows, err := tx.Query(ctx, `select f.severity,
		`+countVulns(`$1::timestamptz - f.first_seen < interval '8 days'`)+`,
		`+countVulns(`$1::timestamptz - f.first_seen >= interval '8 days' and $1::timestamptz - f.first_seen < interval '31 days'`)+`,
		`+countVulns(`$1::timestamptz - f.first_seen >= interval '31 days' and $1::timestamptz - f.first_seen < interval '91 days'`)+`,
		`+countVulns(`$1::timestamptz - f.first_seen >= interval '91 days'`)+`,
		`+countVulns(`f.due_at < $1::timestamptz`)+`, `+countVulns("")+`
		`+vulnFrom+` where `+where+` and `+openish+` and $2::int is not null group by 1`, common...)
	if err != nil {
		return nil, err
	}
	bySev := map[string]AgingRow{}
	for rows.Next() {
		var r AgingRow
		if err := rows.Scan(&r.Severity, &r.Buckets[0], &r.Buckets[1], &r.Buckets[2], &r.Buckets[3], &r.Overdue, &r.Total); err != nil {
			rows.Close()
			return nil, err
		}
		bySev[r.Severity] = r
	}
	rows.Close()
	for _, sev := range VulnSeverities {
		r, ok := bySev[sev]
		if !ok {
			r = AgingRow{Severity: sev}
		}
		d.Aging = append(d.Aging, r)
	}

	// Per team e per applicazione.
	group := func(sel, from, groupBy, order string, limit int) ([]GroupRow, error) {
		rows, err := tx.Query(ctx, `select `+sel+`,
			`+countVulns("")+`, `+countVulns(`f.due_at < $1::timestamptz`)+`,
			`+countVulns(`f.due_at >= $1::timestamptz and f.due_at < $1::timestamptz + $2::int * interval '1 day'`)+`,
			`+countVulns(`f.severity in ('critical','high')`)+`,
			coalesce(max(extract(epoch from ($1::timestamptz - f.due_at)) / 86400) filter (where f.due_at < $1::timestamptz), 0)::int
			`+from+` where `+where+` and `+openish+` group by `+groupBy+` order by `+order+` limit `+strconv.Itoa(limit), common...)
		if err != nil {
			return nil, err
		}
		// Mai nil: senza vulnerabilità l'interfaccia riceve [] (con null andava in errore).
		out := []GroupRow{}
		for rows.Next() {
			var r GroupRow
			var id, key *string
			if err := rows.Scan(&id, &key, &r.Name, &r.Team, &r.Criticality, &r.DORA, &r.Open, &r.Overdue, &r.Soon, &r.Critical, &r.OldestDays); err != nil {
				rows.Close()
				return nil, err
			}
			if id != nil {
				r.ID = *id
			}
			if key != nil {
				r.Key = *key
			}
			out = append(out, r)
		}
		rows.Close()
		return out, rows.Err()
	}
	if d.Teams, err = group(`f.team_id::text, null::text, coalesce(t.name, 'Senza team'), null::text, null::text, false`, vulnFrom,
		"f.team_id, t.name", "8 desc, 7 desc, 3", 25); err != nil {
		return nil, err
	}
	// Ordine: scadute, poi aperte.
	if d.Apps, err = group(`f.application_element_id::text, ae.ref, coalesce(ae.title, 'Senza applicazione'), t.name, a.criticality, coalesce(a.supports_critical_function, false)`, vulnFrom,
		"f.application_element_id, ae.ref, ae.title, t.name, a.criticality, a.supports_critical_function", "8 desc, 7 desc, 3", 30); err != nil {
		return nil, err
	}
	// Le colonne dell'elenco per team contano da sole le eccezioni: una query a parte.
	exc := map[string]int{}
	erows, err := tx.Query(ctx, `select application_id::text, count(*) from vuln_exceptions where status = 'approved' and until >= $1::date group by 1`, s.today())
	if err != nil {
		return nil, err
	}
	for erows.Next() {
		var id string
		var n int
		if err := erows.Scan(&id, &n); err != nil {
			erows.Close()
			return nil, err
		}
		exc[id] = n
	}
	erows.Close()
	for i := range d.Apps {
		d.Apps[i].Exceptions = exc[d.Apps[i].ID]
	}
	// La coda senza padrone: applicazioni senza team owner con vulnerabilità da correggere.
	if d.Ownerless, err = group(`f.application_element_id::text, ae.ref, ae.title, null::text, a.criticality, coalesce(a.supports_critical_function, false)`,
		vulnFrom, "f.application_element_id, ae.ref, ae.title, a.criticality, a.supports_critical_function having bool_and(a.owner_team_id is null) and f.application_element_id is not null",
		"8 desc, 7 desc, 3", 50); err != nil {
		return nil, err
	}
	if err := s.groupOrigins(ctx, tx, d.Apps, d.Ownerless); err != nil {
		return nil, err
	}
	d.PhaseDays = PhaseDays
	if d.Phases, d.PhaseTeams, err = s.phaseStats(ctx, tx, actor, fl); err != nil {
		return nil, err
	}
	if d.Fixes, err = s.fixStats(ctx, tx); err != nil {
		return nil, err
	}

	// Andamento delle ultime dodici settimane.
	trows, err := tx.Query(ctx, `select w.t,
		`+countVulns(`f.first_seen <= w.t and (f.closed_at is null or f.closed_at > w.t)`)+`,
		`+countVulns(`f.first_seen <= w.t and (f.closed_at is null or f.closed_at > w.t) and f.due_at < w.t`)+`,
		`+countVulns(`f.first_seen > w.t - interval '7 days' and f.first_seen <= w.t`)+`,
		`+countVulns(`f.closed_at > w.t - interval '7 days' and f.closed_at <= w.t`)+`
		from generate_series($1::timestamptz - interval '77 days', $1::timestamptz, interval '7 days') w(t)
		left join lateral (select f.* `+vulnFrom+` where `+where+` and $2::int is not null) f on true
		group by w.t order by w.t`, common...)
	if err != nil {
		return nil, err
	}
	for trows.Next() {
		var p TrendPoint
		if err := trows.Scan(&p.At, &p.Open, &p.Overdue, &p.Opened, &p.Closed); err != nil {
			trows.Close()
			return nil, err
		}
		d.Trend = append(d.Trend, p)
	}
	trows.Close()
	if err := trows.Err(); err != nil {
		return nil, err
	}

	// Voci dei filtri.
	frows, err := tx.Query(ctx, "select id::text, name from org_units where kind = 'team' and not archived order by name")
	if err != nil {
		return nil, err
	}
	for frows.Next() {
		var t IDName
		if err := frows.Scan(&t.ID, &t.Name); err != nil {
			frows.Close()
			return nil, err
		}
		d.Filter.Teams = append(d.Filter.Teams, t)
	}
	frows.Close()
	arows, err := tx.Query(ctx, `select distinct ae.id::text, ae.ref, ae.title
		from findings f join elements ae on ae.tenant_id = f.tenant_id and ae.id = f.application_element_id
		join spaces asp on asp.tenant_id = ae.tenant_id and asp.id = ae.space_id
		where f.stage in `+openStages+findingNotArchived+` order by 3 limit 300`)
	if err != nil {
		return nil, err
	}
	for arows.Next() {
		var t IDName
		if err := arows.Scan(&t.ID, &t.Key, &t.Name); err != nil {
			arows.Close()
			return nil, err
		}
		d.Filter.Apps = append(d.Filter.Apps, t)
	}
	arows.Close()
	if d.Filter.Teams == nil {
		d.Filter.Teams = []IDName{}
	}
	if d.Filter.Apps == nil {
		d.Filter.Apps = []IDName{}
	}
	return d, arows.Err()
}

// groupOrigins segna l'origine sulle righe per applicazione (le sole di terze parti ne portano una
// diversa da internal; le altre restano «internal»).
func (s *Service) groupOrigins(ctx context.Context, tx pgx.Tx, lists ...[]GroupRow) error {
	ids := []string{}
	for _, l := range lists {
		for _, r := range l {
			if r.ID != "" {
				ids = append(ids, r.ID)
			}
		}
	}
	rows, err := tx.Query(ctx, "select element_id::text from ext_application where origin = 'third_party' and element_id::text = any($1)", ids)
	if err != nil {
		return err
	}
	third := map[string]bool{}
	var id string
	if _, err := pgx.ForEachRow(rows, []any{&id}, func() error { third[id] = true; return nil }); err != nil {
		return err
	}
	for _, l := range lists {
		for i := range l {
			if l[i].ID != "" {
				l[i].Origin = "internal"
				if third[l[i].ID] {
					l[i].Origin = "third_party"
				}
			}
		}
	}
	return nil
}
