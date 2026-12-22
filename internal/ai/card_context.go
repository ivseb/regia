package ai

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/ai/tools"
	"regia/internal/engine"
	"regia/internal/platform/clip"
)

// cardComment è un commento con il suo alias per il modello (c1, c2…).
type cardComment struct {
	alias, id, author, body string
	at                      time.Time
}

// cardCtx è ciò che la persona può leggere dell'elemento, già pronto per il modello.
type cardCtx struct {
	el       *engine.Element
	fields   []engine.FieldView
	links    *engine.Links
	comments []cardComment
	refs     []tools.Ref
	reporter string
	text     string
	// wiki: le pagine pertinenti della wiki personale, già delimitate come dato.
	wiki string
}

func (c *cardCtx) refByKey(key string) *tools.Ref {
	key = strings.ToUpper(strings.TrimSpace(key))
	for i := range c.refs {
		if strings.ToUpper(c.refs[i].Key) == key {
			return &c.refs[i]
		}
	}
	return nil
}

func (c *cardCtx) field(key string) *engine.FieldView {
	key = strings.ToLower(strings.TrimSpace(key))
	for i := range c.fields {
		if strings.ToLower(c.fields[i].Key) == key {
			return &c.fields[i]
		}
	}
	return nil
}

func (c *cardCtx) comment(alias string) *cardComment {
	alias = strings.ToLower(strings.Trim(strings.TrimSpace(alias), "[]"))
	for i := range c.comments {
		if c.comments[i].alias == alias {
			return &c.comments[i]
		}
	}
	return nil
}

// emptyValue: il valore di un campo è vuoto.
func emptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case []string:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

// fieldText mostra il valore di un campo come lo vede la persona (nomi delle opzioni, etichette).
func fieldText(f engine.FieldView) string {
	if emptyValue(f.Value) {
		return "vuoto"
	}
	one := func(v any) string {
		s := fmt.Sprint(v)
		for _, o := range f.Options {
			if o.ID == s {
				return o.Name
			}
		}
		if l, ok := f.Labels[s]; ok {
			if l.Key != "" {
				return l.Key + " " + l.Label
			}
			return l.Label
		}
		return s
	}
	switch x := f.Value.(type) {
	case []any:
		parts := make([]string, 0, len(x))
		for _, v := range x {
			parts = append(parts, one(v))
		}
		return strings.Join(parts, ", ")
	case bool:
		if x {
			return "sì"
		}
		return "no"
	}
	return clip.Runes(one(f.Value), 500)
}

// loadCard legge l'elemento con i permessi della persona e prepara il contesto.
func (s *Service) loadCard(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*cardCtx, error) {
	el, err := s.o.Tools.Engine.Get(ctx, tx, actor, strings.TrimSpace(key))
	if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c := &cardCtx{el: el}
	r := tools.Ref{ID: el.ID, Key: el.Key, Title: el.Title, Type: el.TypeKey}
	if r.Key == "" {
		r.Key = el.ID
	}
	c.refs = append(c.refs, r)
	if err := s.loadCardRelated(ctx, tx, actor, c); err != nil {
		return nil, err
	}
	c.text = clip.Runes(cardText(c), maxCardText)
	return c, nil
}

// loadCardRelated legge campi, collegamenti, commenti e chi ha aperto l'elemento, con i permessi della persona.
func (s *Service) loadCardRelated(ctx context.Context, tx pgx.Tx, actor engine.Actor, c *cardCtx) error {
	el := c.el
	var err error
	if c.fields, err = s.o.Tools.Engine.FieldViews(ctx, tx, el); err != nil {
		return err
	}
	if c.links, err = s.o.Tools.Engine.ElementLinks(ctx, tx, actor, el); err != nil && !errors.Is(err, engine.ErrForbidden) {
		return err
	}
	if c.links == nil {
		c.links = &engine.Links{}
	}
	if s.o.Tools.Collab != nil {
		cs, err := s.o.Tools.Collab.Comments(ctx, tx, actor, el.ID)
		if err != nil && !errors.Is(err, engine.ErrForbidden) {
			return err
		}
		if len(cs) > maxCardComments {
			cs = cs[len(cs)-maxCardComments:]
		}
		for i, cm := range cs {
			c.comments = append(c.comments, cardComment{alias: fmt.Sprintf("c%d", i+1), id: cm.ID, author: cm.AuthorName, body: cm.Body, at: cm.CreatedAt})
		}
	}
	if el.ReporterID != nil {
		c.reporter, _ = aisql.New(tx).MemberDisplayName(ctx, *el.ReporterID)
	}
	return nil
}

// cardText compone il testo dell'elemento che va al modello (e aggiunge ai riferimenti i collegati).
func cardText(c *cardCtx) string {
	el := c.el
	var b strings.Builder
	fmt.Fprintf(&b, "chiave: %s\ntipo: %s (%s)\nfase: %s\ntitolo: %s\n", c.refs[0].Key, el.TypeName, el.TypeKey, el.State, el.Title)
	fmt.Fprintf(&b, "creata: %s, aggiornata: %s\n", el.CreatedAt.Format(time.DateOnly), el.UpdatedAt.Format(time.DateOnly))
	if c.reporter != "" {
		fmt.Fprintf(&b, "aperta da: %s\n", c.reporter)
	}
	if el.StartAt != nil {
		fmt.Fprintf(&b, "inizio pianificato: %s\n", el.StartAt.Format(time.DateOnly))
	}
	if el.DueAt != nil {
		fmt.Fprintf(&b, "fine pianificata: %s\n", el.DueAt.Format(time.DateOnly))
	}
	if len(c.fields) > 0 {
		b.WriteString("campi (chiave · nome · valore):\n")
		for _, f := range c.fields {
			if !f.Visible || f.Archived {
				continue
			}
			req := ""
			if f.RequiredNow {
				req = " [obbligatorio adesso]"
			}
			fmt.Fprintf(&b, "- %s · %s · %s%s\n", f.Key, f.Name, fieldText(f), req)
		}
	}
	body := strings.TrimSpace(el.BodyText)
	if body == "" {
		b.WriteString("descrizione: vuota\n")
	} else {
		fmt.Fprintf(&b, "descrizione:\n%s\n", clip.Runes(body, 6000))
	}
	writeCardLinks(&b, c)
	if len(c.comments) == 0 {
		b.WriteString("commenti: nessuno\n")
	} else {
		b.WriteString("commenti (dal più vecchio, con l'alias fra parentesi quadre):\n")
		for _, cm := range c.comments {
			fmt.Fprintf(&b, "[%s] %s, %s: %s\n", cm.alias, cm.author, cm.at.Format(time.DateOnly), clip.Runes(strings.TrimSpace(cm.body), 800))
		}
	}
	return b.String()
}

// writeCardLinks scrive i collegamenti e li aggiunge ai riferimenti del contesto.
func writeCardLinks(b *strings.Builder, c *cardCtx) {
	b.WriteString("collegamenti:\n")
	add := func(l engine.LinkedElement, kind string) {
		c.refs = append(c.refs, tools.Ref{ID: l.ID, Key: l.Key, Title: l.Title, Type: l.Type})
		fmt.Fprintf(b, "- %s: %s %s (%s, %s)\n", kind, l.Key, clip.Runes(l.Title, 200), l.TypeName, l.State)
	}
	if c.links.Parent != nil {
		add(*c.links.Parent, "genitore")
	}
	for i, l := range c.links.Children {
		if i >= 30 {
			fmt.Fprintf(b, "- (altri %d figli)\n", len(c.links.Children)-30)
			break
		}
		add(l, "figlio")
	}
	for i, l := range c.links.Relations {
		if i >= 30 {
			break
		}
		add(l, "relazione «"+l.Relation+"»")
	}
	if c.links.Parent == nil && len(c.links.Children)+len(c.links.Relations) == 0 {
		b.WriteString("- nessuno\n")
	}
}

// regiaGaps sono le mancanze che Regia trova da sé, senza il modello: campi obbligatori adesso
// e vuoti, descrizione vuota o troppo breve, nessun collegamento, una richiesta senza impatti.
func regiaGaps(c *cardCtx) []CardGap {
	var out []CardGap
	for _, f := range c.fields {
		if f.Visible && !f.Archived && f.RequiredNow && emptyValue(f.Value) {
			out = append(out, CardGap{Kind: GapField, Field: f.Key, FieldName: f.Name, RequiredBy: f.RequiredFrom, Source: "regia",
				Text: fmt.Sprintf("«%s» è obbligatorio in questa fase ed è vuoto.", f.Name)})
		}
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(c.el.BodyText)); n < 40 {
		msg := "La descrizione è vuota: chi decide non sa qual è il bisogno."
		if n > 0 {
			msg = "La descrizione è molto breve: mancano contesto e bisogno."
		}
		out = append(out, CardGap{Kind: GapDescription, Field: gapFieldDescription, Source: "regia", Text: msg})
	}
	if c.links.Parent == nil && len(c.links.Children)+len(c.links.Relations) == 0 {
		out = append(out, CardGap{Kind: GapRelation, Source: "regia", Text: "Nessun collegamento: non si vede con cosa ha a che fare (applicazioni, progetti, rischi…)."})
	} else if c.el.TypeKey == "business_request" && !slices.ContainsFunc(c.links.Children, func(l engine.LinkedElement) bool { return l.Type == "impact" }) {
		out = append(out, CardGap{Kind: GapRelation, Source: "regia", Text: "Nessun impatto: non si sa quali applicazioni e team tocca."})
	}
	return out
}
