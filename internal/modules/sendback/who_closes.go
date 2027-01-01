package sendback

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/sendback/internal/sendbacksql"
	"regia/internal/platform/rbac"
)

const (
	// OutcomeNotFeasible: il progetto torna alla richiesta perché così non si può fare.
	OutcomeNotFeasible = "not_feasible"
	// OutcomeCloseProposed: chi guida il progetto propone di chiuderlo.
	OutcomeCloseProposed = "close_proposed"

	// ClosePropose: chi guarda propone la chiusura e il business decide.
	ClosePropose = "propose"
	// CloseDirect: chi guarda chiude da sé.
	CloseDirect = "direct"
)

// CloseMode dice se chi guarda chiude il progetto da sé o lo propone al business, e perché: business (decide il business),
// setting (l'organizzazione ha scelto così), no_request, nobody (nessuno parla per il business), decider (è chi decide per il
// business), finance, admin.
type CloseMode struct {
	Mode string `json:"mode"`
	Why  string `json:"why"`
	// Deciders: chi decide per il business.
	Deciders []string `json:"deciders"`
}

// closeMode applica la scelta dell'organizzazione a chi guarda. Senza una richiesta aperta, o se nessuno può decidere per il
// business, non c'è a chi proporre: si chiude direttamente.
func (s *Service) closeMode(ctx context.Context, tx pgx.Tx, a engine.Actor, reqs []projectRequest) (CloseMode, error) {
	direct := func(why string) CloseMode { return CloseMode{Mode: CloseDirect, Why: why, Deciders: []string{}} }
	set, err := s.GetSettings(ctx, tx)
	if err != nil {
		return direct(""), err
	}
	if !set.BusinessCloses {
		return direct("setting"), nil
	}
	i := slices.IndexFunc(reqs, func(r projectRequest) bool { return open(r.Element) })
	if i < 0 {
		return direct("no_request"), nil
	}
	req := reqs[i].Element
	can, byAdmin, err := s.canDecide(ctx, tx, a, req)
	switch {
	case err != nil:
		return direct(""), err
	case can && !byAdmin:
		return direct("decider"), nil
	case byAdmin:
		return direct("admin"), nil
	case a.Has(rbac.FinanceWrite):
		return direct("finance"), nil
	}
	_, names, err := s.deciders(ctx, tx, req)
	if err != nil {
		return direct(""), err
	}
	if len(names) == 0 {
		return direct("nobody"), nil
	}
	return CloseMode{Mode: ClosePropose, Why: "business", Deciders: names}, nil
}

// deciders: chi può decidere per il business sulla richiesta, tra le persone attive.
func (s *Service) deciders(ctx context.Context, tx pgx.Tx, req *engine.Element) (ids, names []string, err error) {
	ids, _, err = engine.RoleHolders(ctx, tx, req.ID, businessRoles)
	if err != nil {
		return nil, nil, err
	}
	if req.ReporterID != nil {
		ids = append(ids, *req.ReporterID)
	}
	rows, err := sendbacksql.New(tx).ActiveMembers(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	ids = nil
	for _, r := range rows {
		ids, names = append(ids, r.ID), append(names, r.DisplayName)
	}
	return ids, names, nil
}

// mayAsk controlla che chi guarda possa riportare il progetto al business, o proporgli di chiuderlo.
func (s *Service) mayAsk(ctx context.Context, tx pgx.Tx, a engine.Actor, pj *engine.Element, closing bool) error {
	reqs, err := s.requestsOf(ctx, tx, pj.ID)
	if err != nil {
		return err
	}
	var ok bool
	if closing {
		ok, err = s.canFree(ctx, tx, a, pj, reqs)
	} else {
		ok, err = s.canReturn(ctx, tx, a, pj.ID)
	}
	switch {
	case err != nil:
		return err
	case !ok:
		return engine.ErrForbidden
	case open(pj) || (closing && leftBehind(pj, reqs)):
		return nil
	}
	return errProjectClosed()
}

func errProjectClosed() error {
	return engine.InvalidCode("validation.sendback.project_closed", "project", "il progetto è già chiuso o annullato")
}

// leftBehind: il progetto è annullato ma la richiesta di cui portava i soldi è ancora aperta, e non prosegue con altri progetti.
func leftBehind(pj *engine.Element, reqs []projectRequest) bool {
	return pj.StateCategory == "cancelled" && slices.ContainsFunc(reqs, func(r projectRequest) bool { return r.carries && open(r.Element) && !r.othersOpen })
}

// sendToBusiness porta la richiesta nella fase di ritorno e avvisa chi decide; dice la fase in cui resta. Una proposta di
// chiusura non ha bisogno di una fase sua: se manca, o il processo non ci arriva da qui, la richiesta resta dov'è.
func (s *Service) sendToBusiness(ctx context.Context, tx pgx.Tx, a engine.Actor, req *engine.Element, to string, in CreateInput, alts []Alternative) (string, error) {
	comment := "Non fattibile così: " + in.Reason
	if in.Close {
		comment = "Proposta di chiudere il progetto: " + in.Reason
	}
	if len(alts) > 0 {
		comment += "\nAlternative:" + summary(alts)
	}
	if to != "" && !strings.EqualFold(req.State, to) {
		err := s.move(ctx, tx, a, req, to, comment)
		var ve *engine.ValidationError
		switch {
		case err == nil:
		case in.Close && errors.As(err, &ve):
			to = req.State
		default:
			return "", err
		}
	} else {
		to = req.State
	}
	if !in.Close {
		return to, nil
	}
	ids, _, err := s.deciders(ctx, tx, req)
	if err != nil {
		return "", err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindBudget, ElementID: req.ID, ActorID: a.MemberID, Members: ids},
		closeNotice{Event: notify.CloseProposedEvent, Note: in.Reason})
	return to, err
}

// SetBusinessCloses sceglie chi decide la chiusura di un progetto che ha una richiesta. Chi configura i processi.
func (s *Service) SetBusinessCloses(ctx context.Context, tx pgx.Tx, a engine.Actor, on bool) error {
	if err := engine.RequireConfigure(ctx, tx, a, engine.AreaProcesses, "", ""); err != nil {
		return err
	}
	if err := sendbacksql.New(tx).SaveBusinessCloses(ctx, sendbacksql.SaveBusinessClosesParams{BusinessCloses: on, UpdatedBy: memberOf(a)}); err != nil {
		return err
	}
	return recordSettings(ctx, tx, a, closesAudit{BusinessCloses: on})
}
