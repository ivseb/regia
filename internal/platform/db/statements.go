package db

import (
	"fmt"
	"regexp"
	"strings"
)

// SplitStatements divide un file SQL nelle sue istruzioni, rispettando stringhe,
// identificatori tra virgolette, blocchi $tag$ … $tag$ e commenti. Le istruzioni
// vuote o fatte solo di commenti si scartano.
func SplitStatements(sql string) ([]string, error) {
	var out []string
	start := 0
	flush := func(end int) {
		st := strings.TrimSpace(sql[start:end])
		if st != "" && !onlyComments(st) {
			out = append(out, st)
		}
		start = end + 1
	}
	for i := 0; i < len(sql); i++ {
		var err error
		switch c := sql[i]; {
		case c == '-' && i+1 < len(sql) && sql[i+1] == '-':
			i = skipLineComment(sql, i)
		case c == '/' && i+1 < len(sql) && sql[i+1] == '*':
			i, err = skipBlockComment(sql, i)
		case c == '\'' || c == '"':
			i, err = skipQuoted(sql, i, c)
		case c == '$':
			i, err = skipDollarQuoted(sql, i)
		case c == ';':
			flush(i)
		}
		if err != nil {
			return nil, err
		}
	}
	if start < len(sql) {
		flush(len(sql))
	}
	return out, nil
}

// skipLineComment restituisce la posizione della fine riga che chiude il commento «--».
func skipLineComment(sql string, i int) int {
	for i < len(sql) && sql[i] != '\n' {
		i++
	}
	return i
}

// skipBlockComment salta un commento «/* */» (anche annidato) e restituisce la posizione dell'ultimo carattere consumato.
func skipBlockComment(sql string, i int) (int, error) {
	depth := 1
	for i += 2; i < len(sql) && depth > 0; i++ {
		switch {
		case sql[i] == '/' && i+1 < len(sql) && sql[i+1] == '*':
			depth++
			i++
		case sql[i] == '*' && i+1 < len(sql) && sql[i+1] == '/':
			depth--
			i++
		}
	}
	if depth > 0 {
		return i, fmt.Errorf("commento /* non chiuso")
	}
	return i - 1, nil
}

// skipQuoted salta una stringa o un identificatore tra virgolette e restituisce la posizione della virgoletta di chiusura.
func skipQuoted(sql string, i int, c byte) (int, error) {
	j := i + 1
	for ; j < len(sql); j++ {
		if sql[j] == c {
			if j+1 < len(sql) && sql[j+1] == c { // '' o "" raddoppiati
				j++
				continue
			}
			break
		}
	}
	if j >= len(sql) {
		return i, fmt.Errorf("stringa %c non chiusa", c)
	}
	return j, nil
}

// skipDollarQuoted salta un blocco $tag$ … $tag$; se in i non inizia un blocco restituisce i invariato.
func skipDollarQuoted(sql string, i int) (int, error) {
	tag := dollarTag(sql[i:])
	if tag == "" {
		return i, nil
	}
	end := strings.Index(sql[i+len(tag):], tag)
	if end < 0 {
		return i, fmt.Errorf("blocco %s non chiuso", tag)
	}
	return i + len(tag) + end + len(tag) - 1, nil
}

var dollarTagRe = regexp.MustCompile(`^\$[A-Za-z_]?[A-Za-z0-9_]*\$`)

func dollarTag(s string) string { return dollarTagRe.FindString(s) }

func stripLeadingComments(st string) string {
	for {
		st = strings.TrimSpace(st)
		if !strings.HasPrefix(st, "--") {
			return st
		}
		nl := strings.IndexByte(st, '\n')
		if nl < 0 {
			return ""
		}
		st = st[nl+1:]
	}
}

func onlyComments(st string) bool {
	for _, line := range strings.Split(st, "\n") {
		if l := strings.TrimSpace(line); l != "" && !strings.HasPrefix(l, "--") {
			return false
		}
	}
	return true
}
