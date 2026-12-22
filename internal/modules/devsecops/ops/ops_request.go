package ops

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/opssql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Richieste

// OpsRequestInput è una richiesta: il tipo di azione e riferimenti a oggetti di Regia. Niente
// testo libero: il servizio (id o nome), la vulnerabilità (id), l'ambiente (id o nome).
type OpsRequestInput struct {
	Kind        string `json:"kind"`
	Service     string `json:"service"`
	Finding     string `json:"finding"`
	Environment string `json:"environment"`
	// Update è l'id di un aggiornamento (dependency_updates) in attesa di approvazione: solo per
	// il tipo renovate. Senza, la richiesta è «cerca aggiornamenti» sul servizio. Per close_update e merge_update è la
	// proposta aperta, che si può indicare anche con il suo ramo.
	Update string `json:"update"`
	// Branch è un ramo che Regia conosce: per rerun, close_update, merge_update e, facoltativo, rescan.
	Branch string `json:"branch"`
}

// OpsScope dice da dove arriva la richiesta: dal portale del fornitore, con il suo perimetro.
type OpsScope struct {
	Supplier bool
	Apps     []string
}

// OpsTarget è la richiesta risolta sugli oggetti di Regia.
type OpsTarget struct {
	Kind                         string
	svc                          opsService
	findingID, cve, pkg          string
	envID, envName               string
	production                   bool
	params                       map[string]string
	paramsKey                    string
	via                          string
	actionID                     string
	settings                     OpsSettings
	tenantID                     string
	requestID, Code, expectedRef string
	number                       int
	action                       *opsAction
	token                        string
	// renovate: il compito (check o approve) e, per approve, l'aggiornamento e il suo ramo
	// (letto dal database, mai dalla richiesta).
	Task, updateID, UpdateBranch string
	// branch, commit e pull: il ramo letto dal database, per le azioni che ne hanno uno; version: ciò che gira.
	branch, commit, version string
	pull                    int
}

// mayRun dice se l'attore può avviare azioni sull'applicazione: la sicurezza ovunque, il team
// (chi può lavorare le vulnerabilità e fa parte del team owner, o lo guida) sulle sue, il
// fornitore sul suo perimetro.
func mayRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, scope OpsScope, appID *string) (string, bool, error) {
	if scope.Supplier {
		return "supplier", appID != nil && slices.Contains(scope.Apps, *appID), nil
	}
	if vulns.CanSecure(actor) {
		return "security", true, nil
	}
	if !vulns.CanAct(actor) || appID == nil || actor.MemberID == "" {
		return "", false, nil
	}
	ok, err := opssql.New(tx).ApplicationTeamMember(ctx, opssql.ApplicationTeamMemberParams{AppID: *appID, MemberID: actor.MemberID})
	return "team", ok, err
}

// resolve trasforma la richiesta in oggetti di Regia e controlla chi può.
func (o *Ops) resolve(ctx context.Context, tx pgx.Tx, actor engine.Actor, scope OpsScope, in OpsRequestInput) (*OpsTarget, error) {
	t := &OpsTarget{Kind: strings.TrimSpace(in.Kind), params: map[string]string{}}
	if !slices.Contains(OpsKinds, t.Kind) {
		return nil, engine.InvalidValue("kind", "azione non valida (%s)", strings.Join(OpsKinds, ", "))
	}
	svcRef := strings.TrimSpace(in.Service)
	if scope.Supplier && !slices.Contains(opsSupplier, t.Kind) { // le altre le muovono il team e la sicurezza
		return nil, engine.ErrNotFound
	}
	if t.Kind == OpsRenovate {
		var err error
		if svcRef, err = o.resolveRenovate(ctx, tx, t, svcRef, strings.TrimSpace(in.Update)); err != nil {
			return nil, err
		}
	}
	if t.Kind == OpsPrepareFix {
		var err error
		if svcRef, err = resolveFinding(ctx, tx, t, svcRef, strings.TrimSpace(in.Finding)); err != nil {
			return nil, err
		}
	}
	if err := resolveService(ctx, tx, actor, scope, t, svcRef); err != nil {
		return nil, err
	}
	t.params["service"] = t.svc.ID
	if err := o.resolveBranch(ctx, tx, t, strings.TrimSpace(in.Branch), strings.TrimSpace(in.Update)); err != nil {
		return nil, err
	}
	if env := strings.TrimSpace(in.Environment); env != "" {
		if err := resolveEnvironment(ctx, tx, t, env); err != nil {
			return nil, err
		}
	}
	if t.Kind == OpsRemoveEnv {
		if t.envID == "" {
			return nil, engine.Required("environment", "indica l'ambiente da spegnere")
		}
		var err error
		t.version, err = opssql.New(tx).TemporaryEnvironmentVersion(ctx, opssql.TemporaryEnvironmentVersionParams{EnvironmentID: t.envID, ServiceID: t.svc.ID})
		if err != nil {
			return nil, err
		}
		if t.version == "" && !t.production { // per la produzione il rifiuto è quello di tutte le azioni, e resta scritto
			return nil, engine.InvalidCode("validation.devsecops.ops_not_temporary", "environment", "si spengono da qui solo gli ambienti temporanei del servizio")
		}
	}
	t.paramsKey = opsParamsKey(t)
	return t, nil
}

// resolveFinding legge la vulnerabilità da correggere e restituisce il servizio a cui appartiene.
func resolveFinding(ctx context.Context, tx pgx.Tx, t *OpsTarget, svcRef, fid string) (string, error) {
	if fid == "" {
		return "", engine.Required("finding", "indica la vulnerabilità da correggere")
	}
	f, err := opssql.New(tx).FindingForFix(ctx, fid)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	svcID, stage := f.ServiceID, f.Stage
	t.findingID, t.cve, t.pkg = f.ID, sqlval.Deref(f.Cve), f.Package
	if svcID == "" {
		// Un rilievo inserito a mano non ha un repository su cui aprire la correzione.
		return "", engine.InvalidCode("validation.devsecops.manual_no_fix", "finding", "un rilievo inserito a mano non ha un servizio: la correzione non si prepara da qui")
	}
	if svcRef != "" && svcRef != svcID {
		return "", engine.InvalidValue("service", "la vulnerabilità è di un altro servizio")
	}
	svcRef = svcID
	if !slices.Contains([]string{"open", "taken", "in_progress"}, stage) {
		return "", engine.InvalidCode("validation.devsecops.ops_finding_closed", "finding", "la vulnerabilità non è da correggere")
	}
	t.params["finding"], t.params["cve"], t.params["package"] = t.findingID, t.cve, t.pkg
	return svcRef, nil
}

// resolveService carica il servizio e controlla che chi chiede possa muoverlo.
func resolveService(ctx context.Context, tx pgx.Tx, actor engine.Actor, scope OpsScope, t *OpsTarget, svcRef string) error {
	if svcRef == "" {
		return engine.Required("service", "indica il servizio")
	}
	svc, err := opssql.New(tx).ServiceForOps(ctx, svcRef)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	t.svc = opsService{ID: svc.ID, Name: svc.Name, Repository: svc.Repository, Provider: svc.Provider, AppID: svc.ApplicationElementID}
	if err := core.ServiceReadable(ctx, tx, svc.ID); err != nil {
		return err
	}
	if svc.Archived {
		return engine.InvalidCode("validation.devsecops.service_archived", "service", "il servizio %s è archiviato: ripristinalo in configurazione per avviare azioni", t.svc.Name)
	}
	via, ok, err := mayRun(ctx, tx, actor, scope, t.svc.AppID)
	if err == nil && slices.Contains(opsGuarded, t.Kind) {
		via, ok, err = mayMerge(ctx, tx, actor, t.svc.AppID)
	}
	if err != nil {
		return err
	}
	if !ok {
		if scope.Supplier {
			return engine.ErrNotFound
		}
		return engine.ErrForbidden
	}
	t.via = via
	return nil
}

func resolveEnvironment(ctx context.Context, tx pgx.Tx, t *OpsTarget, env string) error {
	e, err := opssql.New(tx).EnvironmentForOps(ctx, env)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.NotFound("environment", "", "ambiente sconosciuto")
	}
	if err != nil {
		return err
	}
	t.envID, t.envName = e.ID, e.Name
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return err
	}
	t.production = e.IsProduction || st.IsProduction(t.envName)
	t.params["environment"] = t.envID
	return nil
}

func opsParamsKey(t *OpsTarget) string {
	keys := make([]string, 0, len(t.params))
	for k := range t.params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	for _, k := range keys {
		// «Prepara la correzione» vale per la CVE e il pacchetto di un servizio, non per la singola riga:
		// la stessa correzione chiesta da un'altra riga (altro strato, altra versione) non ne avvia una seconda.
		if t.Kind == OpsPrepareFix && k == "finding" {
			continue
		}
		sb.WriteString(k + "=" + t.params[k] + ";")
	}
	return sb.String()
}

// mayMerge è il permesso a parte: il responsabile del team che ha l'applicazione, chi gestisce i rilasci,
// l'amministratore.
func mayMerge(ctx context.Context, tx pgx.Tx, actor engine.Actor, appID *string) (string, bool, error) {
	if actor.Has(rbac.TenantAdmin) || actor.Has(rbac.ReleaseManage) {
		return "release", true, nil
	}
	if appID == nil || actor.MemberID == "" {
		return "", false, nil
	}
	ok, err := opssql.New(tx).ApplicationTeamLead(ctx, opssql.ApplicationTeamLeadParams{AppID: *appID, MemberID: actor.MemberID})
	return "team", ok, err
}

// resolveBranch legge dal database il ramo delle azioni che ne hanno uno: alla pipeline arriva quello, mai il
// testo della richiesta.
func (o *Ops) resolveBranch(ctx context.Context, tx pgx.Tx, t *OpsTarget, branch, update string) error {
	q := opssql.New(tx)
	switch t.Kind {
	case OpsRescan:
		if branch == "" {
			return nil
		}
	case OpsRebuild:
		var err error
		t.version, err = q.RunningVersionForRebuild(ctx, t.svc.ID)
		return err
	case OpsRerun, OpsCloseUpdate, OpsMergeUpdate:
		var err error
		if branch, err = updateBranch(ctx, q, t, branch, update); err != nil {
			return err
		}
	default:
		return nil
	}
	br, err := q.BranchForOps(ctx, opssql.BranchForOpsParams{ServiceID: t.svc.ID, Ref: vulns.CleanRef(branch)})
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.NotFound("branch", "", "ramo sconosciuto")
	}
	if err != nil {
		return err
	}
	t.branch, t.commit, t.pull = br.Ref, br.Commit, int(br.Pull)
	state, kind := br.State, br.Kind
	if !RenovateBranchRe.MatchString(t.branch) || strings.Contains(t.branch, "..") {
		return engine.InvalidCode("validation.devsecops.ops_update_branch", "branch", "il nome del ramo non è valido")
	}
	t.params["branch"] = t.branch
	if state != "open" && state != "draft" {
		return engine.InvalidCode("validation.devsecops.ops_update_closed", "branch", "il ramo è già unito o chiuso")
	}
	return checkMergeable(ctx, q, t, state, kind)
}

// updateBranch ricava il ramo dall'aggiornamento di dipendenze indicato; senza aggiornamento serve il ramo.
func updateBranch(ctx context.Context, q *opssql.Queries, t *OpsTarget, branch, update string) (string, error) {
	if update != "" {
		u, err := q.OpenDependencyUpdate(ctx, opssql.OpenDependencyUpdateParams{UpdateID: update, ServiceID: t.svc.ID})
		t.updateID, branch = u.ID, u.Ref
		if errors.Is(err, pgx.ErrNoRows) {
			return branch, engine.InvalidCode("validation.devsecops.ops_update_closed", "update", "l'aggiornamento è chiuso")
		}
		if err != nil {
			return branch, err
		}
	}
	if branch == "" {
		return branch, engine.Required("branch", "indica il ramo")
	}
	return branch, nil
}

// checkMergeable controlla che chiudere o unire la proposta sia possibile.
func checkMergeable(ctx context.Context, q *opssql.Queries, t *OpsTarget, state, kind string) error {
	if t.Kind != OpsCloseUpdate && t.Kind != OpsMergeUpdate {
		return nil
	}
	if kind != "pull_request" {
		return engine.InvalidCode("validation.devsecops.ops_no_pull", "branch", "su questo ramo non c'è una pull request aperta")
	}
	if t.Kind == OpsCloseUpdate {
		return nil
	}
	// Si unisce solo ciò che ha i controlli riusciti sull'ultimo commit che Regia conosce.
	t.params["commit"] = t.commit
	passed, err := q.CommitChecksPassed(ctx, opssql.CommitChecksPassedParams{ServiceID: t.svc.ID, Commit: t.commit})
	if err != nil {
		return err
	}
	if !passed || state == "draft" {
		return engine.InvalidCode("validation.devsecops.ops_checks_not_passed", "branch", "si unisce solo una proposta pronta, con i controlli riusciti sull'ultimo commit")
	}
	return nil
}

// Ready dice quali azioni chi guarda può chiedere adesso, servizio per servizio: i pannelli mostrano il pulsante
// solo dove funziona, e altrove il collegamento alla piattaforma.
func (o *Ops) Ready(ctx context.Context, tx pgx.Tx, actor engine.Actor) (map[string][]string, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	rows, err := opssql.New(tx).OpsReady(ctx, opssql.OpsReadyParams{MemberID: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)), FileMissing: opsFileMissing})
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, r := range rows {
		ok := vulns.CanSecure(actor) || vulns.CanAct(actor) && (r.Lead || r.Member)
		if slices.Contains(opsGuarded, r.Kind) {
			ok = r.Lead || actor.Has(rbac.TenantAdmin) || actor.Has(rbac.ReleaseManage)
		}
		if ok && o.engines[r.Engine] != nil {
			out[r.ID] = append(out[r.ID], r.Kind)
		}
	}
	return out, nil
}

// RenovateBranchRe è il ramo di Renovate come arriva al workflow: prudente, senza spazi né
// caratteri della shell.
var RenovateBranchRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)

// resolveRenovate risolve il tipo renovate: senza aggiornamento è «cerca aggiornamenti» sul servizio
// (che è obbligatorio); con l'aggiornamento è «chiedi la proposta»: deve essere aperto e in attesa
// di approvazione, il servizio si ricava da lì e il ramo viene dal database. Restituisce il servizio.
//
// La regola «mai produzione» riguarda l'ambiente della richiesta, che qui non c'è: un repository
// infrastrutturale è per natura di produzione, ma chiedere a Renovate di proporre non tocca la
// produzione (apre al più una pull request, che passa dalle revisioni e dal cancello di rilascio).
func (o *Ops) resolveRenovate(ctx context.Context, tx pgx.Tx, t *OpsTarget, svcRef, updateRef string) (string, error) {
	if updateRef == "" {
		if svcRef == "" {
			return "", engine.Required("service", "indica il servizio")
		}
		t.Task = RenovateCheck
		t.params["task"] = RenovateCheck
		return svcRef, nil
	}
	q := opssql.New(tx)
	u, err := q.DependencyUpdateForOps(ctx, updateRef)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.NotFound("update", "", "aggiornamento sconosciuto")
	}
	if err != nil {
		return "", err
	}
	t.updateID, t.UpdateBranch = u.ID, u.Ref
	svcID, state, closed := u.ServiceID, u.State, u.Closed
	if svcRef != "" && svcRef != svcID {
		same, err := q.ServiceNameMatches(ctx, opssql.ServiceNameMatchesParams{ServiceID: svcID, Name: svcRef})
		if err != nil {
			return "", err
		}
		if !same {
			return "", engine.InvalidValue("service", "l'aggiornamento è di un altro servizio")
		}
	}
	switch {
	case closed:
		return "", engine.InvalidCode("validation.devsecops.ops_update_closed", "update", "l'aggiornamento è chiuso")
	case state != "pending_approval":
		return "", engine.InvalidCode("validation.devsecops.ops_update_not_pending", "update", "l'aggiornamento non è in attesa di approvazione")
	case !RenovateBranchRe.MatchString(t.UpdateBranch) || strings.Contains(t.UpdateBranch, ".."):
		return "", engine.InvalidCode("validation.devsecops.ops_update_branch", "update", "il ramo dell'aggiornamento non è valido")
	}
	t.Task = RenovateApprove
	t.params["task"], t.params["update"] = RenovateApprove, t.updateID
	return svcID, nil
}

// RequestOperation registra e avvia una richiesta. Restituisce la richiesta (nuova o quella
// uguale già in corso: Deduplicated) oppure l'errore: le richieste respinte (produzione,
// limite, file cambiato) restano salvate e l'errore lo dice.
func (o *Ops) RequestOperation(ctx context.Context, run TxRunner, tenantID string, actor engine.Actor, scope OpsScope, in OpsRequestInput) (*OpItem, error) {
	st := &opsRequestState{}
	// 1. Registrazione: controlli, idempotenza, limiti.
	err := run(ctx, false, func(tx pgx.Tx) error {
		return o.registerRequest(ctx, tx, actor, scope, in, tenantID, st)
	})
	if err != nil {
		return nil, err
	}
	if st.existing != nil {
		return st.existing, nil
	}
	t, rejected := st.t, st.rejected
	if rejected != nil {
		return nil, withOperation(rejected, t.Code)
	}
	// 2. Lo SHA del file e l'avvio, fuori dalla transazione.
	outcome, rejected := o.dispatchRequest(ctx, tenantID, t)
	// 3. L'esito.
	out, err := o.finishRequest(ctx, run, actor, t, outcome)
	if err != nil {
		return nil, err
	}
	if rejected != nil {
		return nil, withOperation(rejected, t.Code)
	}
	return out, nil
}

// opsRequestState porta fuori dalla transazione di registrazione ciò che serve ai passi successivi.
type opsRequestState struct {
	t        *OpsTarget
	existing *OpItem
	rejected error
}

// opsOutcome è l'esito dell'avvio, da scrivere sulla richiesta.
type opsOutcome struct {
	status, reason, detail, sha string
	run                         OpsRun
}

func (o *Ops) registerRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, scope OpsScope, in OpsRequestInput, tenantID string, st *opsRequestState) error {
	var err error
	if st.t, err = o.resolve(ctx, tx, actor, scope, in); err != nil {
		return err
	}
	t := st.t
	t.tenantID = tenantID
	if err := o.loadRequestAction(ctx, tx, t); err != nil {
		return err
	}
	if err := core.Lock(ctx, tx, "dso/ops/"+t.svc.ID); err != nil {
		return err
	}
	if t.settings, err = loadOpsSettings(ctx, tx); err != nil {
		return err
	}
	now := o.s.NowUTC()
	if t.production {
		st.rejected = engine.InvalidCode("validation.devsecops.ops_production", "environment", "la produzione passa solo dal cancello di rilascio")
		return o.insertRequest(ctx, tx, actor, t, "rejected", "production", "La produzione passa solo dal cancello di rilascio.", now)
	}
	// Idempotenza: la stessa richiesta in corso, o riuscita da poco, si restituisce.
	q := opssql.New(tx)
	exID, err := q.OpsRequestDuplicate(ctx, opssql.OpsRequestDuplicateParams{ServiceID: t.svc.ID, Kind: t.Kind, ParamsKey: t.paramsKey, Now: now,
		StaleHours: opsStaleHours, WindowMinutes: int32(t.settings.WindowMinutes)})
	if err == nil {
		st.existing, err = o.item(ctx, tx, exID)
		if st.existing != nil {
			st.existing.Deduplicated = true
		}
		return err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if stop, err := o.rejectOverRate(ctx, tx, actor, q, t, now, st); stop || err != nil {
		return err
	}
	if t.token, err = o.token(t.action); err != nil {
		return err
	}
	return o.insertRequest(ctx, tx, actor, t, "checking", "", "", now)
}

// loadRequestAction trova l'azione del catalogo per la richiesta e controlla che si possa avviare.
func (o *Ops) loadRequestAction(ctx context.Context, tx pgx.Tx, t *OpsTarget) error {
	var err error
	if t.actionID, err = actionFor(ctx, tx, t.Kind, t.svc.Provider); err != nil {
		return err
	}
	if t.actionID == "" || t.svc.Repository == "" {
		return engine.InvalidCode("validation.devsecops.ops_no_action", "kind", "nessuna azione consentita di questo tipo per il servizio")
	}
	if t.action, err = o.loadAction(ctx, tx, t.actionID); err != nil {
		return err
	}
	if !t.action.canTrigger() {
		return engine.InvalidCode("validation.devsecops.ops_read_only", "kind", "Regia qui può solo leggere: manca la credenziale per avviare")
	}
	if len(t.action.Approved) == 0 {
		return engine.InvalidCode("validation.devsecops.ops_not_approved", "kind", "la sicurezza non ha ancora approvato il file di questa azione")
	}
	return nil
}

// rejectOverRate applica i limiti di frequenza: contano le richieste avviate o in corso dell'ultima ora.
// Se uno è superato salva la richiesta come respinta e restituisce true.
func (o *Ops) rejectOverRate(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *opssql.Queries, t *OpsTarget, now time.Time, st *opsRequestState) (bool, error) {
	if err := core.Lock(ctx, tx, "dso/ops-rate"); err != nil {
		return false, err
	}
	rates, err := q.OpsRequestRates(ctx, opssql.OpsRequestRatesParams{ServiceID: t.svc.ID, Now: now})
	if err != nil {
		return false, err
	}
	perSvc, perTenant := int(rates.PerService), int(rates.PerTenant)
	switch {
	case perSvc >= t.settings.PerServiceHour:
		st.rejected = engine.InvalidParams("validation.devsecops.ops_rate_service", "service", map[string]any{"max": t.settings.PerServiceHour},
			"al massimo %d richieste all'ora per questo servizio: riprova più tardi", t.settings.PerServiceHour)
		return true, o.insertRequest(ctx, tx, actor, t, "rejected", "rate_service", fmt.Sprintf("Limite di %d richieste all'ora per il servizio.", t.settings.PerServiceHour), now)
	case perTenant >= t.settings.PerTenantHour:
		st.rejected = engine.InvalidParams("validation.devsecops.ops_rate_tenant", "service", map[string]any{"max": t.settings.PerTenantHour},
			"al massimo %d richieste all'ora per l'organizzazione: riprova più tardi", t.settings.PerTenantHour)
		return true, o.insertRequest(ctx, tx, actor, t, "rejected", "rate_tenant", fmt.Sprintf("Limite di %d richieste all'ora per l'organizzazione.", t.settings.PerTenantHour), now)
	}
	return false, nil
}

// dispatchRequest legge lo SHA del file e avvia il workflow; restituisce l'esito e, se il file è cambiato,
// l'errore da dare a chi ha chiesto.
func (o *Ops) dispatchRequest(ctx context.Context, tenantID string, t *OpsTarget) (opsOutcome, error) {
	var rejected error
	eng := o.engines[t.action.Engine]
	c := o.call(tenantID, t.action, t.svc.Repository)
	out := opsOutcome{status: "running"}
	if eng == nil {
		out.status, out.reason, out.detail = "failed", "engine_error", "Motore non disponibile."
	} else if s, err := eng.FileSHA(ctx, c); err != nil {
		out.status, out.reason, out.detail = "failed", "engine_error", "Lettura del file non riuscita: "+core.Clip(err.Error(), 1500)
	} else {
		out.sha = strings.ToLower(s)
		if !slices.Contains(t.action.Approved, out.sha) {
			out.status, out.reason, out.detail = "blocked", "sha_changed", "Il file del workflow è cambiato: la sicurezza deve riapprovarlo."
			rejected = engine.InvalidParams("validation.devsecops.ops_sha_changed", "kind", nil, "il file del workflow è cambiato: la sicurezza deve riapprovarlo")
		} else {
			c.Token = t.token
			c.Inputs = OpsInputs(t)
			if out.run, err = eng.Dispatch(ctx, c); err != nil {
				out.status, out.reason, out.detail = "failed", "engine_error", "Avvio non riuscito: "+core.Clip(err.Error(), 1500)
			}
		}
	}
	return out, rejected
}

// finishRequest scrive sulla richiesta l'esito dell'avvio e lo porta nel registro.
func (o *Ops) finishRequest(ctx context.Context, run TxRunner, actor engine.Actor, t *OpsTarget, r opsOutcome) (*OpItem, error) {
	status, reason, detail, sha, runRes := r.status, r.reason, r.detail, r.sha, r.run
	var out *OpItem
	err := run(ctx, false, func(tx pgx.Tx) error {
		now := o.s.NowUTC()
		var fin *time.Time
		if status != "running" {
			fin = &now
		}
		if err := opssql.New(tx).FinishOpsRequest(ctx, opssql.FinishOpsRequestParams{ID: t.requestID, Status: status, Reason: reason, Detail: detail, Sha: sha,
			RunID: core.Clip(runRes.ID, 200), RunUrl: sqlval.OptionalString(strings.TrimSpace(vulns.CleanURL(runRes.URL))), At: now, FinishedAt: fin}); err != nil {
			return err
		}
		if sha != "" {
			if err := upsertFileState(ctx, tx, t.action.ID, t.svc.ID, sha, "", now); err != nil {
				return err
			}
		}
		if err := plan.PlanOpsAudit(ctx, tx, actor, "devsecops.ops_request", "ops_request", t.requestID, OpsRequestPayload{Number: t.number, Kind: t.Kind,
			Action: t.action.Name, Service: t.svc.Name, Params: t.params, Status: status, Reason: reason, SHA: &sha, Via: t.via}); err != nil {
			return err
		}
		var err error
		out, err = o.item(ctx, tx, t.requestID)
		return err
	})
	return out, err
}
