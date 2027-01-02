package reviews

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/sqlval"
)

// Chi dà i pareri.
//
// Un parere (sicurezza, architettura, privacy…) è una competenza, non un ufficio: ogni organizzazione dice quale delle
// sue unità la segue, oppure che non le serve. Finché non lo dice le valutazioni si aprono lo stesso, senza unità:
// contano nei gate come le altre, avvisano chi amministra e passano all'unità appena la si indica.

// Area è una competenza su cui l'organizzazione chiede pareri. UnitID vuoto = da assegnare.
type Area struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	UnitID  string   `json:"unit_id"`
	Unit    string   `json:"unit"`
	Lead    string   `json:"lead"`
	Members int      `json:"members"`
	Needed  bool     `json:"needed"`
	Types   []string `json:"types"`   // valutazioni che chiede
	Waiting int      `json:"waiting"` // valutazioni aperte che aspettano di sapere chi le esamina
}

// AreaInput modifica una competenza; i campi assenti restano come sono. UnitID vuoto = da assegnare.
type AreaInput struct {
	Name   *string `json:"name"`
	UnitID *string `json:"unit_id"`
	Needed *bool   `json:"needed"`
}

// Areas elenca le competenze dell'organizzazione.
func (s *Service) Areas(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Area, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	rows, err := reviewsql.New(tx).ListAdviceAreas(ctx)
	if err != nil {
		return nil, err
	}
	return convertRows(rows, func(r reviewsql.ListAdviceAreasRow) Area {
		return Area{Key: r.Key, Name: r.Name, UnitID: r.UnitID, Unit: r.Unit, Lead: r.Lead, Members: int(r.Members), Needed: r.Needed,
			Types: r.Types, Waiting: int(r.Waiting)}
	}), nil
}

func (s *Service) area(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Area, error) {
	list, err := s.Areas(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(list, func(a Area) bool { return a.Key == key })
	if i < 0 {
		return nil, engine.ErrNotFound
	}
	return &list[i], nil
}

// UpdateArea cambia nome, unità o utilità di una competenza. L'unità passa ai tipi di valutazione della competenza (non
// a quelli affidati a mano a un'altra unità) e alle valutazioni e ai requisiti che aspettavano di averne una; ciò che è
// già in mano a qualcuno non si sposta.
func (s *Service) UpdateArea(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, in AreaInput) (*Area, error) {
	if err := requireAdmin(ctx, tx, actor); err != nil {
		return nil, err
	}
	a, err := s.area(ctx, tx, actor, key)
	if err != nil {
		return nil, err
	}
	next, err := a.with(ctx, tx, in)
	if err != nil {
		return nil, err
	}
	q := reviewsql.New(tx)
	unit := sqlval.OptionalString(next.UnitID)
	if err := q.UpdateAdviceArea(ctx, reviewsql.UpdateAdviceAreaParams{Key: key, Name: next.Name, UnitID: unit, Needed: next.Needed}); err != nil {
		return nil, err
	}
	if next.UnitID != a.UnitID {
		if err := q.MoveAreaTypes(ctx, reviewsql.MoveAreaTypesParams{AreaKey: key, UnitID: unit, Before: sqlval.OptionalString(a.UnitID)}); err != nil {
			return nil, err
		}
	}
	if next.Needed != a.Needed {
		if err := q.ArchiveAreaTypes(ctx, reviewsql.ArchiveAreaTypesParams{AreaKey: key, Archived: !next.Needed}); err != nil {
			return nil, err
		}
	}
	if next.UnitID != "" {
		if err := s.handOver(ctx, tx, actor, key, next.UnitID); err != nil {
			return nil, err
		}
	}
	if err := auditCfg(ctx, tx, actor, "advice_area.update", "advice_area", "", areaAudit{key, next.Name, next.UnitID, next.Needed}); err != nil {
		return nil, err
	}
	return s.area(ctx, tx, actor, key)
}

type areaAudit struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	UnitID string `json:"unit_id"`
	Needed bool   `json:"needed"`
}

// with applica le modifiche chieste, controllandole.
func (a Area) with(ctx context.Context, tx pgx.Tx, in AreaInput) (Area, error) {
	if in.Name != nil {
		if a.Name = strings.TrimSpace(*in.Name); a.Name == "" || len(a.Name) > 120 {
			return a, engine.TooLong("name", 120, "nome obbligatorio (massimo 120 caratteri)")
		}
	}
	if in.Needed != nil {
		a.Needed = *in.Needed
	}
	if in.UnitID != nil {
		a.UnitID = ""
		if *in.UnitID != "" {
			t, err := teamOf(ctx, tx, *in.UnitID)
			if errors.Is(err, engine.ErrNotFound) {
				return a, engine.NotFound("unit_id", "unit", "unità %q inesistente", *in.UnitID)
			}
			if err != nil {
				return a, err
			}
			a.UnitID = t.ID
		}
	}
	return a, nil
}

// handOver affida all'unità le valutazioni aperte e i requisiti della competenza che non avevano nessuno.
func (s *Service) handOver(ctx context.Context, tx pgx.Tx, actor engine.Actor, key, unitID string) error {
	q := reviewsql.New(tx)
	rows, err := q.AreaReviewsWithoutUnit(ctx, key)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := q.SetReviewUnit(ctx, reviewsql.SetReviewUnitParams{ElementID: row.ID, UnitID: unitID}); err != nil {
			return err
		}
		r, err := s.loadReview(ctx, tx, row.ID, false)
		if err != nil {
			return err
		}
		waits := false
		if closesByAnswers(r) {
			if waits, err = teamWaits(ctx, tx, r.Deciders, r.TemplateID); err != nil {
				return err
			}
		}
		if !waits {
			if err := setUnitRole(ctx, tx, actor, row.ID, RoleTeam, unitID); err != nil {
				return err
			}
		}
		if r.LeadID != nil {
			if err := setRole(ctx, tx, actor, row.ID, RoleLead, *r.LeadID, ""); err != nil {
				return err
			}
		}
		if row.Closed || waits {
			continue
		}
		if err := s.tellTeam(ctx, tx, actor, r); err != nil {
			return err
		}
	}
	reqs, err := q.SetAreaRequirementsUnit(ctx, reviewsql.SetAreaRequirementsUnitParams{AreaKey: key, UnitID: unitID})
	if err != nil {
		return err
	}
	for _, id := range reqs {
		if err := setUnitRole(ctx, tx, actor, id, roleRequirementVerifier, unitID); err != nil {
			return err
		}
	}
	return nil
}

// roleRequirementVerifier è il ruolo con cui il modulo dei requisiti segna chi verifica.
const roleRequirementVerifier = "requirement_verifier"

func (s *Service) tellTeam(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow) error {
	members, err := unitMembers(ctx, tx, r.UnitID)
	if err != nil {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReview, ElementID: r.ID, ActorID: actor.MemberID,
		Members: append(members, sqlval.Deref(r.LeadID))}, openedNotice{Event: "opened", Team: r.Team, Type: r.TypeName})
	return err
}

// ensureArea registra la competenza, con l'unità che ha già quel codice o quel nome; se non ce n'è una resta da
// assegnare: Regia non inventa uffici.
func ensureArea(ctx context.Context, tx pgx.Tx, t PackageTeam) error {
	name := strings.TrimSpace(t.Name)
	if !keyRe.MatchString(t.Key) {
		return engine.InvalidValue("key", "chiave non valida (minuscole, cifre e _)")
	}
	if name == "" || len(name) > 120 {
		return engine.TooLong("name", 120, "nome del team obbligatorio (massimo 120 caratteri)")
	}
	q := reviewsql.New(tx)
	unit, err := q.UnitForArea(ctx, reviewsql.UnitForAreaParams{Key: t.Key, Name: name})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return q.InsertAdviceArea(ctx, reviewsql.InsertAdviceAreaParams{Key: t.Key, Name: name, UnitID: sqlval.OptionalString(unit)})
}
