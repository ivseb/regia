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
	"regia/internal/devtools/fakeai"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Gli elementi scelti per una conversazione arrivano al modello a ogni domanda, riletti con i
// permessi di chi chiede, e restano scritti con la domanda. Un elemento che non si vede non passa.
func TestAITalkAboutItems(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("aiitem-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Elementi " + slug, AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, work.Provision}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Work: work.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	fake := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Finto"}, http.StatusCreated)
	model := "items-" + slug
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true,
		"deep": map[string]any{"provider_id": fake["id"], "model": "scenario:" + model}}, http.StatusOK)
	create := func(title string) (string, string) {
		el := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "description": "Testo di " + title}, http.StatusCreated)
		return el["key"].(string), el["id"].(string)
	}
	first, firstID := create("App per i clienti")
	second, secondID := create("Portale rifatto")

	ask := func(body map[string]any) (string, []any, map[string]any) {
		t.Helper()
		fakeai.Program(model, fakeai.Step{Text: "va bene"})
		res := admin.do("POST", "/api/v1/ai/ask", body, http.StatusOK)
		reqs := fakeai.Requests(model)
		msgs := reqs[0].Messages
		return msgs[len(msgs)-1].Text, res["messages"].([]any)[0].(map[string]any)["refs"].([]any), res
	}
	// Per chiave e per identificativo, senza doppioni.
	text, refs, res := ask(map[string]any{"question": "che cosa non torna?", "items": []string{first, secondID, second}})
	for _, want := range []string{"chiave: " + first, "Testo di App per i clienti", "chiave: " + second, "che cosa non torna?"} {
		if !strings.Contains(text, want) {
			t.Fatalf("al modello manca %q: %s", want, text)
		}
	}
	if len(refs) != 2 || strings.Count(text, "chiave: "+second) != 1 {
		t.Fatalf("elementi salvati con la domanda: %v", refs)
	}
	// La domanda dopo rilegge l'elemento com'è adesso, e la storia non ripete i testi di prima.
	el := admin.do("GET", "/api/v1/elements/"+first, nil, http.StatusOK)["element"].(map[string]any)
	admin.do("PATCH", "/api/v1/elements/"+firstID, map[string]any{"title": "App nuova per i clienti", "version": el["version"]}, http.StatusOK)
	conv := res["conversation"].(map[string]any)["id"]
	text, _, _ = ask(map[string]any{"question": "e adesso?", "items": []string{first}, "conversation_id": conv})
	if !strings.Contains(text, "titolo: App nuova per i clienti") || strings.Contains(text, second) {
		t.Fatalf("l'elemento non è stato riletto: %s", text)
	}
	if history := fakeai.Requests(model)[0].Messages; len(history) != 3 || strings.Contains(history[0].Text, "chiave: ") {
		t.Fatalf("la storia porta anche gli elementi: %+v", history)
	}
	// Un elemento che non c'è si dichiara, senza fermare la conversazione.
	text, refs, _ = ask(map[string]any{"question": "e questo?", "items": []string{"DEM-9999"}})
	if len(refs) != 0 || !strings.Contains(text, "non ci sono più") || strings.Contains(text, "DEM-9999") {
		t.Fatalf("elemento mancante: %v %s", refs, text)
	}
	admin.do("POST", "/api/v1/ai/ask", map[string]any{"question": "troppi", "items": make([]string, 9)}, http.StatusUnprocessableEntity)

	// «Tiriamo le somme» prepara proposte: niente cambia finché la persona non conferma.
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true,
		"deep": map[string]any{"provider_id": fake["id"], "model": "fake-deep"}}, http.StatusOK)
	res = admin.do("POST", "/api/v1/ai/ask", map[string]any{"question": "tiriamo le somme", "items": []string{first}}, http.StatusOK)
	props := res["messages"].([]any)[1].(map[string]any)["proposals"].([]any)
	if len(props) != 1 || props[0].(map[string]any)["status"] != "pending" {
		t.Fatalf("la proposta aspetta la conferma: %v", props)
	}
}
