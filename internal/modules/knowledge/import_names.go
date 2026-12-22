package knowledge

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"unicode"
)

func isIndexName(base string) bool {
	b := strings.ToLower(base)
	return b == "index.md" || b == "readme.md" || b == "_index.md" || b == "indice.md"
}

// isFolderIndex: il file che fa da contenuto della propria cartella: index.md, README.md, indice.md o un file che
// ha lo stesso nome della cartella («PRJ-22-casse/PRJ-22-casse.md»). Se la cartella ha già un file così, l'altro
// resta una pagina figlia.
func isFolderIndex(name string) bool {
	if path.Dir(name) == "." {
		return false
	}
	base := path.Base(name)
	return isIndexName(base) || strings.EqualFold(strings.TrimSuffix(base, path.Ext(base)), path.Base(path.Dir(name)))
}

// folderTitle è il titolo di una cartella senza pagina: conserva i trattini del nome («PRJ-22-casse»), che spesso
// sono parte di una sigla; i trattini bassi diventano spazi.
func folderTitle(name string) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, "_", " "))
	if name == "" {
		return "Senza titolo"
	}
	r := []rune(name)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// naturalLess ordina «PRJ-4» prima di «PRJ-10»: le cifre contano come numeri, il resto senza badare alle maiuscole.
func naturalLess(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for a != "" && b != "" {
		da, db := a[0] >= '0' && a[0] <= '9', b[0] >= '0' && b[0] <= '9'
		if da && db {
			i, j := 0, 0
			for i < len(a) && a[i] >= '0' && a[i] <= '9' {
				i++
			}
			for j < len(b) && b[j] >= '0' && b[j] <= '9' {
				j++
			}
			na, nb := strings.TrimLeft(a[:i], "0"), strings.TrimLeft(b[:j], "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			a, b = a[i:], b[j:]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

// nodeTitle: il titolo senza intestazione: per una cartella (pagina-indice) il nome con i trattini, per un file il nome leggibile.
func nodeTitle(n *importNode, logical string) string {
	if n.file != "" && path.Dir(n.file) != "." && logical == path.Dir(n.file) {
		return folderTitle(path.Base(logical))
	}
	return humanize(path.Base(logical))
}

func humanize(name string) string {
	name = strings.TrimSuffix(name, path.Ext(name))
	name = strings.NewReplacer("-", " ", "_", " ").Replace(name)
	name = strings.TrimSpace(name)
	if name == "" {
		return "Senza titolo"
	}
	r := []rune(name)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// splitFrontMatter separa l'intestazione «---» dal testo.
func splitFrontMatter(src string) (map[string]string, string) {
	src = strings.TrimPrefix(src, "\xEF\xBB\xBF")
	src = strings.ReplaceAll(src, "\r\n", "\n")
	meta := map[string]string{}
	if !strings.HasPrefix(src, "---\n") {
		return meta, src
	}
	rest := src[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return meta, src
	}
	after := rest[end+4:]
	if after != "" && !strings.HasPrefix(after, "\n") {
		return meta, src
	}
	for _, line := range strings.Split(rest[:end], "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		switch {
		case strings.HasPrefix(v, `"`):
			var s string
			if json.Unmarshal([]byte(v), &s) == nil {
				v = s
			}
		case len(v) >= 2 && strings.HasPrefix(v, "'") && strings.HasSuffix(v, "'"):
			v = strings.ReplaceAll(v[1:len(v)-1], "''", "'")
		}
		meta[k] = v
	}
	return meta, strings.TrimLeft(after, "\n")
}

func firstH1(body string) (string, string, bool) {
	lines := strings.Split(body, "\n")
	inCode := false
	for i, l := range lines {
		if fenceRe.MatchString(l) {
			inCode = !inCode
		}
		if inCode {
			continue
		}
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "# ") {
			rest := lines[i+1:]
			for len(rest) > 0 && strings.TrimSpace(rest[0]) == "" {
				rest = rest[1:]
			}
			return strings.TrimSpace(strings.TrimLeft(t, "# ")), strings.Join(append(append([]string{}, lines[:i]...), rest...), "\n"), true
		}
		break
	}
	return "", body, false
}

func readZipFile(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("file troppo grande")
	}
	return b, nil
}

func cleanZipName(name string) (string, bool) {
	name = strings.ReplaceAll(name, "\\", "/")
	if strings.HasSuffix(name, "/") || slices.Contains(strings.Split(name, "/"), "..") {
		return "", false
	}
	name = path.Clean("/" + name)[1:]
	if name == "" || name == "." {
		return "", false
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == ".." || strings.HasPrefix(seg, ".") || seg == "__MACOSX" {
			return "", false
		}
	}
	return name, true
}
