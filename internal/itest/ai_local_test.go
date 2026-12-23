//go:build devtools

package itest

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Un modello della rete interna: chi arriva quarto vede di essere in coda, e quando il computer si spegne la persona
// lo legge in chiaro.
func TestLocalModelQueueAndOutage(t *testing.T) {
	e := newNotebookEnv(t, "dlocal")
	admin := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	release, arrived := make(chan struct{}), make(chan struct{}, 10)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if strings.HasSuffix(r.URL.Path, "/models") {
			_, _ = io.WriteString(w, `{"data":[{"id":"casa"}]}`)
			return
		}
		arrived <- struct{}{}
		<-release
		_, _ = io.WriteString(w, `{"model":"casa","choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"Ecco."}}]}`)
	}))
	p := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "openai_compat", "name": "Casa", "base_url": model.URL}, 201)
	level := map[string]any{"provider_id": p["id"], "model": "casa"}
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": level, "fast": level}, 200)
	if st := admin.do("GET", "/api/v1/ai/status", nil, 200); st["local"] != true {
		t.Fatal(st)
	}
	if q := admin.do("GET", "/api/v1/ai/queue", nil, 200); q["waiting"] != false {
		t.Fatal(q)
	}
	done := make(chan struct{}, 4)
	ask := func(u *user) {
		u.do("POST", "/api/v1/ai/ask", map[string]any{"question": "Che cosa c'è da fare?"}, 200)
		done <- struct{}{}
	}
	for range 3 {
		go ask(admin)
		<-arrived
	}
	go ask(e.owner)
	waiting := false
	for range 100 {
		if q := e.owner.do("GET", "/api/v1/ai/queue", nil, 200); q["waiting"] == true && q["ahead"] == 0.0 {
			waiting = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if q := admin.do("GET", "/api/v1/ai/queue", nil, 200); !waiting || q["waiting"] != false {
		t.Fatal("la coda non si vede", waiting, q)
	}
	close(release)
	for range 4 {
		<-done
	}
	model.Close()
	if got := e.owner.do("POST", "/api/v1/ai/ask", map[string]any{"question": "Ci sei?"}, 503); got["code"] != "ai.provider_down" {
		t.Fatal(got)
	}
}
