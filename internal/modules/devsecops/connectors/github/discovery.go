package github

import (
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

var sensitiveContent = regexp.MustCompile(`(?i)-----BEGIN [^\n]*PRIVATE KEY|(?:password|client_secret|api[_-]?key|access[_-]?token)\s*["']?\s*[:=]+\s*["'][^"'\n]{6,}|gh[pousr]_[a-z0-9]{20,}|AKIA[A-Z0-9]{16}|AIza[\w-]{30,}`)

// safeContent scarta i file che contengono chiavi, password o gettoni, e quelli che non sono testo.
func safeContent(b []byte) bool {
	return len(b) > 0 && len(b) <= 256*1024 && utf8.Valid(b) && !sensitiveContent.Match(b)
}

// safeDiscoveryPath tiene codice e documentazione, senza cartelle generate, di prova o di segreti.
func safeDiscoveryPath(file string) bool {
	if file == "" || len(file) > 260 || path.IsAbs(file) || path.Clean(file) != file || (strings.HasPrefix(file, ".") && !workflowPath.MatchString(file)) || strings.Contains(file, "/.") || strings.ContainsAny(file, "\\%?#:\n\r") {
		return false
	}
	lower := "/" + strings.ToLower(file)
	for _, skip := range []string{"/vendor/", "/generated/", "/fixtures/", "/testdata/", "/coverage/", "/keys/", "/secrets/", "/auth-token/", "/dist/", "/node_modules/", "/build/", "/test-results/", "secret", "credential", "password", "private_key", ".min."} {
		if strings.Contains(lower, skip) {
			return false
		}
	}
	if workflowPath.MatchString(file) {
		return true
	}
	switch path.Ext(lower) {
	case ".md", ".go", ".ts", ".tsx", ".java", ".cs", ".kt", ".py", ".rs", ".js", ".rb", ".php", ".sql", ".txt", ".swift", ".cpp", ".scala", ".vue", ".cbl", ".cob", ".jsx", ".cshtml", ".c", ".h", ".dart", ".html":
		return true
	}
	return false
}
