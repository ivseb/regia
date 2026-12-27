package approval

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
	"regia/internal/platform/sqlval"
)

func hasIndependent(rule Rule) bool {
	return slices.ContainsFunc(rule.Steps, func(s Step) bool { return s.Independent })
}

// bindIndependent è comune ad anteprima e richiesta. Non modifica i passi della
// politica condivisa fra le fasi. Esclude anche il gruppo che attesta la
// realizzazione nel primo passo, non solo il suo eventuale firmatario.
func bindIndependent(ctx context.Context, tx pgx.Tx, projectID, phaseID string, rule *Rule) error {
	if !hasIndependent(*rule) {
		return nil
	}
	if phaseID == "" {
		return engine.Invalid("phase", "Per la verifica indipendente serve una fase del piano.")
	}
	workers, err := approvalsql.New(tx).PhaseContributors(ctx, approvalsql.PhaseContributorsParams{ProjectID: projectID, PhaseID: phaseID})
	if err != nil {
		return err
	}
	rule.Steps = slices.Clone(rule.Steps)
	for i, st := range rule.Steps {
		if st.Independent {
			rule.Steps[i].excluded = append([]string{}, workers...)
		}
		if i != 0 || st.Independent || len(rule.Steps) == 1 {
			continue
		}
		for _, a := range st.Approvers {
			var ids []string
			var err error
			switch {
			case a.Group != "":
				ids, err = engine.GroupMembers(ctx, tx, a.Group)
			case a.Role != "":
				ids, _, err = engine.RoleHolders(ctx, tx, projectID, []string{a.Role})
			case a.Member != "":
				ids = []string{a.Member}
			}
			if err != nil {
				return err
			}
			workers = append(workers, ids...)
		}
	}
	return nil
}

// Chi apre una richiesta non la approva.
//
// Chi apre una richiesta (business_request) non ne è lo sponsor e non decide né il suo passaggio di fase né il suo
// budget, anche quando in approvazione li manda un altro: altrimenti chiederebbe e concederebbe i soldi da solo.
// L'organizzazione può permetterlo (separation.OpenerMaySign), e con una sola persona attiva la regola non vale. La
// regola sulle richieste di approvazione già aperte è in approval_requesters_barred (migrazione 0630); qui ci sono
// la nomina dello sponsor e l'anteprima, che vengono prima.

const requestType = "business_request"

// OpenerMaySign dice se chi apre una richiesta può anche esserne lo sponsor e approvarla.
func OpenerMaySign(ctx context.Context, tx pgx.Tx) (bool, error) {
	return approvalsql.New(tx).OpenerMaySign(ctx)
}

// CheckSponsor rifiuta come sponsor la persona che ha aperto la richiesta, se l'organizzazione non lo permette. Chi
// amministra può indicare sé stesso, perché decide d'ufficio con un motivo; non un altro che l'ha aperta: uno sponsor
// che non può firmare fermerebbe la richiesta.
func CheckSponsor(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, field, memberID string) error {
	if memberID == "" || el.TypeKey != requestType || sqlval.Deref(el.ReporterID) != memberID ||
		engine.ActsAsAdmin(actor) && memberID == actor.MemberID {
		return nil
	}
	allowed, err := OpenerMaySign(ctx, tx)
	if err != nil || allowed {
		return err
	}
	return engine.InvalidCode("validation.sponsor_opener", field,
		"chi ha aperto la richiesta non può esserne lo sponsor: approverebbe da solo il budget che chiede. Scegli un'altra persona")
}

// barredFrom: chi non potrà decidere l'approvazione che l'attore sta per chiedere. subject è il soggetto della
// richiesta o la fase della politica: i trasferimenti di budget li decide chi risponde delle aree, non lo sponsor.
func barredFrom(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, subject string) ([]string, error) {
	opener := sqlval.Deref(el.ReporterID)
	if el.TypeKey != requestType || opener == "" || subject == AreaTransfer || subject == "@"+AreaTransfer {
		return []string{actor.MemberID}, nil
	}
	allowed, err := OpenerMaySign(ctx, tx)
	switch {
	case err != nil:
		return nil, err
	case !allowed:
		return []string{actor.MemberID, opener}, nil
	case opener == actor.MemberID:
		return nil, nil
	}
	return []string{actor.MemberID}, nil
}

// withoutOpeners toglie da chi può decidere le approvazioni aperte chi ha aperto la richiesta e non la può approvare:
// se era l'unico, l'approvazione è ferma. Chi ha chiesto l'approvazione l'elenco l'ha già tolto.
func withoutOpeners(ctx context.Context, tx pgx.Tx, items []OpenItem) error {
	byID := map[string]*OpenItem{}
	ids := make([]string, 0, len(items))
	for i := range items {
		if items[i].ElementID != "" && items[i].Deciders > 0 {
			byID[items[i].RequestID] = &items[i]
			ids = append(ids, items[i].RequestID)
		}
	}
	steps, err := approvalsql.New(tx).ActiveStepsOfBarredOpeners(ctx, ids)
	if err != nil {
		return err
	}
	for _, st := range steps {
		ok, _, err := mayDecideRaw(ctx, tx, st.StepID, st.OpenerID)
		if err != nil {
			return err
		}
		if it := byID[st.RequestID]; ok && it.Deciders > 0 {
			it.Deciders--
		}
	}
	return nil
}
