package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/opssql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// withOperation aggiunge ai parametri dell'errore il codice della richiesta salvata (OP-n).
func withOperation(err error, code string) error {
	var ve *engine.ValidationError
	if errors.As(err, &ve) && code != "" {
		p := map[string]any{"operation": code}
		for k, v := range ve.Params {
			p[k] = v
		}
		ve.Params = p
	}
	return err
}

// insertRequest salva la richiesta con il suo numero; le respinte vanno anche nel registro.
func (o *Ops) insertRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, t *OpsTarget, status, reason, detail string, now time.Time) error {
	if err := core.Lock(ctx, tx, "dso/ops-number"); err != nil {
		return err
	}
	n, err := opssql.New(tx).NextOpsNumber(ctx)
	if err != nil {
		return err
	}
	t.number = int(n)
	t.requestID, t.Code = db.NewID(), fmt.Sprintf("OP-%d", t.number)
	if t.Kind == OpsPrepareFix {
		t.expectedRef = fmt.Sprintf("regia/op-%d", t.number)
	}
	params, _ := json.Marshal(t.params)
	var fin *time.Time
	if status == "rejected" {
		fin = &now
	}
	if err := opssql.New(tx).InsertOpsRequest(ctx, opssql.InsertOpsRequestParams{ID: t.requestID, Number: n, ActionID: sqlval.OptionalString(strings.TrimSpace(t.actionID)),
		Kind: t.Kind, ServiceID: t.svc.ID, ApplicationElementID: t.svc.AppID, FindingID: sqlval.OptionalString(strings.TrimSpace(t.findingID)), Cve: t.cve, Package: t.pkg,
		EnvironmentID: sqlval.OptionalString(strings.TrimSpace(t.envID)), Environment: t.envName, Params: params, ParamsKey: t.paramsKey, Status: status,
		Reason: reason, Detail: detail, Engine: t.action.Engine, ExpectedRef: t.expectedRef, RequestedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)),
		Via: t.via, At: now, FinishedAt: fin, DependencyUpdateID: sqlval.OptionalString(strings.TrimSpace(t.updateID))}); err != nil {
		return err
	}
	if status == "rejected" {
		return plan.PlanOpsAudit(ctx, tx, actor, "devsecops.ops_request", "ops_request", t.requestID, OpsRequestPayload{Number: t.number, Kind: t.Kind,
			Action: t.action.Name, Service: t.svc.Name, Params: t.params, Status: status, Reason: reason, Via: t.via})
	}
	return nil
}

// OpsInputs sono gli input del workflow: il codice della richiesta e i dati presi da Regia.
func OpsInputs(t *OpsTarget) map[string]string {
	in := map[string]string{"regia_operation": t.Code}
	if t.Kind == OpsPrepareFix {
		in["cve"], in["package"], in["fix_branch"] = t.cve, t.pkg, t.expectedRef
	}
	if t.Kind == OpsRenovate {
		in["task"] = t.Task
		if t.Task == RenovateApprove {
			in["update_branch"] = t.UpdateBranch
		}
	}
	if t.envName != "" {
		in["environment"] = t.envName
	}
	if t.branch != "" {
		in["branch"] = t.branch
	}
	if t.Kind == OpsRerun || t.Kind == OpsMergeUpdate {
		in["commit"] = t.commit
	}
	if t.pull > 0 && (t.Kind == OpsCloseUpdate || t.Kind == OpsMergeUpdate) {
		in["pull_request"] = strconv.Itoa(t.pull)
	}
	if t.version != "" {
		in["version"] = t.version
	}
	return in
}
