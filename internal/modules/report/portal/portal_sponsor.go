package portal

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/modules/report/status"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// «È questa»: invece di un duplicato, la persona si aggiunge alla richiesta già aperta.

// Support aggiunge la persona come richiedente della richiesta simile e un commento; restituisce la chiave.
func (s *Service) Support(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, text string) (string, error) {
	if !canPortal(actor) {
		return "", engine.ErrForbidden
	}
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 2000 {
		return "", engine.InvalidCode("validation.portal.support_text", "comment", "scrivi una riga per dire che hai la stessa esigenza")
	}
	q := portalsql.New(tx)
	target, err := q.SupportTarget(ctx, portalsql.SupportTargetParams{MemberID: actor.MemberID, Ref: ref, CanRead: actor.Has(rbac.ElementRead)})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	id, key := target.ID, sqlval.Deref(target.Ref)
	if !target.Mine {
		role, err := q.RequesterRoleExists(ctx)
		if err != nil {
			return "", err
		}
		if role {
			if err := engine.SetStakeholder(ctx, tx, actor, id, "requester", actor.MemberID, "", false); err != nil {
				return "", err
			}
		}
	}
	cid := db.NewID()
	body, _ := json.Marshal(commentBody{Format: "markdown", Mentions: []any{}})
	if err := q.AddComment(ctx, portalsql.AddCommentParams{ID: cid, ElementID: id, AuthorID: &actor.MemberID, Body: body, BodyText: text}); err != nil {
		return "", err
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "comment", "added", commentAdded{CommentID: cid}, nil); err != nil {
		return "", err
	}
	return key, audit.Append(ctx, tx, audit.Event{Action: "portal.support", EntityType: "element", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// ---------------------------------------------------------------------------
// Sponsor delle richieste del portale

// sponsorText dice al richiedente chi indicherà lo sponsor quando il modulo non glielo chiede.
func sponsorText(mode string) string {
	switch mode {
	case "unit_manager":
		return "Lo sponsor sarà il responsabile dell'unità richiedente o, se la richiesta è sua, quello dell'unità sopra."
	case "member":
		return "Lo sponsor è già stabilito per questo tipo di richiesta."
	case "requester":
		return ""
	}
	return "Lo sponsor lo indicherà il demand manager durante la valutazione."
}

// activeMember: il membro esiste, è attivo e non è solo del portale (può fare lo sponsor).
func activeMember(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	if !status.UuidOK(id) {
		return false, nil
	}
	return portalsql.New(tx).ActiveStandardMember(ctx, id)
}

// openerToSkip: chi ha aperto la richiesta, da non proporre come sponsor; nil se l'organizzazione lo permette.
func openerToSkip(ctx context.Context, tx pgx.Tx, el *engine.Element) (*string, error) {
	allowed, err := approval.OpenerMaySign(ctx, tx)
	if err != nil || allowed {
		return nil, err
	}
	return el.ReporterID, nil
}

// applySponsor applica la regola dello sponsor della voce. La scelta del richiedente sostituisce quella di
// prima (anche quando modifica la richiesta tornata in bozza); le altre regole valgono solo se manca lo sponsor.
func (s *Service) applySponsor(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, rule SponsorRule, data map[string]any) error {
	q := portalsql.New(tx)
	has, err := q.SponsorPresent(ctx, el.ID)
	if err != nil {
		return err
	}
	member, replace := "", false
	switch rule.Mode {
	case "requester":
		id, _ := data["sponsor_id"].(string)
		if id = strings.TrimSpace(id); id == "" {
			return nil
		}
		ok, err := activeMember(ctx, tx, id)
		if err != nil {
			return err
		}
		if !ok {
			return engine.InvalidCode("validation.portal.sponsor_member", "sponsor_id", "scegli la persona che fa da sponsor")
		}
		if err := approval.CheckSponsor(ctx, tx, actor, el, "sponsor_id", id); err != nil {
			return err
		}
		member, replace = id, true
	case "unit_manager":
		if has {
			return nil
		}
		unit, _ := data["requesting_unit_id"].(string)
		if !status.UuidOK(unit) {
			u, err := q.RequestingUnit(ctx, el.ID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			unit = sqlval.Deref(u)
		}
		if !status.UuidOK(unit) {
			return nil
		}
		skip, err := openerToSkip(ctx, tx, el)
		if err != nil {
			return err
		}
		mgr, err := q.UnitManager(ctx, portalsql.UnitManagerParams{UnitID: unit, Skip: skip})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if mgr == nil {
			return nil
		}
		member = *mgr
	case "member":
		if has {
			return nil
		}
		ok, err := activeMember(ctx, tx, rule.MemberID)
		if err != nil || !ok {
			return err
		}
		skip, err := openerToSkip(ctx, tx, el)
		if err != nil || sqlval.Deref(skip) == rule.MemberID {
			return err // la richiesta è sua: lo sponsor lo indicherà il demand manager
		}
		member = rule.MemberID
	default:
		return nil
	}
	if err := engine.SetStakeholder(ctx, tx, actor, el.ID, "sponsor", member, "", replace); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "rule", "portal_sponsor",
		routingRule{Rule: "Sponsor dal portale", Action: "assign_role", Note: rule.Mode}, nil)
}

// PortalPeople cerca per nome le persone che possono fare da sponsor (al massimo 20), per il modulo del portale.
func (s *Service) PortalPeople(ctx context.Context, tx pgx.Tx, actor engine.Actor, text string) ([]NamedField, error) {
	if !canPortal(actor) {
		return nil, engine.ErrForbidden
	}
	text = strings.TrimSpace(text)
	out := []NamedField{}
	if len([]rune(text)) < 2 {
		return out, nil
	}
	if len(text) > 100 {
		text = text[:100]
	}
	like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(text) + "%"
	rows, err := portalsql.New(tx).PortalPeople(ctx, portalsql.PortalPeopleParams{Pattern: like, MemberID: actor.MemberID})
	if err != nil {
		return nil, err
	}
	return namedFields(rows, func(r portalsql.PortalPeopleRow) NamedField { return NamedField(r) }), nil
}

// entryDescLabel è il nome con cui il modulo chiama la descrizione del bisogno.
func entryDescLabel(e *Entry) string {
	if e.Form.DescLabel != "" {
		return e.Form.DescLabel
	}
	return "Descrizione"
}
