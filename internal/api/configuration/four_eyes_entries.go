package configuration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/grc"
	"regia/internal/modules/requirements"
	"regia/internal/modules/risk"
)

// VApprovalPolicy identifica le modifiche alle politiche di approvazione soggette al controllo dei quattro occhi.
const (
	VApprovalPolicy    = "approval_policy"
	VApprovalStage     = "approval_stage_policy"
	VRiskAcceptance    = "risk_acceptance_policy"
	VRiskMatrix        = "risk_matrix"
	VReqException      = "requirement_exception_policy"
	VVulnException     = "vuln_exception_policy"
	VGateApprovers     = "gate_approvers"
	VGatePolicy        = "gate_policy"
	VGatePolicyDelete  = "gate_policy_delete"
	VGateEvidence      = "gate_evidence_map"
	VReqApplicability  = "requirement_applicability"
	VCtrlApplicability = "control_applicability"
	VProcessPublish    = "process_publish"

	areaRisk = "risk"
	areaGRC  = "grc"
)

// rulesPayload è l'input delle rotte che riscrivono una politica con le sole regole.
type rulesPayload struct {
	Rules []approval.Rule `json:"rules"`
}

// policyPayload è il contenuto di una politica di approvazione proposta.
type policyPayload struct {
	Version int             `json:"version"`
	Rules   approval.Policy `json:"rules"`
}

// stagePayload è il contenuto di una politica nuova per una fase.
type stagePayload struct {
	Stage string          `json:"stage"`
	Rules approval.Policy `json:"rules"`
}

// approversPayload è l'elenco proposto degli approvatori degli override del gate.
type approversPayload struct {
	Approvers []devsecops.GateApprover `json:"approvers"`
}

// evidencePayload è la mappa proposta delle evidenze del gate.
type evidencePayload struct {
	Items []devsecops.EvidenceMapItem `json:"items"`
}

// decisionsPayload è l'elenco proposto delle decisioni di applicabilità.
type decisionsPayload struct {
	Items []grc.Decision `json:"items"`
}

// sensitiveNameOf dà il titolo di una voce con il nome letto dal suo modulo; se non lo trova resta la chiave.
func sensitiveNameOf(look func(ctx context.Context, tx pgx.Tx, key string) (string, error)) func(ctx context.Context, tx pgx.Tx, key string, _ json.RawMessage) string {
	return func(ctx context.Context, tx pgx.Tx, key string, _ json.RawMessage) string {
		n, err := look(ctx, tx, key)
		if err != nil {
			return key
		}
		return n
	}
}

// fixedTitle dà un titolo costante alla voce sensibile.
func fixedTitle(name string) func(context.Context, pgx.Tx, string, json.RawMessage) string {
	return func(context.Context, pgx.Tx, string, json.RawMessage) string { return name }
}

// permOnly ammette chi ha almeno uno dei permessi indicati.
func permOnly(perms ...string) func(context.Context, pgx.Tx, engine.Actor, string) (bool, error) {
	return func(_ context.Context, _ pgx.Tx, a engine.Actor, _ string) (bool, error) {
		for _, p := range perms {
			if a.Has(p) {
				return true, nil
			}
		}
		return false, nil
	}
}

func (s *Server) registerSensitive() {
	s.registerSensitiveApprovals()
	s.registerSensitiveRulePolicies()
	s.registerSensitiveGateApprovers()
	s.registerSensitiveGatePolicies()
	s.registerSensitiveGateEvidence()
	s.registerSensitiveRiskMatrix()
	s.registerSensitiveApplicability()
	// --- Pubblicazione di un processo con passi di approvazione -----------------------------
	s.registerProcessPublish()
}

// approvalPerms sono i permessi di chi amministra un iter di approvazione di una qualunque area.
var approvalPerms = []string{"process.admin", "finance.write", "risk.admin", "devsecops.admin", "requirements.admin"}

// registerSensitiveApprovals registra le politiche di approvazione e quelle create per fase.
func (s *Server) registerSensitiveApprovals() {
	s.FourEyes.Register(engine.Sensitive{
		Kind: VApprovalPolicy, Area: engine.AreaApprovals, ObjectKind: engine.KindApprovalPolicy, Perms: approvalPerms, Default: true,
		Can: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string) (bool, error) {
			d, err := s.Approvals.PolicyByID(ctx, tx, a, key)
			if errors.Is(err, engine.ErrForbidden) || errors.Is(err, engine.ErrNotFound) {
				return false, nil
			}
			return err == nil && d.CanEdit, err
		},
		Title: sensitiveNameOf(approval.PolicyName),
		Current: func(ctx context.Context, tx pgx.Tx, key string) (any, error) {
			if !engine.IsUUID(key) {
				return nil, engine.ErrNotFound
			}
			v, err := approval.PolicyCurrentVersion(ctx, tx, key)
			if err != nil {
				return nil, engine.ErrNotFound
			}
			return versionOut{Version: v}, nil
		},
		Changes: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			in, err := decodeRaw[policyPayload](raw)
			if err != nil {
				return nil, err
			}
			pv, err := s.Approvals.PreviewPolicy(ctx, tx, a, key, in.Rules)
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
			return s.Approvals.SavePolicy(ctx, tx, a, key, in.Version, in.Rules)
		},
	})
	s.FourEyes.Register(engine.Sensitive{
		Kind: VApprovalStage, Area: engine.AreaApprovals, ObjectKind: "", Perms: approvalPerms, Default: true,
		Can: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string) (bool, error) {
			scope, err := engine.LoadConfigScope(ctx, tx, a)
			if err != nil {
				return false, err
			}
			return approval.CanAdministerIn(scope, a, "", key, "", ""), nil
		},
		Title:   fixedTitle(""),
		Current: approval.StageCurrent,
		Changes: func(_ context.Context, _ pgx.Tx, _ engine.Actor, key string, _ json.RawMessage) ([]engine.SensitiveChange, error) {
			return []engine.SensitiveChange{{Code: "policy_created", Params: map[string]any{"stage": key}}}, nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[stagePayload](raw)
			if err != nil {
				return nil, err
			}
			return s.Approvals.CreateStagePolicy(ctx, tx, a, key, in.Rules)
		},
	})

}

func (s *Server) registerStageKind(kind, area, objKind, stage string, perms []string, can func(context.Context, pgx.Tx, engine.Actor, string) (bool, error),
	title string, apply func(ctx context.Context, tx pgx.Tx, a engine.Actor, rules []approval.Rule) (any, error)) {
	s.FourEyes.Register(engine.Sensitive{
		Kind: kind, Area: area, ObjectKind: objKind, Perms: perms, Default: true, Can: can,
		Title: fixedTitle(title),
		Current: func(ctx context.Context, tx pgx.Tx, _ string) (any, error) {
			return approval.StageCurrent(ctx, tx, stage)
		},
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

// registerSensitiveRulePolicies registra le politiche con le sole regole: rischi, deroghe e vulnerabilità.
func (s *Server) registerSensitiveRulePolicies() {
	s.registerStageKind(VRiskAcceptance, areaRisk, "", risk.PolicyAcceptance, []string{risk.PermAdmin}, nil, "Accettazione dei rischi",
		func(ctx context.Context, tx pgx.Tx, a engine.Actor, rules []approval.Rule) (any, error) {
			return s.Risk.UpdatePolicy(ctx, tx, a, rules)
		})
	s.registerStageKind(VReqException, engine.AreaRequirements, "", requirements.PolicyException, nil, nil, "Deroghe ai requisiti",
		func(ctx context.Context, tx pgx.Tx, a engine.Actor, rules []approval.Rule) (any, error) {
			return s.Requirements.UpdatePolicy(ctx, tx, a, rules)
		})
	// DevSecOps: i moduli controllano il solo permesso devsecops.admin; chi approva ha lo stesso.
	dso := permOnly("devsecops.admin")
	s.registerStageKind(VVulnException, engine.AreaDevsecops, "", devsecops.PolicyVulnException, []string{"devsecops.admin"}, dso, "Eccezioni sulle vulnerabilità",
		func(ctx context.Context, tx pgx.Tx, a engine.Actor, rules []approval.Rule) (any, error) {
			return s.DevSecOps.UpdateExceptionPolicy(ctx, tx, a, rules)
		})

}

// registerSensitiveGateApprovers registra gli approvatori degli override del gate.
func (s *Server) registerSensitiveGateApprovers() {
	dso := permOnly("devsecops.admin")
	s.FourEyes.Register(engine.Sensitive{
		Kind: VGateApprovers, Area: engine.AreaDevsecops, Perms: []string{"devsecops.admin"}, Default: true, Can: dso,
		Title: fixedTitle("Approvatori degli override del gate"),
		Current: func(ctx context.Context, tx pgx.Tx, _ string) (any, error) {
			return approval.StageCurrent(ctx, tx, "@gate_override")
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, _ string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			in, err := decodeRaw[approversPayload](raw)
			if err != nil {
				return nil, err
			}
			cur, err := s.DevSecOps.ApproversOf(ctx, tx)
			if err != nil {
				return nil, err
			}
			names := func(l []devsecops.GateApprover) []string {
				out := []string{}
				for _, x := range l {
					n := x.Name
					if n == "" && x.Member != "" {
						n, _ = engine.MemberDisplayName(ctx, tx, x.Member)
					}
					if n == "" && x.Role != "" {
						n, _ = engine.StakeholderRoleName(ctx, tx, x.Role)
					}
					out = append(out, n)
				}
				return out
			}
			return engine.FieldChanges(approversOut[string]{Approvers: names(cur)}, approversOut[string]{Approvers: names(in.Approvers)}), nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, _ string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[approversPayload](raw)
			if err != nil {
				return nil, err
			}
			out, err := s.DevSecOps.SaveApprovers(ctx, tx, a, in.Approvers)
			return approversOut[devsecops.GateApprover]{Approvers: out}, err
		},
	})

}

// registerSensitiveGatePolicies registra la politica del gate per ambiente e la sua cancellazione.
func (s *Server) registerSensitiveGatePolicies() {
	dso := permOnly("devsecops.admin")
	gateCurrent := func(ctx context.Context, tx pgx.Tx, env string) (any, error) {
		return s.DevSecOps.GatePolicyOf(ctx, tx, env)
	}
	s.FourEyes.Register(engine.Sensitive{
		Kind: VGatePolicy, Area: engine.AreaDevsecops, Perms: []string{"devsecops.admin"}, Default: true, Can: dso,
		Title:   func(_ context.Context, _ pgx.Tx, key string, _ json.RawMessage) string { return key },
		Current: gateCurrent,
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, key string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			in, err := decodeRaw[devsecops.GatePolicy](raw)
			if err != nil {
				return nil, err
			}
			cur, err := s.DevSecOps.GatePolicyOf(ctx, tx, key)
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
			return s.DevSecOps.SaveGatePolicy(ctx, tx, a, key, in)
		},
	})
	s.FourEyes.Register(engine.Sensitive{
		Kind: VGatePolicyDelete, Area: engine.AreaDevsecops, Perms: []string{"devsecops.admin"}, Default: true, Can: dso,
		Title:   func(_ context.Context, _ pgx.Tx, key string, _ json.RawMessage) string { return key },
		Current: gateCurrent,
		Changes: func(_ context.Context, _ pgx.Tx, _ engine.Actor, key string, _ json.RawMessage) ([]engine.SensitiveChange, error) {
			return []engine.SensitiveChange{{Code: "gate_policy_deleted", Params: map[string]any{"environment": key}}}, nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, _ json.RawMessage) (any, error) {
			return nil, s.DevSecOps.DeleteGatePolicy(ctx, tx, a, key)
		},
	})
}

// registerSensitiveGateEvidence registra la mappa delle evidenze del gate.
func (s *Server) registerSensitiveGateEvidence() {
	dso := permOnly("devsecops.admin")
	evidenceView := func(items []devsecops.EvidenceMapItem) itemsOut[evidenceRowOut] {
		out := []evidenceRowOut{}
		for _, it := range items {
			out = append(out, evidenceRowOut{Key: it.Source + " → " + strings.ToUpper(strings.TrimSpace(it.Control)), ValidDays: it.ValidDays, ProductionOnly: it.ProductionOnly})
		}
		return itemsOut[evidenceRowOut]{Items: out}
	}
	s.FourEyes.Register(engine.Sensitive{
		Kind: VGateEvidence, Area: engine.AreaDevsecops, Perms: []string{"devsecops.admin"}, Default: true, Can: dso,
		Title: fixedTitle("Evidenze del gate"),
		Current: func(ctx context.Context, tx pgx.Tx, _ string) (any, error) {
			items, err := s.DevSecOps.EvidenceItemsOf(ctx, tx)
			return evidenceView(items), err
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, _ string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			in, err := decodeRaw[evidencePayload](raw)
			if err != nil {
				return nil, err
			}
			cur, err := s.DevSecOps.EvidenceItemsOf(ctx, tx)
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
			return s.DevSecOps.SaveEvidenceMap(ctx, tx, a, in.Items)
		},
	})

}

// registerSensitiveRiskMatrix registra le matrici dei rischi.
func (s *Server) registerSensitiveRiskMatrix() {
	matrixCurrent := func(ctx context.Context, tx pgx.Tx, key string) (*risk.Matrix, error) {
		ms, err := s.Risk.Matrices(ctx, tx)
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
	s.FourEyes.Register(engine.Sensitive{
		Kind: VRiskMatrix, Area: areaRisk, Perms: []string{risk.PermAdmin}, Default: true,
		Title: sensitiveNameOf(risk.MatrixName),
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
			return s.Risk.SaveMatrix(ctx, tx, a, in)
		},
	})

}

// registerSensitiveApplicability registra le decisioni di applicabilità di norme e controlli.
func (s *Server) registerSensitiveApplicability() {
	s.FourEyes.Register(engine.Sensitive{
		Kind: VReqApplicability, Area: areaGRC, Perms: []string{grc.PermAdmin}, Default: true,
		Title: sensitiveNameOf(grc.RequirementLabel),
		Current: func(ctx context.Context, tx pgx.Tx, key string) (any, error) {
			return grc.RequirementDecisions(ctx, tx, key)
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, key string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			cur, err := grc.RequirementDecisions(ctx, tx, key)
			if err != nil {
				return nil, err
			}
			return decisionChanges(ctx, tx, cur, raw)
		},
		Rebase: func(ctx context.Context, tx pgx.Tx, key string, pending, proposed json.RawMessage) (json.RawMessage, error) {
			cur, err := grc.RequirementDecisions(ctx, tx, key)
			if err != nil {
				return nil, err
			}
			return rebaseDecisions(cur, pending, proposed)
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[decisionsPayload](raw)
			if err != nil {
				return nil, err
			}
			if err := s.GRC.SetRequirementApplicability(ctx, tx, a, key, in.Items); err != nil {
				return nil, err
			}
			return s.GRC.Requirement(ctx, tx, a, key)
		},
	})
	s.FourEyes.Register(engine.Sensitive{
		Kind: VCtrlApplicability, Area: areaGRC, Perms: []string{grc.PermAdmin}, Default: true,
		Title: sensitiveNameOf(grc.ControlTitle),
		Current: func(ctx context.Context, tx pgx.Tx, key string) (any, error) {
			return grc.ControlDecisions(ctx, tx, key)
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, key string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			cur, err := grc.ControlDecisions(ctx, tx, key)
			if err != nil {
				return nil, err
			}
			return decisionChanges(ctx, tx, cur, raw)
		},
		Rebase: func(ctx context.Context, tx pgx.Tx, key string, pending, proposed json.RawMessage) (json.RawMessage, error) {
			cur, err := grc.ControlDecisions(ctx, tx, key)
			if err != nil {
				return nil, err
			}
			return rebaseDecisions(cur, pending, proposed)
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[decisionsPayload](raw)
			if err != nil {
				return nil, err
			}
			return s.GRC.SetControlScopes(ctx, tx, a, key, in.Items)
		},
	})

}

// «Cosa cambia» delle decisioni: solo le righe diverse da quelle in vigore, con il nome e la
// chiave del perimetro e la motivazione (prima l'approvatore leggeva l'id).
func decisionChanges(ctx context.Context, tx pgx.Tx, current json.RawMessage, raw json.RawMessage) ([]engine.SensitiveChange, error) {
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
		ref, name := grc.ScopeName(ctx, tx, d.Scope, d.Target)
		out = append(out, engine.SensitiveChange{Code: "decision", Params: map[string]any{"scope": d.Scope, "target": d.Target,
			"ref": ref, "name": name, "status": d.Status, "justification": d.Justification}})
	}
	for _, d := range cur {
		if now[decisionKey(d)] {
			continue
		}
		ref, name := grc.ScopeName(ctx, tx, d.Scope, d.Target)
		out = append(out, engine.SensitiveChange{Code: "decision_removed", Params: map[string]any{"scope": d.Scope, "target": d.Target,
			"ref": ref, "name": name, "status": d.Status}})
	}
	return out, nil
}

// decisionKey identifica il perimetro di una decisione (tutta l'organizzazione non ha target).
func decisionKey(d grc.Decision) string { return d.Scope + ":" + d.Target }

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
	return json.Marshal(itemsOut[grc.Decision]{Items: out})
}

// stageChanges: «Cosa cambia» di una politica di stage, con l'anteprima di «Chi approva».
func (s *Server) stageChanges(ctx context.Context, tx pgx.Tx, a engine.Actor, stage string, rules []approval.Rule) ([]engine.SensitiveChange, error) {
	id, raw, err := approval.ActiveStagePolicy(ctx, tx, stage)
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
	pv, err := s.Approvals.PreviewPolicy(ctx, tx, a, id, pol)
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
	load := engine.LoadProcessDraft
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
	s.FourEyes.Register(engine.Sensitive{
		Kind: VProcessPublish, Area: engine.AreaProcesses, ObjectKind: engine.KindProcess, Default: true,
		Title: func(ctx context.Context, tx pgx.Tx, key string, _ json.RawMessage) string {
			n, err := engine.ProcessName(ctx, tx, key)
			if err != nil {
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
				return processDraftOut{}, err
			}
			return processDraftOut{Draft: &d.ID, Number: &d.Number, Hash: &d.Hash}, nil
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, key string, _ json.RawMessage) ([]engine.SensitiveChange, error) {
			d, err := load(ctx, tx, key)
			if err != nil || d == nil {
				return nil, err
			}
			inForce, _ := engine.PublishedProcessNumber(ctx, tx, key)
			out := []engine.SensitiveChange{{Code: "process_publish", Params: map[string]any{"version": d.Number, "in_force": inForce}}}
			for _, t := range approvals(d.Raw) {
				out = append(out, engine.SensitiveChange{Code: "process_approval", Params: map[string]any{"to": t.To, "approval": t.Approval}})
			}
			return out, nil
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			body, err := decodeRaw[PublishBody](raw)
			if err != nil {
				return nil, err
			}
			in, err := body.Input()
			if err != nil {
				return nil, err
			}
			out, problems, err := s.Engine.PublishWith(ctx, tx, a, key, in)
			if err != nil {
				return nil, &ProblemsErr{Err: err, Problems: problems}
			}
			return processPublishOut{Process: out, Problems: problems}, nil
		},
	})
}
