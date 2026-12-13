package testmgmt

import (
	"sort"
	"strings"
	"unicode/utf8"

	"regia/internal/engine"
)

// Una riga per combinazione. L'ordine delle chiavi è irrilevante.
// Non si interpretano formule o espressioni nel testo del caso.
func normalizeVariants(input []string) ([]string, error) {
	if len(input) == 0 {
		return []string{""}, nil
	}
	fail := func() ([]string, error) {
		return nil, engine.InvalidCode("validation.testing.variant", "variants", "Usa una riga per variante, nel formato ruolo=cliente, canale=app. Massimo 100 righe di 240 caratteri.")
	}
	if len(input) > 100 {
		return fail()
	}
	out := make([]string, 0, len(input))
	for _, line := range input {
		var parts []string
		seen := map[string]bool{}
		for _, pair := range strings.Split(line, ",") {
			key, value, ok := strings.Cut(pair, "=")
			key = strings.TrimSpace(key)
			value = strings.TrimSpace(value)
			if !ok || key == "" || value == "" || seen[key] || strings.ContainsAny(key, " {}\t\n\r") || strings.ContainsAny(value, "\n\r") {
				return fail()
			}
			seen[key] = true
			parts = append(parts, key+"="+value)
		}
		sort.Strings(parts)
		variant := strings.Join(parts, ", ")
		if utf8.RuneCountInString(variant) > 240 {
			return fail()
		}
		out = append(out, variant)
	}
	return out, nil
}

func variantReplacer(variant string) *strings.Replacer {
	var rules []string
	for _, part := range strings.Split(variant, ", ") {
		if k, v, ok := strings.Cut(part, "="); ok {
			rules = append(rules, "{{"+k+"}}", v)
		}
	}
	return strings.NewReplacer(rules...)
}
