//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// answersEnv è un'organizzazione con un tipo di valutazione che nessuno decide («parere_auto»): vale l'esito calcolato
// dalle risposte. Il team è Architetture (arch), con capo come responsabile; compila dm, che apre le richieste.
type answersEnv struct {
	t                     *testing.T
	slug                  string
	rev                   *reviews.Service
	admin, dm, arch, capo *user
}

func newAnswersEnv(t *testing.T) *answersEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("auto-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Chiusura dalle risposte", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision},
	}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"dm":   {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"arch": {Roles: []string{"assessor"}, Groups: []string{"Architetture"}, Units: []string{"architecture"}},
		"capo": {Roles: []string{"assessor"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	e := &answersEnv{t: t, slug: slug, rev: reviews.Register(eng)}
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Reviews: e.rev, Requirements: requirements.Register(eng, ap),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	t.Cleanup(srv.Close)
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	e.admin, e.dm, e.arch, e.capo = u("admin"), u("dm"), u("arch"), u("capo")
	setReviewLead(t, e.admin, "architecture", e.capo.member)

	e.admin.do("POST", "/api/v1/fields", map[string]any{"key": "punti_auto", "name": "Punti", "data_type": "decimal"}, http.StatusCreated)
	e.admin.do("PUT", "/api/v1/fields/punti_auto/types/business_request", map[string]any{}, http.StatusOK)
	e.template("quest_auto", map[string]any{"thresholds": []any{map[string]any{"min": 0, "outcome": "no"}, map[string]any{"min": 50, "outcome": "ok"}}})
	e.newType("parere_auto", "quest_auto", "answers")
	return e
}

// template pubblica un questionario: una domanda a punti e due sì/no, che propongono una prescrizione e un requisito.
func (e *answersEnv) template(key string, scoring any) map[string]any {
	e.t.Helper()
	def := map[string]any{"name": "Parere", "sections": []any{map[string]any{"key": "g", "title": "Generale", "questions": []any{
		map[string]any{"key": "maturity", "label": "Quanto è matura la soluzione?", "type": "scale", "min": 1, "max": 5, "required": true},
		map[string]any{"key": "internet", "label": "È esposta a Internet?", "type": "yes_no", "required": true},
		map[string]any{"key": "backup", "label": "Serve una copia dei dati?", "type": "yes_no"},
	}}}, "derivations": []any{
		map[string]any{"key": "two_factor", "when": "internet: sì", "text": "Accesso con due fattori"},
		map[string]any{"key": "daily_backup", "kind": "requirement", "when": "backup: sì", "title": "Copia ogni notte", "text": "I dati si copiano ogni notte"},
	}}
	if scoring != nil {
		def["scoring"] = scoring
	}
	e.admin.do("PUT", "/api/v1/review-config/templates/"+key+"/draft", map[string]any{"definition": def}, http.StatusOK)
	out := e.admin.do("GET", "/api/v1/review-config/templates/"+key, nil, http.StatusOK)
	e.admin.do("POST", "/api/v1/review-config/templates/"+key+"/publish", map[string]any{}, http.StatusOK)
	return out
}

func (e *answersEnv) newType(key, template, deciders string) map[string]any {
	e.t.Helper()
	return e.admin.do("POST", "/api/v1/review-config/types", map[string]any{"key": key, "name": "Tipo " + key, "team": "Architetture",
		"scope": "request", "mandatory": true, "template_key": template, "deciders": deciders, "outcomes": []any{
			map[string]any{"key": "ok", "label": "Favorevole", "polarity": "positive"},
			map[string]any{"key": "cond", "label": "Con prescrizioni", "polarity": "conditional"},
			map[string]any{"key": "no", "label": "Non favorevole", "polarity": "negative"}},
		"output_fields": []any{map[string]any{"source": "percent", "field": "punti_auto"}}}, http.StatusCreated)
}

// filled apre una valutazione su una richiesta nuova e la compila; restituisce richiesta, chiave e id della valutazione.
func (e *answersEnv) filled(typ string, answers map[string]any) (request, key, id string) {
	e.t.Helper()
	request = e.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo portale"}, http.StatusCreated)["key"].(string)
	key, id = e.open(request, typ, answers)
	return request, key, id
}

func (e *answersEnv) open(request, typ string, answers map[string]any) (key, id string) {
	e.t.Helper()
	rv := e.dm.do("POST", "/api/v1/elements/"+request+"/reviews", map[string]any{"type": typ}, http.StatusCreated)
	key, id = asObj(rv["review"])["key"].(string), asObj(rv["element"])["id"].(string)
	e.dm.do("PUT", "/api/v1/reviews/"+key+"/answers", map[string]any{"answers": answers}, http.StatusOK)
	return key, id
}

func (e *answersEnv) send(id string) map[string]any {
	e.t.Helper()
	return e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata al team"}, http.StatusOK)
}

func (e *answersEnv) view(key string) map[string]any {
	e.t.Helper()
	return e.dm.do("GET", "/api/v1/reviews/"+key, nil, http.StatusOK)
}

func (e *answersEnv) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := testDB.Owner.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// told dice se la persona ha ricevuto un avviso sulla valutazione.
func (e *answersEnv) told(u *user, id string) bool {
	e.t.Helper()
	return e.count(`select count(*) from notifications where member_id::text = $1 and element_id::text = $2`, u.member, id) > 0
}

// Chi compila legge prima dell'invio con quale esito si chiude; inviandola la valutazione è conclusa, senza nessuno che
// decida, e fa tutto ciò che fa una decisione del team. Al team non arriva niente.
func TestReviewClosesByAnswers(t *testing.T) {
	e := newAnswersEnv(t)
	request, key, id := e.filled("parere_auto", map[string]any{"maturity": 5.0, "backup": true})
	if c := asObj(e.view(key)["answers_close"]); c["closed"] != false || c["why"] != "missing" || c["outcome"] != nil {
		t.Fatalf("con una risposta che manca: %v", c)
	}
	v := e.dm.do("PUT", "/api/v1/reviews/"+key+"/answers", map[string]any{"answers": map[string]any{"internet": false}}, http.StatusOK)
	if c := asObj(v["answers_close"]); asObj(c["outcome"])["key"] != "ok" || c["why"] != nil || c["send_to"] != "Inviata al team" {
		t.Fatalf("prima dell'invio si legge l'esito: %v", c)
	}
	e.send(id)

	v = e.view(key)
	r := asObj(v["review"])
	if r["stage"] != "concluded" || r["outcome"] != "ok" || r["decided_by"] != nil || r["due_on"] != nil || asObj(v["answers_close"])["closed"] != true {
		t.Fatalf("la valutazione doveva chiudersi da sola: %v, %v", r, v["answers_close"])
	}
	if asObj(v["element"])["state"] != "Conclusa" {
		t.Fatalf("fase del processo: %v", asObj(v["element"])["state"])
	}
	if e.told(e.arch, id) || e.count(`select count(*) from notifications where element_id::text = $1 and member_id::text = $2 and kind <> 'phase'`, id, e.capo.member) != 0 {
		t.Fatal("il team non va avvisato: non deve fare niente")
	}
	if got := jsonString(e.arch.do("GET", "/api/v1/reviews/inbox", nil, http.StatusOK)); strings.Contains(got, `"`+key+`"`) {
		t.Fatalf("la valutazione non è nella coda del team: %s", got)
	}
	el := e.admin.do("GET", "/api/v1/elements/"+request, nil, http.StatusOK)
	if got := asObj(asObj(el["element"])["fields"])["punti_auto"]; got != 100.0 {
		t.Fatalf("campo di uscita: %v", got)
	}
	if n := e.count(`select count(*) from audit_log where entity_id::text = $1 and action = 'review.close_by_answers' and payload->>'outcome' = 'ok'`, id); n != 1 {
		t.Fatalf("il registro deve dire che si è chiusa da sola: %d", n)
	}
	if n := e.count(`select count(*) from audit_log where entity_id::text = $1 and action = 'review.decide'`, id); n != 0 {
		t.Fatalf("nessuno ha deciso: %d", n)
	}
	if n := e.count(`select count(*) from activities a join elements x on x.id = a.element_id where x.ref = $1 and a.kind = 'review'
		and a.field_key = 'decided' and a.added->>'by_answers' = 'true' and x.tenant_id = (select id from tenants where slug = $2)`, request, e.slug); n != 1 {
		t.Fatalf("la storia della richiesta deve dirlo: %d", n)
	}
	if got := jsonString(v["requirement_proposals"]); strings.Contains(got, `"requirement":null`) || !strings.Contains(got, "Copia ogni notte") {
		t.Fatalf("il requisito proposto dalle risposte doveva nascere: %s", got)
	}
	if got := asObj(e.dm.do("GET", "/api/v1/elements/"+request+"/reviews", nil, http.StatusOK)["facts"])["open_mandatory_assessments"]; got != 0.0 {
		t.Fatalf("la valutazione conta ancora come aperta: %v", got)
	}

	// Si può rifare come le altre: la nuova prende il posto della vecchia, e si chiude da sola anche lei.
	key2, id2 := e.open(request, "parere_auto", map[string]any{"maturity": 1.0, "internet": false, "backup": false})
	e.send(id2)
	if r := asObj(e.view(key2)["review"]); r["outcome"] != "no" || r["stage"] != "concluded" {
		t.Fatalf("con il punteggio più basso l'esito è non favorevole, e non serve una motivazione: %v", r)
	}
	if r := asObj(e.view(key)["review"]); r["superseded_by"] != key2 {
		t.Fatalf("la prima è sostituita: %v", r["superseded_by"])
	}
}

// Le regole «review:<tipo>» scattano anche se l'esito non l'ha deciso nessuno.
func TestReviewClosedByAnswersRunsRules(t *testing.T) {
	e := newAnswersEnv(t)
	e.newType("parere_dopo", "quest_auto", "team")
	def := asObj(e.admin.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)["current"])
	def["rules"] = append(asList(def["rules"]), map[string]any{"key": "after_auto", "name": "Dopo il parere", "on": "review:parere_auto",
		"when": "assessment.outcome: ok", "actions": []any{map[string]any{"kind": "open_review", "ref": "parere_dopo"}}})
	e.admin.do("PUT", "/api/v1/processes/demand_standard/draft", map[string]any{"definition": def, "notes": "Dopo il parere"}, http.StatusOK)
	e.admin.do("POST", "/api/v1/processes/demand_standard/publish", map[string]any{"notes": "Dopo il parere"}, http.StatusOK)
	request, _, id := e.filled("parere_auto", map[string]any{"maturity": 5.0, "internet": false, "backup": false})
	e.send(id)
	if got := jsonString(e.dm.do("GET", "/api/v1/elements/"+request+"/reviews", nil, http.StatusOK)["items"]); !strings.Contains(got, `"parere_dopo"`) {
		t.Fatalf("la regola doveva aprire la seconda valutazione: %s", got)
	}
}

// Le prescrizioni proposte dalle risposte si danno per accettate, e l'esito diventa quello «con prescrizioni».
func TestReviewClosedByAnswersAcceptsDirectives(t *testing.T) {
	e := newAnswersEnv(t)
	_, key, id := e.filled("parere_auto", map[string]any{"maturity": 5.0, "internet": true, "backup": false})
	if c := asObj(e.view(key)["answers_close"]); asObj(c["outcome"])["key"] != "cond" {
		t.Fatalf("prima dell'invio: %v", c)
	}
	e.send(id)
	v := e.view(key)
	if r := asObj(v["review"]); r["outcome"] != "cond" || r["stage"] != "concluded" {
		t.Fatalf("esito con prescrizioni: %v", r)
	}
	p := asList(v["prescriptions"])
	if len(p) != 1 || asObj(p[0])["status"] != "accepted" || asObj(p[0])["decided_by"] != nil {
		t.Fatalf("prescrizione accettata da nessuno in particolare: %v", p)
	}
	if got := jsonString(e.dm.do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)); !strings.Contains(got, "Chiusa dalle risposte") {
		t.Fatalf("la storia della valutazione deve dire perché è avanzata da sola: %.600s", got)
	}
}

// Se l'esito non si può calcolare la valutazione non si ferma: la esamina il team, che solo ora viene avvisato e ha la
// sua scadenza, e la pagina dice perché.
func TestReviewWithoutOutcomeGoesToTeam(t *testing.T) {
	e := newAnswersEnv(t)
	e.template("quest_plain", nil)
	e.newType("parere_senza_punti", "quest_plain", "answers")
	_, key, id := e.filled("parere_senza_punti", map[string]any{"maturity": 5.0, "internet": false})
	if c := asObj(e.view(key)["answers_close"]); c["why"] != "no_score" || e.told(e.arch, id) {
		t.Fatalf("prima dell'invio: %v, team avvisato %v", c, e.told(e.arch, id))
	}
	e.send(id)
	v := e.view(key)
	if r := asObj(v["review"]); r["stage"] != "submitted" || r["due_on"] == nil || r["submitted_at"] == nil || asObj(v["answers_close"])["why"] != "no_score" {
		t.Fatalf("la valutazione va al team con la sua scadenza: %v, %v", r, v["answers_close"])
	}
	if !e.told(e.arch, id) {
		t.Fatal("il team va avvisato quando gli tocca")
	}
	// Dopo i chiarimenti resta al team, anche se intanto il modello o le risposte basterebbero.
	e.arch.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "In esame"}, http.StatusOK)
	e.arch.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Chiarimenti", "comment": "Quali dati?"}, http.StatusOK)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "In esame"}, http.StatusOK)
	v = e.arch.do("POST", "/api/v1/reviews/"+key+"/decision", map[string]any{"outcome": "ok"}, http.StatusOK)
	if r := asObj(v["review"]); r["stage"] != "concluded" || r["decided_by"] != "arch" {
		t.Fatalf("la decide il team, come le altre: %v", r)
	}
}

// Il processo della valutazione rifiuta la chiusura: ciò che era già stato scritto si annulla e la valutazione va al team.
func TestReviewCloseRefusedByProcessGoesToTeam(t *testing.T) {
	e := newAnswersEnv(t)
	def := asObj(e.admin.do("GET", "/api/v1/processes/review_standard", nil, http.StatusOK)["current"])
	def["gates"] = append(asList(def["gates"]), map[string]any{"key": "never", "name": "Mai", "condition": "stage: mai", "message": "non ancora"})
	for _, x := range asList(def["transitions"]) {
		if tr := asObj(x); tr["to"] == "Conclusa" {
			tr["gates"] = []any{"never"}
		}
	}
	e.admin.do("PUT", "/api/v1/processes/review_standard/draft", map[string]any{"definition": def, "notes": "Controllo in più"}, http.StatusOK)
	e.admin.do("POST", "/api/v1/processes/review_standard/publish", map[string]any{"notes": "Controllo in più"}, http.StatusOK)
	_, key, id := e.filled("parere_auto", map[string]any{"maturity": 5.0, "internet": true, "backup": false})
	e.send(id)
	v := e.view(key)
	r := asObj(v["review"])
	if r["stage"] != "submitted" || r["outcome"] != nil || asObj(v["element"])["state"] != "Inviata al team" || asObj(v["answers_close"])["why"] != "blocked" {
		t.Fatalf("la valutazione torna com'era appena inviata: %v, %v", r, v["answers_close"])
	}
	if p := asList(v["prescriptions"]); len(p) != 1 || asObj(p[0])["status"] != "proposed" {
		t.Fatalf("le prescrizioni aspettano ancora il team: %v", p)
	}
	if !e.told(e.arch, id) {
		t.Fatal("il team va avvisato")
	}
}

// Su una valutazione chiusa da sola il disaccordo va al team, che non l'aveva ancora vista: decide chiunque ne faccia
// parte, non solo il responsabile.
func TestReviewClosedByAnswersDisputeGoesToTeam(t *testing.T) {
	e := newAnswersEnv(t)
	_, key, id := e.filled("parere_auto", map[string]any{"maturity": 1.0, "internet": false, "backup": false})
	e.send(id)
	v := e.dm.do("POST", "/api/v1/reviews/"+key+"/dispute", map[string]any{"note": "La soluzione è già in uso altrove"}, http.StatusOK)
	if who, _ := asObj(v["dispute"])["who"].(string); !strings.Contains(who, "Architetture") || !strings.Contains(who, "arch") {
		t.Fatalf("decide il team: %v", v["dispute"])
	}
	inQueue := func(u *user) bool {
		return strings.Contains(jsonString(u.do("GET", "/api/v1/reviews/inbox", nil, http.StatusOK)["dispute"]), `"`+key+`"`)
	}
	if !inQueue(e.arch) || !inQueue(e.capo) || inQueue(e.admin) || !e.told(e.arch, id) {
		t.Fatalf("code: team %v, responsabile %v, amministratore %v, avviso %v", inQueue(e.arch), inQueue(e.capo), inQueue(e.admin), e.told(e.arch, id))
	}
	e.dm.do("POST", "/api/v1/reviews/"+key+"/dispute/decision", map[string]any{"outcome": "ok", "note": "Va bene"}, http.StatusForbidden)
	v = e.arch.do("POST", "/api/v1/reviews/"+key+"/dispute/decision", map[string]any{"outcome": "ok", "note": "È già in uso altrove"}, http.StatusOK)
	if d := asObj(v["dispute"]); d["decision"] != "changed" || d["decided_by"] != "arch" || d["by_admin"] == true || asObj(v["review"])["outcome"] != "ok" {
		t.Fatalf("esito cambiato dal team: %v", d)
	}
}

// La configurazione accetta il tipo che nessuno decide, lo porta nell'esportazione e avvisa se il modello non basta.
func TestReviewTypeClosedByAnswersConfig(t *testing.T) {
	e := newAnswersEnv(t)
	typeOf := func(list any, key string) map[string]any {
		for _, x := range asList(list) {
			if asObj(x)["key"] == key {
				return asObj(x)
			}
		}
		t.Fatalf("tipo %s assente", key)
		return nil
	}
	if got := typeOf(e.admin.do("GET", "/api/v1/review-config", nil, http.StatusOK)["types"], "parere_auto"); got["deciders"] != "answers" || got["answers_gap"] != nil {
		t.Fatalf("il modello con le soglie basta: %v", got["answers_gap"])
	}
	pkg := e.admin.do("GET", "/api/v1/review-config/export", nil, http.StatusOK)
	if got := typeOf(pkg["types"], "parere_auto"); got["deciders"] != "answers" {
		t.Fatalf("esportazione: %v", got["deciders"])
	}
	e.admin.do("PATCH", "/api/v1/review-config/types/parere_auto", map[string]any{"deciders": "lead"}, http.StatusOK)
	e.admin.do("POST", "/api/v1/review-config/import", pkg, http.StatusOK)
	if got := typeOf(e.admin.do("GET", "/api/v1/review-config", nil, http.StatusOK)["types"], "parere_auto"); got["deciders"] != "answers" {
		t.Fatalf("importazione: %v", got["deciders"])
	}
	e.admin.do("PATCH", "/api/v1/review-config/types/parere_auto", map[string]any{"deciders": "nobody"}, http.StatusUnprocessableEntity)
	// Un modello senza punti si sceglie lo stesso: il tipo lo dice, e lo dice anche la bozza del modello.
	e.template("quest_plain", nil)
	if got := e.newType("parere_senza_punti", "quest_plain", "answers"); got["answers_gap"] != "no_score" {
		t.Fatalf("avviso sul tipo: %v", got["answers_gap"])
	}
	draft := e.template("quest_plain", nil)
	if got := jsonString(draft["draft_problems"]); !strings.Contains(got, "Tipo parere_senza_punti") || strings.Contains(got, `"error"`) {
		t.Fatalf("avviso sulla bozza del modello: %s", got)
	}
}
