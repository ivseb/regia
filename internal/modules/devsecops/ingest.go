package devsecops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/internal/deploysql"
	"regia/internal/modules/requirements"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Ingestor: ogni metodo è idempotente (lo stesso oggetto ricevuto due volte non crea
// duplicati) e lavora nella transazione del tenant. I servizi si creano al primo dato,
// gli ambienti al primo utilizzo, i change al primo rilascio che li cita.

// SvcRef è un servizio risolto: id e applicazione associata (se c'è).
type SvcRef struct {
	ID    string
	AppID string
	Name  string
}

var providers = map[string]bool{"github": true, "gitlab": true, "gitea": true, "azure_devops": true, "bitbucket": true, "other": true}

func CleanURL(s string) string {
	s = Clip(s, 2000)
	if s == "" {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "" // solo link http(s): l'interfaccia li mostra come collegamenti
	}
	return s
}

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

// EnsureService crea o aggiorna il servizio. source: "pipeline" (dati della pipeline o di un
// connettore) o "manual" (interfaccia). touch: il servizio è sulla pipeline (ha mandato dati).
// L'associazione fatta dall'interfaccia prevale su quella dichiarata dalla pipeline.
func (s *Service) EnsureService(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.Service, source string, touch bool) (SvcRef, error) {
	name := Clip(in.Name, 200)
	if name == "" {
		name = Clip(in.Repository, 200)
	}
	if name == "" {
		return SvcRef{}, engine.Required("service.name", "serve il nome del servizio")
	}
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	if provider != "" && !providers[provider] {
		provider = "other"
	}
	if err := Lock(ctx, tx, "dso/svc/"+strings.ToLower(name)); err != nil {
		return SvcRef{}, err
	}
	declared := Clip(in.Application, 120)
	appID, err := AppByRef(ctx, tx, declared)
	if err != nil {
		return SvcRef{}, err
	}
	var ref SvcRef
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
		if err := q.InsertService(ctx, deploysql.InsertServiceParams{ID: ref.ID, Name: name, Repository: IngestOptional(Clip(in.Repository, 300)), Provider: IngestOptional(provider),
			Url: IngestOptional(CleanURL(in.URL)), ApplicationID: IngestOptional(appID), DeclaredApplication: IngestOptional(declared), MappingSource: src, SeenAt: seen, CreatedAt: now}); err != nil {
			return SvcRef{}, err
		}
		ref.AppID = appID
		return ref, AuditDeployPayload(ctx, tx, actor, "devsecops.service.create", "service", ref.ID, serviceCreateAudit{Application: appID, Source: source})
	case err != nil:
		return SvcRef{}, err
	}
	ref.ID = cur.ID
	curApp, curSource := cur.ApplicationElementID, cur.MappingSource
	if curApp != nil {
		ref.AppID = *curApp
	}
	// Associazione: la pipeline non scavalca quella manuale; dall'interfaccia vale sempre.
	newApp := ref.AppID
	if appID != "" && (source == "manual" || curSource == nil || *curSource != "manual") {
		newApp = appID
	}
	if err := q.UpdateServiceFromIngest(ctx, deploysql.UpdateServiceFromIngestParams{ID: ref.ID, Repository: IngestOptional(Clip(in.Repository, 300)), Provider: IngestOptional(provider),
		Url: IngestOptional(CleanURL(in.URL)), DeclaredApplication: IngestOptional(declared), ApplicationID: IngestOptional(newApp), Source: source, Touch: touch, Now: &now}); err != nil {
		return SvcRef{}, err
	}
	if newApp != ref.AppID {
		if err := s.remap(ctx, tx, actor, ref.ID, ref.AppID, newApp, source); err != nil {
			return SvcRef{}, err
		}
		ref.AppID = newApp
	}
	return ref, nil
}

// remap allinea all'associazione nuova i deploy del servizio e l'uso dei componenti.
func (s *Service) remap(ctx context.Context, tx pgx.Tx, actor engine.Actor, serviceID, oldApp, newApp, source string) error {
	q := deploysql.New(tx)
	if err := q.RemapServiceDeployments(ctx, deploysql.RemapServiceDeploymentsParams{ServiceID: &serviceID, ApplicationID: IngestOptional(newApp)}); err != nil {
		return err
	}
	if err := q.RemapServiceFindings(ctx, deploysql.RemapServiceFindingsParams{ServiceID: &serviceID, ApplicationID: IngestOptional(newApp)}); err != nil {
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
	return AuditDeployPayload(ctx, tx, actor, "devsecops.service.map", "service", serviceID, ServiceMapAudit{From: oldApp, To: newApp, Source: source})
}

// IngestService registra un servizio (repository scoperto, servizio censito) senza segnarlo
// come già sulla pipeline.
func (s *Service) IngestService(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.Service) error {
	_, err := s.EnsureService(ctx, tx, actor, in, "pipeline", false)
	return err
}

// RegisterService è IngestService con la fonte esplicita e il risultato (API di push e
// interfaccia).
func (s *Service) RegisterService(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.Service, source string) (*ServiceView, error) {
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
func ensureEnv(ctx context.Context, tx pgx.Tx, name string, st Settings) (string, bool, error) {
	name = NormEnv(name)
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

// ---------------------------------------------------------------------------
// Change

func NormChange(s string) string { return strings.ToUpper(Clip(s, 120)) }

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
func (s *Service) EnsureChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, number, title string, aliases []string, st Settings) (string, string, error) {
	number = NormChange(number)
	if number == "" {
		return "", "", nil
	}
	als := []string{}
	for _, a := range aliases {
		if a = NormChange(a); a != "" && a != number && !slices.Contains(als, a) && len(als) < 20 {
			als = append(als, a)
		}
	}
	if err := Lock(ctx, tx, "dso/change"); err != nil { // i change sono pochi: un solo lucchetto per tenant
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
		if err := q.InsertChange(ctx, deploysql.InsertChangeParams{ID: id, Number: number, Aliases: als, Title: Clip(title, 300)}); err != nil {
			return "", "", err
		}
		if err := AuditDeployPayload(ctx, tx, actor, "devsecops.change.create", "change", id, ChangeCreateAudit{Number: number, Aliases: als}); err != nil {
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
			if err := AuditDeployPayload(ctx, tx, actor, "devsecops.change.link", "change", id, changeLinkAudit{Request: req, By: how}); err != nil {
				return "", "", err
			}
		}
	}
	// Il change ha il suo elemento con processo (modulo «change»): se non c'è lo crea chi ascolta.
	if err := s.Eng.Emit(ctx, tx, EventChange, id); err != nil {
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
	if err := q.MergeChange(ctx, deploysql.MergeChangeParams{ID: id, Number: number, Aliases: clean, Title: Clip(title, 300), RequestID: IngestOptional(request)}); err != nil {
		return "", "", nil, err
	}
	if keep.number != number || len(found) > 1 {
		dropped := len(found) - 1
		if err := AuditDeployPayload(ctx, tx, actor, "devsecops.change.renumber", "change", id,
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

// ---------------------------------------------------------------------------
// Esiti dei controlli

var (
	modes    = map[string]bool{"off": true, "warn": true, "block": true}
	Outcomes = map[string]string{"passed": "passed", "pass": "passed", "success": "passed", "ok": "passed",
		"failed": "failed", "fail": "failed", "failure": "failed", "error": "failed",
		"skipped": "skipped", "skip": "skipped", "not_run": "not_run", "neutral": "not_run", "cancelled": "not_run"}
)

// NormChecks pulisce gli esiti: nomi in minuscolo, modalità e esiti nei valori del contratto.
func NormChecks(in []contract.CheckResult) ([]contract.CheckResult, error) {
	if len(in) > 200 {
		return nil, engine.InvalidCode("validation.devsecops.checks_too_many", "checks", "al massimo 200 controlli")
	}
	out := make([]contract.CheckResult, 0, len(in))
	for i, c := range in {
		c.Name = strings.ToLower(Clip(c.Name, 80))
		if c.Name == "" {
			// I parametri di traduzione sono una mappa per costruzione di engine.InvalidParams.
			return nil, engine.InvalidParams("validation.devsecops.check_unnamed", "checks", map[string]any{"row": i + 1}, "controllo %d senza nome", i+1)
		}
		c.Mode = strings.ToLower(strings.TrimSpace(c.Mode))
		if c.Mode == "" {
			c.Mode = "warn"
		}
		if !modes[c.Mode] {
			return nil, engine.InvalidValue("checks", "controllo %s: modalità non ammessa (off, warn, block)", c.Name)
		}
		o, ok := Outcomes[strings.ToLower(strings.TrimSpace(c.Outcome))]
		if !ok {
			return nil, engine.InvalidValue("checks", "controllo %s: esito non ammesso (passed, failed, skipped, not_run)", c.Name)
		}
		c.Outcome = o
		if c.DurationMS < 0 || c.DurationMS > 2592000000 {
			return nil, engine.InvalidValue("duration_ms", "durata non valida")
		}
		c.Summary, c.URL, c.Stage = Clip(c.Summary, 500), CleanURL(c.URL), Clip(strings.TrimSpace(c.Stage), 80)
		if c.Skip != nil {
			c.Skip.By, c.Skip.Reason = Clip(c.Skip.By, 120), Clip(c.Skip.Reason, 1000)
			if c.Skip.By == "" {
				c.Skip.By = "?"
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// IngestCheckRun salva l'esito dei controlli di un commit (uno per commit ed esecuzione).
func (s *Service) IngestCheckRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, c contract.CheckRun) error {
	_, err := s.ReceiveCheckRun(ctx, tx, actor, c)
	return err
}

func (s *Service) ReceiveCheckRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, c contract.CheckRun) (*Receipt, error) {
	if c.DurationMS < 0 || c.DurationMS > 2592000000 {
		return nil, engine.InvalidValue("duration_ms", "durata non valida")
	}
	commit := Clip(c.Commit, 80)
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
	checks, err := NormChecks(c.Checks)
	if err != nil {
		return nil, err
	}
	verdict := strings.ToLower(strings.TrimSpace(c.Verdict))
	if verdict == "" {
		verdict = "passed"
		for _, x := range checks {
			if x.Mode == "block" && x.Outcome == "failed" && x.Skip == nil {
				verdict = "failed"
			}
		}
	}
	if o := Outcomes[verdict]; o == "passed" || o == "failed" {
		verdict = o
	} else {
		return nil, engine.InvalidValue("verdict", "esito complessivo non ammesso (passed, failed)")
	}
	ref, err := s.EnsureService(ctx, tx, actor, c.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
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
		Ref: IngestOptional(Clip(strings.TrimPrefix(c.Ref, "refs/heads/"), 200)), RunID: Clip(c.RunID, 120), Url: IngestOptional(CleanURL(c.URL)),
		Verdict: verdict, Checks: raw, At: at, Target: CleanRef(c.Target), PullRequest: pullRequest, DurationMs: c.DurationMS})
	if errors.Is(err, pgx.ErrNoRows) {
		// Il vincolo e il lock del servizio serializzano i reinvii. Un esito tardivo non annulla il successivo.
		current, err := q.CheckRunVerdict(ctx, deploysql.CheckRunVerdictParams{ServiceID: ref.ID, Commit: commit, RunID: Clip(c.RunID, 120)})
		if err != nil {
			return nil, err
		}
		return &Receipt{Kind: "check_run", ID: current.ID, Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID,
			Summary: fmt.Sprintf("%s: esito invariato (%s)", Short(commit), current.Verdict)}, nil
	} else if err != nil {
		return nil, err
	}
	id, inserted := saved.ID, saved.Inserted
	if err := q.DeleteActiveCheckRun(ctx, deploysql.DeleteActiveCheckRunParams{ServiceID: ref.ID, Commit: commit, RunID: Clip(c.RunID, 120)}); err != nil {
		return nil, err
	}
	if err := SeeBranch(ctx, tx, ref.ID, c.Ref, c.Target, commit, c.PullRequest, at); err != nil {
		return nil, err
	}
	if inserted {
		if err := AuditDeployPayload(ctx, tx, actor, "devsecops.check_run", "check_run", id, checkRunAudit{Service: ref.ID, Verdict: verdict, Checks: len(checks)}); err != nil {
			return nil, err
		}
	}
	return &Receipt{Kind: "check_run", ID: id, Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Created: inserted, Changed: true,
		Summary: fmt.Sprintf("%s: %d controlli, esito %s", Short(commit), len(checks), verdict)}, nil
}

func Short(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

// ---------------------------------------------------------------------------
// Rilasci

// Receipt è il riepilogo di un oggetto ricevuto (risposta dell'API di push).
type Receipt struct {
	Kind        string `json:"kind"`
	ID          string `json:"id"`
	Service     string `json:"service"`
	ServiceID   string `json:"service_id"`
	Application string `json:"application_id,omitempty"`
	Environment string `json:"environment,omitempty"`
	Production  bool   `json:"production,omitempty"`
	// Created: oggetto nuovo; Changed: false = identico a quello già ricevuto (nessun effetto).
	Created bool   `json:"created"`
	Changed bool   `json:"changed"`
	Summary string `json:"summary"`
	// Change collegato e richiesta di Regia trovata dal numero.
	Change  string `json:"change,omitempty"`
	Request string `json:"request,omitempty"`
	// Requisiti verificati automaticamente da questo rilascio.
	Verified []requirements.AutoVerified `json:"verified_requirements,omitempty"`
	// Conteggi di SBOM e report.
	Components int            `json:"components,omitempty"`
	Counts     map[string]int `json:"counts,omitempty"`
	Warnings   []string       `json:"warnings,omitempty"`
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

// IngestRelease salva un rilascio (uno per servizio, ambiente e versione), crea il suo
// deploy, collega il change alla richiesta e verifica i requisiti da evidenza. Senza ambiente è
// una versione pubblicata: niente deploy, perché nessuno ha detto dove gira.
func (s *Service) IngestRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, r contract.Release) error {
	_, err := s.ReceiveRelease(ctx, tx, actor, r)
	return err
}

func (s *Service) ReceiveRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, r contract.Release) (*Receipt, error) {
	return s.IngestReleaseAs(ctx, tx, actor, r, false)
}

// IngestReleaseAs è l'ingest del rilascio; manual: lo registra a mano il release manager (plans_manual.go),
// quindi un servizio nuovo nasce dall'interfaccia e non risulta visto da una pipeline.
func (s *Service) IngestReleaseAs(ctx context.Context, tx pgx.Tx, actor engine.Actor, r contract.Release, manual bool) (*Receipt, error) {
	version := Clip(r.Version, 200)
	if version == "" {
		return nil, engine.Required("version", "serve la versione rilasciata")
	}
	checks, err := NormChecks(r.Checks)
	if err != nil {
		return nil, err
	}
	st, err := LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	source, touch := "pipeline", true
	if manual {
		source, touch = "manual", false
	}
	ref, err := s.EnsureService(ctx, tx, actor, r.Service, source, touch)
	if err != nil {
		return nil, err
	}
	application, err := validatePublication(ctx, tx, ref.Name, r, manual)
	if err != nil {
		return nil, err
	}
	if err := Lock(ctx, tx, "dso/rel/"+ref.ID); err != nil {
		return nil, err
	}
	switch r.State = strings.ToLower(strings.TrimSpace(r.State)); r.State {
	case "", "published":
		r.State = ""
	case "candidate", "approved", "withdrawn":
		return s.ingestCandidate(ctx, tx, actor, ref, r, version, checks, st)
	default:
		return nil, engine.InvalidValue("state", "stato non ammesso (candidate, approved, published, withdrawn)")
	}
	var envID string
	var prod bool
	if NormEnv(r.Environment) != "" {
		if envID, prod, err = ensureEnv(ctx, tx, r.Environment, st); err != nil {
			return nil, err
		}
	}
	at := r.At
	if at.IsZero() {
		at = s.NowUTC()
	}
	if r.IncludedKeys != nil {
		if len(*r.IncludedKeys) > 500 {
			return nil, engine.Invalid("included_keys", "massimo 500 elementi")
		}
		for i, k := range *r.IncludedKeys {
			k = strings.ToUpper(strings.TrimSpace(k))
			if k == "" || len(k) > 80 {
				return nil, engine.Invalid("included_keys", "chiave non valida")
			}
			(*r.IncludedKeys)[i] = k
		}
	}
	r.Version, r.Checks, r.At, r.CVEsAtRelease = version, checks, at.UTC(), normSummary(r.CVEsAtRelease)
	r.Environment = NormEnv(r.Environment)
	r.Service = contract.Service{Name: ref.Name}
	norm, _ := json.Marshal(r)
	sum := sha256.Sum256(norm)
	hash := hex.EncodeToString(sum[:])

	rc := &Receipt{Kind: "release", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Production: prod}
	where := "pubblicata"
	q := deploysql.New(tx)
	if envID != "" {
		if name, err := q.EnvironmentName(ctx, envID); err == nil {
			rc.Environment = name
		}
		where = "in " + rc.Environment
	}
	var existing, oldHash string
	var known, voided bool
	// Una versione sta in una riga sola finché si può: il primo rilascio che dice l'ambiente prende la
	// riga della versione pubblicata, e una pubblicazione non si aggiunge a un rilascio che l'ambiente
	// ce l'ha già (known: non c'è niente da cambiare).
	prev, err := q.ReleaseForIngest(ctx, deploysql.ReleaseForIngestParams{ServiceID: ref.ID, Version: version, EnvironmentID: IngestOptional(envID)})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		existing, oldHash, known, voided = prev.ID, prev.PayloadSha256, prev.Known, prev.Voided
	}
	// È uscita: non è più una candidata. Ciò che la candidata sapeva, e il rilascio non ripete, resta.
	if application {
		if err := s.publishCandidate(ctx, tx, ref.ID, &r); err != nil {
			return nil, err
		}
	}
	// Una registrazione annullata a mano (release_void.go) si riapre con un rilascio nuovo: non è «già ricevuto».
	if existing != "" && !voided && (oldHash == hash || known) {
		rc.ID, rc.Summary = existing, fmt.Sprintf("%s %s %s: già ricevuto, nessuna modifica", ref.Name, version, where)
		if cr, err := q.ReleaseChangeRequest(ctx, existing); err == nil {
			rc.Change, rc.Request = cr.Change, cr.Request
		}
		return rc, nil
	}
	changeID, requestID, err := s.EnsureChange(ctx, tx, actor, r.ChangeNumber, r.ChangeTitle, r.ChangeAliases, st)
	if err != nil {
		return nil, err
	}
	if err := markProvisional(ctx, tx, changeID, r.ChangeProvisional); err != nil {
		return nil, err
	}
	// Controlli del commit rilasciato: dal rilascio, altrimenti dall'ultimo esito del commit.
	checksSource := "release"
	if len(checks) == 0 {
		checksSource = ""
		if c := Clip(r.Commit, 80); c != "" {
			raw, err := q.LatestCheckRunChecks(ctx, deploysql.LatestCheckRunChecksParams{ServiceID: ref.ID, Commit: c})
			if err == nil {
				_ = json.Unmarshal(raw, &checks)
				checksSource = "check_run"
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
		}
	}
	rawChecks, _ := json.Marshal(checks)
	var cves []byte
	if r.CVEsAtRelease != nil {
		cves, _ = json.Marshal(r.CVEsAtRelease)
	}
	// received_by: il membro del token che ha inviato il rilascio (migrazione 0190).
	if existing == "" {
		existing = db.NewID()
		rc.Created = true
		err = q.InsertRelease(ctx, deploysql.InsertReleaseParams{ID: existing, ServiceID: ref.ID, EnvironmentID: IngestOptional(envID), Version: version,
			Commit: IngestOptional(Clip(r.Commit, 80)), Image: IngestOptional(Clip(r.Image, 500)), Digest: IngestOptional(Clip(r.Digest, 200)), ChangeID: IngestOptional(changeID),
			ChangeNumber: IngestOptional(NormChange(r.ChangeNumber)), RequestedBy: IngestOptional(Clip(r.RequestedBy, 200)), ApprovedBy: IngestOptional(Clip(r.ApprovedBy, 200)),
			ApprovedAt: r.ApprovedAt, PullRequest: IngestOptional(CleanURL(r.PullRequest)), ReleaseUrl: IngestOptional(CleanURL(r.ReleaseURL)), ReleasedAt: r.At,
			CvesAtRelease: cves, Checks: rawChecks, ChecksSource: IngestOptional(checksSource), PayloadSha256: hash, ReceivedBy: IngestOptional(actor.MemberID)})
	} else {
		err = q.UpdateRelease(ctx, deploysql.UpdateReleaseParams{ID: existing, ServiceID: ref.ID, EnvironmentID: IngestOptional(envID), Version: version,
			Commit: IngestOptional(Clip(r.Commit, 80)), Image: IngestOptional(Clip(r.Image, 500)), Digest: IngestOptional(Clip(r.Digest, 200)), ChangeID: IngestOptional(changeID),
			ChangeNumber: IngestOptional(NormChange(r.ChangeNumber)), RequestedBy: IngestOptional(Clip(r.RequestedBy, 200)), ApprovedBy: IngestOptional(Clip(r.ApprovedBy, 200)),
			ApprovedAt: r.ApprovedAt, PullRequest: IngestOptional(CleanURL(r.PullRequest)), ReleaseUrl: IngestOptional(CleanURL(r.ReleaseURL)), ReleasedAt: r.At,
			CvesAtRelease: cves, Checks: rawChecks, ChecksSource: IngestOptional(checksSource), PayloadSha256: hash, ReceivedBy: IngestOptional(actor.MemberID)})
	}
	if err != nil {
		return nil, err
	}
	var included []string
	if r.IncludedKeys != nil {
		included = *r.IncludedKeys
	}
	if err = q.SetReleaseIncludedKeys(ctx, deploysql.SetReleaseIncludedKeysParams{ID: existing, IncludedKeys: included}); err != nil {
		return nil, err
	}
	rc.ID, rc.Changed = existing, true
	if err := q.ReopenRelease(ctx, deploysql.ReopenReleaseParams{ID: existing, PlannedFor: r.PlannedFor}); err != nil {
		return nil, err
	}
	// Il rilascio pianificato con la stessa versione si aggancia (plans.go); se la pipeline non
	// dichiara il change, vale quello del piano.
	if err := s.MatchPlan(ctx, tx, actor, existing); err != nil {
		return nil, err
	}
	if changeID == "" {
		plan, err := q.ReleasePlanChange(ctx, existing)
		if err != nil {
			return nil, err
		}
		changeID, requestID = sqlval.Deref(plan.ChangeID), sqlval.Deref(plan.RequestElementID)
	}
	// Il rilascio in un ambiente è anche un deploy riuscito lì; una versione pubblicata no.
	if envID == "" {
		// niente deploy
	} else if err := q.UpsertReleaseDeployment(ctx, releaseDeployment(existing, envID, version, ref, r, changeID)); err != nil {
		return nil, err
	} else if err := markInstalled(ctx, tx, ref.ID, envID, r.At); err != nil {
		return nil, err
	}
	if err := s.RefreshFindings(ctx, tx, ref.ID); err != nil {
		return nil, err
	}
	if changeID != "" {
		// Il rilascio ora c'è: l'elemento del change può annotarne l'origine.
		if err := s.Eng.Emit(ctx, tx, EventChange, changeID); err != nil {
			return nil, err
		}
	}
	if changeID != "" && envID != "" && prod {
		// Un rilascio riuscito in produzione porta il change in attuazione e in osservazione.
		if err := s.Eng.Emit(ctx, tx, EventChangeInProduction, changeID); err != nil {
			return nil, err
		}
	}
	if changeID != "" {
		if cr, err := q.ChangeNumberAndRequest(ctx, changeID); err == nil {
			rc.Change, rc.Request = cr.Number, cr.Request
		}
		if requestID != "" {
			if err := engine.AddActivity(ctx, tx, requestID, actor.MemberID, "release", "devsecops",
				releaseActivityPayload{Service: ref.Name, Version: version, Environment: rc.Environment, Change: rc.Change}, nil); err != nil {
				return nil, err
			}
		}
	}
	if err := AuditDeployPayload(ctx, tx, actor, "devsecops.release", "release", existing, ReleaseAudit{Service: ref.ID, Environment: IngestOptional(envID),
		Change: changeID, Request: requestID, Created: rc.Created, Checks: len(checks)}); err != nil {
		return nil, err
	}
	// Requisiti da evidenza: i controlli in block superati senza eccezioni.
	if application && s.Req != nil && ref.AppID != "" {
		passed := evidenceKeys(checks, r.CVEsAtRelease)
		if len(passed) > 0 {
			note := fmt.Sprintf("Rilascio %s %s %s del %s: controlli in modalità block superati (%s).",
				ref.Name, version, where, r.At.Format("02/01/2006"), strings.Join(BlockPassed(checks), ", "))
			if rc.Change != "" {
				note += " Change " + rc.Change + "."
			}
			v, err := s.Req.VerifyFromEvidence(ctx, tx, actor, requirements.PipelineEvidence{ApplicationID: ref.AppID, RequestID: requestID,
				Checks: passed, Collector: "devsecops", Note: note, Links: []string{CleanURL(r.ReleaseURL), CleanURL(r.PullRequest)}, Ref: existing})
			if err != nil {
				return nil, err
			}
			rc.Verified = v
		}
	}
	// Evidenze automatiche dei controlli GRC mappati (gate_evidence.go).
	if application && ref.AppID != "" {
		if _, err := s.ReleaseEvidence(ctx, tx, actor, ref.AppID, existing, ref.Name, version, rc.Environment, prod, checks, r.At, r.ReleaseURL, rc.Change); err != nil {
			return nil, err
		}
	}
	rc.Summary = fmt.Sprintf("%s %s %s", ref.Name, version, where)
	if ref.AppID == "" {
		rc.Warnings = append(rc.Warnings, "servizio non associato a un'applicazione del catalogo: indicare service.application o associarlo da Configurazione → DevSecOps")
	}
	return rc, nil
}

// releaseDeployment è il deploy riuscito che un rilascio in un ambiente porta con sé.
func releaseDeployment(releaseID, envID, version string, ref SvcRef, r contract.Release, changeID string) deploysql.UpsertReleaseDeploymentParams {
	extRef := "release:" + releaseID
	return deploysql.UpsertReleaseDeploymentParams{ID: db.NewID(), ApplicationID: IngestOptional(ref.AppID), EnvironmentID: envID, Version: version, At: r.At,
		ExternalRef: &extRef, ServiceID: &ref.ID, Digest: IngestOptional(Clip(r.Digest, 200)), ReleaseID: &releaseID, ChangeID: IngestOptional(changeID),
		RequestedBy: IngestOptional(Clip(r.RequestedBy, 200)), ApprovedBy: IngestOptional(Clip(r.ApprovedBy, 200)), ApprovedAt: r.ApprovedAt}
}

// cveChecks sono i controlli delle dipendenze e dell'immagine: per l'evidenza vogliono anche
// zero CVE critiche o alte correggibili al rilascio, se il rilascio le dichiara.
var cveChecks = map[string]bool{"cves": true, "cve": true, "sca": true, "dependencies": true, "vulnerabilities": true, "image": true}

// checkAliases: chiavi dei cataloghi di requisiti che corrispondono a un controllo della
// pipeline (il catalogo di partenza usa secret_scan e sca_block).
var checkAliases = map[string][]string{
	"secrets": {"secret_scan", "secret-scan", "gitleaks"},
	"cves":    {"sca_block", "sca"}, "sca": {"sca_block"}, "dependencies": {"sca_block"},
}

func BlockPassed(checks []contract.CheckResult) []string {
	out := []string{}
	for _, c := range checks {
		if c.Mode == "block" && c.Outcome == "passed" && c.Skip == nil {
			out = append(out, c.Name)
		}
	}
	return out
}

// evidenceKeys sono le chiavi di controllo che il rilascio soddisfa: nome, "release.<nome>"
// e gli alias del catalogo.
func evidenceKeys(checks []contract.CheckResult, cves *contract.VulnSummary) []string {
	keys := []string{}
	add := func(k string) {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	for _, name := range BlockPassed(checks) {
		if cveChecks[name] && cves != nil && cves.FixableCritical+cves.FixableHigh > 0 {
			continue
		}
		add(name)
		add("release." + name)
		for _, a := range checkAliases[name] {
			add(a)
		}
	}
	return keys
}

// ---------------------------------------------------------------------------
// Deploy

var deployStatus = map[string]string{"running": "running", "in_progress": "running", "succeeded": "succeeded", "success": "succeeded",
	"synced": "succeeded", "healthy": "succeeded", "failed": "failed", "failure": "failed", "error": "failed",
	"rolled_back": "rolled_back", "rollback": "rolled_back",
	"waiting": "waiting", "pending": "waiting", "removed": "removed"}

var deploySources = map[string]bool{"gitops": true, "pipeline": true, "manual": true}

// IngestDeployment salva un deploy: per riferimento esterno (aggiornamenti di stato dello
// stesso deploy) o per servizio, ambiente, versione e istante.
func (s *Service) IngestDeployment(ctx context.Context, tx pgx.Tx, actor engine.Actor, d contract.Deployment) error {
	_, err := s.ReceiveDeployment(ctx, tx, actor, d)
	return err
}

func (s *Service) ReceiveDeployment(ctx context.Context, tx pgx.Tx, actor engine.Actor, d contract.Deployment) (*Receipt, error) {
	r := &deployReceipt{s: s, tx: tx, actor: actor, d: d}
	if err := r.validate(); err != nil {
		return nil, err
	}
	if err := r.resolveTarget(ctx); err != nil {
		return nil, err
	}
	var finished *time.Time
	if r.status != "running" {
		finished = &r.at
	}
	r.extRef = Clip(d.ExternalRef, 300)
	if strings.HasPrefix(r.extRef, "release:") {
		r.extRef = "x-" + r.extRef // riservato ai deploy dei rilasci
	}
	if r.status == "removed" {
		return s.removeDeployment(ctx, tx, actor, r.ref, r.envID, r.version, r.at)
	}
	if err := r.resolveChange(ctx); err != nil {
		return nil, err
	}
	if r.status == "waiting" {
		return s.waitDeployment(ctx, tx, actor, r.ref, r.envID, r.changeID, r.version, r.source, r.extRef, r.at, d)
	}
	id, inserted, err := r.save(ctx, finished)
	if err != nil {
		return nil, err
	}
	if err := r.afterSave(ctx); err != nil {
		return nil, err
	}
	if err := r.recordEffects(ctx, id, inserted); err != nil {
		return nil, err
	}
	return r.receipt(ctx, id, inserted), nil
}

// deployReceipt tiene i valori che i passi di ReceiveDeployment si passano.
type deployReceipt struct {
	s         *Service
	tx        pgx.Tx
	actor     engine.Actor
	d         contract.Deployment
	version   string
	status    string
	source    string
	health    string
	extRef    string
	st        Settings
	ref       SvcRef
	envID     string
	prod      bool
	at        time.Time
	changeID  string
	requestID string
}

func (r *deployReceipt) validate() error {
	r.version = Clip(r.d.Version, 200)
	if r.version == "" {
		return engine.Required("version", "serve la versione")
	}
	status, ok := deployStatus[strings.ToLower(strings.TrimSpace(r.d.Status))]
	if !ok {
		return engine.InvalidValue("status", "stato non ammesso (running, succeeded, failed, rolled_back, waiting, removed)")
	}
	r.status = status
	r.source = strings.ToLower(strings.TrimSpace(r.d.Source))
	if !deploySources[r.source] {
		r.source = "pipeline"
	}
	return nil
}

// resolveTarget risolve impostazioni, servizio e ambiente e controlla la salute dichiarata.
func (r *deployReceipt) resolveTarget(ctx context.Context) error {
	var err error
	if r.st, err = LoadSettings(ctx, r.tx); err != nil {
		return err
	}
	if r.ref, err = r.s.EnsureService(ctx, r.tx, r.actor, r.d.Service, "pipeline", true); err != nil {
		return err
	}
	role, err := serviceRole(ctx, r.tx, r.ref.Name)
	if err != nil {
		return err
	}
	if !role.Application() {
		return unsupportedVersion(ctx)
	}
	if err := Lock(ctx, r.tx, "dso/rel/"+r.ref.ID); err != nil {
		return err
	}
	if r.envID, r.prod, err = ensureEnv(ctx, r.tx, r.d.Environment, r.st); err != nil {
		return err
	}
	r.at = r.d.At
	if r.at.IsZero() {
		r.at = r.s.NowUTC()
	}
	if err := r.s.describeEnv(ctx, r.tx, r.envID, r.prod, r.d); err != nil {
		return err
	}
	r.health = strings.ToLower(strings.TrimSpace(r.d.Health))
	if r.health != "" && r.health != "healthy" && r.health != "degraded" && r.health != "unknown" {
		return engine.InvalidValue("health", "salute non ammessa (healthy, degraded, unknown)")
	}
	return nil
}

func (r *deployReceipt) resolveChange(ctx context.Context) error {
	var err error
	r.changeID, r.requestID, err = r.s.EnsureChange(ctx, r.tx, r.actor, r.d.ChangeNumber, r.d.ChangeTitle, r.d.ChangeAliases, r.st)
	if err != nil {
		return err
	}
	// Chi autorizza un arrivo parla di una versione che esiste: se nessuno l'ha mai pubblicata si registra,
	// altrimenti il change e la certificazione non avrebbero un rilascio da mostrare.
	if r.changeID != "" || r.d.ApprovedAt != nil || strings.TrimSpace(r.d.ApprovedBy) != "" {
		known, err := deploysql.New(r.tx).ServiceReleaseKnown(ctx, deploysql.ServiceReleaseKnownParams{ServiceID: r.ref.ID, Version: r.version})
		if err != nil {
			return err
		}
		if !known {
			if _, err := r.s.ReceiveRelease(ctx, r.tx, r.actor, contract.Release{Service: contract.Service{Name: r.ref.Name}, Version: r.version, Digest: r.d.Digest, At: r.at}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *deployReceipt) save(ctx context.Context, finished *time.Time) (string, bool, error) {
	d := r.d
	write := deploymentWrite{ID: db.NewID(), ApplicationID: IngestOptional(r.ref.AppID), EnvironmentID: r.envID, Version: r.version, Status: r.status, StartedAt: r.at,
		FinishedAt: finished, ServiceID: r.ref.ID, Digest: IngestOptional(Clip(d.Digest, 200)), Source: r.source, ChangeID: IngestOptional(r.changeID),
		RequestedBy: IngestOptional(Clip(d.RequestedBy, 200)), ApprovedBy: IngestOptional(Clip(d.ApprovedBy, 200)), ApprovedAt: d.ApprovedAt,
		ReworkFor: IngestOptional(Clip(strings.TrimSpace(d.ReworkFor), 200))}
	if r.extRef != "" {
		write.ExternalRef = &r.extRef
	}
	return saveDeployment(ctx, deploysql.New(r.tx), write)
}

// afterSave aggiorna l'installazione, chiude le attese e ricalcola i rilievi.
func (r *deployReceipt) afterSave(ctx context.Context) error {
	q := deploysql.New(r.tx)
	if r.status == "succeeded" || r.status == "running" {
		if err := markInstalled(ctx, r.tx, r.ref.ID, r.envID, r.at); err != nil {
			return err
		}
		if r.health != "" {
			if err := q.SetInstallationHealth(ctx, deploysql.SetInstallationHealthParams{ServiceID: r.ref.ID, EnvironmentID: r.envID, Health: r.health, At: &r.at}); err != nil {
				return err
			}
		}
		if u := CleanURL(r.d.URL); u != "" {
			if err := q.SetInstallationURL(ctx, deploysql.SetInstallationURLParams{ServiceID: r.ref.ID, EnvironmentID: r.envID, Url: &u}); err != nil {
				return err
			}
		}
	}
	if err := clearWaiting(ctx, r.tx, r.ref.ID, r.envID, r.extRef, r.version, r.status, r.at); err != nil {
		return err
	}
	if r.changeID != "" && r.prod && r.status == "succeeded" {
		if err := r.s.Eng.Emit(ctx, r.tx, EventChangeInProduction, r.changeID); err != nil {
			return err
		}
	}
	// Anche fuori produzione: può essere cambiata la versione seguita (trackedVersion).
	return r.s.RefreshFindings(ctx, r.tx, r.ref.ID)
}

// recordEffects scrive l'attività sulla richiesta e il registro, solo per un deploy nuovo.
func (r *deployReceipt) recordEffects(ctx context.Context, id string, inserted bool) error {
	if inserted && r.requestID != "" {
		numEnv, err := deploysql.New(r.tx).ChangeNumberAndEnvironment(ctx, deploysql.ChangeNumberAndEnvironmentParams{ChangeID: r.changeID, EnvironmentID: r.envID})
		if err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, r.tx, r.requestID, r.actor.MemberID, "release", "devsecops",
			releaseActivityPayload{Service: r.ref.Name, Version: r.version, Environment: numEnv.Name, Change: numEnv.Number}, nil); err != nil {
			return err
		}
	}
	if inserted {
		return AuditDeployPayload(ctx, r.tx, r.actor, "devsecops.deployment", "deployment", id, DeploymentAudit{Service: r.ref.ID, Environment: r.envID, Status: r.status, Change: IngestOptional(r.changeID)})
	}
	return nil
}

func (r *deployReceipt) receipt(ctx context.Context, id string, inserted bool) *Receipt {
	rc := &Receipt{Kind: "deployment", ID: id, Service: r.ref.Name, ServiceID: r.ref.ID, Application: r.ref.AppID, Production: r.prod, Created: inserted, Changed: true}
	if name, err := deploysql.New(r.tx).EnvironmentName(ctx, r.envID); err == nil {
		rc.Environment = name
	}
	rc.Summary = fmt.Sprintf("%s %s in %s: %s", r.ref.Name, r.version, rc.Environment, r.status)
	return rc
}

// prodVersion è la versione in produzione del servizio all'istante indicato: l'ultimo deploy
// riuscito (o in corso) in un ambiente di produzione.
func prodVersion(ctx context.Context, tx pgx.Tx, serviceID string, at time.Time) (string, error) {
	v, err := deploysql.New(tx).ProductionVersionAt(ctx, deploysql.ProductionVersionAtParams{ServiceID: &serviceID, At: at})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// TrackedVersion è la versione su cui si seguono le vulnerabilità del servizio: quella in
// produzione; se non è in produzione, quella che gira nell'ambiente più vicino; se non risulta
// installato da nessuna parte, l'ultima pubblicata; se non ha mai pubblicato, l'ultima analizzata
// (non di un ramo). Un'applicazione che si distribuisce soltanto ha comunque vulnerabilità da
// correggere, e si chiudono con la versione nuova.
func TrackedVersion(ctx context.Context, tx pgx.Tx, serviceID string, at time.Time) (string, error) {
	v, err := prodVersion(ctx, tx, serviceID, at)
	if err != nil || v != "" {
		return v, err
	}
	// Testuale: la sottoquery dei deploy in corso è un frammento condiviso (envRunningSQL).
	err = tx.QueryRow(ctx, `select version from (
			(select run.version, 0 as pri from (`+EnvRunningSQL("d.service_id = $1")+`) run order by run.ordinal desc, run.started_at desc limit 1)
			union all
			(select r.version, 1 from releases r where r.service_id = $1 and r.released_at <= $2 and r.withdrawn_at is null order by r.released_at desc, r.id desc limit 1)
			union all
			(select vr.version, 2 from vuln_reports vr where vr.service_id = $1 and vr.branch = '' and vr.scanned_at <= $2 order by vr.scanned_at desc limit 1)
		) x order by pri limit 1`, serviceID, at).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// RefreshFindings allinea lo stato dei finding del servizio alla versione seguita (trackedVersion):
// aperti quelli dell'ultimo report (per scanner) di quella versione e di quelle che girano nelle altre
// produzioni, corretti gli altri. Le decisioni di una persona (accettato, falso positivo) non si toccano.
func (s *Service) RefreshFindings(ctx context.Context, tx pgx.Tx, serviceID string) error {
	if err := s.RefreshStatus(ctx, tx, serviceID); err != nil {
		return err
	}
	// Ciclo di vita, scadenze e team (vulnlife.go).
	return s.SyncVulnLifecycle(ctx, tx, serviceID)
}

func (s *Service) RefreshStatus(ctx context.Context, tx pgx.Tx, serviceID string) error {
	v, err := TrackedVersion(ctx, tx, serviceID, s.NowUTC().Add(time.Minute))
	if err != nil || v == "" {
		return err
	}
	// Con più produzioni una segnalazione basta per riaprire, anche se
	// un'altra sede non ha ancora un report. Per chiudere occorre invece
	// una verifica della fonte originaria su ogni versione seguita.
	// Durante un deploy resta valida anche la versione confermata prima
	// dell'avvio, fino a quando il cambio si conclude.
	// Testuale: come in trackedVersion, la sottoquery dei deploy in corso è un frammento condiviso (envRunningSQL).
	_, err = tx.Exec(ctx, `
		with versions as (
			select lower($2::text) as v union select lower(run.version) from (`+EnvRunningSQL("d.service_id = $1")+`) run where run.is_production
			union select lower(run.version) from (`+EnvRunningSQL("d.service_id = $1 and d.status = 'succeeded'")+`) run where run.is_production
		), rep as (
			select distinct on (lower(version), scanner) id,lower(version) as v,scanner
			from vuln_reports where service_id = $1 and lower(version) in (select v from versions)
			order by lower(version), scanner, scanned_at desc,received_at desc,id desc
		), cur as (
			select distinct l.finding_id from vuln_report_findings l join rep on rep.id = l.report_id
		), covered as (
			select scanner from rep group by scanner having count(*)=(select count(*) from versions)
		)
		update findings f set status = case when exists (select 1 from cur where cur.finding_id = f.id) then 'open' else 'fixed' end
		where f.service_id = $1 and f.category = 'vulnerability' and f.status in ('open', 'fixed')
		  and (f.status = 'fixed' or f.source in (select scanner from covered))
		  and (f.status = 'open') is distinct from exists (select 1 from cur where cur.finding_id = f.id)`, serviceID, v)
	return err
}
