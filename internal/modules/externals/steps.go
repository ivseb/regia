package externals

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/externals/internal/externalsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Step è qualcosa che si decide su un servizio.
type Step struct {
	// Step: retire, non si usa più; restore, si usa ancora; ours, è un indirizzo nostro; merge, è lo stesso di Into;
	// accept, ciò che manca va bene così; ask, chiedere a To di sistemarlo.
	Step string `json:"step"`
	Note string `json:"note"`
	Into string `json:"into"`
	To   string `json:"to"`
}

// Il contenuto delle voci del registro e degli avvisi.
type (
	saved struct {
		Name         string `json:"name"`
		Applications int    `json:"applications,omitempty"`
	}
	used struct {
		Application string `json:"application"`
		Uses        bool   `json:"uses"`
	}
	decided struct {
		Step string   `json:"step"`
		Note string   `json:"note,omitempty"`
		Gaps []string `json:"gaps,omitempty"`
		To   string   `json:"to,omitempty"`
		Into string   `json:"into,omitempty"`
	}
	notice struct {
		Event   string `json:"event"`
		Service string `json:"service_id"`
		Name    string `json:"name"`
		By      string `json:"by,omitempty"`
	}
)

// Do registra una decisione su un servizio e restituisce com'è dopo; con merge restituisce quello che resta.
func (s *Service) Do(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in Step) (*Item, error) {
	q := externalsql.New(tx)
	row, err := s.lock(ctx, tx, q, actor, id)
	if err != nil {
		return nil, err
	}
	if in.Note = strings.TrimSpace(in.Note); utf8.RuneCountInString(in.Note) > 2000 {
		return nil, engine.InvalidValue("note", "al massimo 2000 caratteri")
	}
	by := sqlval.OptionalString(actor.MemberID)
	log := decided{Step: in.Step, Note: in.Note}
	switch in.Step {
	case "retire":
		err = q.SetStatus(ctx, externalsql.SetStatusParams{ID: id, Status: "retired", Note: in.Note, By: by})
	case "restore":
		err = q.SetStatus(ctx, externalsql.SetStatusParams{ID: id, Status: "active", Note: in.Note, By: by})
	case "ours":
		if len(row.Addresses) == 0 {
			return nil, engine.InvalidValue("step", "senza un indirizzo non si può riconoscere come nostro")
		}
		err = q.SetStatus(ctx, externalsql.SetStatusParams{ID: id, Status: "ours", Note: in.Note, By: by})
	case "merge":
		return s.merge(ctx, tx, q, actor, id, in.Into)
	case "accept":
		log.Gaps, err = s.accept(ctx, tx, q, actor, id, in.Note)
	case "ask":
		log.To, err = in.To, s.ask(ctx, tx, q, actor, id, in)
	default:
		return nil, engine.InvalidValue("step", "passo sconosciuto: %q", in.Step)
	}
	if err != nil {
		return nil, err
	}
	return s.done(ctx, tx, actor, id, "step", log)
}

// done scrive il registro e, se non manca più niente, avvisa chi aveva chiesto di sistemarlo.
func (s *Service) done(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, action string, payload any) (*Item, error) {
	if err := audit.AppendPayload(ctx, tx, event(actor, action, id), payload); err != nil {
		return nil, err
	}
	x, err := s.one(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if x.Ask == nil || x.Ask.SettledAt != nil || x.State == StateNew || x.State == StateFix {
		return x, nil
	}
	by, err := externalsql.New(tx).Settle(ctx, id)
	if err != nil {
		return nil, err
	}
	if by != "" && by != actor.MemberID {
		if _, err := notify.EmitDirectPayload(ctx, tx, notify.KindExternalService, []string{by}, notice{Event: "settled", Service: id, Name: x.Name}); err != nil {
			return nil, err
		}
	}
	return s.one(ctx, tx, actor, id)
}

// accept segna che ciò che manca oggi va bene così. Se domani manca qualcos'altro, torna da sistemare.
func (s *Service) accept(ctx context.Context, tx pgx.Tx, q *externalsql.Queries, actor engine.Actor, id, note string) ([]string, error) {
	if !manages(actor) {
		return nil, engine.ErrForbidden
	}
	if note == "" {
		return nil, engine.Required("note", "scrivi perché va bene così")
	}
	x, err := s.one(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	gaps := x.open()
	if x.State != StateFix || slices.Contains(gaps, GapBack) {
		return nil, engine.InvalidValue("step", "non c'è niente da accettare")
	}
	for _, g := range x.Gaps {
		if g.Accepted {
			gaps = append(gaps, g.Code)
		}
	}
	return gaps, q.AcceptGaps(ctx, externalsql.AcceptGapsParams{ID: id, Gaps: gaps, Note: note, By: sqlval.OptionalString(actor.MemberID)})
}

func (s *Service) ask(ctx context.Context, tx pgx.Tx, q *externalsql.Queries, actor engine.Actor, id string, in Step) error {
	if !manages(actor) {
		return engine.ErrForbidden
	}
	if err := activeMember(ctx, q, "to", in.To); err != nil {
		return err
	}
	x, err := s.one(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	if x.State != StateNew && x.State != StateFix {
		return engine.InvalidValue("step", "non manca niente")
	}
	if err := q.AskToSettle(ctx, externalsql.AskToSettleParams{ID: id, AskedTo: in.To, By: sqlval.OptionalString(actor.MemberID), Message: in.Note}); err != nil {
		return err
	}
	who, err := q.MemberName(ctx, actor.MemberID)
	if err != nil {
		return err
	}
	_, err = notify.EmitDirectPayload(ctx, tx, notify.KindExternalService, []string{in.To}, notice{Event: "asked", Service: id, Name: x.Name, By: who})
	return err
}

// merge porta usi, indirizzi e avvistamenti su un altro servizio e toglie il doppione.
func (s *Service) merge(ctx context.Context, tx pgx.Tx, q *externalsql.Queries, actor engine.Actor, id, into string) (*Item, error) {
	if into == id || !engine.IsUUID(into) {
		return nil, engine.InvalidValue("into", "scegli l'altro servizio")
	}
	from, err := s.one(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	target, err := s.lock(ctx, tx, q, actor, into)
	if err != nil {
		return nil, err
	}
	if err := q.MoveUses(ctx, externalsql.MoveUsesParams{FromID: id, IntoID: into}); err != nil {
		return nil, err
	}
	if err := q.MoveSightings(ctx, externalsql.MoveSightingsParams{FromID: id, IntoID: into}); err != nil {
		return nil, err
	}
	addresses := target.Addresses
	for _, a := range from.Addresses {
		if !slices.Contains(addresses, a) && len(addresses) < maxAddresses {
			addresses = append(addresses, a)
		}
	}
	if err := q.DeleteService(ctx, id); err != nil {
		return nil, err
	}
	if err := q.SetAddresses(ctx, externalsql.SetAddressesParams{ID: into, Addresses: addresses}); err != nil {
		return nil, err
	}
	return s.done(ctx, tx, actor, into, "step", decided{Step: "merge", Note: from.Name, Into: into})
}
