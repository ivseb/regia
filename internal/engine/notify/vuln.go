package notify

import "regia/internal/platform/i18n"

// KindVulnerability: vulnerabilità governate: scadenze in arrivo
// o superate con l'escalation, eccezioni decise, in scadenza o scadute. L'elemento della
// notifica è l'applicazione. Sta in un file a parte per aggiungersi a Kinds senza toccare la
// lista degli altri moduli.
const KindVulnerability = "vulnerability"

func init() { Kinds = append(Kinds, KindVulnerability) }

// describeVuln è il testo delle notifiche KindVulnerability, nella lingua di chi le riceve.
func describeVuln(lang string, it Item, p i18n.P) string {
	num := func(k string) int { f, _ := it.Payload[k].(float64); return int(f) }
	if it.ElementKey == "" {
		p["key"] = i18n.T(lang, "notify.an_app")
	}
	p["n"] = i18n.T(lang, "notify.vuln.count", i18n.P{"count": num("count")})
	return byEvent(lang, "notify.vuln", releaseEvent(it.Payload), p)
}

// releaseEvent sceglie la frase: lo stesso avviso dice cose diverse se va confermato, se il via libera era stato negato o
// se le versioni sono più di una.
func releaseEvent(payload map[string]any) string {
	event, _ := payload["event"].(string)
	flag := func(k string) bool { b, _ := payload[k].(bool); return b }
	count, _ := payload["count"].(float64)
	switch {
	case event == "app_opened" && flag("waiting") && flag("security"):
		return "app_opened_confirm"
	case event == "app_opened" && flag("waiting"):
		return "app_opened_waiting"
	case event == "app_exploited" && flag("accepted"):
		return "app_exploited_accepted"
	case event == "app_exploited" && payload["due"] == nil:
		return "app_exploited_undated"
	case event == "app_secrets" && payload["due"] == nil:
		return "app_secrets_undated"
	case event == "release_unapproved" && count > 1:
		return "releases_of_app"
	case event == "release_unapproved" && flag("asked"):
		return "release_refused"
	}
	return event
}

// SecurityLink è la pagina che apre un avviso della sintesi della sicurezza; vuoto per gli altri avvisi sulle vulnerabilità.
func SecurityLink(payload map[string]any) string {
	str := func(k string) string { v, _ := payload[k].(string); return v }
	// Chi risponde dell'applicazione apre la scheda dell'applicazione (appTab): le pagine della sicurezza potrebbe non
	// poterle vedere.
	security, _ := payload["security"].(bool)
	waiting, _ := payload["waiting"].(bool)
	switch str("event") {
	case "app_opened":
		if security && waiting {
			return "/devsecops/reach?view=missing"
		}
		return ""
	case "apps_opened":
		return "/devsecops/reach?all=1"
	case "release_unapproved":
		if security {
			return "/devsecops/posture?all=1&open=unapproved"
		}
		return ""
	case "app_secrets":
		if security {
			return "/devsecops/vulnerabilities?category=secret&view=list"
		}
		return "/my-applications"
	case "apps_secrets":
		return "/devsecops/vulnerabilities?category=secret&view=list"
	case "app_exploited":
		// Un rischio accettato non è fra i problemi da correggere: si apre dove si può decidere di nuovo.
		accepted, _ := payload["accepted"].(bool)
		switch {
		case security && accepted:
			return "/devsecops/posture?all=1&open=expiring"
		case security:
			return "/devsecops/posture?all=1&open=exploited"
		}
		return "/my-applications"
	case "apps_exploited":
		return "/devsecops/posture?all=1&open=exploited"
	case "releases_unapproved":
		return "/devsecops/posture?all=1&open=unapproved"
	case "security_ask":
		return "/my-applications"
	case "closure_waiting":
		return "/devsecops/posture?all=1&open=closures"
	case "protection_soon", "protection_ended":
		return "/devsecops/reach?view=protections"
	case "connection_stopped", "connections_stopped":
		return "/settings/links?state=stopped"
	case "pipeline_key_soon", "pipeline_key_ended":
		return "/settings/links"
	case "security_answer":
		return "/devsecops/actions"
	case "action_checked", "action_back", "action_time", "action_granted", "action_refused", "action_closed":
		if security || str("event") == "action_time" {
			return "/devsecops/actions"
		}
		return "/my-applications"
	case "security_report":
		if q := str("query"); q != "" {
			return "/devsecops/posture?report=1&" + q
		}
		return "/devsecops/posture?report=1"
	}
	return ""
}

// appTab è la scheda dell'applicazione che mostra ciò di cui parla l'avviso.
func appTab(payload map[string]any) string {
	switch payload["event"] {
	case "app_opened":
		return "?tab=production"
	case "release_unapproved":
		return "?tab=gate"
	}
	return ""
}
