package gate

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/platform/sqlval"
)

type policyRow struct {
	version         int32
	mode            string
	rules           []byte
	overrideEnabled bool
	overrideHours   int32
	by              *string
	at              time.Time
}

// same: le regole salvate sono identiche a quelle in vigore (a parità di contenuto, non di testo JSON).
func (r *policyRow) same(mode string, rules []byte, overrideEnabled bool, overrideHours int) bool {
	if r.mode != mode || r.overrideEnabled != overrideEnabled || int(r.overrideHours) != overrideHours {
		return false
	}
	// Mappe perché si confronta il contenuto di parametri che hanno forma diversa a seconda del tipo di regola.
	var a, b []map[string]any
	if json.Unmarshal(r.rules, &a) != nil || json.Unmarshal(rules, &b) != nil {
		return false
	}
	// L'id di una regola nuova lo assegna il server a ogni salvataggio: non conta per dire «è cambiato qualcosa».
	for _, l := range [][]map[string]any{a, b} {
		for _, m := range l {
			delete(m, "id")
		}
	}
	return reflect.DeepEqual(a, b)
}

func currentPolicyRow(ctx context.Context, tx pgx.Tx, env string) (*policyRow, error) {
	r, err := gatesql.New(tx).CurrentPolicy(ctx, env)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &policyRow{version: r.Version, mode: r.Mode, rules: r.Rules, overrideEnabled: r.OverrideEnabled, overrideHours: r.OverrideHours, by: r.UpdatedBy, at: r.UpdatedAt}, nil
}

// archivePolicyRow copia la versione in vigore nello storico, sostituita da chi agisce ora.
func archivePolicyRow(ctx context.Context, tx pgx.Tx, actor engine.Actor, env string, r *policyRow, removed bool) error {
	return gatesql.New(tx).ArchivePolicyVersion(ctx, gatesql.ArchivePolicyVersionParams{Environment: env, Version: r.version, Mode: r.mode, Rules: r.rules,
		OverrideEnabled: r.overrideEnabled, OverrideHours: r.overrideHours, CreatedBy: r.by, CreatedAt: &r.at,
		ReplacedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)), Removed: removed})
}

// GatePolicyVersion è una versione delle regole di un ambiente.
type GatePolicyVersion struct {
	Version         int             `json:"version"`
	Current         bool            `json:"current"`
	Removed         bool            `json:"removed"`
	By              *string         `json:"by"`
	At              *time.Time      `json:"at"`
	ReplacedBy      *string         `json:"replaced_by"`
	ReplacedAt      *time.Time      `json:"replaced_at"`
	Mode            string          `json:"mode"`
	Rules           json.RawMessage `json:"rules"`
	OverrideEnabled bool            `json:"override_enabled"`
	OverrideHours   int             `json:"override_hours"`
}

// GatePolicyHistory: la versione in vigore (se c'è) e quelle sostituite, dalla più recente.
func (s *Service) GatePolicyHistory(ctx context.Context, tx pgx.Tx, actor engine.Actor, env string, page *core.HistoryPage) ([]GatePolicyVersion, error) {
	if !actor.Has(core.PermRead) && !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	env = strings.ToLower(strings.TrimSpace(env))
	if err := page.Count(ctx, tx, `from (select version from gate_policies where environment=$1 union all select version from gate_policy_versions where environment=$1) h`, env); err != nil {
		return nil, err
	}
	// Testuale: la pagina (limit e offset) si compone a runtime con page.window, condiviso con le altre cronologie.
	rows, err := tx.Query(ctx, `
  select p.version, true, false, m.display_name, p.updated_at, null::text, null::timestamptz, p.mode, p.rules, p.override_enabled, p.override_hours
		from gate_policies p left join members m on m.tenant_id = p.tenant_id and m.id = p.updated_by
		where p.environment = $1
		union all
		select v.version, false, v.removed, cm.display_name, v.created_at, rm.display_name, v.replaced_at, v.mode, v.rules, v.override_enabled, v.override_hours
		from gate_policy_versions v
		left join members cm on cm.tenant_id = v.tenant_id and cm.id = v.created_by
		left join members rm on rm.tenant_id = v.tenant_id and rm.id = v.replaced_by
		where v.environment = $1
		order by 1 desc`+page.Window(""), env)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[GatePolicyVersion])
}
