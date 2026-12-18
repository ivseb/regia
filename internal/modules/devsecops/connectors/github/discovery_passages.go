package github

import (
	"regexp"
	"strings"
)

const excerptRunes = 2200

// An explicit file match can spend a second slot on the same contiguous
// passage. With one candidate this is still below the three-excerpt budget.
func excerpt(text string, limit int) string {
	// Bound work even for large files and long generated lines.
	raw := []rune(text[:min(len(text), 4*limit)])
	if len(raw) <= limit {
		return text
	}
	clipped := string(raw[:limit])
	if at := strings.LastIndexByte(clipped, '\n'); at >= len(clipped)*3/4 {
		return clipped[:at]
	}
	return clipped
}

var blockStart = regexp.MustCompile(`^(?:(?:export|pub|public|private|internal|async|static|protected|final|abstract|default|override)\s+)*(?:func|fn|def|function|const|class|type|interface|enum|struct|fun|let|var|void)\b`)

func coverage(text string, terms []string) int {
	low := strings.ToLower(text)
	score := 0
	for _, term := range terms {
		if len(term) >= 3 && strings.Contains(low, term) {
			score++
		}
	}
	return score
}

// Configuration and the code applying it often reside far apart. Consider a
// second, non-overlapping declaration in an already-read file. It must match
// more distinct search terms than a weaker result to take its place.
func companion(text string, primary Evidence, terms []string) (Evidence, int) {
	lines := strings.SplitAfter(text, "\n")
	first := primary.Line - 1
	boundary := len(strings.Join(lines[:first], ""))
	last := first + strings.Count(primary.Text, "\n")
	// Prefer text that answers a part of the question missing from the
	// original excerpt over a second definition of the same fields.
	var missing []string
	low := strings.ToLower(primary.Text)
	for _, term := range terms {
		if !strings.Contains(low, term) {
			missing = append(missing, term)
		}
	}
	offsets := make([]int, len(lines))
	var candidate Evidence
	best, novelty, checked, startByte := 0, 0, 0, 0
	for i, line := range lines {
		offsets[i] = startByte
		startByte += len(line)
		if checked >= 128 {
			break
		}
		if !blockStart.MatchString(strings.TrimSpace(line)) {
			continue
		}
		start := max(0, i-3)
		if start >= first && start <= last {
			continue
		}
		checked++
		fragment := text[offsets[start]:]
		if start < first {
			fragment = text[offsets[start]:boundary]
		}
		window := excerpt(fragment, excerptRunes)
		hits := coverage(window, terms)
		fresh := coverage(window, missing)
		if hits >= 3 && (hits > best || hits == best && fresh > novelty) {
			novelty = fresh
			best = hits
			candidate = primary
			candidate.Text = window
			candidate.Line = start + 1
		}
	}
	return candidate, best
}

// Keep the primary anchor for each companion and prefer a primary on ties.
func addCompanion(out []Evidence, extra Evidence, score int, terms []string) ([]Evidence, bool) {
	if score == 0 {
		return out, false
	}
	if len(out) < 3 {
		return append(out, extra), false
	}
	replace := -1
	for i, f := range out {
		if f.Path == extra.Path {
			continue
		}
		if weight := coverage(f.Text, terms); weight < score {
			replace = i
			score = weight
		}
	}
	if replace < 0 {
		return out, false
	}
	out[replace] = extra
	return out, true
}
