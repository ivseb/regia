package github

import (
	"regexp"
	"slices"
	"strings"
)

// DefaultUpdateAuthors sono i robot delle dipendenze riconosciuti sempre: le loro pull request
// aperte diventano aggiornamenti delle dipendenze (DevSecOps, passo 5).
var DefaultUpdateAuthors = []string{"renovate[bot]", "dependabot[bot]"}

var authorRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,59}(\[bot\])?$`)

// CleanUpdateAuthors valida gli autori in più (separati da virgole, spazi o a capo), senza doppioni
// e senza quelli predefiniti. Vale anche per Gitea.
func CleanUpdateAuthors(in []string) ([]string, error) {
	var out []string
	for _, o := range in {
		for _, a := range strings.FieldsFunc(o, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
			if !authorRe.MatchString(a) {
				return nil, invalid("update_authors", "nome utente non valido: "+a)
			}
			if slices.ContainsFunc(DefaultUpdateAuthors, func(x string) bool { return strings.EqualFold(x, a) }) ||
				slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, a) }) {
				continue
			}
			out = append(out, a)
		}
	}
	if len(out) > 10 {
		return nil, invalid("update_authors", "al massimo 10 autori in più")
	}
	return out, nil
}

// IsUpdateAuthor dice se login è un robot delle dipendenze (predefinito o in più).
func IsUpdateAuthor(login string, extra []string) bool {
	eq := func(x string) bool { return strings.EqualFold(x, login) }
	return slices.ContainsFunc(DefaultUpdateAuthors, eq) || slices.ContainsFunc(extra, eq)
}
