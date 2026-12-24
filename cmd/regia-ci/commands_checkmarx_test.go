package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const checkmarxResults = `{"totalCount":6,"results":[
 {"type":"sca","id":"CVE-2026-1","status":"NEW","state":"TO_VERIFY","severity":"HIGH","data":{"packageIdentifier":"Npm-@acme/es6-lib-4.2.8","recommendedVersion":"4.2.9"},"vulnerabilityDetails":{"cveName":"CVE-2026-1"}},
 {"type":"sca","id":"CVE-2026-2","status":"FIXED","severity":"HIGH","data":{"packageIdentifier":"Npm-old-1.0.0"}},
 {"type":"kics","similarityId":"k1","status":"NEW","state":"NOT_EXPLOITABLE","severity":"MEDIUM","description":"Serve un utente [Taken from KICS]","data":{"queryName":"Missing User","filename":"/Dockerfile","line":1,"expectedValue":"USER","value":"niente","platform":"Dockerfile"}},
 {"type":"sscs-secret-detection","id":"s1","status":"NEW","severity":"CRITICAL","description":"trovato valore-segreto","data":{"ruleName":"cloud-key","ruleDescription":"Chiave cloud","filename":"/src/a.ts","line":4,"validity":"Valid","snippet":"valore-segreto"}},
 {"type":"sast","id":"c1","similarityId":"c9","status":"NEW","state":"CONFIRMED","severity":"HIGH","data":{"queryName":"SQL_Injection","group":"Java","nodes":[{"fileName":"/src/Dao.java","line":12},{"fileName":"/src/Db.java","line":40}]}},
 {"type":"sscs-scorecard","severity":"LOW","data":{}}]}`

func TestCheckmarxResults(t *testing.T) {
	file := filepath.Join(t.TempDir(), "results.json")
	if err := os.WriteFile(file, []byte(checkmarxResults), 0o600); err != nil {
		t.Fatal(err)
	}
	p := nuova(t, nil, nil)
	if c := p.a.run([]string{"checkmarx", "--file", file, "--types", "sca,containers"}); c != 0 {
		t.Fatalf("uscita %d: %s", c, p.tutto())
	}
	if len(p.chiam) != 5 {
		t.Fatalf("invii %d: %s", len(p.chiam), p.tutto())
	}
	all := ""
	for _, c := range p.chiam {
		all += string(c.Grezzo) + "\n"
	}
	for _, want := range []string{`"purl":"pkg:npm/%40acme/es6-lib@4.2.8"`, `"fixed_in":"4.2.9"`, `"scanner":"checkmarx-sca"`, `"file":"src/Dao.java"`, `"line":12`,
		`"tool_state":"not_exploitable"`, `"summary":"Serve un utente"`, `"validity":"Valid"`} {
		if !strings.Contains(all, want) {
			t.Errorf("manca %s in %s", want, all)
		}
	}
	// Le immagini sono state analizzate e non hanno niente: Regia deve saperlo per chiudere ciò che c'era.
	if !strings.Contains(string(p.chiam[1].Grezzo), `"scanner":"checkmarx-containers"`) || !strings.Contains(string(p.chiam[1].Grezzo), `"vulnerabilities":[]`) {
		t.Errorf("immagini: %s", p.chiam[1].Grezzo)
	}
	if strings.Contains(all, "valore-segreto") || strings.Contains(all, "CVE-2026-2") || strings.Contains(all, "to_verify") {
		t.Errorf("è partito ciò che non doveva: %s", all)
	}
}

func TestCheckmarxRefusesWhatItCannotRead(t *testing.T) {
	file := filepath.Join(t.TempDir(), "x.json")
	for body, want := range map[string]string{`{"runs":[]}`: "Checkmarx One", `{"results":[]}`: "--types"} {
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		p := nuova(t, nil, nil)
		if c := p.a.run([]string{"checkmarx", "--file", file}); c != 2 || len(p.chiam) != 0 || !strings.Contains(p.err.String(), want) {
			t.Errorf("%s: uscita %d, invii %d, %s", body, c, len(p.chiam), p.tutto())
		}
	}
}
