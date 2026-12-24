//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

const kindsService = "mag-zeta-api"

// pushKinds manda ciò che trovano gli strumenti sul codice, sulle configurazioni e sulle immagini di base della versione
// in produzione. I valori sono inventati.
func pushKinds(t *testing.T, p *postureEnv, scanned time.Time) {
	t.Helper()
	at := scanned.UTC().Format(time.RFC3339)
	service := map[string]any{"name": kindsService, "repository": "shop/" + kindsService, "application": "MAG"}
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"], body["service"], body["version"], body["scanned_at"] = "regia.devsecops/v1", service, "9.41.7", at
		p.e.a.writeCli.doRaw("POST", "/api/v1/devsecops/"+path, body).expect(t, http.StatusAccepted)
	}
	place := func(rule, validity, file string, line int) map[string]any {
		return map[string]any{"ruleId": rule, "message": map[string]any{"text": "trovato"}, "properties": map[string]any{"validationStatus": validity},
			"locations": []any{map[string]any{"physicalLocation": map[string]any{"artifactLocation": map[string]any{"uri": file},
				"region": map[string]any{"startLine": line, "snippet": map[string]any{"text": "zeta-inventato-998877"}}}}}}
	}
	push("findings", map[string]any{"category": "secret", "report": map[string]any{"version": "2.1.0", "runs": []any{map[string]any{
		"tool": map[string]any{"driver": map[string]any{"name": "2ms", "rules": []any{
			map[string]any{"id": "cloud-key", "shortDescription": map[string]any{"text": "Chiave di un servizio cloud"}},
			map[string]any{"id": "generic-key", "shortDescription": map[string]any{"text": "Chiave generica"}}}}},
		"results": []any{place("cloud-key", "Valid", "src/maps.ts", 4), place("cloud-key", "Unknown", "src/other.ts", 9),
			place("generic-key", "Unknown", "tests/login.test.ts", 11), place("generic-key", "Unknown", "tests/users.test.ts", 12)}}}}})
	file := func(name, actual string) map[string]any {
		return map[string]any{"file_name": "../../path/" + name, "similarity_id": name, "line": 3, "expected_value": "should contain USER", "actual_value": actual}
	}
	push("findings", map[string]any{"category": "config", "report": map[string]any{"kics_version": "v2", "queries": []any{
		map[string]any{"query_name": "Missing User Instruction", "severity": "HIGH", "platform": "Dockerfile", "category": "Build Process", "description": "Serve un utente",
			"files": []any{file("Dockerfile", "RUN curl https://robot:zeta-inventato-998877@repo.example.com"), file("Dockerfile.dev", "no USER")}}}}})
	vuln := func(id, pkg, version, fixed string) map[string]any {
		return map[string]any{"id": id, "severity": "high", "package": pkg, "version": version, "fixed_in": fixed}
	}
	push("vuln-reports", map[string]any{"scanner": "grype-kinds",
		"vulnerabilities": []any{vuln("CVE-2026-70001", "tarlib", "7.5.1", "7.5.9"), vuln("CVE-2026-70002", "ownlib", "1.0.0", "1.0.1")},
		"base_images": []any{map[string]any{"image": "node:24-alpine", "file": "Dockerfile", "vulnerabilities": []any{
			vuln("CVE-2026-70001", "tarlib", "7.5.1", "7.5.9"), vuln("CVE-2026-70003", "musl", "1.2.5", "")}}}})
}

// TestFindingKinds segue ciò che non è una libreria: segreti, configurazioni e immagini di base entrano nelle stesse
// azioni, scadenze, eccezioni, avvisi e grafici delle vulnerabilità.
func TestFindingKinds(t *testing.T) {
	p := newPostureEnv(t)
	p.policy(t, map[string]any{"secret_days": 1})
	pushKinds(t, p, time.Now().Add(-time.Hour))
	dso := p.e.a.dso
	mine := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, x := range dso.do("GET", "/api/v1/devsecops/interventions", nil, http.StatusOK)["items"].([]any) {
			it := x.(map[string]any)
			if it["service"] != kindsService {
				continue
			}
			key := it["kind"].(string)
			if key == "secret" {
				key += fmt.Sprint(" ", it["validity"], " ", it["test"])
			} else if it["image"] != nil {
				key += " " + it["image"].(string)
			}
			out[key] = it
		}
		return out
	}

	t.Run("una riga per lavoro", func(t *testing.T) {
		p.e.retarget(t)
		rows := mine()
		for key, count := range map[string]float64{"secret valid <nil>": 1, "secret unknown <nil>": 1, "secret unknown true": 2, "config": 2, "image node:24-alpine": 2} {
			if rows[key] == nil || rows[key]["count"] != count {
				t.Errorf("%s: %s", key, jsonString(rows[key]))
			}
		}
		if c := rows["config"]; c != nil {
			if places := jsonString(c["places"]); !strings.Contains(places, "should contain USER") || !strings.Contains(places, "***@") {
				t.Errorf("la configurazione non dice che cosa c'è e che cosa manca: %s", places)
			}
		}
		if i := rows["image node:24-alpine"]; i != nil && (fmt.Sprint(i["image_files"]) != "[Dockerfile]" || i["image_fixes"] != 1.0) {
			t.Errorf("immagine di base: %s", jsonString(i))
		}
	})
	t.Run("il valore non resta", func(t *testing.T) {
		if got := p.one("select ((select count(*) from findings f where f::text like '%zeta-inventato%') + (select count(*) from code_scans c where c::text like '%zeta-inventato%'))::text where $1::text is not null"); got != "0" {
			t.Fatalf("il valore del segreto è nel database: %s righe", got)
		}
	})
	t.Run("lo stesso problema sta solo nell'immagine", func(t *testing.T) {
		if got := p.one("select string_agg(coalesce(base_image, '-') || ' ' || layer, ',') from findings where tenant_id = $1 and cve = 'CVE-2026-70001'"); got != "node:24-alpine image" {
			t.Errorf("CVE dell'immagine di base: %s", got)
		}
	})
	secret := p.one("select id::text from findings where tenant_id = $1 and validity = 'valid'")
	t.Run("scadenza e avviso", func(t *testing.T) {
		p.e.retarget(t)
		if got := p.one("select (due_at < now() + interval '25 hours')::text from findings where tenant_id = $1 and id = '" + secret + "'"); got != "true" {
			t.Errorf("il segreto valido non scade in un giorno: %s", got)
		}
		p.tell(t)
		p.tell(t)
		if got := p.told("app_secrets", dso.member, " and payload ->> 'count' = '1' and payload ->> 'due' is not null"); got != "1" {
			t.Errorf("chi fa sicurezza: %s avvisi, atteso 1", got)
		}
		p.forget(t)
	})
	t.Run("nessuna eccezione su un segreto valido", func(t *testing.T) {
		p.e.retarget(t)
		ask := map[string]any{"ids": []string{secret}, "reason": "Lo cambiamo con la prossima versione", "until": time.Now().AddDate(0, 0, 20).Format(time.DateOnly)}
		if r := jsonString(dso.do("POST", "/api/v1/devsecops/vuln/exceptions", ask, http.StatusUnprocessableEntity)); !strings.Contains(r, "revocato") {
			t.Errorf("il rifiuto non dice che cosa fare: %s", r)
		}
		p.policy(t, map[string]any{"secret_days": 1, "valid_secret_waivers": true})
		dso.doRaw("POST", "/api/v1/devsecops/vuln/exceptions", ask).expect(t, http.StatusCreated)
		p.exec(t, "update findings set stage = 'open', exception_id = null where tenant_id = $1 and id = '"+secret+"'")
	})
	t.Run("elenco, grafico e mappa", func(t *testing.T) {
		p.e.retarget(t)
		count := func(category string) int {
			n := 0
			for _, x := range dso.do("GET", "/api/v1/devsecops/vuln/items?limit=200&category="+category, nil, http.StatusOK)["items"].([]any) {
				if x.(map[string]any)["service"] == kindsService {
					n++
				}
			}
			return n
		}
		if s, c, i := count("secret"), count("config"), count("image"); s != 4 || c != 2 || i != 2 {
			t.Errorf("elenco per tipo: segreti %d, configurazioni %d, immagini %d", s, c, i)
		}
		groups := map[string]float64{}
		for _, g := range dso.do("GET", "/api/v1/charts/data?source=vulnerabilities&measure=count&by=type", nil, http.StatusOK)["groups"].([]any) {
			groups[g.(map[string]any)["key"].(string)] = g.(map[string]any)["value"].(float64)
		}
		if groups["secret"] != 4 || groups["config"] != 2 || groups["image"] < 2 || groups["library"] < 1 {
			t.Errorf("grafico per tipo: %v", groups)
		}
		m := jsonString(dso.do("GET", "/api/v1/devsecops/reach?all=1", nil, http.StatusOK))
		if !strings.Contains(m, `"live_secret":true`) {
			t.Error("la mappa non dice del segreto ancora valido")
		}
	})
	t.Run("revocato", func(t *testing.T) {
		p.exec(t, "update findings set validity = 'invalid' where tenant_id = $1 and id = '"+secret+"'")
		if got := p.one("select coalesce(valid_since::text, '-') || coalesce(valid_told_at::text, '-') from findings where tenant_id = $1 and id = '" + secret + "'"); got != "--" {
			t.Errorf("un segreto revocato conserva le date: %s", got)
		}
	})
}
