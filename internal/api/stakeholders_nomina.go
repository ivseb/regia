package api

import (
	"context"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// «Chi nomina» un ruolo (stakeholder_roles.capabilities.appointed_by): se il ruolo lo dichiara, assegnarlo
// (o toglierlo) su un elemento è permesso solo a chi ha sull'elemento uno dei ruoli elencati, al presidente o
// a un membro di un organo del tipo «body:<tipo>», al responsabile del team dell'elemento («team_lead») e
// all'amministratore, che passa sempre. Se l'elenco è vuoto vale la regola di sempre.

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

// isTeamLeadOf: l'attore è il responsabile (lead_id) del team dell'elemento: work package o impatto.
func isTeamLeadOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (bool, error) {
	if !engine.IsUUID(actor.MemberID) {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `select exists (
		select 1 from teams t where t.lead_id = $2::uuid and t.id in (
			select team_id from ext_work_package where element_id = $1
			union all select team_id from ext_impact where element_id = $1))`, el.ID, actor.MemberID).Scan(&ok)
	return ok, err
}

// isBodyPerson: l'attore presiede o fa parte di un organo (non archiviato) di quel tipo.
func isBodyPerson(ctx context.Context, tx pgx.Tx, actor engine.Actor, kind string) (bool, error) {
	if !engine.IsUUID(actor.MemberID) {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `select exists (
		select 1 from governance_bodies b where b.kind = $1 and not b.archived
		  and (b.chair_id = $2::uuid or exists (select 1 from governance_body_members m
		       where m.tenant_id = b.tenant_id and m.body_id = b.id and m.member_id = $2::uuid)))`, kind, actor.MemberID).Scan(&ok)
	return ok, err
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
					v, e := isTeamLeadOf(ctx, tx, actor, el)
					if e != nil {
						return nil, e
					}
					lead = &v
				}
				ok = *lead
			case strings.HasPrefix(by, "body:"):
				ok, err = isBodyPerson(ctx, tx, actor, strings.TrimPrefix(by, "body:"))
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
