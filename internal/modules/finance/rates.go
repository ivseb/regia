package finance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Tariffe
// ---------------------------------------------------------------------

// Rate è una tariffa oraria (centesimi) per una persona o per un ruolo, valida in un intervallo di date; Uses conta le voci di costo calcolate con essa.
type Rate struct {
	ID          string  `json:"id"`
	MemberID    *string `json:"member_id"`
	Member      *string `json:"member"`
	RoleKey     *string `json:"role_key"`
	HourlyCents int64   `json:"hourly_cents"`
	Currency    string  `json:"currency"`
	ValidFrom   string  `json:"valid_from"`
	ValidTo     *string `json:"valid_to"`
	Note        string  `json:"note"`
	Uses        int64   `json:"uses"` // voci di costo calcolate con questa tariffa
}

// Rates elenca le tariffe; serve il permesso di lettura sulla finanza.
func (s *Service) Rates(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Rate, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	rows, err := allocsql.New(tx).ListRates(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Rate, 0, len(rows))
	for _, r := range rows {
		out = append(out, Rate{ID: r.ID, MemberID: r.MemberID, Member: r.Member, RoleKey: r.RoleKey, HourlyCents: r.HourlyCents,
			Currency: r.Currency, ValidFrom: r.ValidFrom.Format(time.DateOnly), ValidTo: dateStr(r.ValidTo), Note: r.Note, Uses: r.Uses})
	}
	return out, nil
}

// RateInput è la creazione di una tariffa oraria (centesimi) per una persona o per un ruolo.
type RateInput struct {
	MemberID    *string `json:"member_id"`
	RoleKey     *string `json:"role_key"`
	HourlyCents int64   `json:"hourly_cents"`
	Currency    string  `json:"currency"`
	ValidFrom   string  `json:"valid_from"`
	ValidTo     *string `json:"valid_to"`
	Note        string  `json:"note"`
}

func normRole(r *string) *string {
	if r == nil {
		return nil
	}
	v := strings.ToLower(strings.TrimSpace(*r))
	if v == "" {
		return nil
	}
	return &v
}

// SaveRate crea (id vuoto) o modifica una tariffa per persona o per ruolo. Le validità
// della stessa persona (o dello stesso ruolo) non si sovrappongono. Dopo la modifica le
// ore interessate si ricalcolano.
func (s *Service) SaveRate(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in RateInput) (*Rate, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	in.RoleKey = normRole(in.RoleKey)
	if in.MemberID != nil && *in.MemberID == "" {
		in.MemberID = nil
	}
	if (in.MemberID == nil) == (in.RoleKey == nil) {
		return nil, engine.Required("member_id", "indica una persona oppure un ruolo")
	}
	if in.HourlyCents <= 0 {
		return nil, engine.InvalidCode("validation.finance.hourly_not_positive", "hourly_cents", "la tariffa oraria deve essere positiva")
	}
	base, err := BaseCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	cur, err := normCurrency(in.Currency, base)
	if err != nil {
		return nil, err
	}
	from, to, err := rateValidity(in)
	if err != nil {
		return nil, err
	}
	q := allocsql.New(tx)
	if err := checkRateSubject(ctx, tx, q, id, in, from, to); err != nil {
		return nil, err
	}
	action := "rate.update"
	var prevMember, prevRole *string
	note := strings.TrimSpace(in.Note)
	if id == "" {
		id, action = db.NewID(), "rate.create"
		err = q.AddRate(ctx, allocsql.AddRateParams{ID: id, MemberID: in.MemberID, RoleKey: in.RoleKey, HourlyCents: in.HourlyCents, Currency: cur,
			ValidFrom: from, ValidTo: to, Note: note, CreatedBy: sqlval.OptionalString(actor.MemberID)})
	} else {
		var prev allocsql.UpdateRateRow
		prev, err = q.UpdateRate(ctx, allocsql.UpdateRateParams{ID: id, MemberID: in.MemberID, RoleKey: in.RoleKey, HourlyCents: in.HourlyCents,
			Currency: cur, ValidFrom: from, ValidTo: to, Note: note})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		prevMember, prevRole = prev.MemberID, prev.RoleKey
	}
	if err != nil {
		return nil, err
	}
	// Nell'audit niente importi delle tariffe per persona: solo identificativi e validità.
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "rate", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, rateAudit{MemberID: in.MemberID, RoleKey: in.RoleKey,
		ValidFrom: from.Format(time.DateOnly), ValidTo: dateStr(to)}); err != nil {
		return nil, err
	}
	if _, err := s.recompute(ctx, tx, actor, workLogScope{memberIDs: compact(in.MemberID, prevMember), roles: compact(in.RoleKey, prevRole)}); err != nil {
		return nil, err
	}
	all, err := s.Rates(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			return &all[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

// checkRateSubject controlla che la persona della tariffa esista e che la validità non si sovrapponga a un'altra tariffa dello stesso soggetto.
func checkRateSubject(ctx context.Context, tx pgx.Tx, q *allocsql.Queries, id string, in RateInput, from time.Time, to *time.Time) error {
	if in.MemberID != nil {
		ok, err := allocsql.New(tx).MemberExists(ctx, *in.MemberID)
		if err != nil {
			return err
		}
		if !ok {
			return engine.NotFound("member_id", "member", "persona inesistente")
		}
	}
	overlap, err := q.RateOverlaps(ctx, allocsql.RateOverlapsParams{ID: id, MemberID: in.MemberID, RoleKey: in.RoleKey, ValidTo: to, ValidFrom: from})
	if err != nil {
		return err
	}
	if overlap {
		return engine.InvalidCode("validation.finance.rate_overlap", "valid_from", "la validità si sovrappone a un'altra tariffa dello stesso soggetto: chiudi prima quella")
	}
	return nil
}

// rateValidity legge l'inizio e l'eventuale fine di validità di una tariffa e controlla che non siano invertite.
func rateValidity(in RateInput) (time.Time, *time.Time, error) {
	from, err := parseDate("valid_from", in.ValidFrom)
	if err != nil {
		return from, nil, err
	}
	var to *time.Time
	if in.ValidTo != nil && *in.ValidTo != "" {
		t, err := parseDate("valid_to", *in.ValidTo)
		if err != nil {
			return from, nil, err
		}
		if t.Before(from) {
			return from, nil, engine.InvalidCode("validation.finance.valid_range_inverted", "valid_to", "la fine della validità precede l'inizio")
		}
		to = &t
	}
	return from, to, nil
}

func compact(vs ...*string) []string {
	var out []string
	for _, v := range vs {
		if v != nil && *v != "" {
			out = append(out, *v)
		}
	}
	return out
}

// DeleteRate elimina una tariffa e ricalcola le ore che la usavano (con un'altra tariffa
// valida, oppure senza costo).
func (s *Service) DeleteRate(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	q := allocsql.New(tx)
	holder, err := q.RateHolder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	member, role := holder.MemberID, holder.RoleKey
	if err := q.DeleteRateCosts(ctx, &id); err != nil {
		return err
	}
	if err := q.DeleteRate(ctx, id); err != nil {
		if strings.Contains(err.Error(), "23503") {
			return engine.InvalidCode("validation.finance.rate_in_use", "id", "la tariffa è usata da voci non calcolate dalle ore")
		}
		return err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "rate.delete", EntityType: "rate", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, rateDeleteAudit{MemberID: member, RoleKey: role}); err != nil {
		return err
	}
	_, err = s.recompute(ctx, tx, actor, workLogScope{memberIDs: compact(member), roles: compact(role)})
	return err
}
