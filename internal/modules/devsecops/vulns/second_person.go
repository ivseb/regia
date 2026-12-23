package vulns

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/sqlval"
)

// Dire che un problema non conta lo toglie dal lavoro da fare e dai controlli prima del rilascio. Sopra la soglia di
// VulnPolicy.SecondPerson non basta una persona: finché un'altra non conferma, il problema resta aperto.

// Che cosa si conferma.
const (
	ClosureStatement     = "statement"      // una dichiarazione «non ci riguarda»
	ClosureFalsePositive = "false_positive" // un falso positivo
)

// holdForSecondPerson toglie dai falsi positivi da segnare quelli che aspettano una seconda persona e ne registra la
// richiesta. Restituisce i problemi rimasti e quanti aspettano.
func (s *Service) holdForSecondPerson(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string, action, note string) ([]string, int, error) {
	if action != "false_positive" || note == "" || len(ids) == 0 {
		return ids, 0, nil
	}
	q := vulnsql.New(tx)
	held, err := q.FindingsNeedingSecondPerson(ctx, vulnsql.FindingsNeedingSecondPersonParams{Ids: ids, Now: s.NowUTC()})
	if err != nil || len(held) == 0 {
		return ids, 0, err
	}
	if err := q.RequestFalsePositive(ctx, vulnsql.RequestFalsePositiveParams{Ids: held, Note: note, MemberID: sqlval.OptionalString(actor.MemberID), Now: s.NowUTC()}); err != nil {
		return nil, 0, err
	}
	rows, err := q.FindingApplications(ctx, held)
	if err != nil {
		return nil, 0, err
	}
	told := map[string]bool{}
	for _, r := range rows {
		app := sqlval.Deref(r.ApplicationID)
		if app == "" || told[app] {
			continue
		}
		told[app] = true
		if err := s.tellSecurity(ctx, tx, actor, app); err != nil {
			return nil, 0, err
		}
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return slices.Contains(held, id) }), len(held), nil
}

type closureNotice struct {
	Event    string `json:"event"`
	Accepted bool   `json:"accepted"`
}

// SecurityPeople sono le persone che fanno sicurezza per tutta l'organizzazione.
func SecurityPeople(ctx context.Context, tx pgx.Tx) ([]string, error) {
	return vulnsql.New(tx).SecurityPeople(ctx)
}

// tellSecurity avvisa chi fa sicurezza, tranne chi ha dichiarato, che c'è una conferma da dare.
func (s *Service) tellSecurity(ctx context.Context, tx pgx.Tx, actor engine.Actor, app string) error {
	people, err := SecurityPeople(ctx, tx)
	if err != nil {
		return err
	}
	people = slices.DeleteFunc(people, func(id string) bool { return id == actor.MemberID })
	return s.NotifyVuln(ctx, tx, app, actor.MemberID, people, nil, closureNotice{Event: "closure_waiting"})
}

// closure è ciò che serve per decidere una conferma.
type closure struct {
	app, author, finding, note string
	decided                    bool
}

func loadClosure(ctx context.Context, q *vulnsql.Queries, kind, id string) (*closure, error) {
	switch kind {
	case ClosureStatement:
		r, err := q.StatementForConfirm(ctx, id)
		return &closure{app: r.ApplicationID, author: r.CreatedBy, decided: r.Decided}, err
	case ClosureFalsePositive:
		r, err := q.FalsePositiveRequest(ctx, id)
		return &closure{app: r.ApplicationID, author: r.RequestedBy, decided: r.Decided, finding: r.FindingID, note: r.Note}, err
	}
	return nil, pgx.ErrNoRows
}

// MayConfirm dice se la persona può fare da seconda persona su ciò che ha dichiarato author, e se lo fa d'ufficio.
// Chi amministra e non ha dichiarato è una seconda persona come le altre; su una dichiarazione sua decide d'ufficio.
func MayConfirm(actor engine.Actor, author string) (ok, byAdmin bool) {
	if author == actor.MemberID {
		return engine.ActsAsAdmin(actor), true
	}
	return CanSecure(actor), false
}

// ConfirmClosure è la risposta della seconda persona: se conferma il problema smette di contare, altrimenti resta da
// correggere e chi l'ha dichiarato riceve il motivo.
func (s *Service) ConfirmClosure(ctx context.Context, tx pgx.Tx, actor engine.Actor, kind, id string, accept bool, note string) error {
	q := vulnsql.New(tx)
	c, err := loadClosure(ctx, q, kind, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if c.app != "" {
		if err := core.AppReadable(ctx, tx, c.app); err != nil {
			return err
		}
	}
	ok, byAdmin := MayConfirm(actor, c.author)
	if !ok {
		return engine.ErrForbidden
	}
	if c.decided {
		return engine.InvalidCode("validation.devsecops.closure_decided", "id", "a questa richiesta è già stata data una risposta")
	}
	if note = core.Clip(note, 1500); !accept && note == "" {
		return engine.Required("note", "spiega perché il problema va corretto")
	}
	if byAdmin {
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "security.closure", ElementID: c.app, NeedReason: true}); err != nil {
			return err
		}
	}
	if kind == ClosureStatement {
		err = s.confirmStatement(ctx, tx, actor, id, accept, note)
	} else {
		err = s.confirmFalsePositive(ctx, tx, actor, id, c, accept, note)
	}
	if err != nil {
		return err
	}
	if c.app != "" && c.author != "" && c.author != actor.MemberID {
		if err := s.NotifyVuln(ctx, tx, c.app, actor.MemberID, []string{c.author}, nil, closureNotice{Event: "closure_decided", Accepted: accept}); err != nil {
			return err
		}
	}
	return vulnAudit(ctx, tx, actor, "devsecops.closure_confirm", "vuln_"+kind, id, closureAudit{Kind: kind, Accepted: accept, Note: note})
}

func (s *Service) confirmStatement(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, accept bool, note string) error {
	q, now := vulnsql.New(tx), s.NowUTC()
	if accept {
		if err := q.ConfirmStatement(ctx, vulnsql.ConfirmStatementParams{ID: id, MemberID: sqlval.OptionalString(actor.MemberID), Now: now}); err != nil {
			return err
		}
	} else if err := q.RevokeStatement(ctx, vulnsql.RevokeStatementParams{ID: id, RevokedAt: &now, RevokedBy: sqlval.OptionalString(actor.MemberID), RevokeNote: note}); err != nil {
		return err
	}
	_, _, err := s.ApplyStatements(ctx, tx)
	return err
}

func (s *Service) confirmFalsePositive(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, c *closure, accept bool, note string) error {
	if err := vulnsql.New(tx).DecideFalsePositive(ctx, vulnsql.DecideFalsePositiveParams{ID: id, MemberID: sqlval.OptionalString(actor.MemberID), Now: s.NowUTC(), Accepted: accept, Note: note}); err != nil {
		return err
	}
	if !accept {
		return nil
	}
	_, err := s.runBulk(ctx, tx, actor, []string{c.finding}, BulkInput{Action: "false_positive"}, c.note)
	return err
}

type closureAudit struct {
	Kind     string `json:"kind"`
	Accepted bool   `json:"accepted"`
	Note     string `json:"note,omitempty"`
}
