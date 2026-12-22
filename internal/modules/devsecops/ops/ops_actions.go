package ops

import (
	"cmp"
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
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Catalogo

// OpsActionInput crea o modifica un'azione. TriggerToken: assente o vuoto = invariata.
type OpsActionInput struct {
	Kind               string  `json:"kind"`
	Name               string  `json:"name"`
	Engine             string  `json:"engine"`
	IntegrationID      string  `json:"integration_id"`
	Workflow           string  `json:"workflow"`
	Ref                string  `json:"ref"`
	Revision           *int    `json:"revision"`
	Enabled            *bool   `json:"enabled"`
	TriggerToken       *string `json:"trigger_token"`
	RemoveTriggerToken bool    `json:"remove_trigger_token"`
}

func (o *Ops) cleanAction(ctx context.Context, tx pgx.Tx, in *OpsActionInput) error {
	in.Kind = strings.TrimSpace(in.Kind)
	if !slices.Contains(OpsKinds, in.Kind) {
		return engine.InvalidValue("kind", "tipo di azione non valido (%s)", strings.Join(OpsKinds, ", "))
	}
	in.Name = core.Clip(strings.Join(strings.Fields(in.Name), " "), 120)
	if in.Name == "" {
		in.Name = opsKindName[in.Kind]
	}
	in.Engine = strings.TrimSpace(in.Engine)
	if o.engines[in.Engine] == nil {
		return engine.InvalidCode("validation.devsecops.ops_engine", "engine", "motore non disponibile")
	}
	in.Workflow = strings.Trim(strings.TrimSpace(in.Workflow), "/")
	if in.Workflow == "" || !pathRe.MatchString(in.Workflow) || strings.Contains(in.Workflow, "..") ||
		!(strings.HasSuffix(in.Workflow, ".yml") || strings.HasSuffix(in.Workflow, ".yaml")) {
		return engine.InvalidCode("validation.devsecops.ops_workflow", "workflow", "indica il file del workflow (per esempio .github/workflows/regia-correzione.yml)")
	}
	if in.Engine == "github" && !strings.HasPrefix(in.Workflow, ".github/workflows/") {
		return engine.InvalidCode("validation.devsecops.ops_workflow", "workflow", "su GitHub il workflow sta in .github/workflows/")
	}
	if in.Engine == "gitea" && !strings.HasPrefix(in.Workflow, ".gitea/workflows/") && !strings.HasPrefix(in.Workflow, ".github/workflows/") {
		return engine.InvalidCode("validation.devsecops.ops_workflow", "workflow", "su Gitea il workflow sta in .gitea/workflows/ (o .github/workflows/)")
	}
	in.Ref = strings.TrimSpace(in.Ref)
	if !refRe.MatchString(in.Ref) || strings.Contains(in.Ref, "..") {
		return engine.InvalidCode("validation.devsecops.ops_ref", "ref", "indica il ramo su cui gira l'azione (per esempio main)")
	}
	in.IntegrationID = strings.TrimSpace(in.IntegrationID)
	if in.Engine == "simulated" {
		in.IntegrationID = ""
		return nil
	}
	ok, err := opssql.New(tx).IntegrationOfKindExists(ctx, opssql.IntegrationOfKindExistsParams{ID: in.IntegrationID, Kind: in.Engine})
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.devsecops.ops_integration", "integration_id", "scegli l'integrazione del motore")
	}
	return nil
}

// SaveAction crea (id vuoto) o modifica un'azione del catalogo. Solo la sicurezza.
func (o *Ops) SaveAction(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in OpsActionInput) (*OpsActionView, error) {
	if !vulns.CanSecure(actor) {
		return nil, engine.ErrForbidden
	}
	if id != "" {
		// Modifica: i campi non indicati restano quelli di prima.
		cur, err := o.loadAction(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		id = cur.ID
		mergeActionDefaults(cur, &in)
	}
	if err := o.cleanAction(ctx, tx, &in); err != nil {
		return nil, err
	}
	now := o.s.NowUTC()
	q := opssql.New(tx)
	created := id == ""
	if created {
		id = db.NewID()
	}
	if err := writeAction(ctx, q, actor, id, created, in, now); err != nil {
		return nil, err
	}
	if err := saveActionRevisionEnabled(ctx, q, id, in); err != nil {
		return nil, err
	}
	token, err := o.saveActionTrigger(ctx, q, id, in, now)
	if err != nil {
		return nil, err
	}
	// Il registro dice cosa è cambiato, mai la credenziale.
	payload := OpsActionPayload{Kind: in.Kind, Name: in.Name, Engine: in.Engine, Workflow: in.Workflow, Ref: in.Ref, Created: created,
		Revision: in.Revision, Enabled: in.Enabled}
	switch {
	case in.RemoveTriggerToken:
		payload.TriggerToken = "removed"
	case token != "":
		payload.TriggerToken = "set"
	}
	if err := plan.PlanOpsAudit(ctx, tx, actor, "devsecops.ops_action", "ops_action", id, payload); err != nil {
		return nil, err
	}
	return o.actionView(ctx, tx, id)
}

func mergeActionDefaults(cur *opsAction, in *OpsActionInput) {
	if in.Engine == "" || in.Engine == cur.Engine {
		in.Engine = cur.Engine
		if in.IntegrationID == "" && cur.IntegrationID != nil {
			in.IntegrationID = *cur.IntegrationID
		}
	}
	in.Kind = cmp.Or(strings.TrimSpace(in.Kind), cur.Kind)
	in.Name = cmp.Or(strings.TrimSpace(in.Name), cur.Name)
	in.Workflow = cmp.Or(strings.TrimSpace(in.Workflow), cur.Workflow)
	in.Ref = cmp.Or(strings.TrimSpace(in.Ref), cur.Ref)
}

func writeAction(ctx context.Context, q *opssql.Queries, actor engine.Actor, id string, created bool, in OpsActionInput, now time.Time) error {
	if created {
		err := q.InsertOpsAction(ctx, opssql.InsertOpsActionParams{ID: id, Kind: in.Kind, Name: in.Name, Engine: in.Engine,
			IntegrationID: sqlval.OptionalString(strings.TrimSpace(in.IntegrationID)), Workflow: in.Workflow, Ref: in.Ref,
			CreatedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)), At: now})
		if err != nil {
			if isUnique(err) {
				return engine.Duplicate("name", "esiste già un'azione con questo nome")
			}
			return err
		}
		return nil
	}
	n, err := q.UpdateOpsAction(ctx, opssql.UpdateOpsActionParams{ID: id, Kind: in.Kind, Name: in.Name, Engine: in.Engine,
		IntegrationID: sqlval.OptionalString(strings.TrimSpace(in.IntegrationID)), Workflow: in.Workflow, Ref: in.Ref, At: now})
	if isUnique(err) {
		return engine.Duplicate("name", "esiste già un'azione con questo nome")
	}
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	return nil
}

func saveActionRevisionEnabled(ctx context.Context, q *opssql.Queries, id string, in OpsActionInput) error {
	if in.Revision != nil {
		if *in.Revision < 1 || *in.Revision > 1000000 {
			return engine.OutOfRange("revision", 1, 1000000, "revisione non valida")
		}
		// La revisione è già limitata a 1..1000000.
		if err := q.SetOpsActionRevision(ctx, opssql.SetOpsActionRevisionParams{ID: id, Revision: int32(*in.Revision)}); err != nil {
			return err
		}
	}
	if in.Enabled != nil {
		if err := q.SetOpsActionEnabled(ctx, opssql.SetOpsActionEnabledParams{ID: id, Enabled: *in.Enabled}); err != nil {
			return err
		}
	}
	return nil
}

// saveActionTrigger applica la rimozione o il nuovo valore della credenziale e restituisce il testo ripulito.
func (o *Ops) saveActionTrigger(ctx context.Context, q *opssql.Queries, id string, in OpsActionInput, now time.Time) (string, error) {
	token := ""
	if in.TriggerToken != nil {
		token = strings.TrimSpace(*in.TriggerToken)
	}
	switch {
	case in.RemoveTriggerToken:
		if err := q.ClearOpsActionTrigger(ctx, id); err != nil {
			return token, err
		}
	case token != "":
		if len(token) > 4000 {
			return token, engine.TooLong("trigger_token", 4000, "credenziale troppo lunga")
		}
		sealed, err := o.box.Seal([]byte(token), secretCtx(id))
		if err != nil {
			return token, err
		}
		if err := q.SetOpsActionTrigger(ctx, opssql.SetOpsActionTriggerParams{ID: id, TriggerSecretEnc: sealed, TriggerSetAt: &now}); err != nil {
			return token, err
		}
	}
	return token, nil
}

// ApproveSHA approva un contenuto del file (solo la sicurezza).
func (o *Ops) ApproveSHA(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, sha, note string) (*OpsActionView, error) {
	if !vulns.CanSecure(actor) {
		return nil, engine.ErrForbidden
	}
	sha = strings.ToLower(strings.TrimSpace(sha))
	if !shaRe.MatchString(sha) {
		return nil, engine.InvalidCode("validation.devsecops.ops_sha", "sha", "lo SHA del file va scritto per intero (40 o 64 caratteri esadecimali)")
	}
	q := opssql.New(tx)
	actionID, err := q.OpsActionID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	note = core.Clip(note, 2000)
	if err := q.ApproveOpsSHA(ctx, opssql.ApproveOpsSHAParams{ActionID: actionID, Sha: sha, Note: note,
		ApprovedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)), ApprovedAt: o.s.NowUTC()}); err != nil {
		return nil, err
	}
	if err := plan.PlanOpsAudit(ctx, tx, actor, "devsecops.ops_approve", "ops_action", actionID, opsApprovePayload{SHA: sha, Note: note}); err != nil {
		return nil, err
	}
	return o.actionView(ctx, tx, actionID)
}

// RevokeSHA toglie un contenuto approvato: le richieste su quel contenuto si bloccano.
func (o *Ops) RevokeSHA(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, sha string) (*OpsActionView, error) {
	if !vulns.CanSecure(actor) {
		return nil, engine.ErrForbidden
	}
	sha = strings.ToLower(strings.TrimSpace(sha))
	n, err := opssql.New(tx).RevokeOpsSHA(ctx, opssql.RevokeOpsSHAParams{ActionID: id, Sha: sha})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, engine.ErrNotFound
	}
	if err := plan.PlanOpsAudit(ctx, tx, actor, "devsecops.ops_revoke", "ops_action", id, opsRevokePayload{SHA: sha}); err != nil {
		return nil, err
	}
	return o.actionView(ctx, tx, id)
}

// opsAction è un'azione del catalogo come serve per avviarla.
type opsAction struct {
	ID, Kind, Name, Engine, Workflow, Ref string
	IntegrationID                         *string
	Revision                              int
	Enabled                               bool
	Sealed                                []byte
	Approved                              []string
	// AppTrigger: l'integrazione ha la sua credenziale di avvio (la GitHub App «azioni»), che vale
	// quando l'azione non ha un token suo.
	AppTrigger bool
}

// canTrigger dice se l'azione ha una credenziale per avviare: il suo token o quella dell'integrazione.
func (a *opsAction) canTrigger() bool { return len(a.Sealed) > 0 || a.AppTrigger }

func (o *Ops) loadAction(ctx context.Context, tx pgx.Tx, id string) (*opsAction, error) {
	r, err := opssql.New(tx).LoadOpsAction(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &opsAction{ID: r.ID, Kind: r.Kind, Name: r.Name, Engine: r.Engine, Workflow: r.Workflow, Ref: r.Ref, IntegrationID: r.IntegrationID,
		Revision: int(r.Revision), Enabled: r.Enabled, Sealed: r.TriggerSecretEnc, Approved: r.Approved, AppTrigger: r.AppTrigger}, nil
}

func (o *Ops) token(a *opsAction) (string, error) {
	if len(a.Sealed) == 0 {
		return "", nil
	}
	plain, err := o.box.Open(a.Sealed, secretCtx(a.ID))
	if err != nil {
		return "", fmt.Errorf("credenziale di avvio dell'azione %s: %w", a.ID, err)
	}
	return string(plain), nil
}

func (o *Ops) call(tenantID string, a *opsAction, repo string) OpsCall {
	c := OpsCall{TenantID: tenantID, Engine: a.Engine, Repository: repo, Workflow: a.Workflow, Ref: a.Ref, Revision: a.Revision}
	if a.IntegrationID != nil {
		c.IntegrationID = *a.IntegrationID
	}
	return c
}

// actionFor sceglie l'azione del tipo indicato che vale per il servizio: prima quella del motore
// del servizio, poi il motore simulato. Le azioni spente non contano.
func actionFor(ctx context.Context, tx pgx.Tx, kind, provider string) (string, error) {
	id, err := opssql.New(tx).OpsActionFor(ctx, opssql.OpsActionForParams{Kind: kind, Provider: provider})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// servicesFor sono i servizi su cui vale un'azione: con il repository e il motore giusto.
func servicesFor(ctx context.Context, tx pgx.Tx, engineName string, limit int) ([]opsService, error) {
	rows, err := opssql.New(tx).OpsServicesFor(ctx, opssql.OpsServicesForParams{EngineName: engineName, RowLimit: int64(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]opsService, 0, len(rows))
	for _, r := range rows {
		out = append(out, opsService{ID: r.ID, Name: r.Name, Repository: r.Repository, Provider: r.Provider, AppID: r.ApplicationElementID})
	}
	return out, nil
}

type opsService struct {
	ID, Name, Repository, Provider string
	AppID                          *string
}

// CheckAction legge lo SHA attuale del file per i servizi su cui vale l'azione (al massimo 100)
// e lo ricorda: la sicurezza vede quali contenuti approvare. Solo la sicurezza.
func (o *Ops) CheckAction(ctx context.Context, run TxRunner, tenantID string, actor engine.Actor, id string) (*OpsActionView, error) {
	if !vulns.CanSecure(actor) {
		return nil, engine.ErrForbidden
	}
	var a *opsAction
	var svcs []opsService
	if err := run(ctx, true, func(tx pgx.Tx) error {
		var err error
		if a, err = o.loadAction(ctx, tx, id); err != nil {
			return err
		}
		svcs, err = servicesFor(ctx, tx, a.Engine, 100)
		return err
	}); err != nil {
		return nil, err
	}
	eng := o.engines[a.Engine]
	type seen struct{ sha, err string }
	res := make([]seen, len(svcs))
	for i, sv := range svcs {
		if eng == nil {
			res[i].err = "motore non disponibile"
			continue
		}
		sha, err := eng.FileSHA(ctx, o.call(tenantID, a, sv.Repository))
		res[i] = seen{sha: strings.ToLower(sha)}
		switch {
		case errors.Is(err, ErrOpsFileMissing):
			res[i] = seen{err: opsFileMissing}
		case err != nil:
			res[i] = seen{err: core.Clip(err.Error(), 500)}
		}
	}
	var out *OpsActionView
	err := run(ctx, false, func(tx pgx.Tx) error {
		now := o.s.NowUTC()
		for i, sv := range svcs {
			if err := upsertFileState(ctx, tx, a.ID, sv.ID, res[i].sha, res[i].err, now); err != nil {
				return err
			}
		}
		if err := plan.PlanOpsAudit(ctx, tx, actor, "devsecops.ops_check", "ops_action", a.ID, opsCheckPayload{Services: len(svcs)}); err != nil {
			return err
		}
		var err error
		out, err = o.actionView(ctx, tx, a.ID)
		return err
	})
	return out, err
}

func upsertFileState(ctx context.Context, tx pgx.Tx, actionID, serviceID, sha, errText string, at time.Time) error {
	return opssql.New(tx).UpsertOpsFileState(ctx, opssql.UpsertOpsFileStateParams{ActionID: actionID, ServiceID: serviceID, Sha: sha,
		Error: errText, CheckedAt: at, FileMissing: opsFileMissing})
}
