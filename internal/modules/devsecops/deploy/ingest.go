package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/deploysql"
	"regia/internal/modules/devsecops/internal/devboardsql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

var providers = map[string]bool{"github": true, "gitlab": true, "gitea": true, "azure_devops": true, "bitbucket": true, "other": true}

// AppByRef trova un'applicazione per codice del catalogo o chiave (ARC-5), o per id.
func AppByRef(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", nil
	}
	id, err := deploysql.New(tx).ApplicationIDByRef(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// declaredApp è l'applicazione a cui appartiene un invio. Con la chiave di una pipeline è quella della chiave, anche se
// l'invio non la nomina; se ne nomina un'altra, si rifiuta.
func declaredApp(ctx context.Context, tx pgx.Tx, actor engine.Actor, declared string) (string, error) {
	id, err := AppByRef(ctx, tx, declared)
	if err != nil || actor.OnlyApplication == "" {
		return id, err
	}
	if declared != "" && id != actor.OnlyApplication {
		return "", engine.InvalidParam("validation.devsecops.key_other_app", "service.application", "application", declared,
			"la chiave è di un'altra applicazione, non di %s", declared)
	}
	return actor.OnlyApplication, nil
}

// EnsureService crea o aggiorna il servizio. source: "pipeline" (dati della pipeline o di un
// connettore) o "manual" (interfaccia). touch: il servizio è sulla pipeline (ha mandato dati).
// L'associazione fatta dall'interfaccia prevale su quella dichiarata dalla pipeline.
func (s *Service) EnsureService(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.Service, source string, touch bool) (vulns.SvcRef, error) {
	name := core.Clip(in.Name, 200)
	if name == "" {
		name = core.Clip(in.Repository, 200)
	}
	if name == "" {
		return vulns.SvcRef{}, engine.Required("service.name", "serve il nome del servizio")
	}
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	if provider != "" && !providers[provider] {
		provider = "other"
	}
	if err := core.Lock(ctx, tx, "dso/svc/"+strings.ToLower(name)); err != nil {
		return vulns.SvcRef{}, err
	}
	declared := core.Clip(in.Application, 120)
	appID, err := declaredApp(ctx, tx, actor, declared)
	if err != nil {
		return vulns.SvcRef{}, err
	}
	var ref vulns.SvcRef
	q := deploysql.New(tx)
	cur, err := q.ServiceByName(ctx, name)
	ref.Name = name
	now := s.NowUTC()
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		ref.ID = db.NewID()
		var src, seen = (*string)(nil), (*time.Time)(nil)
		if appID != "" {
			src = &source
		}
		if touch {
			seen = &now
		}
		if err := q.InsertService(ctx, deploysql.InsertServiceParams{ID: ref.ID, Name: name, Repository: core.IngestOptional(core.Clip(in.Repository, 300)), Provider: core.IngestOptional(provider),
			Url: core.IngestOptional(vulns.CleanURL(in.URL)), ApplicationID: core.IngestOptional(appID), DeclaredApplication: core.IngestOptional(declared), MappingSource: src, SeenAt: seen, CreatedAt: now}); err != nil {
			return vulns.SvcRef{}, err
		}
		ref.AppID = appID
		return ref, core.AuditDeployPayload(ctx, tx, actor, "devsecops.service.create", "service", ref.ID, serviceCreateAudit{Application: appID, Source: source})
	case err != nil:
		return vulns.SvcRef{}, err
	}
	ref.ID = cur.ID
	curApp, curSource := cur.ApplicationElementID, cur.MappingSource
	// Una chiave non prende un servizio di altri, nemmeno se non è ancora di nessuno: chi la usa leggerebbe le sue
	// vulnerabilità solo conoscendone il nome.
	if actor.OnlyApplication != "" && sqlval.Deref(curApp) != actor.OnlyApplication {
		return vulns.SvcRef{}, engine.InvalidParam("validation.devsecops.key_service_taken", "service.name", "service", name,
			"il servizio %s esiste già e non è di questa applicazione: associalo in Regia o usa un altro nome", name)
	}
	if curApp != nil {
		ref.AppID = *curApp
	}
	// Associazione: la pipeline non scavalca quella manuale; dall'interfaccia vale sempre.
	newApp := ref.AppID
	if appID != "" && (source == "manual" || curSource == nil || *curSource != "manual") {
		newApp = appID
	}
	if err := q.UpdateServiceFromIngest(ctx, deploysql.UpdateServiceFromIngestParams{ID: ref.ID, Repository: core.IngestOptional(core.Clip(in.Repository, 300)), Provider: core.IngestOptional(provider),
		Url: core.IngestOptional(vulns.CleanURL(in.URL)), DeclaredApplication: core.IngestOptional(declared), ApplicationID: core.IngestOptional(newApp), Source: source, Touch: touch, Now: &now}); err != nil {
		return vulns.SvcRef{}, err
	}
	if newApp != ref.AppID {
		if err := s.remap(ctx, tx, actor, ref.ID, ref.AppID, newApp, source); err != nil {
			return vulns.SvcRef{}, err
		}
		ref.AppID = newApp
	}
	return ref, nil
}

// remap allinea all'associazione nuova i deploy del servizio e l'uso dei componenti.
func (s *Service) remap(ctx context.Context, tx pgx.Tx, actor engine.Actor, serviceID, oldApp, newApp, source string) error {
	q := deploysql.New(tx)
	if err := q.RemapServiceDeployments(ctx, deploysql.RemapServiceDeploymentsParams{ServiceID: &serviceID, ApplicationID: core.IngestOptional(newApp)}); err != nil {
		return err
	}
	if err := q.RemapServiceFindings(ctx, deploysql.RemapServiceFindingsParams{ServiceID: &serviceID, ApplicationID: core.IngestOptional(newApp)}); err != nil {
		return err
	}
	if newApp != "" {
		if err := q.ClearServiceIntakeOwner(ctx, serviceID); err != nil {
			return err
		}
		if err := unjoin(ctx, tx, actor, newApp); err != nil {
			return err
		}
		if err := q.AddServiceComponentUsages(ctx, deploysql.AddServiceComponentUsagesParams{ApplicationID: newApp, ServiceID: serviceID}); err != nil {
			return err
		}
	}
	return core.AuditDeployPayload(ctx, tx, actor, "devsecops.service.map", "service", serviceID, ServiceMapAudit{From: oldApp, To: newApp, Source: source})
}

// IngestService registra un servizio (repository scoperto, servizio censito) senza segnarlo
// come già sulla pipeline.
func (s *Service) IngestService(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.Service) error {
	_, err := s.EnsureService(ctx, tx, actor, in, "pipeline", false)
	return err
}

// RegisterService è IngestService con la fonte esplicita e il risultato (API di push e
// interfaccia).
func (s *Service) RegisterService(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.Service, source string) (*vulns.ServiceView, error) {
	ref, err := s.EnsureService(ctx, tx, actor, in, source, false)
	if err != nil {
		return nil, err
	}
	return s.ServiceView(ctx, tx, ref.ID)
}

// ---------------------------------------------------------------------------
// Ambienti

var envOrdinals = map[string]int{
	"dev": 10, "development": 10, "sviluppo": 10, "int": 15, "integration": 15, "test": 20, "qa": 25, "collaudo": 30, "uat": 30,
	"staging": 30, "stage": 30, "pre": 40, "preprod": 40, "pre-prod": 40, "preproduzione": 40, "prod": 50, "production": 50, "produzione": 50,
}

// ensureEnv trova o crea l'ambiente; è di produzione se il nome è tra quelli delle impostazioni.
func ensureEnv(ctx context.Context, tx pgx.Tx, name string, st core.Settings) (string, bool, error) {
	name = core.NormEnv(name)
	if name == "" {
		name = st.ProductionEnvs[0]
	}
	q := deploysql.New(tx)
	// Il nome o uno degli alias (Prepara → Ambienti e rami): «production» può essere «prod».
	found, err := q.EnvironmentByNameOrAlias(ctx, name)
	if err == nil {
		return found.ID, found.IsProduction, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}
	prod := st.IsProduction(name)
	ord, ok := envOrdinals[name]
	if !ok {
		ord = 35
	}
	if prod {
		ord = 50
	}
	if err := q.InsertEnvironment(ctx, deploysql.InsertEnvironmentParams{ID: db.NewID(), Name: name, IsProduction: prod, Ordinal: ord, Kind: envKind(name, prod)}); err != nil {
		return "", false, err
	}
	created, err := q.EnvironmentByName(ctx, name)
	return created.ID, created.IsProduction, err
}

// changeFound è un change già noto con il numero, o con uno degli alias, cercato.
type changeFound struct {
	id, number string
	aliases    []string
	request    string
	element    string // l'elemento del change, se c'è già
}

// EnsureChange trova o crea il change del numero (o di un suo alias) e prova a collegarlo
// alla richiesta. Gli alias sono numeri provvisori: se esiste già un change con un alias come
// numero, quel change prende il numero definitivo; se ne esistono due si uniscono.
func (s *Service) EnsureChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, number, title string, aliases []string, st core.Settings) (string, string, error) {
	number = plan.NormChange(number)
	if number == "" {
		return "", "", nil
	}
	als := []string{}
	for _, a := range aliases {
		if a = plan.NormChange(a); a != "" && a != number && !slices.Contains(als, a) && len(als) < 20 {
			als = append(als, a)
		}
	}
	if err := core.Lock(ctx, tx, "dso/change"); err != nil { // i change sono pochi: un solo lucchetto per tenant
		return "", "", err
	}
	all := append([]string{number}, als...)
	q := deploysql.New(tx)
	rows, err := q.ChangesByNumbers(ctx, deploysql.ChangesByNumbersParams{Numbers: all, Number: number})
	if err != nil {
		return "", "", err
	}
	found := make([]changeFound, len(rows))
	for i, r := range rows {
		found[i] = changeFound{id: r.ID, number: r.Number, aliases: r.Aliases, request: r.Request, element: r.Element}
	}
	var id, request string
	if len(found) == 0 {
		id = db.NewID()
		if err := q.InsertChange(ctx, deploysql.InsertChangeParams{ID: id, Number: number, Aliases: als, Title: core.Clip(title, 300)}); err != nil {
			return "", "", err
		}
		if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.change.create", "change", id, ChangeCreateAudit{Number: number, Aliases: als}); err != nil {
			return "", "", err
		}
	} else {
		var clean []string
		if id, request, clean, err = s.mergeChanges(ctx, tx, actor, found, number, als, title); err != nil {
			return "", "", err
		}
		all = append([]string{number}, clean...)
	}
	if request == "" {
		req, how, err := MatchRequest(ctx, tx, all, st.ChangeField)
		if err != nil {
			return "", "", err
		}
		if req != "" {
			request = req
			if err := q.SetChangeRequestFromIngest(ctx, deploysql.SetChangeRequestFromIngestParams{ID: id, RequestElementID: &req, RequestSource: &how}); err != nil {
				return "", "", err
			}
			if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.change.link", "change", id, changeLinkAudit{Request: req, By: how}); err != nil {
				return "", "", err
			}
		}
	}
	// Il change ha il suo elemento con processo (modulo «change»): se non c'è lo crea chi ascolta.
	if err := s.Eng.Emit(ctx, tx, plan.EventChange, id); err != nil {
		return "", "", err
	}
	return id, request, nil
}

// mergeChanges tiene il primo dei change trovati, vi porta ciò che puntava agli altri e li cancella.
// Restituisce il suo id, la richiesta collegata e gli alias che restano.
func (s *Service) mergeChanges(ctx context.Context, tx pgx.Tx, actor engine.Actor, found []changeFound, number string, als []string, title string) (string, string, []string, error) {
	q := deploysql.New(tx)
	keep := found[0]
	id, request := keep.id, keep.request
	merged := slices.Clone(keep.aliases)
	for _, c := range found[1:] {
		merged = append(merged, c.number)
		merged = append(merged, c.aliases...)
		if request == "" {
			request = c.request
		}
		if err := moveChangeReferences(ctx, q, id, c.id); err != nil {
			return "", "", nil, err
		}
		if err := q.DeleteChange(ctx, c.id); err != nil {
			return "", "", nil, err
		}
		// Il change che sopravvive prende l'elemento di quello che sparisce, se non ne ha uno suo.
		if keep.element == "" && c.element != "" {
			keep.element = c.element
			if err := q.SetChangeElement(ctx, deploysql.SetChangeElementParams{ID: id, ElementID: &c.element}); err != nil {
				return "", "", nil, err
			}
		}
	}
	if keep.number != number {
		merged = append(merged, keep.number) // il numero provvisorio diventa un alias
	}
	merged = append(merged, als...)
	clean := []string{}
	for _, a := range merged {
		if a != number && !slices.Contains(clean, a) {
			clean = append(clean, a)
		}
	}
	if err := q.MergeChange(ctx, deploysql.MergeChangeParams{ID: id, Number: number, Aliases: clean, Title: core.Clip(title, 300), RequestID: core.IngestOptional(request)}); err != nil {
		return "", "", nil, err
	}
	if keep.number != number || len(found) > 1 {
		dropped := len(found) - 1
		if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.change.renumber", "change", id,
			ChangeRenumberAudit{Number: number, Previous: keep.number, Merged: &dropped}); err != nil {
			return "", "", nil, err
		}
	}
	return id, request, clean, nil
}

// moveChangeReferences porta sul change che resta tutto ciò che puntava a quello che sparisce.
func moveChangeReferences(ctx context.Context, q *deploysql.Queries, keep, drop string) error {
	moves := []func() error{
		func() error {
			return q.MoveReleasesChange(ctx, deploysql.MoveReleasesChangeParams{Keep: &keep, Drop: &drop})
		},
		func() error {
			return q.MoveDeploymentsChange(ctx, deploysql.MoveDeploymentsChangeParams{Keep: &keep, Drop: &drop})
		},
		func() error {
			return q.MoveCandidatesChange(ctx, deploysql.MoveCandidatesChangeParams{Keep: &keep, Drop: &drop})
		},
		func() error {
			return q.MoveWaitingChange(ctx, deploysql.MoveWaitingChangeParams{Keep: &keep, Drop: &drop})
		},
		func() error {
			return q.MovePlansChange(ctx, deploysql.MovePlansChangeParams{Keep: &keep, Drop: &drop})
		},
		func() error {
			return q.MoveAssetReleasesChange(ctx, deploysql.MoveAssetReleasesChangeParams{Keep: keep, Drop: drop})
		},
	}
	for _, move := range moves {
		if err := move(); err != nil {
			return err
		}
	}
	return nil
}

// MatchRequest cerca la richiesta del change: per chiave (DEM-12) o per il campo configurato.
func MatchRequest(ctx context.Context, tx pgx.Tx, numbers []string, field string) (string, string, error) {
	q := deploysql.New(tx)
	id, err := q.RequestByKeys(ctx, numbers)
	if err == nil {
		return id, "key", nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", "", err
	}
	if field == "" {
		return "", "", nil
	}
	for _, n := range numbers {
		for _, v := range []string{n, strings.ToLower(n)} {
			id, err := q.RequestByField(ctx, deploysql.RequestByFieldParams{Field: field, Value: v})
			if err == nil {
				return id, "field", nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return "", "", err
			}
		}
	}
	return "", "", nil
}

// IngestCheckRun salva l'esito dei controlli di un commit (uno per commit ed esecuzione).
func (s *Service) IngestCheckRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, c contract.CheckRun) error {
	_, err := s.ReceiveCheckRun(ctx, tx, actor, c)
	return err
}

// ReceiveCheckRun salva l'esito dei controlli come IngestCheckRun e restituisce anche il
// riepilogo per la risposta dell'API di push.
func (s *Service) ReceiveCheckRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, c contract.CheckRun) (*vulns.Receipt, error) {
	if c.DurationMS < 0 || c.DurationMS > 2592000000 {
		return nil, engine.InvalidValue("duration_ms", "durata non valida")
	}
	commit := core.Clip(c.Commit, 80)
	if commit == "" {
		return nil, engine.Required("commit", "serve il commit")
	}
	switch status := strings.ToLower(strings.TrimSpace(c.Status)); status {
	case "", "completed":
	case "queued", "running":
		return s.IngestActiveRun(ctx, tx, actor, c, status)
	default:
		return nil, engine.InvalidValue("status", "stato non ammesso (queued, running, completed)")
	}
	checks, err := vulns.NormChecks(c.Checks)
	if err != nil {
		return nil, err
	}
	verdict, err := checkRunVerdict(c.Verdict, checks)
	if err != nil {
		return nil, err
	}
	ref, err := s.EnsureService(ctx, tx, actor, c.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	return s.storeCheckRun(ctx, tx, actor, c, ref, commit, checks, verdict)
}

// checkRunVerdict normalizza l'esito complessivo; se manca lo deduce dai controlli bloccanti falliti.
func checkRunVerdict(raw string, checks []contract.CheckResult) (string, error) {
	verdict := strings.ToLower(strings.TrimSpace(raw))
	if verdict == "" {
		verdict = "passed"
		for _, x := range checks {
			if x.Mode == "block" && x.Outcome == "failed" && x.Skip == nil {
				verdict = "failed"
			}
		}
	}
	if o := vulns.Outcomes[verdict]; o == "passed" || o == "failed" {
		return o, nil
	}
	return "", engine.InvalidValue("verdict", "esito complessivo non ammesso (passed, failed)")
}

// storeCheckRun scrive l'esito dei controlli di un commit e ne traccia la prima ricezione.
func (s *Service) storeCheckRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, c contract.CheckRun, ref vulns.SvcRef, commit string, checks []contract.CheckResult, verdict string) (*vulns.Receipt, error) {
	at := c.At
	if at.IsZero() {
		at = s.NowUTC()
	}
	raw, _ := json.Marshal(checks)
	pullRequest, err := sqlval.Int32(max(c.PullRequest, 0))
	if err != nil {
		return nil, err
	}
	q := deploysql.New(tx)
	saved, err := q.UpsertCheckRun(ctx, deploysql.UpsertCheckRunParams{ID: db.NewID(), ServiceID: ref.ID, Commit: commit,
		Ref: core.IngestOptional(core.Clip(strings.TrimPrefix(c.Ref, "refs/heads/"), 200)), RunID: core.Clip(c.RunID, 120), Url: core.IngestOptional(vulns.CleanURL(c.URL)),
		Verdict: verdict, Checks: raw, At: at, Target: vulns.CleanRef(c.Target), PullRequest: pullRequest, DurationMs: c.DurationMS})
	if errors.Is(err, pgx.ErrNoRows) {
		// Il vincolo e il lock del servizio serializzano i reinvii. Un esito tardivo non annulla il successivo.
		current, err := q.CheckRunVerdict(ctx, deploysql.CheckRunVerdictParams{ServiceID: ref.ID, Commit: commit, RunID: core.Clip(c.RunID, 120)})
		if err != nil {
			return nil, err
		}
		return &vulns.Receipt{Kind: "check_run", ID: current.ID, Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID,
			Summary: fmt.Sprintf("%s: esito invariato (%s)", vulns.Short(commit), current.Verdict)}, nil
	} else if err != nil {
		return nil, err
	}
	id, inserted := saved.ID, saved.Inserted
	if err := q.DeleteActiveCheckRun(ctx, deploysql.DeleteActiveCheckRunParams{ServiceID: ref.ID, Commit: commit, RunID: core.Clip(c.RunID, 120)}); err != nil {
		return nil, err
	}
	if err := vulns.SeeBranch(ctx, tx, ref.ID, c.Ref, c.Target, commit, c.PullRequest, at); err != nil {
		return nil, err
	}
	if inserted {
		if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.check_run", "check_run", id, checkRunAudit{Service: ref.ID, Verdict: verdict, Checks: len(checks)}); err != nil {
			return nil, err
		}
	}
	return &vulns.Receipt{Kind: "check_run", ID: id, Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Created: inserted, Changed: true,
		Summary: fmt.Sprintf("%s: %d controlli, esito %s", vulns.Short(commit), len(checks), verdict)}, nil
}

func normSummary(v *contract.VulnSummary) *contract.VulnSummary {
	if v == nil {
		return nil
	}
	c := *v
	for _, p := range []*int{&c.Critical, &c.High, &c.Medium, &c.Low, &c.FixableCritical, &c.FixableHigh} {
		if *p < 0 {
			*p = 0
		}
	}
	return &c
}

// markInstalled registra che il servizio gira nell'ambiente dall'istante at. Un'installazione dismessa
// torna attiva solo se il deploy è successivo alla dismissione: rileggere un deploy vecchio non la riapre.
func markInstalled(ctx context.Context, tx pgx.Tx, serviceID, envID string, at time.Time) error {
	return devboardsql.New(tx).InstallationMark(ctx, devboardsql.InstallationMarkParams{ServiceID: serviceID, EnvironmentID: envID, At: &at})
}
