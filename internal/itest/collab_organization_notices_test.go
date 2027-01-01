//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"regia/internal/engine/notify"
)

// Avvisi dell'organizzazione (docs/development/org-notices.md): il responsabile di un processo
// crea una regola «entra in fase X → gruppo G»; i membri del gruppo ricevono l'avviso, tranne l'autore
// e chi non può leggere la richiesta riservata; le preferenze personali tolgono solo l'email; il
// responsabile di un altro processo non tocca la regola; l'audit ha il prima e il dopo.
func TestOrganizationAlerts(t *testing.T) {
	e := newRespEnv(t, viewers("resp", "resp2", "m1", "m2", "m3", "m4", "estraneo", "pa:process_admin"))
	adm := e.adm
	ctx := context.Background()
	proc := adm.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)
	adm.do("POST", "/api/v1/processes", map[string]any{"key": "altro_processo", "name": "Altro processo", "type": proc["type"], "copy_from": "demand_standard"}, http.StatusCreated)
	e.assign("processes", "process", "demand_standard", map[string]any{"member_id": e.ids["resp"]})
	e.assign("processes", "process", "altro_processo", map[string]any{"member_id": e.ids["resp2"]})
	resp, resp2, m3, estraneo, pa := e.as("resp"), e.as("resp2"), e.as("m3"), e.as("estraneo"), e.as("pa")

	// Il gruppo PMO: quattro persone e l'amministratore, che è anche l'autore dei passaggi.
	var admID string
	if err := testDB.Owner.QueryRow(ctx, `select id::text from members where email = $1`, "admin@"+e.slug+".test").Scan(&admID); err != nil {
		t.Fatal(err)
	}
	e.ids["admin"] = admID
	pmo := e.group("Gruppo avvisi", "m1", "m2", "m3", "m4", "admin")

	rules := "/api/v1/org-notification-rules"
	body := func(process, event, stage string, extra map[string]any) map[string]any {
		b := map[string]any{"process": process, "event": event, "stage": stage, "recipients": []any{map[string]any{"kind": "group", "id": pmo}}}
		for k, v := range extra {
			b[k] = v
		}
		return b
	}

	// Chi non è responsabile di niente non vede e non scrive.
	estraneo.do("GET", rules, nil, http.StatusForbidden)
	estraneo.do("POST", rules, body("demand_standard", "phase_enter", "Triage", nil), http.StatusForbidden)

	// Dati sbagliati: fase che non c'è, fase mancante, nessun destinatario, condizione illeggibile, destinatario inesistente.
	resp.do("POST", rules, body("demand_standard", "phase_enter", "Fase inventata", nil), http.StatusUnprocessableEntity)
	resp.do("POST", rules, body("demand_standard", "phase_enter", "", nil), http.StatusUnprocessableEntity)
	resp.do("POST", rules, body("demand_standard", "boh", "Triage", nil), http.StatusUnprocessableEntity)
	resp.do("POST", rules, body("demand_standard", "phase_enter", "Triage", map[string]any{"recipients": []any{}}), http.StatusUnprocessableEntity)
	resp.do("POST", rules, body("demand_standard", "phase_enter", "Triage", map[string]any{"when": "oppure oppure"}), http.StatusUnprocessableEntity)
	resp.do("POST", rules, body("demand_standard", "phase_enter", "Triage", map[string]any{"recipients": []any{map[string]any{"kind": "group", "id": "00000000-0000-0000-0000-0000000000aa"}}}), http.StatusUnprocessableEntity)
	resp.do("POST", rules, body("demand_standard", "phase_enter", "Triage", map[string]any{"message": repeat("x", 301)}), http.StatusUnprocessableEntity)
	// Il responsabile di un altro processo non scrive su questo.
	resp2.do("POST", rules, body("demand_standard", "phase_enter", "Triage", nil), http.StatusForbidden)

	// Il responsabile crea la regola: entrata in Triage, avvisa il PMO, anche per email.
	rule := resp.do("POST", rules, body("demand_standard", "phase_enter", "Triage", map[string]any{"email": true, "message": "Da guardare entro domani"}), http.StatusCreated)
	ruleID := rule["id"].(string)
	if rule["can_edit"] != true || rule["event"] != "phase_enter" || rule["stage"] != "Triage" || rule["process_name"] == "" {
		t.Fatalf("regola creata: %v", rule)
	}
	if rc := asList(rule["recipients"]); len(rc) != 1 || asObj(rc[0])["name"] != "Gruppo avvisi" {
		t.Fatalf("destinatari con il nome: %v", rule["recipients"])
	}

	// L'elenco: il responsabile vede la regola e la può modificare; il responsabile dell'altro processo la vede (sola lettura).
	list := resp.do("GET", rules+"?process=demand_standard", nil, http.StatusOK)
	if len(asList(list["items"])) != 1 || len(asList(list["processes"])) != 1 {
		t.Fatalf("elenco del processo: %v", list)
	}
	all := resp2.do("GET", rules, nil, http.StatusOK)
	if its := asList(all["items"]); len(its) != 1 || asObj(its[0])["can_edit"] != false {
		t.Fatalf("l'altro responsabile vede la regola senza poterla cambiare: %v", all["items"])
	}
	if ph := asList(asObj(asList(list["processes"])[0])["phases"]); len(ph) < 5 {
		t.Fatalf("fasi del processo: %v", ph)
	}
	resp2.do("GET", rules+"?process=demand_standard", nil, http.StatusForbidden)

	// Il responsabile dell'altro processo non può cambiarla né cancellarla (403).
	resp2.do("PUT", rules+"/"+ruleID, body("demand_standard", "phase_enter", "Triage", map[string]any{"message": "no"}), http.StatusForbidden)
	resp2.do("DELETE", rules+"/"+ruleID, nil, http.StatusForbidden)
	estraneo.do("DELETE", rules+"/"+ruleID, nil, http.StatusForbidden)

	// Preferenze: m3 ha silenziato tutto, in app e per email.
	notify.EnableEmail(true)
	defer notify.EnableEmail(false)
	prefs := m3.do("GET", "/api/v1/me/notification-prefs", nil, http.StatusOK)
	var kinds []any
	hasOrg := false
	for _, k := range asList(prefs["kinds"]) {
		o := asObj(k)
		if o["kind"] == notify.KindOrg {
			hasOrg = true
			if o["mandatory"] != true || o["in_app"] != true {
				t.Fatalf("la riga dell'organizzazione è obbligatoria in app: %v", o)
			}
		}
		kinds = append(kinds, map[string]any{"kind": o["kind"], "in_app": false, "email": false})
	}
	if !hasOrg {
		t.Fatalf("manca il tipo %q nelle preferenze: %v", notify.KindOrg, prefs)
	}
	saved := m3.do("PUT", "/api/v1/me/notification-prefs", map[string]any{"kinds": kinds}, http.StatusOK)
	for _, k := range asList(saved["kinds"]) {
		if o := asObj(k); o["kind"] == notify.KindOrg && (o["in_app"] != true || o["email"] != false) {
			t.Fatalf("togliere tutto lascia l'avviso in app e toglie l'email: %v", o)
		}
		if o := asObj(k); o["kind"] == notify.KindComment && o["in_app"] != false {
			t.Fatalf("gli altri tipi restano silenziabili: %v", o)
		}
	}

	// Una richiesta aperta e una riservata (m4 non è nell'elenco di chi la vede).
	mk := func(title string) (string, string) {
		c := adm.do("POST", "/api/v1/demand/requests", map[string]any{"title": title}, http.StatusCreated)
		return c["key"].(string), c["id"].(string)
	}
	_, openID := mk("Richiesta aperta")
	_, secretID := mk("Richiesta riservata")
	adm.do("PUT", "/api/v1/elements/"+secretID+"/confidential",
		map[string]any{"on": true, "members": []string{e.ids["m1"], e.ids["m2"], e.ids["m3"]}}, http.StatusOK)

	count := func(who, element string) int {
		var n int
		if err := testDB.Owner.QueryRow(ctx, `select count(*) from notifications where kind = 'org' and member_id = $1::uuid and element_id = $2::uuid`, e.ids[who], element).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	mails := func(who, element string) int {
		var n int
		if err := testDB.Owner.QueryRow(ctx, `select count(*) from outbox_events o join notifications n on n.id::text = o.payload->>'notification_id'
			where o.kind = 'notification.email' and n.kind = 'org' and n.member_id = $1::uuid and n.element_id = $2::uuid`, e.ids[who], element).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// La richiesta entra in Triage: l'amministratore (autore) la fa avanzare.
	for _, id := range []string{openID, secretID} {
		adm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	}
	for _, who := range []string{"m1", "m2", "m3", "m4"} {
		if n := count(who, openID); n != 0 {
			t.Fatalf("%s ha già un avviso prima di Triage: %d", who, n)
		}
	}
	for _, id := range []string{openID, secretID} {
		adm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	}
	// Richiesta aperta: tutto il PMO, tranne l'autore; una sola notifica a testa.
	for _, who := range []string{"m1", "m2", "m3", "m4"} {
		if n := count(who, openID); n != 1 {
			t.Fatalf("%s: avvisi sulla richiesta aperta: %d, attesa 1", who, n)
		}
	}
	if n := count("admin", openID); n != 0 {
		t.Fatalf("l'autore non avvisa sé stesso: %d", n)
	}
	// Richiesta riservata: chi non la può leggere non riceve niente.
	for who, want := range map[string]int{"m1": 1, "m2": 1, "m3": 1, "m4": 0, "admin": 0} {
		if n := count(who, secretID); n != want {
			t.Fatalf("%s: avvisi sulla riservata: %d, attesi %d", who, n, want)
		}
	}
	// Email: m1 e m2 sì; m3 ha tolto l'email; m4 sì ma solo sull'aperta.
	for who, want := range map[string]int{"m1": 1, "m2": 1, "m3": 0, "m4": 1} {
		if n := mails(who, openID); n != want {
			t.Fatalf("%s: email sulla richiesta aperta: %d, attese %d", who, n, want)
		}
	}
	// m3 ha silenziato tutto e riceve comunque l'avviso in app; il testo porta la fase e il messaggio.
	var found bool
	for _, it := range asList(m3.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
		o := asObj(it)
		if o["kind"] != notify.KindOrg || o["element_id"] != openID {
			continue
		}
		found = true
		if p := asObj(o["payload"]); p["stage"] != "Triage" || p["message"] != "Da guardare entro domani" || p["event"] != "phase_enter" {
			t.Fatalf("payload dell'avviso: %v", p)
		}
	}
	if !found {
		t.Fatalf("m3 non vede l'avviso in app")
	}

	// Un altro passaggio (Valutazione) non riavvisa nessuno.
	adm.do("POST", "/api/v1/elements/"+openID+"/transitions", map[string]any{"to": "Valutazione"}, http.StatusOK)
	if n := count("m1", openID); n != 1 {
		t.Fatalf("un'altra fase non deve riavvisare: %d", n)
	}

	// Modifica: il responsabile cambia il messaggio e spegne l'email; il prima e il dopo finiscono nell'audit.
	resp.do("PUT", rules+"/"+ruleID, body("demand_standard", "phase_enter", "Triage", map[string]any{"email": false, "message": "Nuovo testo"}), http.StatusOK)
	if got := audited(t, ctx, "notification_rule.update", ruleID); got == nil ||
		asObj(got["before"])["message"] != "Da guardare entro domani" || asObj(got["before"])["email"] != true ||
		asObj(got["after"])["message"] != "Nuovo testo" || asObj(got["after"])["email"] != false || got["key"] != "demand_standard" {
		t.Fatalf("audit della modifica: %v", got)
	}
	if got := audited(t, ctx, "notification_rule.create", ruleID); got == nil || got["before"] != nil || asObj(got["after"])["event"] != "phase_enter" {
		t.Fatalf("audit della creazione: %v", got)
	}
	// Il riquadro «Ultime modifiche qui» del processo le trova (area processes, per chiave); l'altro responsabile no.
	items := asList(resp.do("GET", "/api/v1/config-audit?area=processes&kind=process&key=demand_standard", nil, http.StatusOK)["items"])
	seen := 0
	for _, it := range items {
		if a, _ := asObj(it)["action"].(string); len(a) > 17 && a[:17] == "notification_rule" {
			seen++
		}
	}
	if seen != 2 {
		t.Fatalf("il registro del processo mostra %d modifiche della regola, attese 2: %v", seen, items)
	}
	resp2.do("GET", "/api/v1/config-audit?area=processes&kind=process&key=demand_standard", nil, http.StatusForbidden)

	// Con l'email spenta nella regola, un'altra richiesta avvisa solo in app.
	_, otherID := mk("Seconda richiesta")
	adm.do("POST", "/api/v1/elements/"+otherID+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	adm.do("POST", "/api/v1/elements/"+otherID+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	if n, ml := count("m1", otherID), mails("m1", otherID); n != 1 || ml != 0 {
		t.Fatalf("regola senza email: avvisi %d, email %d", n, ml)
	}

	// Regola disattivata: niente avviso. Amministratore e process.admin gestiscono tutto.
	resp.do("PUT", rules+"/"+ruleID, body("demand_standard", "phase_enter", "Triage", map[string]any{"enabled": false}), http.StatusOK)
	_, offID := mk("Terza richiesta")
	adm.do("POST", "/api/v1/elements/"+offID+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	adm.do("POST", "/api/v1/elements/"+offID+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	if n := count("m1", offID); n != 0 {
		t.Fatalf("regola spenta: %d avvisi", n)
	}
	pa.do("PUT", rules+"/"+ruleID, body("demand_standard", "phase_enter", "Triage", map[string]any{"enabled": true}), http.StatusOK)

	// Evento «nasce»: regola sul processo, avvisa una persona sola e per ruolo non assegnato (niente).
	created := resp.do("POST", rules, body("demand_standard", "created", "ignorata", map[string]any{
		"recipients": []any{map[string]any{"kind": "member", "id": e.ids["m2"]}}}), http.StatusCreated)
	if created["stage"] != "" {
		t.Fatalf("la nascita non ha una fase: %v", created["stage"])
	}
	nk := adm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nata dopo la regola", "sponsor_id": e.ids["m1"]}, http.StatusCreated)
	newID := nk["id"].(string)
	if n := count("m2", newID); n != 1 {
		t.Fatalf("avviso alla nascita: %d", n)
	}
	if n := count("m1", newID); n != 0 {
		t.Fatalf("alla nascita avvisa solo m2: m1 ha %d", n)
	}

	// Evento «si apre un'approvazione»: la richiesta arriva in Approvazione.
	resp.do("POST", rules, body("demand_standard", "approval_opened", "Approvazione", map[string]any{"message": "Serve il PMO"}), http.StatusCreated)
	adm.do("PATCH", "/api/v1/demand/requests/"+newID, map[string]any{"estimate_low_cents": 8_000_000, "estimate_high_cents": 12_000_000, "estimate_effort_days": 140}, http.StatusNoContent)
	budgetApprovato(t, newID) // si chiede l'approvazione con il budget approvato
	for _, to := range []string{"Inviata", "Triage", "Valutazione", "Prioritizzazione", "Approvazione"} {
		adm.do("POST", "/api/v1/elements/"+newID+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	var nAppr int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from notifications where kind = 'org' and member_id = $1::uuid and element_id = $2::uuid and payload->>'event' = 'approval_opened'`, e.ids["m1"], newID).Scan(&nAppr); err != nil || nAppr != 1 {
		t.Fatalf("avviso all'apertura dell'approvazione: %d %v", nAppr, err)
	}

	// Cancellazione: il responsabile cancella, l'audit conserva la regola com'era.
	resp.do("DELETE", rules+"/"+ruleID, nil, http.StatusNoContent)
	if got := audited(t, ctx, "notification_rule.delete", ruleID); got == nil || got["after"] != nil || asObj(got["before"])["stage"] != "Triage" {
		t.Fatalf("audit della cancellazione: %v", got)
	}
	resp.do("DELETE", rules+"/"+ruleID, nil, http.StatusNotFound)
}

func repeat(s string, n int) string {
	out := make([]byte, 0, len(s)*n)
	for i := 0; i < n; i++ {
		out = append(out, s...)
	}
	return string(out)
}

// wantDeletedName: dopo un'eliminazione il registro dice ancora il nome di ciò che è stato tolto.
func wantDeletedName(t *testing.T, action, id, name string) {
	t.Helper()
	if p := audited(t, context.Background(), action, id); p["name"] != name {
		t.Fatalf("%s: nel registro manca il nome %q: %v", action, name, p)
	}
}

// audited: il payload dell'ultimo evento di audit con quell'azione per la regola.
func audited(t *testing.T, ctx context.Context, action, id string) map[string]any {
	t.Helper()
	var payload map[string]any
	err := testDB.Owner.QueryRow(ctx, `select payload from audit_log where action = $1 and entity_id = $2::uuid order by seq desc limit 1`, action, id).Scan(&payload)
	if err != nil {
		return nil
	}
	return payload
}
