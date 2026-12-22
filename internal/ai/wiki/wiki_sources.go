package wiki

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/wiki/internal/wikisql"
	"regia/internal/engine"
	"regia/internal/platform/sqlval"
)

// Source è una fonte aggiunta a mano, da leggere al prossimo aggiornamento.
type Source struct {
	ID        string
	Kind      string
	ElementID string
	PageID    string
	Text      string
	Note      string
	CreatedAt time.Time
}

// AddSource registra una fonte aggiunta a mano.
func AddSource(ctx context.Context, tx pgx.Tx, member, kind, elementID, pageID, text, note string) error {
	return wikisql.New(tx).AddSource(ctx, wikisql.AddSourceParams{MemberID: member, Kind: kind, ElementID: sqlval.OptionalString(elementID),
		PageID: sqlval.OptionalString(pageID), Text: clip(text, MaxText), Note: clip(note, MaxNote)})
}

// PendingSources sono le fonti non ancora usate da un aggiornamento (al massimo 20).
func PendingSources(ctx context.Context, tx pgx.Tx, member string) ([]Source, error) {
	rows, err := wikisql.New(tx).PendingSources(ctx, member)
	return convertAll(rows, func(r wikisql.PendingSourcesRow) Source { return Source(r) }), err
}

// MarkUsed segna le fonti come usate.
func MarkUsed(ctx context.Context, tx pgx.Tx, member string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return wikisql.New(tx).MarkSourcesUsed(ctx, wikisql.MarkSourcesUsedParams{Member: member, Ids: ids})
}

// AddInput è «aggiungi alla wiki»: un elemento (da una scheda) o un testo (una risposta
// dell'assistente), aggiunto in fondo a una pagina e ricordato come fonte per l'assistente.
type AddInput struct {
	Element string `json:"element"`
	Text    string `json:"text"`
	// Page è la pagina della persona; vuota = la pagina con il titolo Title (creata se manca).
	Page  string `json:"page"`
	Title string `json:"title"`
	Note  string `json:"note"`
}

// DefaultAddTitle è la pagina di «aggiungi alla wiki» se la persona non ne sceglie una.
const DefaultAddTitle = "Appunti"

// Add aggiunge un elemento o un testo alla wiki della persona, con i suoi permessi: funziona
// anche senza AI (è una modifica della persona), e il prossimo aggiornamento lo legge.
func Add(ctx context.Context, tx pgx.Tx, eng *engine.Service, actor engine.Actor, in AddInput) (*Page, error) {
	member := actor.MemberID
	in.Text = strings.TrimSpace(strings.ReplaceAll(in.Text, "\r\n", "\n"))
	in.Note = clip(strings.Join(strings.Fields(in.Note), " "), MaxNote)
	in.Element = strings.TrimSpace(in.Element)
	if (in.Element == "") == (in.Text == "") {
		return nil, invalid("element", "wiki.add_invalid", "indica un elemento oppure un testo da aggiungere")
	}
	if utf8.RuneCountInString(in.Text) > MaxText {
		return nil, invalid("text", "wiki.text_invalid", "testo troppo lungo (al massimo 8000 caratteri)")
	}
	var line, note, kind, elementID string
	if in.Element != "" {
		el, err := eng.Get(ctx, tx, actor, in.Element)
		if err != nil {
			return nil, err // inesistente o non visibile: 404 come per la scheda
		}
		kind, elementID = "element", el.ID
		key := el.Key
		if key == "" {
			key = el.ID
		}
		line = fmt.Sprintf("- %s — %s", key, strings.Join(strings.Fields(el.Title), " "))
		if in.Note != "" {
			line += ": " + in.Note
		}
		note = "Aggiunto " + key
	} else {
		kind = "answer"
		var b strings.Builder
		for _, l := range strings.Split(in.Text, "\n") {
			b.WriteString("> " + l + "\n")
		}
		line = strings.TrimRight(b.String(), "\n")
		if in.Note != "" {
			line = in.Note + "\n\n" + line
		}
		note = "Aggiunta una risposta dell'assistente"
	}
	var page *Page
	var err error
	switch {
	case in.Page != "":
		if page, err = own(ctx, tx, member, in.Page); err == nil && page.Deleted {
			err = ErrNotFound
		}
	default:
		title := strings.Join(strings.Fields(in.Title), " ")
		if title == "" {
			title = DefaultAddTitle
		}
		page, err = FindByTitle(ctx, tx, member, title)
		if errors.Is(err, ErrNotFound) {
			page, err = Save(ctx, tx, member, SaveInput{Title: title, Body: line, Author: AuthorPerson, Note: note})
			if err != nil {
				return nil, err
			}
			return page, AddSource(ctx, tx, member, kind, elementID, page.ID, in.Text, in.Note)
		}
	}
	if err != nil {
		return nil, err
	}
	body := line
	if strings.TrimSpace(page.Body) != "" {
		body = page.Body + "\n\n" + line
	}
	if page, err = Save(ctx, tx, member, SaveInput{ID: page.ID, Title: page.Title, Body: body, Author: AuthorPerson, Note: note}); err != nil {
		return nil, err
	}
	return page, AddSource(ctx, tx, member, kind, elementID, page.ID, in.Text, in.Note)
}

// State è lo stato dell'aggiornamento con l'AI della wiki della persona.
type State struct {
	Auto        bool       `json:"auto"`
	Running     bool       `json:"running"`
	RequestedAt *time.Time `json:"requested_at,omitempty"`
	LastRunAt   *time.Time `json:"last_run_at,omitempty"`
	LastOutcome string     `json:"last_outcome,omitempty"`
	LastError   string     `json:"last_error,omitempty"`
	LastPages   int        `json:"last_pages"`
	LastNote    string     `json:"last_note,omitempty"`
}

// GetState legge lo stato (senza riga: spento, mai aggiornata).
func GetState(ctx context.Context, tx pgx.Tx, member string) (State, error) {
	row, err := wikisql.New(tx).WikiState(ctx, member)
	if errors.Is(err, pgx.ErrNoRows) {
		return State{}, nil
	}
	return State{Auto: row.Auto, Running: row.Running, RequestedAt: row.RequestedAt, LastRunAt: row.LastRunAt,
		LastOutcome: sqlval.Deref(row.LastOutcome), LastError: sqlval.Deref(row.LastError), LastPages: row.LastPages, LastNote: row.LastNote}, err
}

// SetAuto accende o spegne l'aggiornamento automatico.
func SetAuto(ctx context.Context, tx pgx.Tx, member string, auto bool) error {
	return wikisql.New(tx).SetAutoUpdate(ctx, wikisql.SetAutoUpdateParams{MemberID: member, Auto: auto})
}

// Claim prende l'aggiornamento della persona per sé (per al massimo ttl): falso se un altro
// aggiornamento è già in corso.
func Claim(ctx context.Context, tx pgx.Tx, member string, ttl time.Duration) (bool, error) {
	n, err := wikisql.New(tx).ClaimUpdate(ctx, wikisql.ClaimUpdateParams{MemberID: member, Ttl: fmt.Sprintf("%d seconds", int(ttl.Seconds()))})
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

// Request chiede un aggiornamento appena possibile («Aggiorna adesso»).
func Request(ctx context.Context, tx pgx.Tx, member string) error {
	return wikisql.New(tx).RequestUpdate(ctx, member)
}

// Finish chiude un aggiornamento con il suo esito.
func Finish(ctx context.Context, tx pgx.Tx, member, outcome, errCode string, pages int, note string) error {
	return wikisql.New(tx).FinishUpdate(ctx, wikisql.FinishUpdateParams{Member: member, Outcome: &outcome, Error: sqlval.OptionalString(clip(errCode, 80)),
		Pages: pages, Note: clip(note, 1000)})
}
