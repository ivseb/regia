package notify

import (
	"fmt"

	"regia/internal/platform/i18n"
)

// KindAccess: revisione degli accessi (internal/modules/access). Eventi nel payload:
//   - review_assigned: una campagna ti chiede di rivedere {count} accessi (con la scadenza in due);
//   - review_reminder: promemoria delle voci ancora da decidere;
//   - review_overdue: la campagna che gestisci è scaduta con {count} voci aperte;
//   - revoke_to_apply: {count} revoche decise da chi non aveva i permessi aspettano te;
//   - expiry_soon: un accesso (tuo o che hai impostato) scade il {at};
//   - expired: un accesso che avevi impostato è scaduto ed è stato tolto.
//
// Non è legata a un elemento (element_id nullo): apre la campagna, «Le mie revisioni» o la
// scheda del membro. Sta in un file a parte per aggiungersi a Kinds senza toccare la lista.
const KindAccess = "access"

func init() {
	Kinds = append(Kinds, KindAccess)
	i18n.Register(map[string]i18n.Msg{
		"notify.access": {It: "Revisione degli accessi: {title}", En: "Access review: {title}"},
		"notify.access.review_assigned": {It: "La campagna «{title}» ti chiede di rivedere {count} accessi{due_suffix}",
			En:    "The campaign “{title}” asks you to review {count} accesses{due_suffix}",
			OneIt: "La campagna «{title}» ti chiede di rivedere un accesso{due_suffix}", OneEn: "The campaign “{title}” asks you to review one access{due_suffix}"},
		"notify.access.review_reminder": {It: "Promemoria: nella campagna «{title}» hai ancora {count} accessi da rivedere{due_suffix}",
			En:    "Reminder: in the campaign “{title}” you still have {count} accesses to review{due_suffix}",
			OneIt: "Promemoria: nella campagna «{title}» hai ancora un accesso da rivedere{due_suffix}", OneEn: "Reminder: in the campaign “{title}” you still have one access to review{due_suffix}"},
		"notify.access.review_overdue": {It: "La campagna «{title}» è scaduta con {count} voci ancora da decidere",
			En:    "The campaign “{title}” is overdue with {count} items still to decide",
			OneIt: "La campagna «{title}» è scaduta con una voce ancora da decidere", OneEn: "The campaign “{title}” is overdue with one item still to decide"},
		"notify.access.revoke_to_apply": {It: "Nella campagna «{title}» {count} revoche aspettano chi ha i permessi per applicarle",
			En:    "In the campaign “{title}” {count} revocations are waiting for someone with the permissions to apply them",
			OneIt: "Nella campagna «{title}» una revoca aspetta chi ha i permessi per applicarla", OneEn: "In the campaign “{title}” one revocation is waiting for someone with the permissions to apply it"},
		"notify.access.expiry_soon": {It: "Scade il {at}: {what}", En: "Expires on {at}: {what}"},
		"notify.access.expired":     {It: "Scaduto e tolto: {what}", En: "Expired and removed: {what}"},
		// Che cosa scade (what).
		"notify.access.what.member": {It: "l'accesso di {member} all'organizzazione", En: "{member}'s access to the organization"},
		"notify.access.what.role":   {It: "il ruolo «{role}» di {member}", En: "{member}'s role “{role}”"},
		"notify.access.what.group":  {It: "{member} nel gruppo «{group}»", En: "{member} in the group “{group}”"},
	})
}

func describeAccess(lang string, it Item, p i18n.P) string {
	event := eventOf(it)
	if event == "expiry_soon" || event == "expired" {
		p["what"] = accessWhat(lang, it.Payload)
	}
	if event == "reorg_failed" {
		day, _ := it.Payload["date"].(string)
		p["day"], p["why"] = dayIn(lang, day), reorgWhy(lang, it.Payload)
	}
	if _, ok := it.Payload["count"]; !ok {
		p["count"] = 1
	}
	return byEvent(lang, "notify.access", event, p)
}

// accessWhat è il testo di ciò che scade, nella lingua di chi riceve (payload di expiry_soon ed expired).
func accessWhat(lang string, payload map[string]any) string {
	str := func(k string) string { s, _ := payload[k].(string); return s }
	return i18n.T(lang, "notify.access.what."+str("what"), i18n.P{"member": str("member"), "role": str("role"), "group": str("group")})
}

// AccessLink è il percorso dell'interfaccia che apre la notifica (per le email).
func AccessLink(payload map[string]any) string {
	switch payload["event"] {
	case "expiry_soon", "expired":
		if m, _ := payload["member_id"].(string); m != "" {
			return "/settings/people?tab=members&sel=" + m
		}
		return "/settings/people"
	case "review_assigned", "review_reminder", "emergency_access":
		return "/access-reviews"
	case "assignment_confirm", "assignment_lapsed":
		return "/settings/organization"
	case "reorg_failed":
		return "/settings/organization/reorgs"
	case "groups_unreadable":
		return "/settings/access?tab=identity"
	}
	if n, ok := payload["number"].(float64); ok {
		return fmt.Sprintf("/settings/access-reviews/%d", int(n))
	}
	if n, ok := payload["number"].(int); ok {
		return fmt.Sprintf("/settings/access-reviews/%d", n)
	}
	return "/settings/access-reviews"
}
