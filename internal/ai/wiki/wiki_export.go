package wiki

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/wiki/internal/wikisql"
)

// Markdown è la pagina in un file Markdown: un'intestazione minima (titolo, data dell'ultima
// modifica, chiavi degli elementi citate nel testo) e il testo così com'è. Nessun dato di altri
// moduli: le chiavi sono quelle già scritte nella pagina.
func Markdown(p Page) string {
	return frontMatter(p) + p.Body + "\n"
}

func frontMatter(p Page) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(p.Title) // stringa tra virgolette, valida anche in YAML
	keys, _ := Tokens(p.Body)
	return fmt.Sprintf("---\ntitolo: %s\ndata: %s\nchiavi: [%s]\n---\n\n", strings.TrimSpace(b.String()),
		p.UpdatedAt.UTC().Format(time.RFC3339), strings.Join(keys, ", "))
}

var slugFold = strings.NewReplacer("à", "a", "á", "a", "â", "a", "ä", "a", "è", "e", "é", "e", "ê", "e", "ì", "i", "í", "i",
	"ò", "o", "ó", "o", "ô", "o", "ö", "o", "ù", "u", "ú", "u", "ü", "u", "ç", "c", "ñ", "n", "ß", "ss")

// FileName è il nome del file di una pagina: il titolo in minuscolo, senza accenti, con i
// trattini, e l'estensione .md.
func FileName(title string) string {
	s := slugFold.Replace(strings.ToLower(title))
	var b strings.Builder
	dash := true
	for _, c := range s {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteRune(c)
			dash = false
		} else if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 60 {
		out = strings.Trim(out[:60], "-")
	}
	if out == "" {
		out = "pagina"
	}
	return out + ".md"
}

var (
	mdLinkRe   = regexp.MustCompile(`\[([^\]\n]*)\]\(([^)\s]+)\)`)
	pageLinkRe = regexp.MustCompile(`^(?:https?://[^/\s]+)?/profile/wiki/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})/?(?:\?[^#\s]*)?(#[^\s]*)?$`)
)

// RelinkPages riscrive i link Markdown alle pagine della wiki (/profile/wiki/<id>, anche con
// l'indirizzo completo) in link relativi ai file, per le pagine in files (id → nome del file).
// I blocchi di codice restano com'erano; i link ad altre pagine pure.
func RelinkPages(md string, files map[string]string) string {
	lines := strings.Split(md, "\n")
	inCode := false
	for i, line := range lines {
		if fenceRe.MatchString(line) {
			inCode = !inCode
			continue
		}
		if inCode || !strings.Contains(line, "/profile/wiki/") {
			continue
		}
		lines[i] = mdLinkRe.ReplaceAllStringFunc(line, func(link string) string {
			m := mdLinkRe.FindStringSubmatch(link)
			pm := pageLinkRe.FindStringSubmatch(m[2])
			if pm == nil {
				return link
			}
			name, ok := files[pm[1]]
			if !ok {
				return link
			}
			return "[" + m[1] + "](" + name + pm[2] + ")"
		})
	}
	return strings.Join(lines, "\n")
}

// Archive scrive la wiki della persona in uno zip: una cartella (dir) con un file Markdown per
// pagina e i link tra le pagine riscritti come link relativi ai file. Solo le pagine della
// persona, mai quelle che gli altri le hanno condiviso.
func Archive(ctx context.Context, tx pgx.Tx, member, dir string, w io.Writer) error {
	pages, err := All(ctx, tx, member)
	if err != nil {
		return err
	}
	sort.SliceStable(pages, func(i, j int) bool { return strings.ToLower(pages[i].Title) < strings.ToLower(pages[j].Title) })
	files := map[string]string{}
	used := map[string]bool{}
	for _, p := range pages {
		name := FileName(p.Title)
		base := strings.TrimSuffix(name, ".md")
		for n := 2; used[name]; n++ {
			name = fmt.Sprintf("%s-%d.md", base, n)
		}
		used[name] = true
		files[p.ID] = name
	}
	zw := zip.NewWriter(w)
	for _, p := range pages {
		p.Body = RelinkPages(p.Body, files)
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: dir + "/" + files[p.ID], Method: zip.Deflate, Modified: p.UpdatedAt})
		if err != nil {
			return err
		}
		if _, err := io.WriteString(fw, Markdown(p)); err != nil {
			return err
		}
	}
	return zw.Close()
}

// Purge applica la conservazione del tenant alla wiki della persona: le pagine tolte da più di
// days giorni si cancellano, della storia restano le revisioni più recenti di days giorni e
// sempre l'ultima di ogni pagina, le fonti usate si cancellano. Le pagine restano.
func Purge(ctx context.Context, tx pgx.Tx, member string, days int) (int64, error) {
	if days <= 0 {
		days = 90
	}
	q := wikisql.New(tx)
	d := int32(min(days, math.MaxInt32))
	var total int64
	n, err := q.PurgeDeletedPages(ctx, wikisql.PurgeDeletedPagesParams{Member: member, Days: d})
	if err != nil {
		return total, err
	}
	total += n
	if n, err = q.PurgeOldRevisions(ctx, wikisql.PurgeOldRevisionsParams{Member: member, Days: d}); err != nil {
		return total, err
	}
	total += n
	if n, err = q.PurgeUsedSources(ctx, wikisql.PurgeUsedSourcesParams{Member: member, Days: d}); err != nil {
		return total, err
	}
	total += n
	return total, nil
}
