package devsecops

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Operazioni (DevSecOps, passo 4): cronologia delle richieste, catalogo per la configurazione e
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

const opCols = `r.id::text, r.number, r.kind, r.action_id::text, oa.name, r.service_id::text, sv.name, r.application_element_id::text, ae.ref, ae.title,
	r.finding_id::text, r.cve, r.package, r.environment, r.status, r.reason, r.detail, r.engine, r.sha, r.run_id, r.run_url, r.expected_ref,
	r.fix_attempt_id::text, case when fa.id is null then null else 'FX-' || fa.number end, m.display_name, r.via, r.created_at, r.updated_at, r.finished_at`

const opFrom = `
	from ops_requests r
	join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
	left join ops_actions oa on oa.tenant_id = r.tenant_id and oa.id = r.action_id
	left join elements ae on ae.tenant_id = r.tenant_id and ae.id = r.application_element_id
	left join fix_attempts fa on fa.tenant_id = r.tenant_id and fa.id = r.fix_attempt_id
	left join members m on m.tenant_id = r.tenant_id and m.id = r.requested_by`

func scanOp(row pgx.Row, now time.Time) (OpItem, error) {
	var x OpItem
	err := row.Scan(&x.ID, &x.Number, &x.Kind, &x.ActionID, &x.Action, &x.ServiceID, &x.Service, &x.AppID, &x.AppKey, &x.App,
		&x.FindingID, &x.CVE, &x.Package, &x.Environment, &x.Status, &x.Reason, &x.Detail, &x.Engine, &x.SHA, &x.RunID, &x.RunURL, &x.ExpectedRef,
		&x.FixID, &x.FixCode, &x.RequestedBy, &x.Via, &x.CreatedAt, &x.UpdatedAt, &x.FinishedAt)
	x.Code = fmt.Sprintf("OP-%d", x.Number)
	x.Stale = (x.Status == "running" || x.Status == "checking") && now.Sub(x.UpdatedAt) > opsStaleHours*time.Hour
	return x, err
}

func (o *Ops) item(ctx context.Context, tx pgx.Tx, id string) (*OpItem, error) {
	x, err := scanOp(tx.QueryRow(ctx, "select "+opCols+opFrom+" where r.id::text = $1 or ('OP-' || r.number) = upper($1)", strings.TrimSpace(id)), o.s.now())
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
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

var opsStatusGroup = map[string]string{
	"active":    "r.status in ('checking','running')",
	"succeeded": "r.status = 'succeeded'",
	"failed":    "r.status = 'failed'",
	"stopped":   "r.status in ('rejected','blocked')",
}

// List elenca le richieste, le più recenti prima.
func (o *Ops) List(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl OpsFilter) (*OpsList, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	var cond []string
	var args []any
	arg := func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }
	if fl.Scoped {
		cond = append(cond, "r.application_element_id = any("+arg(fl.Apps)+"::uuid[])")
	}
	if slices.Contains(OpsKinds, fl.Kind) {
		cond = append(cond, "r.kind = "+arg(fl.Kind))
	}
	if fl.Service != "" {
		p := arg(fl.Service)
		cond = append(cond, "(r.service_id::text = "+p+" or lower(sv.name) = lower("+p+"))")
	}
	if fl.Application != "" {
		p := arg(fl.Application)
		cond = append(cond, "(r.application_element_id::text = "+p+" or r.application_element_id = element_ref_id("+p+"))")
	}
	if fl.Finding != "" {
		cond = append(cond, "r.finding_id::text = "+arg(fl.Finding))
	}
	if q := strings.TrimSpace(fl.Q); q != "" {
		p := arg("%" + strings.ToLower(q) + "%")
		cond = append(cond, "(lower(sv.name) like "+p+" or lower(coalesce(ae.title, '')) like "+p+" or lower(r.cve) like "+p+" or lower(r.package) like "+p+
			" or ('op-' || r.number) = lower("+arg(q)+"))")
	}
	base := "true"
	if len(cond) > 0 {
		base = strings.Join(cond, " and ")
	}
	out := &OpsList{Items: []OpItem{}, Counts: map[string]int{}}
	var all, active, ok, failed, stopped int
	if err := tx.QueryRow(ctx, `select count(*), count(*) filter (where `+opsStatusGroup["active"]+`), count(*) filter (where `+opsStatusGroup["succeeded"]+`),
		count(*) filter (where `+opsStatusGroup["failed"]+`), count(*) filter (where `+opsStatusGroup["stopped"]+`)`+opFrom+" where "+base, args...).
		Scan(&all, &active, &ok, &failed, &stopped); err != nil {
		return nil, err
	}
	out.Counts = map[string]int{"all": all, "active": active, "succeeded": ok, "failed": failed, "stopped": stopped}
	where := base
	if g, found := opsStatusGroup[fl.Status]; found {
		where += " and " + g
	}
	if err := tx.QueryRow(ctx, "select count(*)"+opFrom+" where "+where, args...).Scan(&out.Total); err != nil {
		return nil, err
	}
	limit := fl.Limit
	if limit < 1 || limit > 200 {
		limit = 50
	}
	rows, err := tx.Query(ctx, "select "+opCols+opFrom+" where "+where+" order by r.created_at desc, r.number desc, r.id desc limit "+strconv.Itoa(limit)+
		" offset "+strconv.Itoa(max(fl.Offset, 0)), args...)
	if err != nil {
		return nil, err
	}
	now := o.s.now()
	for rows.Next() {
		x, err := scanOp(rows, now)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out.Items = append(out.Items, x)
	}
	rows.Close()
	return out, rows.Err()
}

// Get legge una richiesta (id o OP-n). Scope limita al perimetro del fornitore.
func (o *Ops) Get(ctx context.Context, tx pgx.Tx, actor engine.Actor, scope OpsScope, id string) (*OpItem, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	x, err := o.item(ctx, tx, id)
	if err != nil {
		return nil, err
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
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	av := &OpsAvailability{Kind: in.Kind, State: "none"}
	t, err := o.resolve(ctx, tx, actor, scope, in)
	var ve *engine.ValidationError
	switch {
	case errors.Is(err, engine.ErrForbidden):
		av.State = "forbidden"
		return av, nil
	case errors.As(err, &ve) && (ve.Code == "validation.devsecops.ops_finding_closed" || ve.Code == "validation.devsecops.ops_update_closed" || ve.Code == "validation.devsecops.ops_update_not_pending" ||
		ve.Code == "validation.devsecops.ops_checks_not_passed" || ve.Code == "validation.devsecops.ops_no_pull" || ve.Code == "validation.devsecops.ops_not_temporary"):
		av.State = "closed"
		return av, nil
	case err != nil:
		return nil, err
	}
	av.Service = t.svc.Name
	actionID, err := actionFor(ctx, tx, t.kind, t.svc.Provider)
	if err != nil || actionID == "" || t.svc.Repository == "" {
		return av, err
	}
	a, err := o.loadAction(ctx, tx, actionID)
	if err != nil {
		return nil, err
	}
	av.ActionID, av.Action, av.Engine = &a.ID, a.Name, a.Engine
	switch {
	case !a.canTrigger():
		av.State = "read_only"
	case len(a.Approved) == 0:
		av.State = "unapproved"
	default:
		av.State = "ready"
		var sha string
		err := tx.QueryRow(ctx, "select sha from ops_file_states where action_id = $1 and service_id = $2", a.ID, t.svc.ID).Scan(&sha)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if sha != "" && !slices.Contains(a.Approved, sha) {
			av.State = "blocked"
		}
	}
	var lastID string
	err = tx.QueryRow(ctx, `select id::text from ops_requests where service_id = $1 and kind = $2 and params_key = $3 order by created_at desc limit 1`,
		t.svc.ID, t.kind, t.paramsKey).Scan(&lastID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if lastID != "" {
		if av.Last, err = o.item(ctx, tx, lastID); err != nil {
			return nil, err
		}
		if (av.Last.Status == "running" || av.Last.Status == "checking") && !av.Last.Stale {
			av.Running = av.Last
		}
	}
	return av, nil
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
	var v OpsActionView
	var sealed, viaApp bool
	err := tx.QueryRow(ctx, `select a.id::text, a.kind, a.name, a.engine, a.integration_id::text, i.name, a.workflow, a.ref, a.revision, a.enabled,
		a.trigger_secret_enc is not null, a.trigger_set_at, a.created_at, a.updated_at, coalesce(`+integrationTriggerSQL+`, false)
		from ops_actions a left join integrations i on i.tenant_id = a.tenant_id and i.id = a.integration_id where a.id::text = $1`, id).
		Scan(&v.ID, &v.Kind, &v.Name, &v.Engine, &v.IntegrationID, &v.Integration, &v.Workflow, &v.Ref, &v.Revision, &v.Enabled, &sealed, &v.TriggerSetAt,
			&v.CreatedAt, &v.UpdatedAt, &viaApp)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	v.TriggerSet = sealed
	switch {
	case sealed:
		v.TriggerVia = "token"
	case viaApp:
		v.TriggerVia = "app"
	}
	v.Approved, v.Files = []OpsSHAView{}, []OpsFileView{}
	rows, err := tx.Query(ctx, `select s.sha, s.note, m.display_name, s.approved_at from ops_action_shas s
		left join members m on m.tenant_id = s.tenant_id and m.id = s.approved_by where s.action_id = $1 order by s.approved_at desc`, v.ID)
	if err != nil {
		return nil, err
	}
	var sv OpsSHAView
	if _, err := pgx.ForEachRow(rows, []any{&sv.SHA, &sv.Note, &sv.By, &sv.At}, func() error { v.Approved = append(v.Approved, sv); return nil }); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `select f.service_id::text, s.name, f.sha, f.error, f.checked_at,
		exists (select 1 from ops_action_shas a where a.tenant_id = f.tenant_id and a.action_id = f.action_id and a.sha = f.sha)
		from ops_file_states f join services s on s.tenant_id = f.tenant_id and s.id = f.service_id and s.archived_at is null where f.action_id = $1
		order by (f.sha <> '' and not exists (select 1 from ops_action_shas a where a.tenant_id = f.tenant_id and a.action_id = f.action_id and a.sha = f.sha)) desc,
		  lower(s.name),s.id`, v.ID)
	if err != nil {
		return nil, err
	}
	var fv OpsFileView
	if _, err := pgx.ForEachRow(rows, []any{&fv.ServiceID, &fv.Service, &fv.SHA, &fv.Error, &fv.CheckedAt, &fv.Approved}, func() error {
		fv.Missing = fv.Error == opsFileMissing
		if fv.Missing {
			fv.Error = ""
		}
		v.Files = append(v.Files, fv)
		if fv.SHA != "" && !fv.Approved {
			v.Blocked++
		}
		return nil
	}); err != nil {
		return nil, err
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
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	out := &OpsCatalog{Items: []OpsActionView{}, CanManage: canSecure(actor), Engines: o.Engines(), Kinds: OpsKinds, Integrations: []OpsIntegration{}}
	var err error
	if out.Settings, err = loadOpsSettings(ctx, tx); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, "select id::text from ops_actions order by array_position(array['prepare_fix','rescan','renovate'], kind), lower(name)")
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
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
		rows, err := tx.Query(ctx, "select id::text, name, kind from integrations where kind in ('github','gitlab','gitea') order by kind, lower(name)")
		if err != nil {
			return nil, err
		}
		var it OpsIntegration
		if _, err := pgx.ForEachRow(rows, []any{&it.ID, &it.Name, &it.Kind}, func() error { out.Integrations = append(out.Integrations, it); return nil }); err != nil {
			return nil, err
		}
	}
	return out, nil
}
