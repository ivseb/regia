package pipeline

import (
	"strings"
	"testing"

	"regia/internal/modules/devsecops/contract"
)

func TestMaskSecretsKeepsTheInstructionButNotTheSecret(t *testing.T) {
	for in, forbidden := range map[string]string{
		"RUN curl https://robot:s3cr3tValue@repo.example.com/x":             "s3cr3tValue",
		"ENV API_TOKEN=abcd1234efgh":                                        "abcd1234efgh",
		"RUN echo aB3dE5gH7jK9mN1pQ3sT5vX7zZ9bC1dE > /etc/key":              "aB3dE5gH7jK9mN1pQ3sT5vX7zZ9bC1dE",
		`RUN npm config set password "Example-only-1"`:                      "Example-only-1",
		"RUN wget --header 'Authorization: Bearer0123456789' http://x.test": "Bearer0123456789",
	} {
		if got := maskSecrets(in); strings.Contains(got, forbidden) || !strings.Contains(got, "***") {
			t.Errorf("%q → %q: il segreto si legge ancora", in, got)
		}
	}
	plain := "RUN apk add --no-cache libc6-compat should pin the version"
	if got := maskSecrets(plain); got != plain {
		t.Errorf("un'istruzione senza segreti è cambiata: %q", got)
	}
}

func TestDetailsOfSecretRulesNeverKeepTheValue(t *testing.T) {
	d := detailsOf("config", contract.CodeFinding{Rule: "Passwords And Secrets - Generic Password", Expected: "no secret", Actual: "hunter2"})
	if d.Actual != "" || d.Expected != "" {
		t.Fatalf("una regola che cerca password ha conservato il valore: %+v", d)
	}
	if d := detailsOf("secret", contract.CodeFinding{Rule: "jwt", Actual: "hunter2"}); d.Actual != "" {
		t.Fatalf("il dettaglio di un segreto ha conservato il valore: %+v", d)
	}
}

func TestIsTestFile(t *testing.T) {
	for file, want := range map[string]bool{"/tests/observability/redact.test.ts": true, "src/app_test.go": true, "auth/actions/send/test.js": true,
		"/.env.example": false, "/app/contest/key.ts": false, "/app/util.tsx": false, "Dockerfile": false} {
		if isTestFile(file) != want {
			t.Errorf("%s: atteso %v", file, want)
		}
	}
}

func TestParseCodeReportReadsKICS(t *testing.T) {
	raw := `{"kics_version":"v2","queries":[{"query_name":"Missing User Instruction","query_id":"q1","query_url":"https://docs.example.com/user","severity":"HIGH",
	  "platform":"Dockerfile","category":"Build Process","description":"Always set a user","files":[
	   {"file_name":"../../path/Dockerfile","similarity_id":"s1","line":3,"issue_type":"MissingAttribute","expected_value":"should contain USER","actual_value":"does not contain USER"}]}]}`
	tool, list, prints, err := parseCodeReport("config", []byte(raw))
	if err != nil || tool != "kics" || len(list) != 1 {
		t.Fatalf("lettura di KICS: %v %s %+v", err, tool, list)
	}
	f := list[0]
	if f.Rule != "Missing User Instruction" || f.File != "path/Dockerfile" || f.Expected == "" || f.Actual == "" || f.Platform != "Dockerfile" || prints[0] != "s1" {
		t.Fatalf("rilievo incompleto: %+v %v", f, prints)
	}
}

func TestParseCodeReportReadsTheValidityOfASecret(t *testing.T) {
	raw := `{"runs":[{"tool":{"driver":{"name":"2ms","rules":[{"id":"0f5a1c9e-1111-4222-8333-444455556666","name":"Gcp-Api-Key","fullDescription":{"text":"A GCP key"}}]}},"results":[
	  {"ruleId":"0f5a1c9e-1111-4222-8333-444455556666","message":{"text":"found"},"properties":{"validationStatus":"Valid","severity":"Critical","resultId":"x1"},
	   "locations":[{"physicalLocation":{"artifactLocation":{"uri":"app/key.ts"},"region":{"startLine":4,"snippet":{"text":"example-value"}}}}]}]}]}`
	_, list, prints, err := parseCodeReport("secret", []byte(raw))
	if err != nil || len(list) != 1 {
		t.Fatalf("lettura del SARIF: %v %+v", err, list)
	}
	if f := list[0]; f.Validity != "Valid" || f.Severity != "critical" || f.Rule != "Gcp-Api-Key" || prints[0] != "x1" {
		t.Fatalf("rilievo incompleto: %+v %v", f, prints)
	}
}
