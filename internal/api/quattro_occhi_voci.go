package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/grc"
	"regia/internal/modules/requirements"
	"regia/internal/modules/risk"
)

// Le voci sensibili predefinite dei «quattro occhi» (docs/sviluppo/quattro-occhi.md). Ogni voce
// dice come applicare l'input conservato chiamando la funzione di salvataggio di sempre del suo
// modulo: nessuna scrittura della configurazione è duplicata qui.
//
// Chiavi delle voci (kind): approval_policy, approval_stage_policy, risk_acceptance_policy,
// risk_matrix, requirement_exception_policy, vuln_exception_policy, gate_approvers, gate_policy,
// gate_policy_delete, gate_evidence_map, requirement_applicability, control_applicability,
// process_publish.

const (
	vApprovalPolicy    = "approval_policy"
	vApprovalStage     = "approval_stage_policy"
	vRiskAcceptance    = "risk_acceptance_policy"
	vRiskMatrix        = "risk_matrix"
	vReqException      = "requirement_exception_policy"
	vVulnException     = "vuln_exception_policy"
	vGateApprovers     = "gate_approvers"
	vGatePolicy        = "gate_policy"
	vGatePolicyDelete  = "gate_policy_delete"
	vGateEvidence      = "gate_evidence_map"
	vReqApplicability  = "requirement_applicability"
	vCtrlApplicability = "control_applicability"
	vProcessPublish    = "process_publish"

	areaRisk = "risk"
	areaGRC  = "grc"
)

// rulesPayload è l'input delle rotte che riscrivono una politica con le sole regole.
type rulesPayload struct {
	Rules []approval.Rule `json:"rules"`
}

func (s *Server) registerSensitive() {
	fe := s.fe
	nameQ := func(q string) func(ctx context.Context, tx pgx.Tx, key string, _ json.RawMessage) string {
		return func(ctx context.Context, tx pgx.Tx, key string, _ json.RawMessage) string {
			var n string
			if tx.QueryRow(ctx, q, key).Scan(&n) != nil {
				return key
			}
			return n
		}
	}
	fixed := func(name string) func(context.Context, pgx.Tx, string, json.RawMessage) string {
		return func(context.Context, pgx.Tx, string, json.RawMessage) string { return name }
	}
	permOnly := func(perms ...string) func(context.Context, pgx.Tx, engine.Actor, string) (bool, error) {
		return func(_ context.Context, _ pgx.Tx, a engine.Actor, _ string) (bool, error) {
			for _, p := range perms {
				if a.Has(p) {
					return true, nil
				}
			}
			return false, nil
		}
	}

	// --- Chi approva ---------------------------------------------------------------------
	type policyPayload struct {
		Version int             `json:"version"`
		Rules   approval.Policy `json:"rules"`
	}
	approvalPerms := []string{"process.admin", "finance.write", "risk.admin", "devsecops.admin", "requirements.admin"}
	fe.Register(engine.Sensitive{
		Kind: vApprovalPolicy, Area: engine.AreaApprovals, ObjectKind: engine.KindApprovalPolicy, Perms: approvalPerms, Default: true,
		Can: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string) (bool, error) {
			d, err := s.approvals.PolicyByID(ctx, tx, a, key)
			if errors.Is(err, engine.ErrForbidden) || errors.Is(err, engine.ErrNotFound) {
				return false, nil
			}
			return err == nil && d.CanEdit, err
		},
		Title: nameQ(`select name from approval_policies where id::text = $1`),
		Current: func(ctx context.Context, tx pgx.Tx, key string) (any, error) {
			if !engine.IsUUID(key) {
				return nil, engine.ErrNotFound
			}
			var v int
			if err := tx.QueryRow(ctx, `select version from approval_policies where id = $1::uuid`, key).Scan(&v); err != nil {
				return nil, engine.ErrNotFound
			}
			return map[string]any{"version": v}, nil
		},
		Changes: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			in, err := decodeRaw[policyPayload](raw)
			if err != nil {
				return nil, err
			}
			pv, err := s.approvals.PreviewPolicy(ctx, tx, a, key, in.Rules)
			if err != nil {
				return nil, err
			}
			return policyChanges(pv.Changes), nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[policyPayload](raw)
			if err != nil {
				return nil, err
			}
			return s.approvals.SavePolicy(ctx, tx, a, key, in.Version, in.Rules)
		},
	})
	type stagePayload struct {
		Stage string          `json:"stage"`
		Rules approval.Policy `json:"rules"`
	}
	fe.Register(engine.Sensitive{
		Kind: vApprovalStage, Area: engine.AreaApprovals, ObjectKind: "", Perms: approvalPerms, Default: true,
		Can: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string) (bool, error) {
			scope, err := engine.LoadConfigScope(ctx, tx, a)
			if err != nil {
				return false, err
			}
			return approval.CanAdministerIn(scope, a, "", key, "", ""), nil
		},
		Title:   fixed(""),
		Current: stageCurrent,
		Changes: func(_ context.Context, _ pgx.Tx, _ engine.Actor, key string, _ json.RawMessage) ([]engine.SensitiveChange, error) {
			return []engine.SensitiveChange{{Code: "policy_created", Params: map[string]any{"stage": key}}}, nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[stagePayload](raw)
			if err != nil {
				return nil, err
			}
			return s.approvals.CreateStagePolicy(ctx, tx, a, key, in.Rules)
		},
	})

	// --- Rischi, deroghe, vulnerabilità, gate: politiche con le sole regole -------------------
	stageKind := func(kind, area, objKind, stage string, perms []string, can func(context.Context, pgx.Tx, engine.Actor, string) (bool, error),
		title string, apply func(ctx context.Context, tx pgx.Tx, a engine.Actor, rules []approval.Rule) (any, error)) {
		fe.Register(engine.Sensitive{
			Kind: kind, Area: area, ObjectKind: objKind, Perms: perms, Default: true, Can: can,
			Title:   fixed(title),
			Current: func(ctx context.Context, tx pgx.Tx, _ string) (any, error) { return stageCurrent(ctx, tx, stage) },
			Changes: func(ctx context.Context, tx pgx.Tx, a engine.Actor, _ string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
				in, err := decodeRaw[rulesPayload](raw)
				if err != nil {
					return nil, err
				}
				return s.stageChanges(ctx, tx, a, stage, in.Rules)
			},
			Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, _ string, raw json.RawMessage) (any, error) {
				in, err := decodeRaw[rulesPayload](raw)
				if err != nil {
					return nil, err
				}
				return apply(ctx, tx, a, in.Rules)
			},
		})
	}
	stageKind(vRiskAcceptance, areaRisk, "", risk.PolicyAcceptance, []string{risk.PermAdmin}, nil, "Accettazione dei rischi",
		func(ctx context.Context, tx pgx.Tx, a engine.Actor, rules []approval.Rule) (any, error) {
			return s.risk.UpdatePolicy(ctx, tx, a, rules)
		})
	stageKind(vReqException, engine.AreaRequirements, "", requirements.PolicyException, nil, nil, "Deroghe ai requisiti",
		func(ctx context.Context, tx pgx.Tx, a engine.Actor, rules []approval.Rule) (any, error) {
			return s.req.UpdatePolicy(ctx, tx, a, rules)
		})
	// DevSecOps: i moduli controllano il solo permesso devsecops.admin; chi approva ha lo stesso.
	dso := permOnly("devsecops.admin")
	stageKind(vVulnException, engine.AreaDevsecops, "", devsecops.PolicyVulnException, []string{"devsecops.admin"}, dso, "Eccezioni sulle vulnerabilità",
		func(ctx context.Context, tx pgx.Tx, a engine.Actor, rules []approval.Rule) (any, error) {
			return s.dso.UpdateExceptionPolicy(ctx, tx, a, rules)
		})

	// Approvatori degli override del gate: lo stato è la politica «@gate_override».
	type approversPayload struct {
		Approvers []devsecops.GateApprover `json:"approvers"`
	}
	fe.Register(engine.Sensitive{
		Kind: vGateApprovers, Area: engine.AreaDevsecops, Perms: []string{"devsecops.admin"}, Default: true, Can: dso,
		Title: fixed("Approvatori degli override del gate"),
		Current: func(ctx context.Context, tx pgx.Tx, _ string) (any, error) {
			return stageCurrent(ctx, tx, "@gate_override")
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, _ string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			in, err := decodeRaw[approversPayload](raw)
			if err != nil {
				return nil, err
			}
			cur, err := s.dso.ApproversOf(ctx, tx)
			if err != nil {
				return nil, err
			}
			names := func(l []devsecops.GateApprover) []string {
				out := []string{}
				for _, x := range l {
					n := x.Name
					if n == "" && x.Member != "" {
						_ = tx.QueryRow(ctx, `select display_name from members where id::text = $1`, x.Member).Scan(&n)
					}
					if n == "" && x.Role != "" {
						_ = tx.QueryRow(ctx, `select name from stakeholder_roles where key = $1`, x.Role).Scan(&n)
					}
					out = append(out, n)
				}
				return out
			}
			return engine.FieldChanges(map[string]any{"approvers": names(cur)}, map[string]any{"approvers": names(in.Approvers)}), nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, _ string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[approversPayload](raw)
			if err != nil {
				return nil, err
			}
			out, err := s.dso.SaveApprovers(ctx, tx, a, in.Approvers)
			return map[string]any{"approvers": out}, err
		},
	})

	// --- Gate di rilascio --------------------------------------------------------------
	gateCurrent := func(ctx context.Context, tx pgx.Tx, env string) (any, error) {
		return s.dso.GatePolicyOf(ctx, tx, env)
	}
	fe.Register(engine.Sensitive{
		Kind: vGatePolicy, Area: engine.AreaDevsecops, Perms: []string{"devsecops.admin"}, Default: true, Can: dso,
		Title:   func(_ context.Context, _ pgx.Tx, key string, _ json.RawMessage) string { return key },
		Current: gateCurrent,
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, key string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			in, err := decodeRaw[devsecops.GatePolicy](raw)
			if err != nil {
				return nil, err
			}
			cur, err := s.dso.GatePolicyOf(ctx, tx, key)
			if err != nil {
				return nil, err
			}
			return engine.FieldChanges(cur, in, "id", "environment"), nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[devsecops.GatePolicy](raw)
			if err != nil {
				return nil, err
			}
			return s.dso.SaveGatePolicy(ctx, tx, a, key, in)
		},
	})
	fe.Register(engine.Sensitive{
		Kind: vGatePolicyDelete, Area: engine.AreaDevsecops, Perms: []string{"devsecops.admin"}, Default: true, Can: dso,
		Title:   func(_ context.Context, _ pgx.Tx, key string, _ json.RawMessage) string { return key },
		Current: gateCurrent,
		Changes: func(_ context.Context, _ pgx.Tx, _ engine.Actor, key string, _ json.RawMessage) ([]engine.SensitiveChange, error) {
			return []engine.SensitiveChange{{Code: "gate_policy_deleted", Params: map[string]any{"environment": key}}}, nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, _ json.RawMessage) (any, error) {
			return nil, s.dso.DeleteGatePolicy(ctx, tx, a, key)
		},
	})
	type evidencePayload struct {
		Items []devsecops.EvidenceMapItem `json:"items"`
	}
	evidenceView := func(items []devsecops.EvidenceMapItem) map[string]any {
		out := []map[string]any{}
		for _, it := range items {
			out = append(out, map[string]any{"key": it.Source + " → " + strings.ToUpper(strings.TrimSpace(it.Control)), "valid_days": it.ValidDays, "production_only": it.ProductionOnly})
		}
		return map[string]any{"items": out}
	}
	fe.Register(engine.Sensitive{
		Kind: vGateEvidence, Area: engine.AreaDevsecops, Perms: []string{"devsecops.admin"}, Default: true, Can: dso,
		Title: fixed("Evidenze del gate"),
		Current: func(ctx context.Context, tx pgx.Tx, _ string) (any, error) {
			items, err := s.dso.EvidenceItemsOf(ctx, tx)
			return evidenceView(items), err
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, _ string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			in, err := decodeRaw[evidencePayload](raw)
			if err != nil {
				return nil, err
			}
			cur, err := s.dso.EvidenceItemsOf(ctx, tx)
			if err != nil {
				return nil, err
			}
			return engine.FieldChanges(evidenceView(cur), evidenceView(in.Items)), nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, _ string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[evidencePayload](raw)
			if err != nil {
				return nil, err
			}
			return s.dso.SaveEvidenceMap(ctx, tx, a, in.Items)
		},
	})

	// --- Matrici dei rischi ------------------------------------------------------------------
	matrixCurrent := func(ctx context.Context, tx pgx.Tx, key string) (*risk.Matrix, error) {
		ms, err := s.risk.Matrices(ctx, tx)
		if err != nil {
			return nil, err
		}
		for _, m := range ms {
			if m.Key == key {
				return m, nil
			}
		}
		return nil, nil
	}
	fe.Register(engine.Sensitive{
		Kind: vRiskMatrix, Area: areaRisk, Perms: []string{risk.PermAdmin}, Default: true,
		Title: nameQ(`select name from risk_matrices where key = $1`),
		Current: func(ctx context.Context, tx pgx.Tx, key string) (any, error) {
			m, err := matrixCurrent(ctx, tx, key)
			if m != nil {
				m.ID = ""
			}
			return m, err
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, key string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			in, err := decodeRaw[risk.Matrix](raw)
			if err != nil {
				return nil, err
			}
			m, err := matrixCurrent(ctx, tx, key)
			if err != nil {
				return nil, err
			}
			if m == nil {
				return []engine.SensitiveChange{{Code: "matrix_created", Params: map[string]any{"name": in.Name}}}, nil
			}
			in.ID, m.ID = "", ""
			return engine.FieldChanges(m, in), nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[risk.Matrix](raw)
			if err != nil {
				return nil, err
			}
			in.Key = key
			return s.risk.SaveMatrix(ctx, tx, a, in)
		},
	})

	// --- Applicabilità delle norme -------------------------------------------------------------
	type decisionsPayload struct {
		Items []grc.Decision `json:"items"`
	}
	// «Cosa cambia» delle decisioni: solo le righe diverse da quelle in vigore, con il nome e la
	// chiave del perimetro e la motivazione (quinta ondata: prima l'approvatore leggeva l'id).
	decisionChanges := func(ctx context.Context, tx pgx.Tx, current json.RawMessage, raw json.RawMessage) ([]engine.SensitiveChange, error) {
		in, err := decodeRaw[decisionsPayload](raw)
		if err != nil {
			return nil, err
		}
		var cur []grc.Decision
		_ = json.Unmarshal(current, &cur)
		out := []engine.SensitiveChange{{Code: "decisions_replaced", Params: map[string]any{"before": len(cur), "after": len(in.Items)}}}
		was := map[string]grc.Decision{}
		for _, d := range cur {
			was[decisionKey(d)] = d
		}
		now := map[string]bool{}
		for _, d := range in.Items {
			now[decisionKey(d)] = true
			if old, ok := was[decisionKey(d)]; ok && old.Status == d.Status && old.Justification == d.Justification {
				continue
			}
			ref, name := scopeNameOf(ctx, tx, d.Scope, d.Target)
			out = append(out, engine.SensitiveChange{Code: "decision", Params: map[string]any{"scope": d.Scope, "target": d.Target,
				"ref": ref, "name": name, "status": d.Status, "justification": d.Justification}})
		}
		for _, d := range cur {
			if now[decisionKey(d)] {
				continue
			}
			ref, name := scopeNameOf(ctx, tx, d.Scope, d.Target)
			out = append(out, engine.SensitiveChange{Code: "decision_removed", Params: map[string]any{"scope": d.Scope, "target": d.Target,
				"ref": ref, "name": name, "status": d.Status}})
		}
		return out, nil
	}
	const decisionsSel = `select coalesce(jsonb_agg(jsonb_build_object('scope', scope_kind, 'target', coalesce(target_element_id, target_org_unit_id)::text,
		'status', status, 'justification', coalesce(justification, '')) order by scope_kind, coalesce(target_element_id, target_org_unit_id)), '[]'::jsonb)
		from applicability where requirement_element_id is null and rule_key is null and `
	fe.Register(engine.Sensitive{
		Kind: vReqApplicability, Area: areaGRC, Perms: []string{grc.PermAdmin}, Default: true,
		Title: nameQ(`select coalesce(f.name || ' ' || r.ref, r.ref) from requirements r join framework_versions v on v.id = r.version_id
			join frameworks f on f.id = v.framework_id where r.id::text = $1`),
		Current: func(ctx context.Context, tx pgx.Tx, key string) (any, error) {
			var cur json.RawMessage
			err := tx.QueryRow(ctx, decisionsSel+`requirement_id::text = $1`, key).Scan(&cur)
			return cur, err
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, key string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			var cur json.RawMessage
			if err := tx.QueryRow(ctx, decisionsSel+`requirement_id::text = $1`, key).Scan(&cur); err != nil {
				return nil, err
			}
			return decisionChanges(ctx, tx, cur, raw)
		},
		Rebase: func(ctx context.Context, tx pgx.Tx, key string, pending, proposed json.RawMessage) (json.RawMessage, error) {
			var cur json.RawMessage
			if err := tx.QueryRow(ctx, decisionsSel+`requirement_id::text = $1`, key).Scan(&cur); err != nil {
				return nil, err
			}
			return rebaseDecisions(cur, pending, proposed)
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[decisionsPayload](raw)
			if err != nil {
				return nil, err
			}
			if err := s.grc.SetRequirementApplicability(ctx, tx, a, key, in.Items); err != nil {
				return nil, err
			}
			return s.grc.Requirement(ctx, tx, a, key)
		},
	})
	const controlID = `(select e.id from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id where sp.key || '-' || e.number = upper($1))`
	fe.Register(engine.Sensitive{
		Kind: vCtrlApplicability, Area: areaGRC, Perms: []string{grc.PermAdmin}, Default: true,
		Title: nameQ(`select e.title from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id where sp.key || '-' || e.number = upper($1)`),
		Current: func(ctx context.Context, tx pgx.Tx, key string) (any, error) {
			var cur json.RawMessage
			err := tx.QueryRow(ctx, decisionsSel+`control_element_id = `+controlID, key).Scan(&cur)
			return cur, err
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, key string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			var cur json.RawMessage
			if err := tx.QueryRow(ctx, decisionsSel+`control_element_id = `+controlID, key).Scan(&cur); err != nil {
				return nil, err
			}
			return decisionChanges(ctx, tx, cur, raw)
		},
		Rebase: func(ctx context.Context, tx pgx.Tx, key string, pending, proposed json.RawMessage) (json.RawMessage, error) {
			var cur json.RawMessage
			if err := tx.QueryRow(ctx, decisionsSel+`control_element_id = `+controlID, key).Scan(&cur); err != nil {
				return nil, err
			}
			return rebaseDecisions(cur, pending, proposed)
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[decisionsPayload](raw)
			if err != nil {
				return nil, err
			}
			return s.grc.SetControlScopes(ctx, tx, a, key, in.Items)
		},
	})

	// --- Pubblicazione di un processo con passi di approvazione -----------------------------
	s.registerProcessPublish()
}

// decisionKey identifica il perimetro di una decisione (tutta l'organizzazione non ha target).
func decisionKey(d grc.Decision) string { return d.Scope + ":" + d.Target }

// scopeNameOf: chiave e nome del perimetro, per «Cosa cambia». Tutta l'organizzazione non ne ha
// (l'interfaccia scrive «a tutta l'organizzazione»); un perimetro sparito resta senza nome.
func scopeNameOf(ctx context.Context, tx pgx.Tx, scope, target string) (ref, name string) {
	switch scope {
	case "tenant", "":
		return "", ""
	case "legal_entity":
		_ = tx.QueryRow(ctx, `select coalesce(code, ''), name from org_units where id::text = $1`, target).Scan(&ref, &name)
	default:
		_ = tx.QueryRow(ctx, `select sp.key || '-' || e.number, e.title from elements e
			join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id where e.id::text = $1`, target).Scan(&ref, &name)
	}
	return ref, name
}

// rebaseDecisions porta sulla proposta in attesa la modifica di quella nuova: le righe che la nuova
// cambia rispetto alla configurazione in vigore (aggiunte, cambiate o tolte) si applicano al
// contenuto in attesa. Se la nuova parte già dal contenuto in attesa il risultato non cambia.
func rebaseDecisions(current, pending, proposed json.RawMessage) (json.RawMessage, error) {
	var cur []grc.Decision
	_ = json.Unmarshal(current, &cur)
	pend, err := decodeRaw[struct {
		Items []grc.Decision `json:"items"`
	}](pending)
	if err != nil {
		return nil, err
	}
	in, err := decodeRaw[struct {
		Items []grc.Decision `json:"items"`
	}](proposed)
	if err != nil {
		return nil, err
	}
	was := map[string]grc.Decision{}
	for _, d := range cur {
		was[decisionKey(d)] = d
	}
	set, drop := map[string]grc.Decision{}, map[string]bool{}
	inNew := map[string]bool{}
	for _, d := range in.Items {
		k := decisionKey(d)
		inNew[k] = true
		if old, ok := was[k]; !ok || old.Status != d.Status || old.Justification != d.Justification {
			set[k] = d
		}
	}
	for _, d := range cur {
		if !inNew[decisionKey(d)] {
			drop[decisionKey(d)] = true
		}
	}
	out := []grc.Decision{}
	seen := map[string]bool{}
	for _, d := range pend.Items {
		k := decisionKey(d)
		if drop[k] || seen[k] {
			continue
		}
		seen[k] = true
		if n, ok := set[k]; ok {
			d = n
		}
		out = append(out, d)
	}
	for _, d := range in.Items {
		k := decisionKey(d)
		if _, ok := set[k]; ok && !seen[k] {
			seen[k] = true
			out = append(out, d)
		}
	}
	return json.Marshal(map[string]any{"items": out})
}

// stageCurrent è lo stato attuale della politica con quello stage: versione e regole. Senza riga
// (la politica nasce alla prima modifica) la versione è 0.
func stageCurrent(ctx context.Context, tx pgx.Tx, stage string) (any, error) {
	var v int
	var rules json.RawMessage
	err := tx.QueryRow(ctx, `select version, rules from approval_policies where stage = $1 and active order by type_id nulls last limit 1`, stage).Scan(&v, &rules)
	if errors.Is(err, pgx.ErrNoRows) {
		return map[string]any{"version": 0}, nil
	}
	return map[string]any{"version": v, "rules": rules}, err
}

// stageChanges: «Cosa cambia» di una politica di stage, con l'anteprima di «Chi approva».
func (s *Server) stageChanges(ctx context.Context, tx pgx.Tx, a engine.Actor, stage string, rules []approval.Rule) ([]engine.SensitiveChange, error) {
	var id string
	var raw json.RawMessage
	err := tx.QueryRow(ctx, `select id::text, rules from approval_policies where stage = $1 and active order by type_id nulls last limit 1`, stage).Scan(&id, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return []engine.SensitiveChange{{Code: "policy_created", Params: map[string]any{"stage": stage}}}, nil
	}
	if err != nil {
		return nil, err
	}
	var pol approval.Policy
	if err := json.Unmarshal(raw, &pol); err != nil {
		return nil, err
	}
	pol.Rules = rules
	pv, err := s.approvals.PreviewPolicy(ctx, tx, a, id, pol)
	if err != nil {
		return nil, err
	}
	return policyChanges(pv.Changes), nil
}

func policyChanges(cs []approval.Change) []engine.SensitiveChange {
	out := make([]engine.SensitiveChange, 0, len(cs))
	for _, c := range cs {
		out = append(out, engine.SensitiveChange{Code: "policy." + c.Code, Params: c.Params})
	}
	return out
}

// registerProcessPublish: la pubblicazione di una bozza che ha fasi con approvazione.
func (s *Server) registerProcessPublish() {
	type draft struct {
		ID, Hash string
		Number   int
		Raw      json.RawMessage
	}
	load := func(ctx context.Context, tx pgx.Tx, key string) (*draft, error) {
		var d draft
		err := tx.QueryRow(ctx, `select v.id::text, v.number, md5(v.definition::text), v.definition from process_versions v
			join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
			where (p.key = $1 or p.id::text = $1) and v.status = 'draft'`, key).Scan(&d.ID, &d.Number, &d.Hash, &d.Raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return &d, err
	}
	approvals := func(raw json.RawMessage) []engine.Transition {
		w, err := engine.DecodeDefinition(raw)
		if err != nil {
			return nil
		}
		var out []engine.Transition
		for _, t := range w.Transitions {
			if t.Approval != "" {
				out = append(out, t)
			}
		}
		return out
	}
	s.fe.Register(engine.Sensitive{
		Kind: vProcessPublish, Area: engine.AreaProcesses, ObjectKind: engine.KindProcess, Default: true,
		Title: func(ctx context.Context, tx pgx.Tx, key string, _ json.RawMessage) string {
			var n string
			if tx.QueryRow(ctx, `select name from process_definitions where key = $1 or id::text = $1`, key).Scan(&n) != nil {
				return key
			}
			return n
		},
		// Sensibile solo se la bozza ha passi di approvazione.
		Applies: func(ctx context.Context, tx pgx.Tx, key string, _ json.RawMessage) (bool, error) {
			d, err := load(ctx, tx, key)
			if err != nil || d == nil {
				return false, err
			}
			return len(approvals(d.Raw)) > 0, nil
		},
		// L'impronta è la bozza: se qualcuno la cambia dopo la proposta, la proposta è superata.
		Current: func(ctx context.Context, tx pgx.Tx, key string) (any, error) {
			d, err := load(ctx, tx, key)
			if err != nil || d == nil {
				return map[string]any{"draft": nil}, err
			}
			return map[string]any{"draft": d.ID, "number": d.Number, "hash": d.Hash}, nil
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, key string, _ json.RawMessage) ([]engine.SensitiveChange, error) {
			d, err := load(ctx, tx, key)
			if err != nil || d == nil {
				return nil, err
			}
			var inForce int
			_ = tx.QueryRow(ctx, `select coalesce(max(v.number), 0) from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
				where (p.key = $1 or p.id::text = $1) and v.status = 'published'`, key).Scan(&inForce)
			out := []engine.SensitiveChange{{Code: "process_publish", Params: map[string]any{"version": d.Number, "in_force": inForce}}}
			for _, t := range approvals(d.Raw) {
				out = append(out, engine.SensitiveChange{Code: "process_approval", Params: map[string]any{"to": t.To, "approval": t.Approval}})
			}
			return out, nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			body, err := decodeRaw[publishBody](raw)
			if err != nil {
				return nil, err
			}
			in, err := body.input()
			if err != nil {
				return nil, err
			}
			out, problems, err := s.eng.PublishWith(ctx, tx, a, key, in)
			if err != nil {
				return nil, &problemsErr{err: err, problems: problems}
			}
			return map[string]any{"process": out, "problems": problems}, nil
		},
	})
}
