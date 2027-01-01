package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/discovery"
	"regia/internal/platform/clip"
)

// ---------------------------------------------------------------------
// Discovery: sola lettura, solo quelle che la persona può vedere e solo le fonti comuni
// ---------------------------------------------------------------------

const (
	maxDiscoveries = 20
	// discoveryPassages è quanto testo delle fonti si manda per una ricerca: il quadro dice già l'essenziale.
	discoveryPassages = 16000
	sourcePassage     = 4000
)

var discoveryTool = Tool{Name: ToolDiscovery, Session: true,
	Description: "Legge le Discovery che la persona può vedere: che cosa si sta capendo prima di una richiesta, da incontri, note e documenti. " +
		"Senza input le elenca; con «text» dice quali ne parlano; con «discovery» (titolo) ne legge obiettivo, quadro, decisioni e bisogni; " +
		"con «discovery» e «text» insieme trova anche i passaggi delle fonti.",
	Schema:  obj(map[string]any{"discovery": str("titolo della Discovery da leggere"), "text": str("parole da cercare nel materiale")}),
	prepare: prepareDiscovery}

type discoveryIn struct {
	Discovery string `json:"discovery"`
	Text      string `json:"text"`
}

func prepareDiscovery(ctx context.Context, _ *Services, tx pgx.Tx, env Env, in json.RawMessage) (*Result, error) {
	var x discoveryIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	x.Discovery, x.Text = strings.TrimSpace(x.Discovery), strings.TrimSpace(x.Text)
	if utf8.RuneCountInString(x.Text) > 300 {
		return nil, bad("il testo da cercare è troppo lungo (al massimo 300 caratteri)")
	}
	terms := discovery.Topics(x.Text)
	if len(terms) == 0 && x.Text != "" {
		terms = []string{strings.ToLower(x.Text)}
	}
	if x.Discovery == "" {
		return listDiscoveries(ctx, tx, terms)
	}
	h, err := findDiscovery(ctx, tx, x.Discovery)
	if err != nil {
		return nil, err
	}
	res, err := readDiscovery(ctx, tx, h, terms)
	if err != nil {
		return nil, err
	}
	if err := discovery.RecordAdminRead(ctx, tx, env.Actor, h, "chat"); err != nil {
		return nil, err
	}
	return res, nil
}

func discoveryRef(h discovery.Head) Ref {
	return Ref{ID: h.ID, Key: h.Title, Title: h.Title, Type: ToolDiscovery}
}

// listDiscoveries elenca le Discovery visibili; con delle parole tiene quelle che ne parlano nel titolo, nell'obiettivo o nelle fonti.
func listDiscoveries(ctx context.Context, tx pgx.Tx, terms []string) (*Result, error) {
	heads, err := discovery.ListHeads(ctx, tx, "", 0)
	if err != nil {
		return nil, err
	}
	// Senza parole da cercare non serve guardare nelle fonti.
	found, err := discovery.Mentioning(ctx, tx, terms)
	if err != nil {
		return nil, err
	}
	res := &Result{}
	var b strings.Builder
	for _, h := range heads {
		if len(terms) > 0 && found[h.ID] == 0 && !mentions(h.Title+" "+h.Goal, terms) {
			continue
		}
		if len(res.Refs) == maxDiscoveries {
			b.WriteString("(altre: cerca con delle parole)\n")
			break
		}
		res.Refs = append(res.Refs, discoveryRef(h))
		fmt.Fprintf(&b, "%s · aggiornata il %s · %s", h.Title, h.Changed.Format(time.DateOnly), clip.Ellipsis(h.Goal, 200))
		if h.Archived {
			b.WriteString(" · archiviata")
		}
		if n := found[h.ID]; n > 0 {
			fmt.Fprintf(&b, " · ne parlano %d fonti", n)
		}
		b.WriteString("\n")
	}
	if len(res.Refs) == 0 {
		b.WriteString("nessuna Discovery trovata fra quelle che la persona può vedere\n")
	}
	res.Text = Data("discovery", strings.TrimSpace(b.String()))
	return res, nil
}

func mentions(text string, terms []string) bool {
	text = strings.ToLower(text)
	for _, t := range terms {
		if strings.Contains(text, t) {
			return true
		}
	}
	return false
}

func findDiscovery(ctx context.Context, tx pgx.Tx, name string) (discovery.Head, error) {
	none := bad("nessuna Discovery «%s» fra quelle che la persona può vedere: chiama discovery senza input per l'elenco", clip.Ellipsis(name, 120))
	if engine.IsUUID(name) {
		h, err := discovery.LoadHead(ctx, tx, name, false)
		if err != nil || h.Access == "" {
			return h, none
		}
		return h, nil
	}
	list, err := discovery.ListHeads(ctx, tx, name, 0)
	if err != nil {
		return discovery.Head{}, err
	}
	for _, h := range list {
		if strings.EqualFold(h.Title, name) || len(list) == 1 {
			// L'elenco porta l'obiettivo tagliato.
			return discovery.LoadHead(ctx, tx, h.ID, false)
		}
	}
	if len(list) == 0 {
		return discovery.Head{}, none
	}
	titles := make([]string, 0, len(list))
	for _, h := range list[:min(len(list), 10)] {
		titles = append(titles, h.Title)
	}
	return discovery.Head{}, bad("più Discovery con questo nome: %s", strings.Join(titles, "; "))
}

// readDiscovery scrive ciò che si sa di una Discovery: prima il quadro, poi quello che il gruppo ha scritto, infine i
// passaggi delle fonti che parlano di ciò che si cerca.
func readDiscovery(ctx context.Context, tx pgx.Tx, h discovery.Head, terms []string) (*Result, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "titolo: %s\nobiettivo: %s\n", h.Title, h.Goal)
	p, err := discovery.LoadPicture(ctx, tx, h.ID)
	if err != nil {
		return nil, err
	}
	b.WriteString(discovery.PictureText(p))
	book, err := discovery.LoadNotebook(ctx, tx, h.ID)
	if err != nil {
		return nil, err
	}
	writeDiscoveryBook(&b, book)
	if len(terms) > 0 {
		sources, err := discovery.SourcesForAssistant(ctx, tx, h.ID, false)
		if err != nil {
			return nil, err
		}
		room := discoveryPassages
		for _, src := range sources {
			text := discovery.Passages(src.Body, terms, min(sourcePassage, room))
			if text == "" {
				continue
			}
			at := src.At
			if src.HeldAt != nil {
				at = *src.HeldAt
			}
			fmt.Fprintf(&b, "\nda «%s» del %s:\n%s\n", src.Title, at.Format(time.DateOnly), text)
			if room -= utf8.RuneCountInString(text); room < 200 {
				b.WriteString("(altri passaggi: cerca con parole più precise)\n")
				break
			}
		}
	}
	return &Result{Text: Data("discovery: "+h.Title, strings.TrimSpace(b.String())), Refs: []Ref{discoveryRef(h)}}, nil
}

// writeDiscoveryBook scrive il documento del gruppo: argomenti, decisioni e ciò che serve.
func writeDiscoveryBook(b *strings.Builder, book discovery.Notebook) {
	for _, t := range book.Topics {
		if strings.TrimSpace(t.Known) != "" {
			fmt.Fprintf(b, "\ndocumento, %s:\n%s\n", t.Title, clip.Ellipsis(t.Known, 3000))
		}
	}
	for _, d := range book.Decisions {
		if d.Chosen != nil {
			fmt.Fprintf(b, "deciso: %s → %s\n", d.Question, d.Options[*d.Chosen].Text)
		} else {
			fmt.Fprintf(b, "da decidere: %s\n", d.Question)
		}
	}
	for _, n := range book.Needs {
		fmt.Fprintf(b, "serve: %s\n", n.Text)
	}
}
