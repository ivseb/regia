package requirements

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/rbac"
)

// BulkCounts dice quanto può fare in blocco chi guarda: un'azione senza niente da fare non si propone. I controlli del
// processo sui singoli requisiti li dice l'anteprima.
type BulkCounts struct {
	Accept int `json:"accept"` // requisiti da accettare
	Ready  int `json:"ready"`  // celle da segnare come realizzate
	Verify int `json:"verify"` // celle pronte da verificare, che non chiedono una prova precisa
}

// BulkCounts conta le righe su cui la persona può agire in blocco, nello stesso perimetro di BulkAction.
func (s *Service) BulkCounts(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, withRequests bool) (*BulkCounts, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	sc, err := s.bulkScopeOf(ctx, tx, actor, el, withRequests)
	if err != nil {
		return nil, err
	}
	rows, err := reqsql.New(tx).BulkPending(ctx, reqsql.BulkPendingParams{ProjectID: sc.project, RequestIds: sc.requests, TargetID: sc.target, MemberID: actor.MemberID})
	if err != nil {
		return nil, err
	}
	var ids []string
	byVersion := map[string][]string{}
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.Stage == StageProposed {
			byVersion[r.ProcessVersionID] = append(byVersion[r.ProcessVersionID], r.ID)
		}
	}
	owned, err := engine.HasRoleAmong(ctx, tx, ids, actor.MemberID, []string{RoleOwner})
	if err != nil {
		return nil, err
	}
	checked, err := engine.HasRoleAmong(ctx, tx, ids, actor.MemberID, []string{RoleVerifier})
	if err != nil {
		return nil, err
	}
	out := &BulkCounts{}
	writes, admin := actor.Has(rbac.ElementWrite), engine.ActsAsAdmin(actor)
	for _, r := range rows {
		if r.Stage != StageProposed {
			if writes || slices.Contains(owned, r.ID) {
				out.Ready += int(r.Open)
			} else {
				out.Ready += int(r.OpenMine)
			}
		}
		switch {
		case proofNeeded(r.Method) != "":
		case admin:
			out.Verify += int(r.ToVerify)
		case slices.Contains(checked, r.ID):
			out.Verify += int(r.ToVerify - r.ToVerifyMine)
		}
	}
	for _, list := range byVersion {
		n, err := s.acceptable(ctx, tx, actor, list)
		if err != nil {
			return nil, err
		}
		out.Accept += n
	}
	return out, nil
}

// acceptable conta i requisiti proposti, tutti della stessa versione di processo, che la persona può accettare: il
// passaggio, e i ruoli che lo possono fare, sono gli stessi per tutti.
func (s *Service) acceptable(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string) (int, error) {
	el, err := s.eng.Get(ctx, tx, reader(actor.MemberID), ids[0])
	if err != nil {
		return 0, err
	}
	phase, err := s.phaseFor(ctx, tx, el, ActionStage, StageAccepted)
	if err != nil || phase == "" {
		return 0, err
	}
	flow, err := s.eng.FlowOf(ctx, tx, el)
	if err != nil {
		return 0, err
	}
	i := slices.IndexFunc(flow.W.Transitions, func(t engine.Transition) bool {
		return !t.System && strings.EqualFold(t.To, phase) && slices.ContainsFunc(t.From, func(f string) bool { return f == "*" || strings.EqualFold(f, el.State) })
	})
	switch {
	case i < 0:
		return 0, nil
	case engine.ActsAsAdmin(actor):
		return len(ids), nil
	case len(flow.W.Transitions[i].Roles) == 0:
		if ok, err := s.eng.WriteBySpace(ctx, tx, actor, el); err != nil || !ok {
			return 0, err
		}
		return len(ids), nil
	}
	mine, err := engine.HasRoleAmong(ctx, tx, ids, actor.MemberID, flow.W.Transitions[i].Roles)
	return len(mine), err
}
