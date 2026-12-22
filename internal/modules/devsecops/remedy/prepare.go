package remedy

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/ops"
	"regia/internal/modules/devsecops/vulns"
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
	Teams        []vulns.IDName       `json:"teams"`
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

// prepSvcRow è un servizio con la sua applicazione, il team e il repository visto dai connettori.
type prepSvcRow struct {
	appID, appKey, app string
	teamID, team, crit *string
	svc                PrepareService
	provider           string
	integID            *string
	mapping            string
}

// scanFacts sono i rilasci, l'SBOM e le scansioni di un servizio.
type scanFacts struct {
	lastRelease, lastScan, lastPeriodic *time.Time
	sbom, report                        bool
}

// prepRepoRead è l'ultima lettura del file di Renovate di un repository.
type prepRepoRead struct {
	content string
	found   bool
	at      time.Time
}

type prepIntegration struct {
	PrepareIntegration
	profile          string
	readsSBOM, reads bool
}

// PrepareVulns calcola la lista di controllo per le applicazioni con servizi.
func (s *Service) PrepareVulns(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl PrepareFilter) (*PrepareView, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	now := s.NowUTC()
	v := &PrepareView{Items: []PrepareApp{}, Teams: []vulns.IDName{}, Integrations: []PrepareIntegration{}, RecentDays: PrepareRecentDays,
		CanConnect: actor.Has(rbac.TenantAdmin), CanPolicy: core.CanConfigure(actor), CanActions: vulns.CanSecure(actor), CanToken: actor.Has(core.PermWrite)}
	v.Summary.Missing = map[string]int{}

	// Integrazioni attive con il profilo e cosa legge.
	integ := map[string]prepIntegration{}
	q := remedysql.New(tx)
	ints, err := q.PrepareIntegrations(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range ints {
		pi := prepIntegration{PrepareIntegration: PrepareIntegration{ID: r.ID, Kind: r.Kind, Name: r.Name}, profile: r.ProfileName, readsSBOM: r.ReadsSbom, reads: r.ReadsVulnerabilities}
		integ[pi.ID] = pi
		v.Integrations = append(v.Integrations, pi.PrepareIntegration)
	}

	// Le applicazioni con servizi e i loro servizi, con il repository
	// visto dai connettori (prima quello confermato).
	svcRows, err := q.PrepareServices(ctx, strings.TrimSpace(fl.Team))
	if err != nil {
		return nil, err
	}
	all := make([]prepSvcRow, 0, len(svcRows))
	for _, r := range svcRows {
		x := prepSvcRow{appID: r.AppID, appKey: r.AppRef, app: r.AppTitle, teamID: r.TeamID, team: r.TeamName, crit: r.Criticality, provider: r.Provider,
			integID: r.IntegrationID, mapping: r.MappingStatus}
		x.svc.ID, x.svc.Name, x.svc.Repository, x.svc.Facts.ConnectorRepo = r.ServiceID, r.ServiceName, r.Repository, r.ConnectorRepo
		all = append(all, x)
	}
	ids := make([]string, len(all))
	for i, x := range all {
		ids[i] = x.svc.ID
	}

	// Rilasci, SBOM e scansioni per servizio, in una query.
	scans := map[string]scanFacts{}
	facts, err := q.PrepareScanFacts(ctx, remedysql.PrepareScanFactsParams{ServiceIds: ids, GapHours: int32(prepareRescanGap / time.Hour)})
	if err != nil {
		return nil, err
	}
	for _, r := range facts {
		scans[r.ID] = scanFacts{lastRelease: r.LastRelease, lastScan: r.LastScan, lastPeriodic: r.LastPeriodic, sbom: r.HasSbom, report: r.HasReport}
	}

	// Azioni consentite accese, con i contenuti approvati, e l'ultimo SHA visto per servizio.
	var actions []prepAction
	acts, err := q.PrepareActions(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range acts {
		actions = append(actions, prepAction{id: r.ID, kind: r.Kind, engine: r.Engine, trigger: r.HasTrigger, approved: r.Approved})
	}
	fileSHA := map[[2]string]string{}
	states, err := q.PrepareFileStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range states {
		fileSHA[[2]string{r.ActionID, r.ServiceID}] = r.Sha
	}

	// Renovate: la politica, i pacchetti bloccati dalle correzioni e il file dei repository.
	pol, _, err := loadRenovatePolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	locks := map[string][]string{}
	lockRows, err := q.PrepareLocks(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range lockRows {
		locks[r.ServiceID] = append(locks[r.ServiceID], r.Package)
	}
	// L'ultima lettura del file: found = false se il repository non lo ha.
	current := map[string]prepRepoRead{}
	reads, err := q.PrepareRepoConfigs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range reads {
		current[r.ServiceID] = prepRepoRead{content: r.Content, found: r.Found, at: r.ReadAt}
	}
	// I servizi da cui sono arrivate pull request di Dependabot.
	dependabot := map[string]bool{}
	depIDs, err := q.PrepareDependabot(ctx, remedysql.PrepareDependabotParams{ServiceIds: ids, Engine: contract.EngineDependabot})
	if err != nil {
		return nil, err
	}
	for _, id := range depIDs {
		dependabot[id] = true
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
			f.Rescan = prepActionState(actions, fileSHA, ops.OpsRescan, x.provider, sv.ID, sv.Repository)
			f.PrepareFix = prepActionState(actions, fileSHA, ops.OpsPrepareFix, x.provider, sv.ID, sv.Repository)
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
	teams, err := q.PrepareTeams(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range teams {
		v.Teams = append(v.Teams, vulns.IDName{ID: t.ID, Name: t.Name})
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
