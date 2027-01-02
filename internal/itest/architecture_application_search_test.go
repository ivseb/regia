//go:build devtools

package itest

import (
	"net/http"
	"net/url"
	"testing"
)

// La pagina che elenca le applicazioni visibili promette di cercare anche in che cosa fanno e nel team; i selettori no,
// perché lì serve trovare un'applicazione di cui si sa il nome. I caratteri speciali di ilike restano lettere.
func TestApplicationSearchLooksWhereThePageSays(t *testing.T) {
	e := newAdminEnv(t)
	team := e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Team Liquidazione"}, http.StatusCreated)["id"]
	e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{
		"name": "Alfa", "code": "ALFA", "description": "Calcola i preventivi", "team_id": team}, http.StatusCreated)
	e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Beta 100%", "code": "BETA"}, http.StatusCreated)
	for _, c := range []struct {
		q, details, want string
	}{
		{"alfa", "", "Alfa"},
		{"liquidazione", "", ""},
		{"liquidazione", "true", "Alfa"},
		{"preventivi", "", ""},
		{"preventivi", "true", "Alfa"},
		{"100%", "true", "Beta 100%"},
		{"a%a", "true", ""},
		{"b_ta", "", ""},
	} {
		got := ""
		for _, it := range e.admin.do("GET", "/api/v1/architecture/applications?q="+url.QueryEscape(c.q)+"&details="+c.details, nil, http.StatusOK)["items"].([]any) {
			got += it.(map[string]any)["name"].(string)
		}
		if got != c.want {
			t.Errorf("q=%q details=%q: %q, want %q", c.q, c.details, got, c.want)
		}
	}
}
