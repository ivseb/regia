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
	str := func(k string) string { s, _ := it.Payload[k].(string); return s }
	num := func(k string) int { f, _ := it.Payload[k].(float64); return int(f) }
	if it.ElementKey == "" {
		p["key"] = i18n.T(lang, "notify.an_app")
	}
	p["n"] = i18n.T(lang, "notify.vuln.count", i18n.P{"count": num("count")})
	return byEvent(lang, "notify.vuln", str("event"), p)
}

// SecurityLink è la pagina che apre un avviso della sintesi della sicurezza; vuoto per gli altri avvisi sulle vulnerabilità.
func SecurityLink(payload map[string]any) string {
	str := func(k string) string { v, _ := payload[k].(string); return v }
	switch str("event") {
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
		return "/devsecops/posture?all=1"
	case "security_report":
		if q := str("query"); q != "" {
			return "/devsecops/posture?report=1&" + q
		}
		return "/devsecops/posture?report=1"
	}
	return ""
}
