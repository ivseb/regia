package devsecops

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/rbac"
)

// «Prepara le vulnerabilità»: per ogni applicazione del catalogo che ha servizi, la lista di
// controllo di quello che serve perché Regia veda e governi le sue vulnerabilità. Cinque passi
// per servizio:
//
//  1. connected: il repository è collegato e confermato in un'integrazione attiva (GitHub,
//     Gitea, GitLab);
//  2. release_scan: Regia ha ricevuto SBOM e report di vulnerabilità legati a un rilascio;
//  3. weekly_scan: negli ultimi PrepareRecentDays giorni è arrivata una scansione periodica (non
//     quella del rilascio): le CVE nuove escono dopo il rilascio;
//  4. actions: «Rilancia l'analisi» e «Prepara la correzione» sono pronte (come Availability,
//     ma senza guardare chi chiede: la pagina descrive il servizio, non i permessi di chi legge);
//  5. renovate: il file di Renovate del repository è allineato alla politica.
//
// Tutto si calcola con poche query per l'intero elenco (al massimo PrepareMaxApps applicazioni),
// non una per servizio.

// PrepareMaxApps è il numero massimo di applicazioni nell'elenco.
const PrepareMaxApps = 500

// PrepareRecentDays: entro quanti giorni la scansione periodica è «recente».
const PrepareRecentDays = 8

// prepareRescanGap: una scansione fatta entro queste ore da un rilascio della stessa versione è
// quella del rilascio, non una periodica.
const prepareRescanGap = 12 * time.Hour

// I passi, nell'ordine in cui si fanno.
const (
	StepConnected   = "connected"
	StepReleaseScan = "release_scan"
	StepWeeklyScan  = "weekly_scan"
	StepActions     = "actions"
	StepRenovate    = "renovate"
)

// PrepareSteps sono i passi nell'ordine.
var PrepareSteps = []string{StepConnected, StepReleaseScan, StepWeeklyScan, StepActions, StepRenovate}

// Stati di un passo.
const (
	PrepDone = "done"
	PrepTodo = "todo"
	PrepNA   = "na"
)

// PrepareStep è lo stato di un passo per un servizio (o, nell'applicazione, del servizio peggiore).
// Reason dice il perché in una parola chiave (i testi stanno nell'interfaccia):
//   - connected: confirmed | not_confirmed (il repository c'è ma l'associazione non è confermata)
//     | not_found (nessuna integrazione lo vede) | no_integration (nessuna integrazione attiva);
//   - release_scan: received | profile_ready (il profilo legge gli allegati: si aspetta il
//     prossimo rilascio) | pipeline_missing (la pipeline non pubblica SBOM e scansione);
//   - weekly_scan: recent | stale (l'ultima è più vecchia) | never (solo scansioni al rilascio) | no_scan (nessuna scansione);
//   - actions: ready | none | read_only | unapproved | blocked | needs_repository;
//   - renovate: aligned | unknown (mai letto) | missing (letto: il repository non ha il file) |
//     different | invalid | needs_repository.
type PrepareStep struct {
	Key    string `json:"key"`
	State  string `json:"state"`
	Reason string `json:"reason"`
	// Service: nel riepilogo dell'applicazione, il servizio da cui viene lo stato (il peggiore).
	Service string `json:"service,omitempty"`
}

// PrepareFacts sono i dati tecnici dietro i passi di un servizio (per i dettagli ripiegati).
type PrepareFacts struct {
	// Integrazione e repository visti dal connettore.
	IntegrationID   *string `json:"integration_id"`
	IntegrationKind string  `json:"integration_kind"`
	IntegrationName string  `json:"integration_name"`
	ConnectorRepo   string  `json:"connector_repository"`
	MappingStatus   string  `json:"mapping_status"`
	// Profilo di pipeline dell'integrazione e cosa legge dagli allegati del rilascio.
	Profile           string `json:"profile"`
	ProfileReadsSBOM  bool   `json:"profile_reads_sbom"`
	ProfileReadsVulns bool   `json:"profile_reads_vulns"`
	// Rilasci e scansioni ricevuti.
	LastReleaseAt    *time.Time `json:"last_release_at"`
	ReleaseSBOM      bool       `json:"release_sbom"`
	ReleaseReport    bool       `json:"release_report"`
	LastScanAt       *time.Time `json:"last_scan_at"`
	LastPeriodicScan *time.Time `json:"last_periodic_scan_at"`
	// Azioni consentite: lo stato di ciascun tipo (come Availability: ready, none, read_only, unapproved, blocked).
	Rescan     string `json:"rescan"`
	PrepareFix string `json:"prepare_fix"`
	// Renovate: il confronto e se un connettore può aprire la pull request.
	Renovate         string `json:"renovate"`
	RenovatePullRepo bool   `json:"renovate_pull_request"`
	// RenovateReadAt: quando Regia ha letto il repository l'ultima volta (con o senza file).
	RenovateReadAt *time.Time `json:"renovate_read_at"`
	// Dependabot: dal repository sono arrivate pull request di Dependabot (aperte o chiuse).
	Dependabot bool `json:"dependabot"`
}

// PrepareService è un servizio con i suoi passi.
type PrepareService struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	Repository string        `json:"repository"`
	Steps      []PrepareStep `json:"steps"`
	Done       int           `json:"done"`
	Facts      PrepareFacts  `json:"facts"`
}

// PrepareApp è un'applicazione con lo stato dei passi (quello del servizio peggiore) e i servizi.
type PrepareApp struct {
	ID       string           `json:"application_id"`
	Key      string           `json:"application_key"`
	Name     string           `json:"application"`
	TeamID   *string          `json:"team_id"`
	Team     *string          `json:"team"`
	Ready    bool             `json:"ready"`
	Next     string           `json:"next_step"`
	Steps    []PrepareStep    `json:"steps"`
	Services []PrepareService `json:"services"`
}

// PrepareIntegration è un'integrazione attiva su cui collegare i repository.
type PrepareIntegration struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// PrepareView è la pagina «Prepara le vulnerabilità».
type PrepareView struct {
	Items     []PrepareApp `json:"items"`
	Truncated bool         `json:"truncated"`
	Summary   struct {
		Applications int `json:"applications"`
		Ready        int `json:"ready"`
		// Missing: per passo, quante applicazioni lo hanno da fare; MostMissing il passo che manca più spesso.
		Missing     map[string]int `json:"missing"`
		MostMissing string         `json:"most_missing"`
	} `json:"summary"`
	Teams        []IDName             `json:"teams"`
	Integrations []PrepareIntegration `json:"integrations"`
	RecentDays   int                  `json:"recent_days"`
	// Chi può andare dove: collegare i repository (amministratore), cambiare la politica della
	// pipeline (configurazione DevSecOps), approvare le azioni consentite (sicurezza), creare un
	// token per il CI (chi ha devsecops.write).
	CanConnect bool `json:"can_connect"`
	CanPolicy  bool `json:"can_policy"`
	CanActions bool `json:"can_actions"`
	CanToken   bool `json:"can_token"`
}

// PrepareFilter: Team è l'id del team owner, "none" per le applicazioni senza team.
type PrepareFilter struct {
	Team string
}

type prepAction struct {
	id, kind, engine string
	trigger          bool
	approved         []string
}

type prepIntegration struct {
	PrepareIntegration
	profile          string
	readsSBOM, reads bool
}

// PrepareVulns calcola la lista di controllo per le applicazioni con servizi.
func (s *Service) PrepareVulns(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl PrepareFilter) (*PrepareView, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	now := s.now()
	v := &PrepareView{Items: []PrepareApp{}, Teams: []IDName{}, Integrations: []PrepareIntegration{}, RecentDays: PrepareRecentDays,
		CanConnect: actor.Has(rbac.TenantAdmin), CanPolicy: CanConfigure(actor), CanActions: canSecure(actor), CanToken: actor.Has(PermWrite)}
	v.Summary.Missing = map[string]int{}

	// Integrazioni attive con il profilo e cosa legge.
	integ := map[string]prepIntegration{}
	rows, err := tx.Query(ctx, `select i.id::text, i.kind, i.name, coalesce(p.name, ''),
		  coalesce(pv.definition->'release'->'sbom'->>'asset', '') <> '',
		  coalesce(pv.definition->'release'->'vulnerabilities'->>'asset', '') <> ''
		from integrations i
		left join pipeline_profiles p on p.tenant_id = i.tenant_id and p.id::text = nullif(i.config->>'profile_id', '')
		left join pipeline_profile_versions pv on pv.tenant_id = p.tenant_id and pv.profile_id = p.id and pv.version = p.current_version
		where i.active and i.kind in ('github', 'gitea', 'gitlab') order by i.kind, lower(i.name)`)
	if err != nil {
		return nil, err
	}
	var pi prepIntegration
	if _, err := pgx.ForEachRow(rows, []any{&pi.ID, &pi.Kind, &pi.Name, &pi.profile, &pi.readsSBOM, &pi.reads}, func() error {
		integ[pi.ID] = pi
		v.Integrations = append(v.Integrations, pi.PrepareIntegration)
		return nil
	}); err != nil {
		return nil, err
	}

	// Le applicazioni con servizi (al massimo PrepareMaxApps) e i loro servizi, con il repository
	// visto dai connettori (prima quello confermato).
	rows, err = tx.Query(ctx, `with apps as (
		  select ae.id, ae.ref, ae.title, a.owner_team_id, a.criticality from elements ae
		  join spaces asp on asp.tenant_id = ae.tenant_id and asp.id = ae.space_id
		  left join ext_application a on a.tenant_id = ae.tenant_id and a.element_id = ae.id
		  where ae.deleted_at is null and exists (select 1 from services s where s.tenant_id = ae.tenant_id and s.application_element_id = ae.id and s.archived_at is null)
		    and ($1 = '' or ($1 = 'none' and a.owner_team_id is null) or a.owner_team_id::text = $1)
		  order by lower(ae.title), ae.id limit $2)
		select ap.id::text, ap.ref, ap.title, t.id::text, t.name, ap.criticality,
		  sv.id::text, sv.name, coalesce(sv.repository, ''), coalesce(sv.provider, ''),
		  cr.integration_id::text, coalesce(cr.full_name, ''), coalesce(cr.mapping_status, '')
		from apps ap
		join services sv on sv.application_element_id = ap.id and sv.archived_at is null
		left join teams t on t.id = ap.owner_team_id
		left join lateral (select r.integration_id, r.full_name, r.mapping_status from connector_repositories r
		  join integrations i on i.tenant_id = r.tenant_id and i.id = r.integration_id and i.active and i.kind in ('github', 'gitea', 'gitlab')
		  where r.missing_since is null and (lower(r.full_name) = lower(coalesce(sv.repository, '')) or lower(r.service_name) = lower(sv.name))
		  order by (r.mapping_status = 'confirmed') desc, r.last_synced_at desc nulls last limit 1) cr on true
		order by lower(ap.title), ap.id, lower(sv.name)`, strings.TrimSpace(fl.Team), PrepareMaxApps+1)
	if err != nil {
		return nil, err
	}
	type svcRow struct {
		appID, appKey, app string
		teamID, team, crit *string
		svc                PrepareService
		provider           string
		integID            *string
		mapping            string
	}
	var all []svcRow
	var r svcRow
	if _, err := pgx.ForEachRow(rows, []any{&r.appID, &r.appKey, &r.app, &r.teamID, &r.team, &r.crit, &r.svc.ID, &r.svc.Name, &r.svc.Repository, &r.provider,
		&r.integID, &r.svc.Facts.ConnectorRepo, &r.mapping}, func() error {
		all = append(all, r)
		return nil
	}); err != nil {
		return nil, err
	}
	// Una applicazione in più della soglia: l'elenco è troncato.
	appSeen := map[string]bool{}
	cut := len(all)
	for i, x := range all {
		if !appSeen[x.appID] {
			if len(appSeen) == PrepareMaxApps {
				cut, v.Truncated = i, true
				break
			}
			appSeen[x.appID] = true
		}
	}
	all = all[:cut]
	ids := make([]string, len(all))
	for i, x := range all {
		ids[i] = x.svc.ID
	}

	// Rilasci, SBOM e scansioni per servizio, in una query.
	type scanFacts struct {
		lastRelease, lastScan, lastPeriodic *time.Time
		sbom, report                        bool
	}
	scans := map[string]scanFacts{}
	rows, err = tx.Query(ctx, `select sv.id::text,
		  (select max(r.released_at) from releases r where r.tenant_id = sv.tenant_id and r.service_id = sv.id),
		  exists (select 1 from releases r join sboms b on b.tenant_id = r.tenant_id and b.service_id = r.service_id and lower(b.version) = lower(r.version)
		          where r.tenant_id = sv.tenant_id and r.service_id = sv.id),
		  exists (select 1 from releases r join vuln_reports vr on vr.tenant_id = r.tenant_id and vr.service_id = r.service_id and lower(vr.version) = lower(r.version)
		          where r.tenant_id = sv.tenant_id and r.service_id = sv.id),
		  (select max(vr.scanned_at) from vuln_reports vr where vr.tenant_id = sv.tenant_id and vr.service_id = sv.id),
		  (select max(vr.scanned_at) from vuln_reports vr where vr.tenant_id = sv.tenant_id and vr.service_id = sv.id
		     and not exists (select 1 from releases r where r.tenant_id = vr.tenant_id and r.service_id = vr.service_id and lower(r.version) = lower(vr.version)
		                     and vr.scanned_at < r.released_at + make_interval(hours => $2::int)))
		from services sv where sv.id = any($1::uuid[])`, ids, int(prepareRescanGap/time.Hour))
	if err != nil {
		return nil, err
	}
	var sid string
	var sf scanFacts
	if _, err := pgx.ForEachRow(rows, []any{&sid, &sf.lastRelease, &sf.sbom, &sf.report, &sf.lastScan, &sf.lastPeriodic}, func() error {
		scans[sid] = sf
		return nil
	}); err != nil {
		return nil, err
	}

	// Azioni consentite accese, con i contenuti approvati, e l'ultimo SHA visto per servizio.
	var actions []prepAction
	rows, err = tx.Query(ctx, `select a.id::text, a.kind, a.engine, a.trigger_secret_enc is not null or coalesce(`+integrationTriggerSQL+`, false),
		  coalesce((select array_agg(s.sha) from ops_action_shas s where s.tenant_id = a.tenant_id and s.action_id = a.id), '{}')
		from ops_actions a left join integrations i on i.tenant_id = a.tenant_id and i.id = a.integration_id
		where a.enabled order by a.created_at`)
	if err != nil {
		return nil, err
	}
	var pa prepAction
	if _, err := pgx.ForEachRow(rows, []any{&pa.id, &pa.kind, &pa.engine, &pa.trigger, &pa.approved}, func() error {
		actions = append(actions, pa)
		return nil
	}); err != nil {
		return nil, err
	}
	fileSHA := map[[2]string]string{}
	rows, err = tx.Query(ctx, "select action_id::text, service_id::text, sha from ops_file_states where service_id = any($1::uuid[])", ids)
	if err != nil {
		return nil, err
	}
	var aid, sha string
	if _, err := pgx.ForEachRow(rows, []any{&aid, &sid, &sha}, func() error {
		fileSHA[[2]string{aid, sid}] = sha
		return nil
	}); err != nil {
		return nil, err
	}

	// Renovate: la politica, i pacchetti bloccati dalle correzioni e il file dei repository.
	pol, _, err := loadRenovatePolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	locks := map[string][]string{}
	rows, err = tx.Query(ctx, `select distinct fa.service_id::text, c.package
		from fix_attempts fa join fix_attempt_changes c on c.tenant_id = fa.tenant_id and c.attempt_id = fa.id and c.strategy <> 'undeclared' and c.layer = 'app'
		where fa.status in ('proposed','ready','merged') and fa.service_id = any($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	var pkg string
	if _, err := pgx.ForEachRow(rows, []any{&sid, &pkg}, func() error {
		locks[sid] = append(locks[sid], pkg)
		return nil
	}); err != nil {
		return nil, err
	}
	// L'ultima lettura del file: found = false se il repository non lo ha.
	type repoRead struct {
		content string
		found   bool
		at      time.Time
	}
	current := map[string]repoRead{}
	rows, err = tx.Query(ctx, "select service_id::text, content, found, read_at from renovate_repo_configs where service_id = any($1::uuid[])", ids)
	if err != nil {
		return nil, err
	}
	var rr repoRead
	if _, err := pgx.ForEachRow(rows, []any{&sid, &rr.content, &rr.found, &rr.at}, func() error {
		current[sid] = rr
		return nil
	}); err != nil {
		return nil, err
	}
	// I servizi da cui sono arrivate pull request di Dependabot.
	dependabot := map[string]bool{}
	rows, err = tx.Query(ctx, "select distinct service_id::text from dependency_updates where engine = $2 and service_id = any($1::uuid[])", ids, contract.EngineDependabot)
	if err != nil {
		return nil, err
	}
	if _, err := pgx.ForEachRow(rows, []any{&sid}, func() error {
		dependabot[sid] = true
		return nil
	}); err != nil {
		return nil, err
	}

	// I passi di ogni servizio, poi il riepilogo per applicazione.
	var app *PrepareApp
	for _, x := range all {
		if app == nil || app.ID != x.appID {
			v.Items = append(v.Items, PrepareApp{ID: x.appID, Key: x.appKey, Name: x.app, TeamID: x.teamID, Team: x.team, Services: []PrepareService{}})
			app = &v.Items[len(v.Items)-1]
		}
		sv := x.svc
		f := &sv.Facts
		f.MappingStatus = x.mapping
		var it *prepIntegration
		if x.integID != nil {
			if p, ok := integ[*x.integID]; ok {
				it = &p
				f.IntegrationID, f.IntegrationKind, f.IntegrationName = x.integID, p.Kind, p.Name
				f.Profile, f.ProfileReadsSBOM, f.ProfileReadsVulns = p.profile, p.readsSBOM, p.reads
			}
		}
		repo := sv.Repository
		if repo == "" {
			repo = f.ConnectorRepo
		}
		step := func(key, state, reason string) PrepareStep {
			return PrepareStep{Key: key, State: state, Reason: reason}
		}

		// 1. Collegata al connettore.
		var s1 PrepareStep
		switch {
		case it != nil && x.mapping == "confirmed":
			s1 = step(StepConnected, PrepDone, "confirmed")
		case it != nil:
			s1 = step(StepConnected, PrepTodo, "not_confirmed")
		case len(integ) == 0:
			s1 = step(StepConnected, PrepTodo, "no_integration")
		default:
			s1 = step(StepConnected, PrepTodo, "not_found")
		}

		// 2. SBOM e scansione al rilascio.
		sc := scans[sv.ID]
		f.LastReleaseAt, f.ReleaseSBOM, f.ReleaseReport, f.LastScanAt, f.LastPeriodicScan = sc.lastRelease, sc.sbom, sc.report, sc.lastScan, sc.lastPeriodic
		var s2 PrepareStep
		switch {
		case sc.sbom && sc.report:
			s2 = step(StepReleaseScan, PrepDone, "received")
		case it != nil && x.mapping == "confirmed" && it.readsSBOM && it.reads:
			s2 = step(StepReleaseScan, PrepTodo, "profile_ready")
		default:
			s2 = step(StepReleaseScan, PrepTodo, "pipeline_missing")
		}

		// 3. Scansione periodica recente.
		var s3 PrepareStep
		switch {
		case sc.lastPeriodic != nil && !sc.lastPeriodic.Before(now.AddDate(0, 0, -PrepareRecentDays)):
			s3 = step(StepWeeklyScan, PrepDone, "recent")
		case sc.lastPeriodic != nil:
			s3 = step(StepWeeklyScan, PrepTodo, "stale")
		case sc.lastScan != nil:
			s3 = step(StepWeeklyScan, PrepTodo, "never")
		default:
			s3 = step(StepWeeklyScan, PrepTodo, "no_scan")
		}

		// 4. Azioni consentite (le stesse regole di Availability, per il servizio).
		var s4 PrepareStep
		if repo == "" {
			s4 = step(StepActions, PrepNA, "needs_repository")
			f.Rescan, f.PrepareFix = "none", "none"
		} else {
			f.Rescan = prepActionState(actions, fileSHA, OpsRescan, x.provider, sv.ID, sv.Repository)
			f.PrepareFix = prepActionState(actions, fileSHA, OpsPrepareFix, x.provider, sv.ID, sv.Repository)
			s4 = step(StepActions, PrepDone, "ready")
			for _, st := range []string{"none", "read_only", "unapproved", "blocked"} {
				if f.Rescan == st || f.PrepareFix == st {
					s4 = step(StepActions, PrepTodo, st)
					break
				}
			}
		}

		// 5. Renovate come la politica.
		var s5 PrepareStep
		if repo == "" {
			s5 = step(StepRenovate, PrepNA, "needs_repository")
			f.Renovate = "unknown"
		} else {
			si := serviceInfo{Criticality: x.crit}
			names := lockedNames(locks[sv.ID])
			var cur *string
			c, read := current[sv.ID]
			if read {
				f.RenovateReadAt = &c.at
				if c.found {
					cur = &c.content
				}
			}
			cmp := CompareRenovate(RenderRenovate(pol, si.crit(), names), cur, pol, names)
			if read && !c.found {
				cmp.Status = "missing"
			}
			f.Renovate = cmp.Status
			f.Dependabot = dependabot[sv.ID]
			f.RenovatePullRepo = it != nil && (it.Kind == "github" || it.Kind == "gitea")
			if cmp.Status == "aligned" {
				s5 = step(StepRenovate, PrepDone, "aligned")
			} else {
				s5 = step(StepRenovate, PrepTodo, cmp.Status)
			}
		}

		sv.Steps = []PrepareStep{s1, s2, s3, s4, s5}
		for _, st := range sv.Steps {
			if st.State == PrepDone {
				sv.Done++
			}
		}
		app.Services = append(app.Services, sv)
	}

	// L'applicazione: per ogni passo lo stato del servizio peggiore (da fare prima di non
	// applicabile prima di fatto); pronta se non ha niente da fare.
	rank := map[string]int{PrepTodo: 0, PrepNA: 1, PrepDone: 2}
	for i := range v.Items {
		a := &v.Items[i]
		a.Steps = make([]PrepareStep, len(PrepareSteps))
		for k := range PrepareSteps {
			for j, sv := range a.Services {
				st := sv.Steps[k]
				if j == 0 || rank[st.State] < rank[a.Steps[k].State] {
					a.Steps[k] = st
					a.Steps[k].Service = sv.Name
				}
			}
			if len(a.Services) == 1 {
				a.Steps[k].Service = ""
			}
			if a.Steps[k].State == PrepTodo {
				v.Summary.Missing[a.Steps[k].Key]++
				if a.Next == "" {
					a.Next = a.Steps[k].Key
				}
			}
		}
		// Prima i servizi più indietro.
		sort.SliceStable(a.Services, func(x, y int) bool { return a.Services[x].Done < a.Services[y].Done })
		a.Ready = a.Next == ""
		if a.Ready {
			v.Summary.Ready++
		}
	}
	v.Summary.Applications = len(v.Items)
	best := 0
	for _, k := range PrepareSteps {
		if n := v.Summary.Missing[k]; n > best {
			best, v.Summary.MostMissing = n, k
		}
	}
	// Voci del filtro: i team attivi.
	rows, err = tx.Query(ctx, "select id::text, name from teams where not archived order by lower(name)")
	if err != nil {
		return nil, err
	}
	var tm IDName
	if _, err := pgx.ForEachRow(rows, []any{&tm.ID, &tm.Name}, func() error { v.Teams = append(v.Teams, tm); return nil }); err != nil {
		return nil, err
	}
	return v, nil
}

// prepActionState è lo stato di un tipo di azione per un servizio, con le regole di actionFor e
// Availability: l'azione del motore del servizio prima, poi la simulata; ready, none (nessuna
// azione o servizio senza repository), read_only, unapproved, blocked.
func prepActionState(actions []prepAction, fileSHA map[[2]string]string, kind, provider, serviceID, repository string) string {
	if repository == "" {
		return "none"
	}
	var pick *prepAction
	for i := range actions {
		a := &actions[i]
		if a.kind != kind || !(provider == "" || provider == "other" || a.engine == provider || a.engine == "simulated") {
			continue
		}
		// L'ordine è per data di creazione: vince la prima del motore del servizio, altrimenti la prima valida.
		if pick == nil || (a.engine == provider && pick.engine != provider) {
			pick = a
		}
	}
	switch {
	case pick == nil:
		return "none"
	case !pick.trigger:
		return "read_only"
	case len(pick.approved) == 0:
		return "unapproved"
	}
	if sha := fileSHA[[2]string{pick.id, serviceID}]; sha != "" && !slices.Contains(pick.approved, sha) {
		return "blocked"
	}
	return "ready"
}
