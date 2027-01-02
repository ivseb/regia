package notify

import (
	"fmt"
	"strings"

	"regia/internal/platform/i18n"
)

// Describe è il testo di una notifica in italiano (lo stesso dell'interfaccia).
func Describe(it Item) string { return DescribeLang(i18n.It, it) }

// DescribeLang è il testo di una notifica nella lingua di chi la riceve.
func DescribeLang(lang string, it Item) string {
	key, p := describeParams(lang, it)
	event := payloadStr(it, "event")
	if s, ok := describeCommon(lang, it, p, event); ok {
		return s
	}
	if s, ok := describeDomain(lang, it, p, event); ok {
		return s
	}
	return i18n.T(lang, "notify.other", i18n.P{"kind": it.Kind, "key": key})
}

// payloadStr legge un campo testuale del payload ("" se manca o non è testo).
func payloadStr(it Item, k string) string { s, _ := it.Payload[k].(string); return s }

// payloadNum legge un campo del payload come testo ("" se manca).
func payloadNum(it Item, k string) string {
	if v := it.Payload[k]; v != nil {
		return fmt.Sprint(v)
	}
	return ""
}

// describeParams prepara la chiave da mostrare e i parametri comuni ai testi della notifica.
func describeParams(lang string, it Item) (string, i18n.P) {
	key := it.ElementKey
	if key == "" && it.Kind == KindApproval {
		key = payloadStr(it, "title") // un'approvazione senza elemento (approvals_standalone.go)
	}
	if key == "" {
		key = i18n.T(lang, "notify.an_item")
	}
	actor := it.ActorName
	if actor == "" {
		actor = i18n.T(lang, "notify.system")
	}
	// Parametri comuni: i campi del payload hanno il loro nome, actor e key sono quelli della notifica.
	p := i18n.P{"actor": actor, "key": key}
	for k, v := range it.Payload {
		if _, taken := p[k]; !taken {
			p[k] = v
		}
	}
	// Scadenza opzionale in coda ai testi di lettura: « entro il …» / « by …».
	if due := payloadStr(it, "due"); due != "" {
		p["due_suffix"] = i18n.T(lang, "notify.due_suffix", i18n.P{"due": due})
	} else {
		p["due_suffix"] = ""
	}
	return key, p
}

// describeCommon scrive i testi delle notifiche di uso comune (menzioni, commenti, ruoli, fasi, approvazioni, valutazioni…);
// ok è falso se il tipo non è tra questi.
func describeCommon(lang string, it Item, p i18n.P, event string) (string, bool) {
	t := func(k string) string { return i18n.T(lang, k, p) }
	str := func(k string) string { return payloadStr(it, k) }
	switch it.Kind {
	case KindMention:
		if inline, _ := it.Payload["inline"].(bool); inline {
			return t("notify.mention.inline"), true
		}
		return t("notify.mention"), true
	case KindComment:
		if k := "notify.comment." + event; event != "" && i18n.Has(k) {
			return t(k), true
		}
		return t("notify.comment"), true
	case KindRole:
		p["role"] = strings.ToLower(str("role_name"))
		if g, _ := it.Payload["group"].(bool); g {
			return t("notify.role.group"), true
		}
		return t("notify.role"), true
	case KindPhase:
		return describePhase(lang, it, p), true
	case KindApproval:
		return byEvent(lang, "notify.approval", event, p), true
	case KindReferent:
		if event == "estimate_nudge" {
			return t("notify.referent.estimate_nudge"), true
		}
		if k := "notify.referent." + event; event != "" && i18n.Has(k) {
			return t(k), true
		}
		return t("notify.referent"), true
	case KindReview:
		return byEvent(lang, "notify.review", event, p), true
	case KindSLA:
		return byEvent(lang, "notify.sla", event, p), true
	}
	return "", false
}

// describeDomain scrive i testi delle notifiche dei moduli (rapporti, requisiti, documenti, rischi, budget…);
// ok è falso se il tipo non è tra questi.
func describeDomain(lang string, it Item, p i18n.P, event string) (string, bool) {
	t := func(k string) string { return i18n.T(lang, k, p) }
	str := func(k string) string { return payloadStr(it, k) }
	num := func(k string) string { return payloadNum(it, k) }
	switch it.Kind {
	case KindReport:
		p["status"] = str("overall")
		if k := "notify.status." + str("overall"); i18n.Has(k) {
			p["status"] = i18n.T(lang, k)
		}
		return byEvent(lang, "notify.report", event, p), true
	case KindRequirement:
		return byEvent(lang, "notify.requirement", event, p), true
	case KindDocument:
		p["version"] = num("version")
		p["missing"] = num("missing")
		if event == "reading_overdue_summary" {
			p["count"] = num("missing")
		}
		p["due"] = str("due")
		for _, e := range []string{"reading_requested", "reading_reminder", "reading_reopened"} {
			if event == e {
				p["due"] = p["due_suffix"] // il testo di queste voci chiude con la scadenza facoltativa
			}
		}
		return byEvent(lang, "notify.document", event, p), true
	case KindRisk:
		return describeRisk(lang, it, p), true
	case KindVulnerability:
		return describeVuln(lang, it, p), true
	case KindAudit:
		return describeAudit(lang, it, p), true
	case KindBudget:
		return describeBudget(lang, it), true
	case KindTimesheet:
		return describeTimesheet(lang, it, p), true
	case KindProgram:
		switch str("condition") {
		case "soon":
			return t("programs.soon"), true
		case "today":
			return t("programs.today"), true
		case "late":
			return t("programs.late"), true
		}
		return i18n.T(lang, "programs.notice"), true
	}
	return describeOther(lang, it, p, event)
}

// describeOther scrive i testi delle notifiche restanti (accessi, deleghe, sedute, avvisi d'ufficio, progetti, automazioni…).
func describeOther(lang string, it Item, p i18n.P, event string) (string, bool) {
	switch it.Kind {
	case KindAccess:
		return describeAccess(lang, it, p), true
	case KindDelegation:
		return describeDelegation(lang, it, p), true
	case KindMeeting:
		return describeMeeting(lang, it, p), true
	case KindByAdmin:
		return describeByAdmin(lang, event, p), true
	case KindCorrection:
		p["fields"], p["reason"] = payloadStr(it, "fields"), payloadStr(it, "reason")
		return i18n.T(lang, "notify.correction", p), true
	case KindExternalService:
		return byEvent(lang, "notify.external_service", event, p), true
	case KindProject:
		if event == CampaignWon || event == CampaignLeftOut || event == CampaignShort {
			return describeCampaignOutcome(lang, it, p), true
		}
		if event == CampaignDecided {
			return describeCampaignDecision(lang, it), true
		}
		if event == "gate_opened" {
			p["why"] = i18n.T(lang, "notify.project.gate_opened."+payloadStr(it, "reason"))
		}
		if strings.HasPrefix(event, scopeEvent) {
			return describeScope(lang, event, it), true
		}
		return byEvent(lang, "notify.project", event, p), true
	case KindConfigChange:
		return byEvent(lang, "notify.config_change", event, p), true
	case KindAutomation:
		return describeAutomation(lang, it, p), true
	case KindOrg:
		return describeOrg(lang, p, event, payloadStr(it, "message")), true
	case KindAI:
		p["percent"] = payloadNum(it, "percent")
		return byEvent(lang, "notify.ai", event, p), true
	}
	return "", false
}

// byEvent sceglie «base.evento» se esiste, altrimenti «base».
func byEvent(lang, base, event string, p i18n.P) string {
	if k := base + "." + event; event != "" && i18n.Has(k) {
		return i18n.T(lang, k, p)
	}
	return i18n.T(lang, base, p)
}
