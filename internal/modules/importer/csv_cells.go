package importer

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"regia/internal/platform/clip"
)

func fillName(u *UserRef, names map[string]string) {
	if u != nil && (u.Name == "" || u.Name == u.Ref) {
		if n, ok := names[u.Ref]; ok {
			u.Name = n
		} else {
			u.Name = u.Ref
		}
	}
}

func userOf(id, name string) *UserRef {
	name = strings.TrimSpace(name)
	id = strings.TrimSpace(id)
	u := &UserRef{Ref: id, Name: name}
	if u.Ref == "" {
		u.Ref = name
	}
	if u.Name == "" {
		u.Name = u.Ref
	}
	if strings.Contains(u.Ref, "@") && !strings.Contains(u.Ref, " ") {
		u.Email = strings.ToLower(u.Ref)
	}
	return u
}

func firstOf(v string, multi bool) string {
	if !multi {
		return strings.TrimSpace(v)
	}
	l := splitList(v)
	if len(l) == 0 {
		return ""
	}
	return l[0]
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == '|' || r == '\n' }) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// splitCell divide i valori multipli di una cella: YouTrack li separa con la virgola; nel
// CSV generico si usa «|», perché la virgola è anche il separatore decimale italiano.
func splitCell(v, system string) []string {
	if system == "youtrack" {
		return splitList(v)
	}
	var out []string
	for _, p := range strings.FieldsFunc(v, func(r rune) bool { return r == '|' || r == '\n' }) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func splitLabels(v, system string) []string {
	if system == "jira" {
		return strings.Fields(v) // le etichette di Jira non hanno spazi
	}
	var out []string
	for _, p := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ';' || r == '|' }) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func appendUnique(list []string, vals ...string) []string {
	for _, v := range vals {
		dup := false
		for _, x := range list {
			if strings.EqualFold(x, v) {
				dup = true
				break
			}
		}
		if !dup && v != "" {
			list = append(list, v)
		}
	}
	return list
}

// parseCommentCell: Jira scrive «data;autore;testo» (il testo può contenere «;»). Altrove
// la cella è solo il testo.
func parseCommentCell(v, system string) (Comment, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return Comment{}, false
	}
	if system == "jira" {
		parts := strings.SplitN(v, ";", 3)
		if len(parts) == 3 {
			if _, err := parseDate(parts[0], "auto", time.UTC); err == nil {
				return Comment{Created: strings.TrimSpace(parts[0]), Author: userOf(parts[1], ""), Body: strings.TrimSpace(parts[2])}, true
			}
		}
	}
	return Comment{Body: v}, true
}

// parseWorklogCell: Jira scrive «commento;data;autore;secondi»; il commento può contenere
// «;», quindi si legge da destra.
func parseWorklogCell(v string) (Worklog, error) {
	parts := strings.Split(v, ";")
	if len(parts) < 4 {
		return Worklog{}, errors.New("formato atteso: commento;data;autore;secondi")
	}
	n := len(parts)
	secs, err := strconv.ParseFloat(strings.TrimSpace(parts[n-1]), 64)
	if err != nil || secs <= 0 {
		return Worklog{}, errors.New("durata in secondi non valida")
	}
	return Worklog{
		Comment: strings.TrimSpace(strings.Join(parts[:n-3], ";")),
		Started: strings.TrimSpace(parts[n-3]),
		Author:  userOf(parts[n-2], ""),
		Minutes: secs / 60,
	}, nil
}

// parseAttachmentCell: Jira scrive «data;autore;nome;url».
func parseAttachmentCell(v string) (Attachment, bool) {
	parts := strings.Split(v, ";")
	if len(parts) < 4 {
		if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
			return Attachment{Name: v[strings.LastIndex(v, "/")+1:], URL: v}, true
		}
		return Attachment{}, false
	}
	n := len(parts)
	return Attachment{
		Created: strings.TrimSpace(parts[0]),
		Author:  userOf(parts[1], ""),
		Name:    strings.TrimSpace(strings.Join(parts[2:n-1], ";")),
		URL:     strings.TrimSpace(parts[n-1]),
	}, true
}

var durTokenRe = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?)\s*(w|sett\w*|weeks?|d|g|gg|giorn\w*|days?|h|ore|ora|hours?|m|min\w*)`)

// parseDurationText legge «1w 2d 3h 30m», «2g 4h» o un numero di minuti. Settimana = 5
// giorni, giorno = 8 ore (come nel campo Stima).
func parseDurationText(v string) (float64, error) {
	v = strings.TrimSpace(v)
	if n, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64); err == nil {
		return n, nil
	}
	ms := durTokenRe.FindAllStringSubmatch(v, -1)
	if len(ms) == 0 {
		return 0, errors.New("durata non leggibile")
	}
	total := 0.0
	for _, m := range ms {
		n, _ := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
		u := strings.ToLower(m[2])
		switch {
		case u == "w" || strings.HasPrefix(u, "sett") || strings.HasPrefix(u, "week"):
			total += n * 5 * 8 * 60
		case u == "d" || u == "g" || u == "gg" || strings.HasPrefix(u, "giorn") || strings.HasPrefix(u, "day"):
			total += n * 8 * 60
		case u == "h" || strings.HasPrefix(u, "or") || strings.HasPrefix(u, "hour"):
			total += n * 60
		default:
			total += n
		}
	}
	return total, nil
}

// short accorcia a 60 caratteri un valore citato in un messaggio d'errore.
func short(s string) string { return clip.Ellipsis(s, 60) }
