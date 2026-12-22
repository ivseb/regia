package textextract

import (
	"html"
	"regexp"
	"strings"
)

var (
	vttTiming  = regexp.MustCompile(`^((?:\d+:)?\d{2}:\d{2})[.,]\d{3}\s+-->`)
	vttSpeaker = regexp.MustCompile(`^<v(?:\.[^\s>]*)?\s+([^>]+)>`)
	vttTag     = regexp.MustCompile(`</?[a-zA-Z0-9][^>]*>`)
)

// VTT rende leggibile una trascrizione WebVTT: una riga per intervento, con il minuto in cui comincia
// e chi parla. Le battute di fila della stessa persona si uniscono, perché una riunione ne ha migliaia.
func VTT(src string) string {
	src = strings.TrimPrefix(strings.ReplaceAll(src, "\r\n", "\n"), "\ufeff")
	var out []string
	last := ""
	for _, block := range strings.Split(src, "\n\n") {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		for len(lines) > 0 && !vttTiming.MatchString(lines[0]) {
			lines = lines[1:]
		}
		if len(lines) < 2 {
			continue
		}
		at, speaker := vttTiming.FindStringSubmatch(lines[0])[1], ""
		if m := vttSpeaker.FindStringSubmatch(lines[1]); m != nil {
			speaker = strings.TrimSpace(html.UnescapeString(m[1]))
		}
		text := html.UnescapeString(vttTag.ReplaceAllString(strings.Join(lines[1:], " "), ""))
		text = strings.Join(strings.Fields(text), " ")
		if text == "" {
			continue
		}
		if speaker != "" && speaker == last {
			out[len(out)-1] += " " + text
			continue
		}
		last = speaker
		if speaker != "" {
			text = speaker + ": " + text
		}
		out = append(out, "["+at+"] "+text)
	}
	return strings.Join(out, "\n")
}
