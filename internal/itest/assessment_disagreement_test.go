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
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Il disaccordo sull'esito: chi ha chiesto la valutazione non è d'accordo e la valutazione sale al livello sopra
// chi ha deciso, il responsabile del team, che conferma o cambia l'esito. Finché non decide la valutazione conta
// come aperta. Se ha deciso il responsabile stesso, decide chi amministra l'organizzazione.
func TestValutazioneDisaccordo(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("dis-"+time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Disaccordo", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision,
	}); err != nil {
		t.Fatal(err)
	}
	add := func(name string, in tenant.MemberInput) {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	add("dm", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"Demand management"}})
	add("arch", tenant.MemberInput{Roles: []string{"assessor"}, Groups: []string{"Architetture"}})
	add("capo", tenant.MemberInput{Roles: []string{"assessor"}})
	eng := engine.New()
	ap := approval.Register(eng)
	dem := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dem, Arch: arc, Reviews: rev,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, dm, arch, capo := u("admin"), u("dm"), u("arch"), u("capo")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	// Il team ha un responsabile: è il livello sopra.
	for _, tm := range list(admin.do("GET", "/api/v1/review-config", nil, http.StatusOK)["teams"]) {
		if obj(tm)["name"] == "Architetture" {
			admin.do("PATCH", "/api/v1/review-config/teams/"+obj(tm)["id"].(string), map[string]any{"lead_id": capo.member}, http.StatusOK)
		}
	}
	admin.do("PUT", "/api/v1/review-config/templates/quest_dis/draft", map[string]any{"definition": map[string]any{"name": "Parere",
		"sections": []any{map[string]any{"key": "g", "title": "Generale", "questions": []any{
			map[string]any{"key": "nuovo", "label": "È un sistema nuovo?", "type": "yes_no", "required": true}}}}}}, http.StatusOK)
	admin.do("POST", "/api/v1/review-config/templates/quest_dis/publish", map[string]any{}, http.StatusOK)
	admin.do("POST", "/api/v1/review-config/types", map[string]any{"key": "parere_dis", "name": "Parere d'architettura", "team": "Architetture",
		"scope": "request", "mandatory": true, "template_key": "quest_dis", "outcomes": []any{
			map[string]any{"key": "ok", "label": "Favorevole", "polarity": "positive"},
			map[string]any{"key": "cond", "label": "Con prescrizioni", "polarity": "conditional"},
			map[string]any{"key": "no", "label": "Non favorevole", "polarity": "negative"}}}, http.StatusCreated)

	br := dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo portale"}, http.StatusCreated)
	brKey := br["key"].(string)
	// concluded apre una valutazione, la compila, la manda al team e la fa decidere da who.
	concluded := func(who *user, outcome string) (string, string) {
		t.Helper()
		rv := dm.do("POST", "/api/v1/elements/"+brKey+"/reviews", map[string]any{"type": "parere_dis"}, http.StatusCreated)
		k, id := obj(rv["review"])["key"].(string), obj(rv["element"])["id"].(string)
		dm.do("PUT", "/api/v1/reviews/"+k+"/answers", map[string]any{"answers": map[string]any{"nuovo": true}}, http.StatusOK)
		dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata al team"}, http.StatusOK)
		who.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "In esame"}, http.StatusOK)
		who.do("POST", "/api/v1/reviews/"+k+"/decision", map[string]any{"outcome": outcome, "note": "Il disegno non regge"}, http.StatusOK)
		return k, id
	}
	fact := func(key string) float64 {
		t.Helper()
		f, _ := obj(dm.do("GET", "/api/v1/elements/"+brKey+"/reviews", nil, http.StatusOK)["facts"])[key].(float64)
		return f
	}
	inQueue := func(who *user, k string) bool {
		t.Helper()
		return strings.Contains(jsonString(who.do("GET", "/api/v1/reviews/inbox", nil, http.StatusOK)["dispute"]), `"`+k+`"`)
	}

	// --- Decide il team, chi ha chiesto non è d'accordo: sale al responsabile ------------------------------
	k, _ := concluded(arch, "no")
	if fact("valutazioni_obbligatorie_aperte") != 0 || fact("valutazioni_non_favorevoli") != 1 {
		t.Fatalf("conclusa con esito non favorevole: aperte %v, non favorevoli %v", fact("valutazioni_obbligatorie_aperte"), fact("valutazioni_non_favorevoli"))
	}
	if v := dm.do("GET", "/api/v1/reviews/"+k, nil, http.StatusOK); obj(v["can"])["dispute"] != true || v["dispute"] != nil {
		t.Fatalf("chi ha chiesto la valutazione può aprire il disaccordo: %v", v["can"])
	}
	// Il team non contesta il suo esito; serve il perché.
	arch.do("POST", "/api/v1/reviews/"+k+"/dispute", map[string]any{"note": "ci ripenso"}, http.StatusForbidden)
	dm.do("POST", "/api/v1/reviews/"+k+"/dispute", map[string]any{"note": " "}, http.StatusUnprocessableEntity)
	v := dm.do("POST", "/api/v1/reviews/"+k+"/dispute", map[string]any{"note": "Il sistema nuovo sostituisce due sistemi vecchi"}, http.StatusOK)
	dis := obj(v["dispute"])
	if dis["open"] != true || !strings.Contains(dis["who"].(string), "capo") || obj(v["can"])["dispute"] == true {
		t.Fatalf("disaccordo aperto, decide il responsabile del team: %v", dis)
	}
	dm.do("POST", "/api/v1/reviews/"+k+"/dispute", map[string]any{"note": "ancora"}, http.StatusUnprocessableEntity)
	openInList := func() bool {
		for _, it := range list(dm.do("GET", "/api/v1/elements/"+brKey+"/reviews", nil, http.StatusOK)["items"]) {
			if obj(it)["key"] == k {
				return obj(it)["dispute_open"] == true
			}
		}
		t.Fatal("valutazione assente dall'elenco")
		return false
	}
	if !openInList() {
		t.Fatal("il disaccordo deve risultare aperto anche in elenco")
	}
	// Finché il livello sopra non decide la valutazione conta come aperta.
	if fact("valutazioni_obbligatorie_aperte") != 1 {
		t.Fatalf("con il disaccordo aperto la valutazione conta come aperta: %v", fact("valutazioni_obbligatorie_aperte"))
	}
	// Il responsabile la trova tra le cose da decidere e in «Da fare»; il team no.
	if !inQueue(capo, k) || inQueue(arch, k) {
		t.Fatalf("coda dei disaccordi: responsabile %v, team %v", inQueue(capo, k), inQueue(arch, k))
	}
	todo := jsonString(capo.do("GET", "/api/v1/todo", nil, http.StatusOK)["reviews"])
	if !strings.Contains(todo, `"`+k+`"`) || !strings.Contains(todo, `"role":"dispute"`) {
		t.Fatalf("il disaccordo è tra le cose da fare del responsabile: %s", todo)
	}
	// Decide solo il livello sopra, con il perché e con un esito coerente con le prescrizioni.
	arch.do("POST", "/api/v1/reviews/"+k+"/dispute/decision", map[string]any{"outcome": "ok", "note": "va bene"}, http.StatusForbidden)
	dm.do("POST", "/api/v1/reviews/"+k+"/dispute/decision", map[string]any{"outcome": "ok", "note": "va bene"}, http.StatusForbidden)
	capo.do("POST", "/api/v1/reviews/"+k+"/dispute/decision", map[string]any{"outcome": "cond", "note": ""}, http.StatusUnprocessableEntity)
	capo.do("POST", "/api/v1/reviews/"+k+"/dispute/decision", map[string]any{"outcome": "cond", "note": "Si può fare con una condizione"}, http.StatusUnprocessableEntity)
	// Per decidere rivede anche le prescrizioni; il team, a valutazione conclusa, no.
	arch.do("POST", "/api/v1/reviews/"+k+"/prescriptions", map[string]any{"text": "Dismettere i due sistemi vecchi"}, http.StatusUnprocessableEntity)
	if cv := capo.do("GET", "/api/v1/reviews/"+k, nil, http.StatusOK); obj(cv["can"])["decide_dispute"] != true || obj(cv["can"])["prescribe"] != true {
		t.Fatalf("il responsabile decide e rivede le prescrizioni: %v", cv["can"])
	}
	capo.do("POST", "/api/v1/reviews/"+k+"/prescriptions", map[string]any{"text": "Dismettere i due sistemi vecchi entro l'anno"}, http.StatusCreated)
	v = capo.do("POST", "/api/v1/reviews/"+k+"/dispute/decision", map[string]any{"outcome": "cond", "note": "Si può fare con una condizione"}, http.StatusOK)
	if openInList() {
		t.Fatal("il disaccordo deciso non è più aperto in elenco")
	}
	dis = obj(v["dispute"])
	if dis["open"] != false || dis["decision"] != "changed" || dis["previous_label"] != "Non favorevole" || obj(v["review"])["outcome"] != "cond" {
		t.Fatalf("esito cambiato dal livello sopra: %v, esito %v", dis, obj(v["review"])["outcome"])
	}
	if fact("valutazioni_obbligatorie_aperte") != 0 || fact("valutazioni_non_favorevoli") != 0 {
		t.Fatalf("deciso il disaccordo: aperte %v, non favorevoli %v", fact("valutazioni_obbligatorie_aperte"), fact("valutazioni_non_favorevoli"))
	}
	if inQueue(capo, k) {
		t.Fatal("deciso il disaccordo, la valutazione esce dalla coda")
	}
	// La decisione del livello sopra chiude: niente secondo disaccordo, niente altre prescrizioni.
	dm.do("POST", "/api/v1/reviews/"+k+"/dispute", map[string]any{"note": "non mi convince"}, http.StatusUnprocessableEntity)
	capo.do("POST", "/api/v1/reviews/"+k+"/prescriptions", map[string]any{"text": "Un'altra"}, http.StatusUnprocessableEntity)
	// La storia della richiesta racconta il disaccordo e la decisione.
	hist := jsonString(dm.do("GET", "/api/v1/elements/"+br["id"].(string)+"/activity", nil, http.StatusOK))
	if !strings.Contains(hist, "dispute_opened") || !strings.Contains(hist, "dispute_decided") {
		t.Fatalf("la storia della richiesta non racconta il disaccordo: %.600s", hist)
	}

	// --- Ha deciso il responsabile: sopra di lui decide chi amministra l'organizzazione --------------------
	k2, _ := concluded(capo, "no")
	v = dm.do("POST", "/api/v1/reviews/"+k2+"/dispute", map[string]any{"note": "Stesso motivo di prima"}, http.StatusOK)
	if who := obj(v["dispute"])["who"].(string); !strings.Contains(who, "amministra") {
		t.Fatalf("se ha deciso il responsabile, decide chi amministra: %s", who)
	}
	if inQueue(capo, k2) {
		t.Fatal("il responsabile non decide sul disaccordo che riguarda il suo esito")
	}
	// Chi amministra lo trova tra le cose da decidere (e non trova quello che spettava al responsabile, già deciso).
	if !inQueue(admin, k2) || inQueue(admin, k) {
		t.Fatal("il disaccordo senza un livello sopra deve stare nella coda di chi amministra, e solo quello")
	}
	if n := jsonString(admin.do("GET", "/api/v1/notifications", nil, http.StatusOK)); !strings.Contains(n, k2) {
		t.Fatalf("chi amministra va avvisato del disaccordo da decidere: %.400s", n)
	}
	capo.do("POST", "/api/v1/reviews/"+k2+"/dispute/decision", map[string]any{"outcome": "no", "note": "Confermo"}, http.StatusForbidden)
	v = admin.do("POST", "/api/v1/reviews/"+k2+"/dispute/decision", map[string]any{"outcome": "no", "note": "L'esito regge"}, http.StatusOK)
	if dis = obj(v["dispute"]); dis["decision"] != "confirmed" || dis["open"] != false || obj(v["review"])["outcome"] != "no" {
		t.Fatalf("esito confermato da chi amministra: %v", dis)
	}
}
