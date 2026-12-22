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

// Il team che valuta è un'unità dell'albero: valutano i suoi membri attivi, il suo responsabile cura i
// questionari dei propri tipi e non quelli degli altri, chi esce dall'unità smette di valutare e chi
// amministra passa sempre.
func TestReviewTeamIsUnit(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("rtu-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Team come unità", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision}}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"req":      {MemberType: "requester", Roles: []string{"requester"}},
		"dm":       {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"capo":     {Roles: []string{"viewer"}},
		"capo2":    {Roles: []string{"viewer"}},
		"membro":   {Roles: []string{"assessor"}},
		"uscente":  {Roles: []string{"assessor"}},
		"estraneo": {Roles: []string{"assessor"}},
		"sponsor":  {Roles: []string{"viewer"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Reviews: rev,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, req, man, capo, capo2 := u("admin"), u("req"), u("dm"), u("capo"), u("capo2")
	membro, uscente, estraneo, sponsor := u("membro"), u("uscente"), u("estraneo"), u("sponsor")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	tpl := func(name string) map[string]any {
		return map[string]any{"name": name, "sections": []any{map[string]any{"key": "generale", "title": "Generale", "questions": []any{
			map[string]any{"key": "mfa", "label": "MFA attiva?", "type": "yes_no"}}}}}
	}
	for _, k := range []string{"quest_a", "quest_b"} {
		admin.do("PUT", "/api/v1/review-config/templates/"+k+"/draft", map[string]any{"definition": tpl(k)}, http.StatusOK)
		admin.do("POST", "/api/v1/review-config/templates/"+k+"/publish", map[string]any{}, http.StatusOK)
	}
	// Due team nell'albero: i responsabili sono quelli delle unità, chi valuta sono i membri.
	unitA := newReviewUnit(t, admin, "team_a", "Team A", capo.member, membro.member, uscente.member)
	newReviewUnit(t, admin, "team_b", "Team B", capo2.member)
	// Un'unità senza codice il cui nome coincide con il codice («Team_A» e «team_a») non prende il posto di
	// quella indicata dal codice.
	admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Team_A", "kind": "department"}, http.StatusCreated)
	for _, ty := range [][3]string{{"tipo_a", "team_a", "quest_a"}, {"tipo_b", "team_b", "quest_b"}} {
		admin.do("POST", "/api/v1/review-config/types", map[string]any{"key": ty[0], "name": ty[0], "team": ty[1], "scope": "request", "template_key": ty[2]}, http.StatusCreated)
	}
	cfg := obj(admin.do("GET", "/api/v1/review-config", nil, http.StatusOK))
	if got := cfg["teams"]; got != nil {
		t.Fatalf("la configurazione non ha più un elenco di team: %v", got)
	}
	for _, ty := range list(cfg["types"]) {
		if obj(ty)["key"] == "tipo_a" && obj(ty)["unit_id"] != unitA {
			t.Fatalf("il tipo va all'unità con il codice team_a: %v", ty)
		}
	}

	// Una richiesta in valutazione con una valutazione del team A, inviata al team.
	br := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta di prova", "sponsor_id": sponsor.member}, http.StatusCreated)
	brKey, brID := br["key"].(string), br["id"].(string)
	move := func(who *user, id, to string, status int, comment ...string) map[string]any {
		body := map[string]any{"to": to}
		if len(comment) > 0 {
			body["comment"] = comment[0]
		}
		return who.do("POST", "/api/v1/elements/"+id+"/transitions", body, status)
	}
	move(req, brID, "Inviata", http.StatusOK)
	move(man, brID, "Triage", http.StatusOK)
	move(man, brID, "Valutazione", http.StatusOK)
	nv := man.do("POST", "/api/v1/elements/"+brKey+"/reviews", map[string]any{"type": "tipo_a"}, http.StatusCreated)
	revID := nv["element"].(map[string]any)["id"].(string)
	move(man, revID, "Inviata al team", http.StatusOK)

	// I membri dell'unità vedono la valutazione nella coda del team; l'estraneo no.
	for _, c := range []struct {
		who  *user
		name string
		want int
	}{{membro, "membro", 1}, {uscente, "uscente", 1}, {capo, "capo", 1}, {estraneo, "estraneo", 0}} {
		if n := len(list(c.who.do("GET", "/api/v1/reviews/inbox", nil, http.StatusOK)["team"])); n != c.want {
			t.Fatalf("coda del team di %s: %d, attese %d", c.name, n, c.want)
		}
	}
	// Valuta chi è nell'unità; chi è fuori no; chi amministra passa.
	move(estraneo, revID, "In esame", http.StatusForbidden)
	move(membro, revID, "In esame", http.StatusOK)

	// Il responsabile dell'unità cura i questionari dei suoi tipi e non quelli di un altro team.
	capo.do("PUT", "/api/v1/review-config/templates/quest_a/draft", map[string]any{"definition": tpl("Rivisto dal responsabile")}, http.StatusOK)
	capo.do("POST", "/api/v1/review-config/templates/quest_a/publish", map[string]any{}, http.StatusOK)
	capo.do("PUT", "/api/v1/review-config/templates/quest_b/draft", map[string]any{"definition": tpl("x")}, http.StatusForbidden)
	capo.do("PATCH", "/api/v1/review-config/types/tipo_b", map[string]any{"sla_days": 3}, http.StatusForbidden)
	capo.do("PATCH", "/api/v1/review-config/types/tipo_a", map[string]any{"sla_days": 3}, http.StatusOK)
	// Chi è solo membro, senza essere responsabile, non cura i questionari.
	membro.do("PUT", "/api/v1/review-config/templates/quest_a/draft", map[string]any{"definition": tpl("x")}, http.StatusForbidden)
	// Chi amministra passa ovunque.
	admin.do("PUT", "/api/v1/review-config/templates/quest_b/draft", map[string]any{"definition": tpl("dall'amministratore")}, http.StatusOK)

	// Chi esce dall'unità non valuta più e la valutazione sparisce dalla sua coda.
	admin.do("DELETE", "/api/v1/org/units/"+unitA+"/members/"+uscente.member, nil, http.StatusNoContent)
	if n := len(list(uscente.do("GET", "/api/v1/reviews/inbox", nil, http.StatusOK)["team"])); n != 0 {
		t.Fatalf("chi è uscito dall'unità ha ancora la valutazione in coda: %d", n)
	}
	move(uscente, revID, "Chiarimenti", http.StatusForbidden, "Che dati passano?")
	move(membro, revID, "Chiarimenti", http.StatusOK, "Che dati passano?")
	// Se il responsabile cambia, i diritti di cura passano al nuovo e lasciano il vecchio.
	admin.do("PATCH", "/api/v1/org/units/"+unitA, map[string]any{"manager_id": capo2.member}, http.StatusOK)
	capo.do("PUT", "/api/v1/review-config/templates/quest_a/draft", map[string]any{"definition": tpl("x")}, http.StatusForbidden)
	capo2.do("PUT", "/api/v1/review-config/templates/quest_a/draft", map[string]any{"definition": tpl("del nuovo responsabile")}, http.StatusOK)
	// Chi amministra decide anche quando non è nell'unità.
	move(admin, revID, "In esame", http.StatusOK)
}
