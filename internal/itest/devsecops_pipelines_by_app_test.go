//go:build devtools

package itest

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

const pipelinesPath = "/api/v1/devsecops/pipelines/applications"

// TestPipelinesByApplication: una riga per applicazione, ferma per chi deve muoversi, con gli stessi giorni della scheda.
func TestPipelinesByApplication(t *testing.T) {
	p := newPostureEnv(t)
	for _, s := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"non arriva niente", p.lineSilent}, {"modifica da guardare", p.lineReview}, {"modifica da sistemare", p.lineFix},
		{"ramo principale rotto", p.lineBroken}, {"servizio senza applicazione", p.lineLoose}, {"chi può", p.linePermissions},
	} {
		if !t.Run(s.name, func(t *testing.T) { p.e.retarget(t); s.run(t) }) {
			return
		}
	}
	p.hide(t)
	t.Run("applicazione riservata", func(t *testing.T) {
		p.e.retarget(t)
		if body := p.e.a.dso.doRaw("GET", pipelinesPath, nil).body; strings.Contains(body, p.appID) {
			t.Error("le pipeline mostrano un'applicazione riservata")
		}
	})
}

// line è la riga di un'applicazione; nil se non c'è.
func (p *postureEnv) line(t *testing.T, id string) map[string]any {
	t.Helper()
	for _, l := range postureList(p.e.a.dso.do("GET", pipelinesPath, nil, http.StatusOK), "items") {
		if l["id"] == id {
			return l
		}
	}
	return nil
}

func (p *postureEnv) wantLine(t *testing.T, state string, review, fix, waiting int) map[string]any {
	t.Helper()
	l := p.line(t, p.webApp)
	if l == nil || l["state"] != state || l["review"] != float64(review) || l["fix"] != float64(fix) || len(postureList(l, "waiting")) != waiting {
		t.Fatalf("attesi %s, %d da guardare, %d da sistemare: %v", state, review, fix, l)
	}
	return l
}

// now è l'ora del server: nelle prove non è quella vera.
func (p *postureEnv) now(t *testing.T) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, p.e.a.dso.do("GET", pipelinesPath, nil, http.StatusOK)["at"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// built manda l'esito dei controlli di un commit; pr è il numero della pull request, se è per una.
func (p *postureEnv) built(t *testing.T, service map[string]any, ref, commit, verdict string, daysAgo, pr int) {
	t.Helper()
	body := map[string]any{"format": "regia.devsecops/v1", "service": service, "commit": commit, "ref": ref, "run_id": commit, "verdict": verdict,
		"at":     p.now(t).AddDate(0, 0, -daysAgo).Add(-time.Hour).Format(time.RFC3339),
		"checks": []any{map[string]any{"name": "unit", "stage": "Prove", "mode": "block", "outcome": verdict}}}
	if pr > 0 {
		body["target"], body["pull_request"] = "main", pr
	}
	p.e.a.writeCli.doRaw("POST", "/api/v1/devsecops/check-runs", body).expect(t, http.StatusAccepted)
}

func (p *postureEnv) webService() map[string]any {
	return map[string]any{"name": p.webSvc, "repository": "shop/web-zeta-api", "application": p.e.a.appCode}
}

func (p *postureEnv) lineSilent(t *testing.T) {
	p.exec(t, "delete from branches where tenant_id = $1")
	p.exec(t, "delete from check_runs where tenant_id = $1")
	p.wantLine(t, "silent", 0, 0, 0)
	p.exec(t, "update ext_application set origin = 'third_party' where tenant_id = $1 and element_id = '"+p.webApp+"'")
	if l := p.line(t, p.webApp); l != nil {
		t.Errorf("il software di altri non ha pipeline nostre: %v", l)
	}
	p.exec(t, "update ext_application set origin = 'internal' where tenant_id = $1 and element_id = '"+p.webApp+"'")
}

func (p *postureEnv) lineReview(t *testing.T) {
	p.built(t, p.webService(), "main", "aaaaaaa1", "passed", 9, 0)
	p.wantLine(t, "calm", 0, 0, 0)
	p.built(t, p.webService(), "feature/zeta", "bbbbbbb1", "passed", 4, 12)
	l := p.wantLine(t, "review", 1, 0, 1)
	if w := postureList(l, "waiting")[0]; w["turn"] != "review" || w["ref"] != "feature/zeta" || w["service"] != p.webSvc {
		t.Errorf("la modifica dice qual è e in quale parte: %v", w)
	}
}

func (p *postureEnv) lineFix(t *testing.T) {
	p.built(t, p.webService(), "feature/zeta", "bbbbbbb2", "failed", 2, 12)
	p.wantLine(t, "fix", 0, 1, 1)
	// Un ramo di lavoro senza pull request che non passa non chiede niente a nessuno.
	p.built(t, p.webService(), "attempt", "ccccccc1", "failed", 2, 0)
	if l := p.wantLine(t, "fix", 0, 1, 1); l["going"] != float64(1) {
		t.Errorf("il ramo di lavoro è in corso: %v", l)
	}
}

func (p *postureEnv) lineBroken(t *testing.T) {
	for i, day := range []int{6, 5, 1} {
		p.built(t, p.webService(), "main", "ddddddd"+strconv.Itoa(i), "failed", day, 0)
	}
	l := p.wantLine(t, "broken", 0, 1, 1)
	broken := postureList(l, "broken")
	if len(broken) != 1 || broken[0]["stage"] != "Prove" || broken[0]["at_least"] != false {
		t.Fatalf("che cosa non passa: %v", broken)
	}
	since, err := time.Parse(time.RFC3339, broken[0]["since"].(string))
	if err != nil || int(p.now(t).Sub(since).Hours()/24) != 6 {
		t.Errorf("è rotto dal primo controllo fallito, sei giorni fa: %v", broken[0]["since"])
	}
	if got := postureList(l, "results"); len(got) != 4 || got[0]["failed"] != false || got[3]["failed"] != true {
		t.Errorf("gli esiti vanno dal più vecchio: %v", got)
	}
	// La scheda dell'applicazione conta gli stessi giorni.
	for _, s := range postureList(p.e.a.dso.do("GET", "/api/v1/devsecops/journeys?application="+p.webApp, nil, http.StatusOK), "items") {
		for _, b := range postureList(s, "branches") {
			if a, _ := b["attention"].(map[string]any); b["turn"] == "broken" && a["days"] != float64(6) {
				t.Errorf("la scheda dice altri giorni: %v", a)
			}
		}
	}
}

func (p *postureEnv) lineLoose(t *testing.T) {
	p.built(t, map[string]any{"name": "loose-zeta", "repository": "shop/loose-zeta"}, "main", "eeeeeee1", "failed", 1, 0)
	id := p.one("select id::text from services where tenant_id = $1 and name = 'loose-zeta'")
	if l := p.line(t, id); l == nil || l["application"] != nil || l["title"] != "loose-zeta" || l["state"] != "broken" {
		t.Errorf("un servizio senza applicazione ha la sua riga: %v", l)
	}
}

func (p *postureEnv) linePermissions(t *testing.T) {
	p.e.a.outsider.doRaw("GET", pipelinesPath, nil).expect(t, http.StatusForbidden)
	if body := p.e.b.dso.doRaw("GET", pipelinesPath, nil).body; strings.Contains(body, p.webApp) {
		t.Error("un'altra organizzazione vede l'applicazione")
	}
	if body := p.e.a.dso.doRaw("GET", pipelinesPath+"?mine=1", nil).body; strings.Contains(body, "loose-zeta") || strings.Contains(body, p.webApp) {
		t.Error("fra le applicazioni dei propri team ce ne sono di altri")
	}
}
