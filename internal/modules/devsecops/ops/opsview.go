package ops

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/opssql"
	"regia/internal/modules/devsecops/vulns"
)

// Operazioni: cronologia delle richieste, catalogo per la configurazione e
// disponibilità dei pulsanti («Rilancia l'analisi», «Prepara la correzione»).

// OpItem è una richiesta nella cronologia.
type OpItem struct {
	ID          string     `json:"id"`
	Number      int        `json:"number"`
	Code        string     `json:"code"` // OP-n
	Kind        string     `json:"kind"`
	ActionID    *string    `json:"action_id"`
	Action      *string    `json:"action"`
	ServiceID   string     `json:"service_id"`
	Service     string     `json:"service"`
	AppID       *string    `json:"application_id"`
	AppKey      *string    `json:"application_key"`
	App         *string    `json:"application"`
	FindingID   *string    `json:"finding_id"`
	CVE         string     `json:"cve"`
	Package     string     `json:"package"`
	Environment string     `json:"environment"`
	Status      string     `json:"status"` // checking, running, succeeded, failed, blocked, rejected
	Reason      string     `json:"reason"`
	Detail      string     `json:"detail"`
	Engine      string     `json:"engine"`
	SHA         string     `json:"sha"`
	RunID       string     `json:"run_id"`
	RunURL      *string    `json:"run_url"`
	ExpectedRef string     `json:"expected_ref"`
	FixID       *string    `json:"fix_id"`
	FixCode     *string    `json:"fix_code"`
	RequestedBy *string    `json:"requested_by"`
	Via         string     `json:"via"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	FinishedAt  *time.Time `json:"finished_at"`
	// Stale: avviata da più di opsStaleHours ore senza notizie dal CI.
	Stale bool `json:"stale"`
	// Deduplicated: la stessa richiesta era già in corso (o appena riuscita): è questa.
	Deduplicated bool `json:"deduplicated,omitempty"`
}

// OpCols sono le colonne della richiesta operativa nell'ordine letto da ScanOp: va usata
// insieme a OpFrom, che definisce gli alias r, sv, oa, ae, fa e m.
const OpCols = `r.id::text, r.number, r.kind, r.action_id::text, oa.name, r.service_id::text, sv.name, r.application_element_id::text, ae.ref, ae.title,
	r.finding_id::text, r.cve, r.package, r.environment, r.status, r.reason, r.detail, r.engine, r.sha, r.run_id, r.run_url, r.expected_ref,
	r.fix_attempt_id::text, case when fa.id is null then null else 'FX-' || fa.number end, m.display_name, r.via, r.created_at, r.updated_at, r.finished_at`

// OpFrom è la clausola from con i collegamenti che servono alle colonne di OpCols; chi la
// usa aggiunge il proprio where.
const OpFrom = `
	from ops_requests r
	join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
	left join ops_actions oa on oa.tenant_id = r.tenant_id and oa.id = r.action_id
	left join elements ae on ae.tenant_id = r.tenant_id and ae.id = r.application_element_id
	left join fix_attempts fa on fa.tenant_id = r.tenant_id and fa.id = r.fix_attempt_id
	left join members m on m.tenant_id = r.tenant_id and m.id = r.requested_by`

// ScanOp legge una riga selezionata con OpCols in una richiesta della cronologia e ne
// calcola il codice (OP-n) e se è ferma da troppo (Stale), rispetto a now.
func ScanOp(row pgx.Row, now time.Time) (OpItem, error) {
	var x OpItem
	err := row.Scan(&x.ID, &x.Number, &x.Kind, &x.ActionID, &x.Action, &x.ServiceID, &x.Service, &x.AppID, &x.AppKey, &x.App,
		&x.FindingID, &x.CVE, &x.Package, &x.Environment, &x.Status, &x.Reason, &x.Detail, &x.Engine, &x.SHA, &x.RunID, &x.RunURL, &x.ExpectedRef,
		&x.FixID, &x.FixCode, &x.RequestedBy, &x.Via, &x.CreatedAt, &x.UpdatedAt, &x.FinishedAt)
	x.Code = fmt.Sprintf("OP-%d", x.Number)
	x.Stale = (x.Status == "running" || x.Status == "checking") && now.Sub(x.UpdatedAt) > opsStaleHours*time.Hour
	return x, err
}

// opItemOf converte la riga letta in richiesta della cronologia. Una richiesta è «ferma» (Stale) se è in corso
// da più di opsStaleHours ore senza notizie dal CI.
func opItemOf(r opssql.OpsRequestByRefRow, now time.Time) OpItem {
	x := OpItem{ID: r.ID, Number: int(r.Number), Code: fmt.Sprintf("OP-%d", r.Number), Kind: r.Kind, ActionID: r.ActionID, Action: r.Action,
		ServiceID: r.ServiceID, Service: r.Service, AppID: r.ApplicationElementID, AppKey: r.ApplicationKey, App: r.Application, FindingID: r.FindingID,
		CVE: r.Cve, Package: r.Package, Environment: r.Environment, Status: r.Status, Reason: r.Reason, Detail: r.Detail, Engine: r.Engine, SHA: r.Sha,
		RunID: r.RunID, RunURL: r.RunUrl, ExpectedRef: r.ExpectedRef, FixID: r.FixAttemptID, FixCode: r.FixCode, RequestedBy: r.RequestedBy, Via: r.Via,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, FinishedAt: r.FinishedAt}
	x.Stale = (x.Status == "running" || x.Status == "checking") && now.Sub(x.UpdatedAt) > opsStaleHours*time.Hour
	return x
}

func (o *Ops) item(ctx context.Context, tx pgx.Tx, id string) (*OpItem, error) {
	r, err := opssql.New(tx).OpsRequestByRef(ctx, strings.TrimSpace(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	x := opItemOf(r, o.s.NowUTC())
	return &x, nil
}

// OpsFilter filtra la cronologia. Status: "" (tutte), active (in corso), succeeded, failed,
// stopped (respinte o bloccate). Scoped limita alle applicazioni Apps (portale del fornitore).
type OpsFilter struct {
	Status      string
	Kind        string
	Service     string
	Application string
	Finding     string
	Q           string
	Limit       int
	Offset      int
	Scoped      bool
	Apps        []string
}

// OpsList è una pagina della cronologia con i conteggi per stato (con gli altri filtri).
type OpsList struct {
	Items  []OpItem       `json:"items"`
	Total  int            `json:"total"`
	Counts map[string]int `json:"counts"`
}

// opsStatusGroups sono i raggruppamenti per stato che il filtro conosce; il loro significato sta nelle query.
var opsStatusGroups = []string{"active", "succeeded", "failed", "stopped"}

// List elenca le richieste, le più recenti prima.
func (o *Ops) List(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl OpsFilter) (*OpsList, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	var apps []string
	if fl.Scoped {
		apps = fl.Apps
	}
	kind := ""
	if slices.Contains(OpsKinds, fl.Kind) {
		kind = fl.Kind
	}
	limit := fl.Limit
	if limit < 1 || limit > 200 {
		limit = 50
	}
	group := ""
	if slices.Contains(opsStatusGroups, fl.Status) {
		group = fl.Status
	}
	search := strings.TrimSpace(fl.Q)
	page := opssql.OpsRequestPageParams{Scoped: fl.Scoped, Apps: apps, Kind: kind, Service: fl.Service, Application: fl.Application, Finding: fl.Finding,
		Search: search, SearchLike: "%" + strings.ToLower(search) + "%", StatusGroup: group, RowLimit: int64(limit), RowOffset: int64(max(fl.Offset, 0))}
	q := opssql.New(tx)
	counts, err := q.OpsRequestCounts(ctx, opssql.OpsRequestCountsParams{Scoped: page.Scoped, Apps: page.Apps, Kind: page.Kind, Service: page.Service,
		Application: page.Application, Finding: page.Finding, Search: page.Search, SearchLike: page.SearchLike})
	if err != nil {
		return nil, err
	}
	total, err := q.OpsRequestTotal(ctx, opssql.OpsRequestTotalParams{Scoped: page.Scoped, Apps: page.Apps, Kind: page.Kind, Service: page.Service,
		Application: page.Application, Finding: page.Finding, Search: page.Search, SearchLike: page.SearchLike, StatusGroup: page.StatusGroup})
	if err != nil {
		return nil, err
	}
	rows, err := q.OpsRequestPage(ctx, page)
	if err != nil {
		return nil, err
	}
	now := o.s.NowUTC()
	out := &OpsList{Items: make([]OpItem, 0, len(rows)), Total: int(total), Counts: map[string]int{"all": int(counts.Total), "active": int(counts.Active),
		"succeeded": int(counts.Succeeded), "failed": int(counts.Failed), "stopped": int(counts.Stopped)}}
	for _, r := range rows {
		out.Items = append(out.Items, opItemOf(opssql.OpsRequestByRefRow(r), now))
	}
	return out, nil
}

// Get legge una richiesta (id o OP-n). Scope limita al perimetro del fornitore.
func (o *Ops) Get(ctx context.Context, tx pgx.Tx, actor engine.Actor, scope OpsScope, id string) (*OpItem, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	x, err := o.item(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if x.AppID != nil {
		if err := core.AppReadable(ctx, tx, *x.AppID); err != nil {
			return nil, err
		}
	}
	if scope.Supplier && (x.AppID == nil || !slices.Contains(scope.Apps, *x.AppID)) {
		return nil, engine.ErrNotFound
	}
	return x, nil
}

// ---------------------------------------------------------------------------
// Disponibilità dei pulsanti

// OpsAvailability dice se il pulsante di un'azione c'è e se si può premere.
// State: ready (si può), none (nessuna azione per questo servizio: niente pulsante), read_only
// (manca la credenziale per avviare), unapproved (la sicurezza non ha approvato il file),
// blocked (il file è cambiato), forbidden (non è un'applicazione del tuo team), closed (la
// vulnerabilità non è da correggere).
type OpsAvailability struct {
	Kind     string  `json:"kind"`
	State    string  `json:"state"`
	ActionID *string `json:"action_id"`
	Action   string  `json:"action"`
	Engine   string  `json:"engine"`
	Service  string  `json:"service"`
	// Running: la stessa richiesta già in corso (premere restituisce questa).
	Running *OpItem `json:"running"`
	// Last: l'ultima richiesta di questo tipo con gli stessi parametri.
	Last *OpItem `json:"last"`
}

// Availability calcola lo stato del pulsante per un servizio o una vulnerabilità.
func (o *Ops) Availability(ctx context.Context, tx pgx.Tx, actor engine.Actor, scope OpsScope, in OpsRequestInput) (*OpsAvailability, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	av := &OpsAvailability{Kind: in.Kind, State: "none"}
	t, err := o.resolve(ctx, tx, actor, scope, in)
	if err != nil {
		if state, ok := unavailableState(err); ok {
			av.State = state
			return av, nil
		}
		return nil, err
	}
	av.Service = t.svc.Name
	actionID, err := actionFor(ctx, tx, t.Kind, t.svc.Provider)
	if err != nil || actionID == "" || t.svc.Repository == "" {
		return av, err
	}
	a, err := o.loadAction(ctx, tx, actionID)
	if err != nil {
		return nil, err
	}
	av.ActionID, av.Action, av.Engine = &a.ID, a.Name, a.Engine
	if av.State, err = buttonState(ctx, tx, a, t); err != nil {
		return nil, err
	}
	if err := o.attachLastRequest(ctx, tx, av, t); err != nil {
		return nil, err
	}
	return av, nil
}

// unavailableState traduce gli errori di risoluzione che non sono guasti ma dicono perché il pulsante non c'è.
func unavailableState(err error) (string, bool) {
	var ve *engine.ValidationError
	switch {
	case errors.Is(err, engine.ErrForbidden):
		return "forbidden", true
	case errors.As(err, &ve) && (ve.Code == "validation.devsecops.ops_finding_closed" || ve.Code == "validation.devsecops.ops_update_closed" || ve.Code == "validation.devsecops.ops_update_not_pending" ||
		ve.Code == "validation.devsecops.ops_checks_not_passed" || ve.Code == "validation.devsecops.ops_no_pull" || ve.Code == "validation.devsecops.ops_not_temporary"):
		return "closed", true
	}
	return "", false
}

// buttonState dice se l'azione si può avviare sul servizio: credenziale, approvazione e file cambiato.
func buttonState(ctx context.Context, tx pgx.Tx, a *opsAction, t *OpsTarget) (string, error) {
	q := opssql.New(tx)
	switch {
	case !a.canTrigger():
		return "read_only", nil
	case len(a.Approved) == 0:
		return "unapproved", nil
	}
	state := "ready"
	sha, err := q.OpsFileStateSHA(ctx, opssql.OpsFileStateSHAParams{ActionID: a.ID, ServiceID: t.svc.ID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if sha != "" && !slices.Contains(a.Approved, sha) {
		state = "blocked"
	}
	return state, nil
}

// attachLastRequest aggiunge l'ultima richiesta con gli stessi parametri e, se è ancora in corso, la segna come in corso.
func (o *Ops) attachLastRequest(ctx context.Context, tx pgx.Tx, av *OpsAvailability, t *OpsTarget) error {
	q := opssql.New(tx)
	lastID, err := q.LastOpsRequest(ctx, opssql.LastOpsRequestParams{ServiceID: t.svc.ID, Kind: t.Kind, ParamsKey: t.paramsKey})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if lastID != "" {
		if av.Last, err = o.item(ctx, tx, lastID); err != nil {
			return err
		}
		if (av.Last.Status == "running" || av.Last.Status == "checking") && !av.Last.Stale {
			av.Running = av.Last
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Catalogo per la configurazione

// OpsSHAView è un contenuto approvato.
type OpsSHAView struct {
	SHA  string    `json:"sha"`
	Note string    `json:"note"`
	By   *string   `json:"approved_by"`
	At   time.Time `json:"approved_at"`
}

// OpsFileView è l'ultimo SHA visto del file su un servizio.
type OpsFileView struct {
	ServiceID string `json:"service_id"`
	Service   string `json:"service"`
	SHA       string `json:"sha"`
	Error     string `json:"error"`
	// Missing: il file del workflow non c'è nel repository (o l'integrazione non lo vede): lì
	// l'azione non si può avviare, ma non è un errore di lettura.
	Missing   bool      `json:"missing"`
	CheckedAt time.Time `json:"checked_at"`
	Approved  bool      `json:"approved"`
}

// OpsActionView è un'azione del catalogo, senza la credenziale (solo se è impostata).
type OpsActionView struct {
	ID            string     `json:"id"`
	Kind          string     `json:"kind"`
	Name          string     `json:"name"`
	Engine        string     `json:"engine"`
	IntegrationID *string    `json:"integration_id"`
	Integration   *string    `json:"integration"`
	Workflow      string     `json:"workflow"`
	Ref           string     `json:"ref"`
	Revision      int        `json:"revision"`
	Enabled       bool       `json:"enabled"`
	TriggerSet    bool       `json:"trigger_set"`
	TriggerSetAt  *time.Time `json:"trigger_set_at"`
	// TriggerVia: da dove viene la credenziale di avvio: token (dell'azione), app (la GitHub App
	// «azioni» dell'integrazione), vuoto (nessuna: sola lettura).
	TriggerVia string        `json:"trigger_via"`
	Approved   []OpsSHAView  `json:"approved"`
	Files      []OpsFileView `json:"files"`
	// State: ready, read_only (manca la credenziale), unapproved (nessun contenuto approvato),
	// blocked (su almeno un servizio il file è cambiato), disabled (spenta).
	State     string    `json:"state"`
	Blocked   int       `json:"blocked"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (o *Ops) actionView(ctx context.Context, tx pgx.Tx, id string) (*OpsActionView, error) {
	q := opssql.New(tx)
	h, err := q.OpsActionHeader(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	v := OpsActionView{ID: h.ID, Kind: h.Kind, Name: h.Name, Engine: h.Engine, IntegrationID: h.IntegrationID, Integration: h.Integration, Workflow: h.Workflow,
		Ref: h.Ref, Revision: int(h.Revision), Enabled: h.Enabled, TriggerSet: h.Sealed, TriggerSetAt: h.TriggerSetAt, CreatedAt: h.CreatedAt, UpdatedAt: h.UpdatedAt}
	switch {
	case h.Sealed:
		v.TriggerVia = "token"
	case h.ViaApp:
		v.TriggerVia = "app"
	}
	shas, err := q.OpsActionSHAs(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	v.Approved = make([]OpsSHAView, 0, len(shas))
	for _, r := range shas {
		v.Approved = append(v.Approved, OpsSHAView{SHA: r.Sha, Note: r.Note, By: r.ApprovedBy, At: r.ApprovedAt})
	}
	files, err := q.OpsActionFiles(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	v.Files = make([]OpsFileView, 0, len(files))
	for _, f := range files {
		fv := OpsFileView{ServiceID: f.ServiceID, Service: f.Service, SHA: f.Sha, Error: f.Error, CheckedAt: f.CheckedAt, Approved: f.Approved, Missing: f.Error == opsFileMissing}
		if fv.Missing {
			fv.Error = ""
		}
		v.Files = append(v.Files, fv)
		if fv.SHA != "" && !fv.Approved {
			v.Blocked++
		}
	}
	switch {
	case !v.Enabled:
		v.State = "disabled"
	case v.TriggerVia == "":
		v.State = "read_only"
	case len(v.Approved) == 0:
		v.State = "unapproved"
	case v.Blocked > 0:
		v.State = "blocked"
	default:
		v.State = "ready"
	}
	return &v, nil
}

// OpsIntegration è un'integrazione su cui può girare un'azione.
type OpsIntegration struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// OpsCatalog è il catalogo con i limiti e chi può gestirlo.
type OpsCatalog struct {
	Items        []OpsActionView  `json:"items"`
	Settings     OpsSettings      `json:"settings"`
	CanManage    bool             `json:"can_manage"`
	Engines      []string         `json:"engines"`
	Kinds        []string         `json:"kinds"`
	Integrations []OpsIntegration `json:"integrations"`
}

// Catalog legge il catalogo delle azioni consentite.
func (o *Ops) Catalog(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*OpsCatalog, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	out := &OpsCatalog{Items: []OpsActionView{}, CanManage: vulns.CanSecure(actor), Engines: o.Engines(), Kinds: OpsKinds, Integrations: []OpsIntegration{}}
	var err error
	if out.Settings, err = loadOpsSettings(ctx, tx); err != nil {
		return nil, err
	}
	q := opssql.New(tx)
	ids, err := q.OpsActionIDs(ctx)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		v, err := o.actionView(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, *v)
	}
	if out.CanManage {
		ints, err := q.OpsIntegrations(ctx)
		if err != nil {
			return nil, err
		}
		for _, it := range ints {
			out.Integrations = append(out.Integrations, OpsIntegration(it))
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Registro

// Dati scritti nel registro dalle operazioni: le chiavi sono quelle lette dal registro e dai cataloghi dei testi.

type opsSettingsPayload struct {
	PerServiceHour int `json:"per_service_hour"`
	PerTenantHour  int `json:"per_tenant_hour"`
	WindowMinutes  int `json:"window_minutes"`
}

// OpsActionPayload dice cosa è cambiato in un'azione del catalogo, mai la credenziale: trigger_token vale «set» o «removed».
type OpsActionPayload struct {
	Kind         string `json:"kind"`
	Name         string `json:"name"`
	Engine       string `json:"engine"`
	Workflow     string `json:"workflow"`
	Ref          string `json:"ref"`
	Created      bool   `json:"created"`
	Revision     *int   `json:"revision,omitempty"`
	Enabled      *bool  `json:"enabled,omitempty"`
	TriggerToken string `json:"trigger_token,omitempty"`
}

type opsApprovePayload struct {
	SHA  string `json:"sha"`
	Note string `json:"note"`
}

type opsRevokePayload struct {
	SHA string `json:"sha"`
}

type opsCheckPayload struct {
	Services int `json:"services"`
}

// OpsRequestPayload è la richiesta nel registro. Params: i parametri chiusi della richiesta, per chiavi che dipendono dal
// tipo di azione, perciò restano una mappa. SHA c'è solo a richiesta avviata (anche vuoto), non nelle respinte.
type OpsRequestPayload struct {
	Number  int               `json:"number"`
	Kind    string            `json:"kind"`
	Action  string            `json:"action"`
	Service string            `json:"service"`
	Params  map[string]string `json:"params"`
	Status  string            `json:"status"`
	Reason  string            `json:"reason"`
	SHA     *string           `json:"sha,omitempty"`
	Via     string            `json:"via"`
}

type opsStatusPayload struct {
	Status string `json:"status"`
	From   string `json:"from"`
}
