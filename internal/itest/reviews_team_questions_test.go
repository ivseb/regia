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

// Una domanda obbligatoria che spetta al team che valuta: chi compila invia lo stesso, il team non dà l'esito finché non
// ha risposto, e la sua risposta sì o no diventa il dato della richiesta.
func TestRequiredTeamQuestion(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("tmq-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Domande del team", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "arch@" + slug + ".test", Name: "arch", Password: testPassword,
		Roles: []string{"assessor"}, Groups: []string{"Architetture"}, Units: []string{"architecture"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap),
		Arch: architecture.Register(eng), Reviews: reviews.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	arch := login(t, srv.URL, "arch@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	admin.do("POST", "/api/v1/fields", map[string]any{"key": "full_study", "name": "Serve lo studio completo", "data_type": "boolean"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/fields/full_study/types/business_request", map[string]any{}, http.StatusOK)
	question := func(key string) map[string]any {
		return map[string]any{"key": key, "label": "Domanda " + key, "type": "yes_no", "required": true}
	}
	admin.do("PUT", "/api/v1/review-config/templates/team_questions/draft", map[string]any{"definition": map[string]any{
		"name": "Studio",
		"sections": []any{
			map[string]any{"key": "facts", "title": "I fatti", "questions": []any{question("sensitive")}},
			map[string]any{"key": "verdict", "title": "La decisione", "filled_by": "team", "questions": []any{question("study_needed")}},
		},
	}}, http.StatusOK)
	admin.do("POST", "/api/v1/review-config/templates/team_questions/publish", map[string]any{}, http.StatusOK)
	admin.do("POST", "/api/v1/review-config/types", map[string]any{"key": "study", "name": "Studio", "team": "Architetture", "scope": "request",
		"template_key": "team_questions", "output_fields": []any{map[string]any{"source": "answer:study_needed", "field": "full_study"}}}, http.StatusCreated)

	// Anche dove chi compila non può decidere: rispondere alle domande del team fa parte dell'esame.
	admin.do("POST", "/api/v1/admin/responsibilities", map[string]any{"action": "rules", "note": "Separazione",
		"rules": map[string]bool{"independent_reviews": true}}, http.StatusOK)

	br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Portale clienti", "driver": "regulatory"}, http.StatusCreated)
	rv := admin.do("POST", "/api/v1/elements/"+br["key"].(string)+"/reviews", map[string]any{"type": "study"}, http.StatusCreated)
	key, id := obj(rv["review"])["key"].(string), obj(rv["element"])["id"].(string)
	answer := func(u *user, q string) {
		t.Helper()
		u.do("PUT", "/api/v1/reviews/"+key+"/answers", map[string]any{"answers": map[string]any{q: true}}, http.StatusOK)
	}
	move := func(u *user, to string, status int) {
		t.Helper()
		u.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, status)
	}
	// Finché manca una sua risposta chi compila non invia.
	move(admin, "Inviata al team", http.StatusUnprocessableEntity)
	answer(admin, "sensitive")
	for _, x := range list(admin.do("GET", "/api/v1/elements/"+br["key"].(string)+"/reviews", nil, http.StatusOK)["items"]) {
		if got := obj(x)["required_missing"]; got != 0.0 {
			t.Fatalf("a chi compila non manca più nulla: %v", got)
		}
	}
	move(admin, "Inviata al team", http.StatusOK)
	move(arch, "In esame", http.StatusOK)
	decide := func(status int) map[string]any {
		t.Helper()
		return arch.do("POST", "/api/v1/reviews/"+key+"/decision", map[string]any{"outcome": "favorable"}, status)
	}
	if got := jsonString(decide(http.StatusUnprocessableEntity)); !strings.Contains(got, "validation.reviews.team_answers_missing") || !strings.Contains(got, "Domanda study_needed") {
		t.Fatalf("il rifiuto deve dire quale risposta manca: %s", got)
	}
	answer(arch, "study_needed")
	decide(http.StatusOK)
	el := admin.do("GET", "/api/v1/elements/"+br["id"].(string), nil, http.StatusOK)
	if got := obj(obj(el["element"])["fields"])["full_study"]; got != true {
		t.Fatalf("la risposta del team doveva diventare il dato della richiesta: %v", got)
	}
}
