package notify

import (
	"strings"
	"testing"

	"regia/internal/platform/i18n"
)

// Ogni tipo di notifica si scrive nelle due lingue, senza segnaposto rimasti e senza chiavi grezze;
// e l'email si compone nella lingua di chi la riceve.
func TestDescribeInBothLanguages(t *testing.T) {
	item := func(kind string, payload map[string]any) Item {
		return Item{Kind: kind, ElementKey: "REQ-7", ActorName: "Ada", Payload: payload}
	}
	cases := []struct {
		it             Item
		wantIt, wantEn string
	}{
		{item(KindMention, map[string]any{}), "Ada ti ha menzionato in REQ-7", "Ada mentioned you in REQ-7"},
		{item(KindComment, map[string]any{"event": "inline_reply"}), "Ada ha risposto in una discussione su REQ-7", "Ada replied in a discussion on REQ-7"},
		{item(KindRole, map[string]any{"role_name": "Sponsor"}), "Ada ti ha assegnato il ruolo sponsor su REQ-7", "Ada assigned you the sponsor role on REQ-7"},
		{item(KindRole, map[string]any{"role_name": "Sponsor", "group": true}), "Ada ha assegnato al tuo gruppo il ruolo sponsor su REQ-7", "Ada assigned the sponsor role on REQ-7 to your group"},
		{item(KindPhase, map[string]any{"from": "Bozza", "to": "Inviata"}), "REQ-7 è passata da Bozza a Inviata", "REQ-7 moved from Bozza to Inviata"},
		{item(KindReview, map[string]any{"event": "opened", "team": "Sicurezza"}), "Nuova valutazione per il team Sicurezza: REQ-7", "New review for the Sicurezza team: REQ-7"},
		{item(KindSLA, map[string]any{"event": "escalation", "late_days": float64(3), "team": "X"}), "Escalation: REQ-7 è in ritardo di 3 giorni lavorativi (team X)", "Escalation: REQ-7 is 3 business days late (X team)"},
		{item(KindReport, map[string]any{"event": "submitted", "overall": "amber"}), "Nuovo status report di REQ-7 (stato giallo)", "New status report of REQ-7 (status amber)"},
		{item(KindRequirement, map[string]any{"event": "verified", "impact": "IMP-1"}), "REQ-7 è stato verificato (IMP-1)", "REQ-7 was verified (IMP-1)"},
		{item(KindDocument, map[string]any{"event": "reading_requested", "version": float64(2), "due": "2026-12-01"}),
			"Devi leggere e confermare REQ-7 (versione 2) entro il 2026-12-01", "You need to read and confirm REQ-7 (version 2) by 2026-12-01"},
		{item(KindDocument, map[string]any{"event": "reading_requested", "version": float64(2)}),
			"Devi leggere e confermare REQ-7 (versione 2)", "You need to read and confirm REQ-7 (version 2)"},
		{item(KindDocument, map[string]any{"event": "reading_overdue_summary", "missing": float64(1)}),
			"Campagna di lettura in ritardo su REQ-7: manca 1 conferma", "Reading campaign overdue on REQ-7: 1 confirmation missing"},
		{item(KindProject, map[string]any{"event": CampaignWon, "campaign": "Campagna 2027", "amount_cents": float64(9_000_000), "asked_cents": float64(11_000_000), "note": "La parte delle foto."}),
			"Campagna 2027: REQ-7 ottiene 90.000 € su 110.000 € richiesti. Resta fuori: La parte delle foto", "Campagna 2027: REQ-7 gets €90,000 of the €110,000 requested. Left out: La parte delle foto"},
		{item(KindProject, map[string]any{"event": CampaignWon, "campaign": "Campagna 2027", "amount_cents": float64(5_000_000), "later_cents": float64(1_000_000), "asked_cents": float64(5_000_000)}),
			"Campagna 2027: REQ-7 ottiene 50.000 €, più 10.000 € negli anni dopo", "Campagna 2027: REQ-7 gets €50,000, plus €10,000 in later years"},
		{item(KindProject, map[string]any{"event": CampaignShort, "campaign": "Campagna 2027", "amount_cents": float64(9_000_000), "asked_cents": float64(11_000_000), "note": "Le foto"}),
			"Campagna 2027: REQ-7 ottiene 90.000 € su 110.000 € richiesti. Resta fuori: Le foto. Hai verificato tu la stima: se non basta, dillo nella richiesta prima che il budget sia firmato",
			"Campagna 2027: REQ-7 gets €90,000 of the €110,000 requested. Left out: Le foto. You verified the estimate: if it isn't enough, say so in the request before the budget is signed"},
		{item(KindProject, map[string]any{"event": CampaignLeftOut, "campaign": "Campagna 2027", "asked_cents": float64(6_000_000), "note": "Non c'è fretta"}),
			"Campagna 2027: REQ-7 per ora non ottiene budget. Perché: Non c'è fretta", "Campagna 2027: REQ-7 gets no budget for now. Why: Non c'è fretta"},
		{item(KindRisk, map[string]any{"event": "risk_accepted", "until": "2027-01-01"}), "Accettazione del rischio REQ-7 approvata fino al 2027-01-01", "Acceptance of risk REQ-7 approved until 2027-01-01"},
		{item(KindVulnerability, map[string]any{"event": "vuln_overdue", "count": float64(1), "step": "alta", "days": float64(9)}),
			"1 vulnerabilità su REQ-7 scadute (alta), la più vecchia da 9 giorni", "1 vulnerability on REQ-7 overdue (alta), the oldest for 9 days"},
		{item(KindVulnerability, map[string]any{"event": "vuln_due_soon", "count": float64(4), "due": "2026-12-01"}),
			"4 vulnerabilità su REQ-7 scadono entro il 2026-12-01", "4 vulnerabilities on REQ-7 are due by 2026-12-01"},
		{item(KindVulnerability, map[string]any{"event": "app_opened", "environment": "prod"}),
			"Con l'ultimo rilascio REQ-7 si raggiunge da Internet (prod)", "Since its latest release REQ-7 can be reached from the Internet (prod)"},
		{item(KindVulnerability, map[string]any{"event": "app_opened", "environment": "prod", "waiting": true}),
			"L'ultimo rilascio dice che REQ-7 si raggiunge da Internet (prod), a Regia risulta di no: la sicurezza deve confermarlo",
			"The latest release says REQ-7 can be reached from the Internet (prod), Regia says otherwise: security has to confirm it"},
		{item(KindVulnerability, map[string]any{"event": "release_unapproved", "version": "2.0", "environment": "prod", "count": float64(1)}),
			"REQ-7 2.0 è in uso (prod) senza aver chiesto il via libera", "REQ-7 2.0 is in use (prod) and nobody asked for the go-ahead"},
		{item(KindVulnerability, map[string]any{"event": "release_unapproved", "version": "2.0", "environment": "prod", "asked": true, "count": float64(1)}),
			"REQ-7 2.0 è in uso (prod) anche se il via libera era stato negato", "REQ-7 2.0 is in use (prod) although the go-ahead had been refused"},
		{item(KindVulnerability, map[string]any{"event": "release_unapproved", "version": "2.0", "count": float64(2)}),
			"2 versioni di REQ-7 sono andate in uso senza il via libera", "2 versions of REQ-7 have gone into use without the go-ahead"},
		{item(KindVulnerability, map[string]any{"event": "app_exploited", "count": float64(1), "due": "06/12/2026"}),
			"REQ-7 ha un problema già usato in attacchi reali, da correggere entro il 06/12/2026", "REQ-7 has a problem already used in real attacks, to be fixed by 06/12/2026"},
		{item(KindVulnerability, map[string]any{"event": "app_exploited", "count": float64(2)}),
			"REQ-7 ha 2 problemi già usati in attacchi reali", "REQ-7 has 2 problems already used in real attacks"},
		{item(KindVulnerability, map[string]any{"event": "app_exploited", "count": float64(1), "accepted": true}),
			"Un rischio accettato su REQ-7 è ora usato in attacchi reali: la decisione va rivista", "An accepted risk on REQ-7 is now used in real attacks: the decision needs another look"},
		{Item{Kind: KindExternalService, Payload: map[string]any{"event": "asked", "name": "Login SpA", "by": "Ada"}},
			"Ada ti chiede di occuparti del servizio esterno «Login SpA»", "Ada asks you to take care of the external service “Login SpA”"},
		{Item{Kind: KindExternalService, Payload: map[string]any{"event": "settled", "name": "Login SpA"}},
			"Al servizio esterno «Login SpA» non manca più niente", "Nothing is missing any more for the external service “Login SpA”"},
		{Item{Kind: KindBudget, Payload: map[string]any{"event": "beyond_unlocked", "key": "PRJ-1", "unlocked_cents": float64(3000000), "spent_cents": float64(4500000)}},
			"PRJ-1 ha speso più di quanto è stato sbloccato: 45.000 € su 30.000 €", "PRJ-1 has spent more than was released: €45,000 of €30,000"},
		{Item{Kind: KindMention, Payload: map[string]any{}}, "Sistema ti ha menzionato in un elemento", "System mentioned you in an item"},
	}
	for _, c := range cases {
		if got := DescribeLang(i18n.It, c.it); got != c.wantIt {
			t.Errorf("it %s: %q, voglio %q", c.it.Kind, got, c.wantIt)
		}
		if got := DescribeLang(i18n.En, c.it); got != c.wantEn {
			t.Errorf("en %s: %q, voglio %q", c.it.Kind, got, c.wantEn)
		}
		if got := Describe(c.it); got != c.wantIt {
			t.Errorf("Describe %s: %q, voglio l'italiano %q", c.it.Kind, got, c.wantIt)
		}
	}
}

func TestComposeInRecipientLanguage(t *testing.T) {
	m := &Mailer{baseURL: "https://regia.example"}
	one := Item{Kind: KindMention, ElementKey: "REQ-7", ActorName: "Ada", Title: "Registro", Payload: map[string]any{}}
	two := []Item{one, one}

	sub, body := m.compose(i18n.It, []Item{one})
	if sub != "[Regia] Ada ti ha menzionato in REQ-7" || !strings.Contains(body, "Novità su Regia:") || !strings.Contains(body, "Tutte le notifiche: https://regia.example/notifications") {
		t.Errorf("italiano: %q\n%s", sub, body)
	}
	sub, body = m.compose(i18n.En, []Item{one})
	if sub != "[Regia] Ada mentioned you in REQ-7" || !strings.Contains(body, "What's new in Regia:") || !strings.Contains(body, "All notifications: https://regia.example/notifications") ||
		!strings.Contains(body, "You can choose which emails you get in your notification preferences.") {
		t.Errorf("inglese: %q\n%s", sub, body)
	}
	if sub, _ = m.compose(i18n.En, two); sub != "[Regia] 2 new notifications" {
		t.Errorf("oggetto con più notifiche: %q", sub)
	}
	if sub, _ = m.compose(i18n.It, two); sub != "[Regia] 2 nuove notifiche" {
		t.Errorf("oggetto con più notifiche in italiano: %q", sub)
	}
}

// TestReleaseNoticeLinks: la sicurezza apre la sua pagina, chi risponde dell'applicazione la scheda dell'applicazione.
func TestReleaseNoticeLinks(t *testing.T) {
	m := &Mailer{baseURL: "https://regia.example"}
	for _, c := range []struct {
		payload map[string]any
		want    string
	}{
		{map[string]any{"event": "app_opened"}, "/e/APP-1?tab=production"},
		{map[string]any{"event": "app_opened", "security": true}, "/e/APP-1?tab=production"},
		{map[string]any{"event": "app_opened", "security": true, "waiting": true}, "/devsecops/reach?view=missing"},
		{map[string]any{"event": "apps_opened"}, "/devsecops/reach?all=1"},
		{map[string]any{"event": "app_exploited"}, "/my-applications"},
		{map[string]any{"event": "app_exploited", "security": true}, "/devsecops/posture?all=1&open=exploited"},
		{map[string]any{"event": "app_exploited", "security": true, "accepted": true}, "/devsecops/posture?all=1&open=expiring"},
		{map[string]any{"event": "apps_exploited"}, "/devsecops/posture?all=1&open=exploited"},
		{map[string]any{"event": "release_unapproved"}, "/e/APP-1?tab=gate"},
		{map[string]any{"event": "release_unapproved", "security": true}, "/devsecops/posture?all=1&open=unapproved"},
		{map[string]any{"event": "releases_unapproved"}, "/devsecops/posture?all=1&open=unapproved"},
	} {
		if got := m.itemLink(Item{Kind: KindVulnerability, ElementKey: "APP-1", Payload: c.payload}); got != m.baseURL+c.want {
			t.Errorf("%v: %s, atteso %s", c.payload, got, c.want)
		}
	}
}

// TestQuestionNoticeLinks: chi deve rispondere arriva alla richiesta anche se entra solo dal portale, che non ha l'elenco.
func TestQuestionNoticeLinks(t *testing.T) {
	m := &Mailer{baseURL: "https://regia.example"}
	for event, want := range map[string]string{
		"question_asked":    "/e/DEM-1",
		"clarify_asked":     "/e/DEM-1",
		"question_answered": "/requests?sel=DEM-1",
	} {
		it := Item{Kind: KindReferent, ElementKey: "DEM-1", Payload: map[string]any{"event": event}}
		if got := m.itemLink(it); got != m.baseURL+want {
			t.Errorf("%s: %s, atteso %s", event, got, want)
		}
		if got := alertOf("it", it).URL; got != "/e/DEM-1" {
			t.Errorf("%s: l'avviso sul dispositivo apre %s", event, got)
		}
	}
}
