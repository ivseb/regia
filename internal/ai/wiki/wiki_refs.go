package wiki

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Ref è un elemento citato in una pagina: per chiave (DEM-12) o per codice (APP-MOB).
type Ref struct {
	Token         string `json:"token"`
	Key           string `json:"key"`
	Title         string `json:"title"`
	Type          string `json:"type"`
	TypeName      string `json:"type_name"`
	State         string `json:"state"`
	StateCategory string `json:"state_category"`
}

var (
	keyRe   = regexp.MustCompile(`\b[A-Z][A-Z0-9_]{1,19}-[1-9][0-9]{0,17}\b`)
	codeRe  = regexp.MustCompile(`\b[A-Z][A-Z0-9_]*(?:[-.][A-Z0-9_]+)+\b`)
	fenceRe = regexp.MustCompile("^\\s*(```|~~~)")
)

// Tokens sono le chiavi e i codici citati nel testo, fuori dai blocchi di codice.
func Tokens(md string) (keys, codes []string) {
	inCode := false
	for _, line := range strings.Split(md, "\n") {
		if fenceRe.MatchString(line) {
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		for _, k := range keyRe.FindAllString(line, -1) {
			if !slices.Contains(keys, k) && len(keys) < 200 {
				keys = append(keys, k)
			}
		}
		for _, c := range codeRe.FindAllString(line, -1) {
			if !keyRe.MatchString(c) && !slices.Contains(codes, c) && len(codes) < 50 {
				codes = append(codes, c)
			}
		}
	}
	return keys, codes
}

// Cited sono chiavi e codici citati in un testo libero (una domanda).
func Cited(text string) []string {
	k, c := Tokens(text)
	return append(k, c...)
}

// Refs risolve chiavi e codici citati con i permessi di chi legge: ciò che non esiste o non
// si vede resta testo.
func Refs(ctx context.Context, tx pgx.Tx, eng *engine.Service, actor engine.Actor, md string) ([]Ref, error) {
	keys, codes := Tokens(md)
	out := []Ref{}
	for _, tok := range append(keys, codes...) {
		el, err := eng.Get(ctx, tx, actor, tok)
		if errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, Ref{Token: tok, Key: el.Key, Title: el.Title, Type: el.TypeKey, TypeName: el.TypeName, State: el.State, StateCategory: el.StateCategory})
	}
	return out, nil
}

var stop = map[string]bool{
	"della": true, "delle": true, "dello": true, "degli": true, "nella": true, "nelle": true, "sono": true, "come": true,
	"quali": true, "quale": true, "questa": true, "questo": true, "anche": true, "dove": true, "quando": true, "perché": true,
	"with": true, "what": true, "which": true, "this": true, "that": true, "from": true, "have": true, "there": true,
	"cosa": true, "fare": true, "sulla": true, "sulle": true, "dalla": true, "alla": true, "alle": true, "miei": true, "mie": true,
}

func words(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if utf8.RuneCountInString(w) >= 4 && !stop[w] && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// Pertinent sceglie le pagine della persona pertinenti a un testo (la domanda, la scheda) e
// alle chiavi citate, finché restano maxChars caratteri: prima quelle che citano le stesse
// chiavi, poi quelle con più parole in comune (prima nel titolo). Il testo di una pagina troppo
// lunga si taglia.
func Pertinent(pages []Page, text string, keys []string, maxChars int) []Page {
	type scored struct {
		p     Page
		score int
	}
	ws := words(text)
	upper := strings.ToUpper(text)
	var list []scored
	for _, p := range pages {
		score := 0
		pk, pc := Tokens(p.Body)
		for _, k := range keys {
			if slices.Contains(pk, k) || slices.Contains(pc, k) {
				score += 10
			}
		}
		for _, k := range append(pk, pc...) {
			if strings.Contains(upper, k) && !slices.Contains(keys, k) {
				score += 10
			}
		}
		title := strings.ToLower(p.Title)
		body := strings.ToLower(p.Body)
		for _, w := range ws {
			if strings.Contains(title, w) {
				score += 3
			} else if strings.Contains(body, w) {
				score++
			}
		}
		if score > 0 {
			list = append(list, scored{p, score})
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].p.UpdatedAt.After(list[j].p.UpdatedAt)
	})
	var out []Page
	left := maxChars
	for _, s := range list {
		need := utf8.RuneCountInString(s.p.Title) + utf8.RuneCountInString(s.p.Body) + 20
		if need > left {
			if left < 400 {
				break
			}
			s.p.Body = clip(s.p.Body, left-utf8.RuneCountInString(s.p.Title)-40)
			need = left
		}
		out = append(out, s.p)
		left -= need
		if len(out) >= 5 || left <= 0 {
			break
		}
	}
	return out
}
