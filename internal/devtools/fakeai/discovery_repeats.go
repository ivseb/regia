//go:build devtools

package fakeai

import (
	"regexp"
	"slices"
	"strings"
)

var repeatsLine = regexp.MustCompile(`(?m)^([NV]\d+) (?:\[[^\]]+\] )?(.+)$`)

// discoveryRepeats considera uguali due voci con le stesse parole lunghe, in qualunque ordine.
func discoveryRepeats(text string) Step {
	type pair struct {
		New string `json:"new"`
		Old string `json:"old"`
	}
	words := func(s string) string {
		s, _, _ = strings.Cut(s, " → ")
		list := slices.DeleteFunc(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune(" ?.,;:!'’«»", r) }),
			func(w string) bool { return len([]rune(w)) < 5 })
		slices.Sort(list)
		return strings.Join(list, " ")
	}
	old, same := map[string]string{}, []pair{}
	for _, m := range repeatsLine.FindAllStringSubmatch(text, -1) {
		if strings.HasPrefix(m[1], "N") {
			old[words(m[2])] = m[1]
		} else if code := old[words(m[2])]; code != "" {
			same = append(same, pair{New: m[1], Old: code})
		}
	}
	return jsonStep(struct {
		Same []pair `json:"same"`
	}{same})
}
