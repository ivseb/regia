package element

import (
	"regia/internal/engine/core"
	"regia/internal/engine/visibility"
)

// VisibleWhere sono le condizioni di visibilità di un elemento con alias a (le stesse di
// CanRead, in SQL): non cancellato né bozza, spazi riservati esclusi e, per chi non ha
// element.read sull'organizzazione, solo ciò che ha aperto, a cui è assegnato, che deve firmare, ciò in cui ha un ruolo, gli spazi in
// cui ha un ruolo che concede la lettura, il perimetro dei suoi incarichi su unità e, se interno, le
// unità aperte.
func VisibleWhere(sb *Sqlb, a string, actor core.Actor, sc visibility.SpaceScope) []string {
	where := []string{a + ".deleted_at is null", "not " + a + ".is_draft"}
	if !actor.Has("element.read") {
		me := sb.Arg(actor.MemberID)
		own := a + ".reporter_id = " + me + "::uuid or " + a + ".assignee_id = " + me + "::uuid or " + stakeholderOf(a+".id", me+"::uuid") +
			" or " + a + ".id = any((select signer_elements(" + me + "::uuid))::uuid[])"
		if len(sc.Granted) > 0 {
			own += " or " + a + ".space_id = any(" + sb.Arg(sc.Granted) + "::uuid[])"
		}
		// Il perimetro degli incarichi su unità; le unità aperte per i soli interni.
		if units := actor.Units["element.read"]; len(units) > 0 {
			own += " or " + a + ".unit_id = any(" + sb.Arg(units) + "::uuid[])"
			own += " or " + a + ".shared_read && " + sb.Arg(actor.Reach["element.read"]) + "::uuid[]"
		}
		own += " or (" + a + ".unit_id in (select id from org_units where visibility = 'open') and member_internal(" + me + "::uuid))"
		where = append(where, "("+own+")")
	}
	if len(sc.Hidden) > 0 {
		where = append(where, "not ("+a+".space_id = any("+sb.Arg(sc.Hidden)+"::uuid[]))")
	}
	if len(sc.ConfHidden) > 0 {
		where = append(where, visibility.ConfHiddenSQL(a, sb.Arg(sc.ConfHidden)))
	}
	if len(sc.TypeHidden) > 0 {
		where = append(where, "("+a+".type_id <> all("+sb.Arg(sc.TypeHidden)+"::uuid[]) or "+visibility.InvolvedSQL(a+".id", sb.Arg(actor.MemberID)+"::uuid")+")")
	}
	return where
}
