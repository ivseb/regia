package elements

import (
	"context"
	"slices"
	"sort"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/platform/sqlval"
)

// rolesWithIn elenca le chiavi dei ruoli con la capacità, dalle capacità già lette.
func rolesWithIn(caps map[string]engine.RoleCaps, capability string) []string {
	out := []string{}
	for k, c := range caps {
		if c.Has(capability) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// appointerFlags dice, per ogni ruolo che dichiara chi lo nomina, se l'attore è tra i nominatori.
func appointerFlags(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, caps map[string]engine.RoleCaps) (map[string]bool, error) {
	out := map[string]bool{}
	var lead *bool
	for role, c := range caps {
		if len(c.AppointedBy) == 0 {
			continue
		}
		ok := false
		for _, by := range c.AppointedBy {
			var err error
			switch {
			case by == "admin":
				ok = engine.ActsAsAdmin(actor)
			case by == "team_lead":
				if lead == nil {
					v, e := engine.IsTeamLeadOf(ctx, tx, actor, el)
					if e != nil {
						return nil, e
					}
					lead = &v
				}
				ok = *lead
			case strings.HasPrefix(by, "body:"):
				ok, err = engine.IsBodyPerson(ctx, tx, actor, strings.TrimPrefix(by, "body:"))
			default:
				ok, err = engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{by})
			}
			if err != nil {
				return nil, err
			}
			if ok {
				break
			}
		}
		out[role] = ok
	}
	return out, nil
}

// notAppointerOr: l'errore di chi non può cambiare il ruolo. Se il ruolo dichiara chi lo nomina lo dice
// (validation.stakeholders.not_appointer); altrimenti è il solito «non consentito».
func notAppointerOr(perm rolePerm, role string) error {
	by := perm.caps[role].AppointedBy
	if len(by) == 0 {
		return engine.ErrForbidden
	}
	who := []string{"l'amministratore"}
	for _, b := range by {
		switch {
		case b == "admin":
		case b == "team_lead":
			who = append(who, "il responsabile del team")
		case strings.HasPrefix(b, "body:"):
			who = append(who, "chi fa parte dell'organo «"+strings.TrimPrefix(b, "body:")+"»")
		default:
			who = append(who, "chi ha il ruolo «"+b+"» sull'elemento")
		}
	}
	return engine.InvalidCode("validation.stakeholders.not_appointer", "role",
		"questo ruolo lo assegna solo %s", strings.Join(who, ", "))
}

// sponsorNotSelf: lo sponsor firma il budget, quindi nella richiesta di un altro nessuno nomina sé stesso, né da solo né
// con un gruppo di cui fa parte; chi amministra passa. Chi ha aperto la richiesta non è mai lo sponsor, se
// l'organizzazione non lo permette (approval.CheckSponsor).
func sponsorNotSelf(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, perm rolePerm, role string, in setStakeholderRequest) error {
	if role != "sponsor" {
		return nil
	}
	if err := approval.CheckSponsor(ctx, tx, actor, el, "member_id", in.MemberID); err != nil {
		return err
	}
	if perm.admin || sqlval.Deref(el.ReporterID) == actor.MemberID {
		return nil
	}
	self := in.MemberID == actor.MemberID
	if in.GroupID != "" {
		people, err := engine.GroupMembers(ctx, tx, in.GroupID)
		if err != nil {
			return err
		}
		self = slices.Contains(people, actor.MemberID)
	}
	if self {
		return engine.InvalidCode("validation.sponsor_self", "member_id", "non puoi nominare te stesso sponsor della richiesta di un altro: lo fa chi l'ha aperta, un collega o chi amministra")
	}
	return nil
}
