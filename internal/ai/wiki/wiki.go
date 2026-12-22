// Package wiki è la wiki personale: le pagine in Markdown
// di ogni persona, con la storia di ogni modifica, l'autore («persona» o «assistente»), le
// differenze e l'annullamento.
//
// Regole:
//   - ogni funzione lavora in una transazione del tenant con il membro impostato
//     (db.TenantOpts.Member): le politiche RLS delle migrazioni 0087 e 0160 lasciano leggere e
//     scrivere solo le pagine della persona, e leggere quelle che gli altri hanno condiviso con
//     tutta l'organizzazione o con lei (direttamente o con un suo gruppo); le query ripetono la
//     stessa condizione, così la regola vale anche se la RLS mancasse;
//   - ogni modifica è una revisione con l'istantanea completa: annullare vuol dire tornare
//     all'istantanea precedente con una revisione nuova, così anche l'annullamento si annulla;
//   - il pacchetto non chiama il modello: l'aggiornamento con l'AI sta in internal/ai.
package wiki

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/wiki/internal/wikisql"
	"regia/internal/modules/knowledge"
)

// Autori di una modifica.
const (
	AuthorPerson    = "person"
	AuthorAssistant = "assistant"
)

// Operazioni della storia.
const (
	OpCreate  = "create"
	OpEdit    = "update"
	OpDelete  = "delete"
	OpRestore = "restore"
	OpUndo    = "undo"
)

// Limiti.
const (
	MaxTitle = 120
	MaxBody  = 50000
	MaxNote  = 500
	MaxPages = 200
	MaxText  = 8000
)

// Error è un errore da mostrare così com'è (l'API lo traduce con il codice).
type Error struct {
	Status int
	Code   string
	Field  string
	Msg    string
}

// Error restituisce il messaggio da mostrare così com'è.
func (e *Error) Error() string { return e.Msg }

var (
	// ErrNotFound: pagina inesistente, tolta o di un'altra persona e non condivisa.
	ErrNotFound = &Error{Status: 404, Code: "wiki.not_found", Msg: "pagina non trovata"}
	// ErrConflict: la pagina è cambiata dopo che l'editor (o l'assistente) l'ha letta.
	ErrConflict = &Error{Status: 409, Code: "wiki.conflict", Msg: "la pagina è cambiata nel frattempo: ricaricala e riprova"}
	// ErrNotOwner: la pagina condivisa si legge, ma la modifica solo chi la possiede.
	ErrNotOwner = &Error{Status: 403, Code: "wiki.not_owner", Msg: "la pagina è di un'altra persona: puoi solo leggerla"}
)

func invalid(field, code, msg string) error {
	return &Error{Status: 422, Code: code, Field: field, Msg: msg}
}

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Page è una pagina della wiki.
type Page struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	Version     int       `json:"version"`
	UpdatedBy   string    `json:"updated_by"`
	Shared      bool      `json:"shared"`
	PromotedKey string    `json:"promoted_key,omitempty"`
	Deleted     bool      `json:"deleted"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	// Mine: la pagina è della persona (altrimenti è condivisa da Owner, in sola lettura).
	Mine  bool   `json:"mine"`
	Owner string `json:"owner,omitempty"`
}

// Summary è una pagina nell'elenco.
type Summary struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Version     int       `json:"version"`
	UpdatedBy   string    `json:"updated_by"`
	Shared      bool      `json:"shared"`
	PromotedKey string    `json:"promoted_key,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
	Excerpt     string    `json:"excerpt"`
	Owner       string    `json:"owner,omitempty"`
	// Audience: per le pagine della persona, con quante persone o gruppi scelti è condivisa.
	Audience int `json:"audience,omitempty"`
	// Scope: per le pagine condivise dagli altri, «organizzazione» o «scelta» (con la persona o
	// con un suo gruppo).
	Scope string `json:"scope,omitempty"`
}

// Revision è una modifica della storia.
type Revision struct {
	ID              string    `json:"id"`
	PageID          string    `json:"page_id"`
	PageTitle       string    `json:"page_title"`
	Version         int       `json:"version"`
	Op              string    `json:"op"`
	Author          string    `json:"author"`
	Title           string    `json:"title"`
	Note            string    `json:"note"`
	Deleted         bool      `json:"deleted"`
	Added           int       `json:"added"`
	Removed         int       `json:"removed"`
	RestoredVersion *int      `json:"restored_version,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	// Latest: è l'ultima modifica della pagina (si può annullare).
	Latest bool `json:"latest"`
}

// ---------------------------------------------------------------------
// Lettura
// ---------------------------------------------------------------------

// pageOf trasforma la riga letta nella pagina da mostrare: di chi non è il lettore si vede
// il nome del proprietario, delle sue pagine no.
func pageOf[R wikisql.ReadablePageRow | wikisql.LockPageRow | wikisql.PageByTitleRow](r R, err error) (*Page, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p := Page(r)
	if p.Mine {
		p.Owner = ""
	}
	return &p, nil
}

// Get legge una pagina della persona o una pagina condivisa da un'altra persona.
func Get(ctx context.Context, tx pgx.Tx, member, id string) (*Page, error) {
	if !uuidRe.MatchString(id) {
		return nil, ErrNotFound
	}
	p, err := pageOf(wikisql.New(tx).ReadablePage(ctx, wikisql.ReadablePageParams{Member: member, ID: id}))
	if err != nil {
		return nil, err
	}
	if p.Deleted {
		return nil, ErrNotFound
	}
	return p, nil
}

// own legge una pagina della persona (anche tolta), bloccandola per la modifica.
func own(ctx context.Context, tx pgx.Tx, member, id string) (*Page, error) {
	if !uuidRe.MatchString(id) {
		return nil, ErrNotFound
	}
	// Prima senza blocco: una pagina condivisa da altri si legge (e la modifica si rifiuta con
	// un errore chiaro), ma la RLS non la lascia bloccare per la modifica.
	q := wikisql.New(tx)
	p, err := pageOf(q.ReadablePage(ctx, wikisql.ReadablePageParams{Member: member, ID: id}))
	if err != nil {
		return nil, err
	}
	if !p.Mine {
		if p.Deleted {
			return nil, ErrNotFound
		}
		return nil, ErrNotOwner
	}
	return pageOf(q.LockPage(ctx, wikisql.LockPageParams{Member: member, ID: id}))
}

// FindByTitle trova una pagina della persona per titolo (senza badare alle maiuscole).
func FindByTitle(ctx context.Context, tx pgx.Tx, member, title string) (*Page, error) {
	return pageOf(wikisql.New(tx).PageByTitle(ctx, wikisql.PageByTitleParams{Member: member, Title: strings.TrimSpace(title)}))
}

// All sono le pagine della persona (non tolte), le più recenti prima.
func All(ctx context.Context, tx pgx.Tx, member string) ([]Page, error) {
	rows, err := wikisql.New(tx).MemberPages(ctx, wikisql.MemberPagesParams{Member: member, MaxRows: MaxPages})
	if err != nil {
		return nil, err
	}
	var out []Page
	for _, r := range rows {
		p := Page(r)
		if p.Mine {
			p.Owner = ""
		}
		out = append(out, p)
	}
	return out, nil
}

// List riassume le pagine della persona.
func List(ctx context.Context, tx pgx.Tx, member string) ([]Summary, error) {
	pages, err := All(ctx, tx, member)
	if err != nil {
		return nil, err
	}
	audience := map[string]int{}
	counts, err := wikisql.New(tx).PageAudience(ctx, member)
	if err != nil {
		return nil, err
	}
	for _, c := range counts {
		audience[c.PageID] = int(c.Audience)
	}
	out := make([]Summary, 0, len(pages))
	for _, p := range pages {
		s := summary(p)
		s.Audience = audience[p.ID]
		out = append(out, s)
	}
	return out, nil
}

// Scope di una pagina condivisa con la persona.
const (
	ScopeOrganization = "organizzazione"
	ScopeChosen       = "scelta"
)

// SharedWithMe sono le pagine che le altre persone hanno condiviso con tutta l'organizzazione
// o con la persona (direttamente o con un suo gruppo).
func SharedWithMe(ctx context.Context, tx pgx.Tx, member string) ([]Summary, error) {
	rows, err := wikisql.New(tx).PagesSharedWithMember(ctx, member)
	if err != nil {
		return nil, err
	}
	out := []Summary{}
	for _, r := range rows {
		p := Page(r)
		s := summary(p)
		s.Scope = ScopeChosen
		if p.Shared {
			s.Scope = ScopeOrganization
		}
		out = append(out, s)
	}
	return out, nil
}

func summary(p Page) Summary {
	return Summary{ID: p.ID, Title: p.Title, Version: p.Version, UpdatedBy: p.UpdatedBy, Shared: p.Shared,
		PromotedKey: p.PromotedKey, UpdatedAt: p.UpdatedAt, Excerpt: Excerpt(p.Body, 160), Owner: p.Owner}
}

var mdNoise = regexp.MustCompile("[#*_`>\\[\\]|]+")

// Excerpt è l'inizio del testo senza i segni del Markdown.
func Excerpt(body string, n int) string {
	var parts []string
	for _, l := range strings.Split(body, "\n") {
		l = strings.TrimSpace(mdNoise.ReplaceAllString(l, ""))
		l = strings.TrimLeft(l, "-+ ")
		if l != "" {
			parts = append(parts, l)
		}
		if utf8.RuneCountInString(strings.Join(parts, " ")) > n {
			break
		}
	}
	return clip(strings.Join(parts, " "), n)
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:n-1])) + "…"
}

// ---------------------------------------------------------------------
// Scrittura
// ---------------------------------------------------------------------

// SaveInput crea (ID vuoto) o modifica una pagina.
type SaveInput struct {
	ID    string
	Title string
	Body  string
	// BaseVersion: versione da cui è partito chi scrive (0 = non controllare).
	BaseVersion int
	Author      string
	Note        string
}

func clean(in *SaveInput) error {
	in.Title = strings.Join(strings.Fields(in.Title), " ")
	if n := utf8.RuneCountInString(in.Title); n < 1 || n > MaxTitle {
		return invalid("title", "wiki.title_invalid", "scrivi un titolo (al massimo 120 caratteri)")
	}
	in.Body = strings.TrimRight(strings.ReplaceAll(in.Body, "\r\n", "\n"), " \n\t")
	if !utf8.ValidString(in.Body) || utf8.RuneCountInString(in.Body) > MaxBody {
		return invalid("body", "wiki.body_invalid", "testo troppo lungo (al massimo 50000 caratteri)")
	}
	in.Note = clip(strings.TrimSpace(in.Note), MaxNote)
	if in.Author != AuthorAssistant {
		in.Author = AuthorPerson
	}
	return nil
}

// Save crea o modifica una pagina della persona, con la revisione.
func Save(ctx context.Context, tx pgx.Tx, member string, in SaveInput) (*Page, error) {
	if err := clean(&in); err != nil {
		return nil, err
	}
	if in.ID == "" {
		q := wikisql.New(tx)
		n, err := q.CountMemberPages(ctx, member)
		if err != nil {
			return nil, err
		}
		if n >= MaxPages {
			return nil, &Error{Status: 422, Code: "wiki.too_many", Msg: "la wiki ha già 200 pagine: togline qualcuna"}
		}
		if err := titleFree(ctx, tx, member, in.Title, ""); err != nil {
			return nil, err
		}
		id, err := q.InsertPage(ctx, wikisql.InsertPageParams{MemberID: member, Title: in.Title, Body: in.Body, UpdatedBy: in.Author})
		if err != nil {
			return nil, err
		}
		note := in.Note
		if note == "" && in.Author == AuthorPerson {
			note = "Pagina creata"
		}
		if err := addRevision(ctx, tx, member, id, 1, OpCreate, in.Author, in.Title, in.Body, false, note, "", nil); err != nil {
			return nil, err
		}
		return Get(ctx, tx, member, id)
	}
	p, err := own(ctx, tx, member, in.ID)
	if err != nil {
		return nil, err
	}
	if p.Deleted {
		return nil, ErrNotFound
	}
	if in.BaseVersion > 0 && in.BaseVersion != p.Version {
		return nil, ErrConflict
	}
	if p.Title == in.Title && p.Body == in.Body {
		return p, nil // niente da salvare: nessuna revisione vuota
	}
	if !strings.EqualFold(p.Title, in.Title) {
		if err := titleFree(ctx, tx, member, in.Title, p.ID); err != nil {
			return nil, err
		}
	}
	if err := write(ctx, tx, member, p, in.Title, in.Body, false, OpEdit, in.Author, in.Note, nil); err != nil {
		return nil, err
	}
	return Get(ctx, tx, member, p.ID)
}

func titleFree(ctx context.Context, tx pgx.Tx, member, title, except string) error {
	exists, err := wikisql.New(tx).TitleTaken(ctx, wikisql.TitleTakenParams{Member: member, Title: title, ExcludedID: except})
	if err != nil {
		return err
	}
	if exists {
		return &Error{Status: 409, Code: "wiki.title_taken", Field: "title", Msg: "hai già una pagina con questo titolo"}
	}
	return nil
}

// write porta la pagina allo stato nuovo e scrive la revisione.
func write(ctx context.Context, tx pgx.Tx, member string, p *Page, title, body string, deleted bool, op, author, note string, restored *int) error {
	v := p.Version + 1
	if err := wikisql.New(tx).WritePage(ctx, wikisql.WritePageParams{ID: p.ID, Title: title, Body: body, Version: v, UpdatedBy: author, Deleted: deleted}); err != nil {
		return err
	}
	from := p.Body
	if p.Deleted {
		from = "" // la pagina era tolta: il confronto parte dal vuoto
	}
	return addRevision(ctx, tx, member, p.ID, v, op, author, title, body, deleted, note, from, restored)
}

// addRevision scrive la revisione con le righe aggiunte e tolte rispetto a from.
func addRevision(ctx context.Context, tx pgx.Tx, member, pageID string, version int, op, author, title, body string, deleted bool, note, from string, restored *int) error {
	to := body
	if deleted {
		to = ""
	}
	_, st := knowledge.Diff(from, to)
	return wikisql.New(tx).AddRevision(ctx, wikisql.AddRevisionParams{PageID: pageID, MemberID: member, Version: version, Op: op, Author: author,
		Title: title, Body: body, Deleted: deleted, Note: note, Added: st.Added + st.Changed, Removed: st.Removed + st.Changed, RestoredVersion: restored})
}

// Delete toglie una pagina (resta nella storia e si ripristina con «annulla»).
func Delete(ctx context.Context, tx pgx.Tx, member, id string) error {
	p, err := own(ctx, tx, member, id)
	if err != nil {
		return err
	}
	if p.Deleted {
		return ErrNotFound
	}
	return write(ctx, tx, member, p, p.Title, p.Body, true, OpDelete, AuthorPerson, "Pagina tolta", nil)
}

// Restore riporta una pagina della persona allo stato di una versione (0 = prima della
// creazione: la pagina si toglie), con una revisione nuova.
func Restore(ctx context.Context, tx pgx.Tx, member, id string, version int, op, author, note string) (*Page, error) {
	p, err := own(ctx, tx, member, id)
	if err != nil {
		return nil, err
	}
	if version < 0 || version >= p.Version {
		return nil, invalid("version", "wiki.version_invalid", "versione inesistente o già quella attuale")
	}
	title, body, deleted := p.Title, p.Body, true
	if version > 0 {
		snap, err := wikisql.New(tx).RevisionSnapshot(ctx, wikisql.RevisionSnapshotParams{PageID: p.ID, Version: version})
		title, body, deleted = snap.Title, snap.Body, snap.Deleted
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, invalid("version", "wiki.version_invalid", "versione non più conservata")
		}
		if err != nil {
			return nil, err
		}
	}
	if !deleted && (p.Deleted || !strings.EqualFold(p.Title, title)) {
		if err := titleFree(ctx, tx, member, title, p.ID); err != nil {
			return nil, err
		}
	}
	v := version
	if err := write(ctx, tx, member, p, title, body, deleted, op, author, note, &v); err != nil {
		return nil, err
	}
	out, err := own(ctx, tx, member, id)
	return out, err
}

// Undo annulla una modifica: deve essere l'ultima della sua pagina (per le precedenti c'è
// «ripristina questa versione» nella storia).
func Undo(ctx context.Context, tx pgx.Tx, member, revisionID, author string) (*Page, error) {
	if !uuidRe.MatchString(revisionID) {
		return nil, ErrNotFound
	}
	rev, err := wikisql.New(tx).RevisionPage(ctx, revisionID)
	pageID, version, current := rev.PageID, rev.Version, rev.CurrentVersion
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if version != current {
		return nil, &Error{Status: 409, Code: "wiki.undo_not_latest", Msg: "si annulla solo l'ultima modifica della pagina: per le precedenti ripristina una versione dalla storia"}
	}
	return Restore(ctx, tx, member, pageID, version-1, OpUndo, author, fmt.Sprintf("Annullata la modifica %d", version))
}

// SetShared condivide (o no) una pagina della persona con le altre persone dell'organizzazione.
func SetShared(ctx context.Context, tx pgx.Tx, member, id string, shared bool) (*Page, error) {
	p, err := own(ctx, tx, member, id)
	if err != nil {
		return nil, err
	}
	if p.Deleted {
		return nil, ErrNotFound
	}
	if err := wikisql.New(tx).SetPageShared(ctx, wikisql.SetPageSharedParams{ID: p.ID, Shared: shared}); err != nil {
		return nil, err
	}
	return Get(ctx, tx, member, p.ID)
}

// SetPromoted ricorda la pagina Knowledge creata dalla pagina.
func SetPromoted(ctx context.Context, tx pgx.Tx, member, id, key string) error {
	return wikisql.New(tx).SetPagePromoted(ctx, wikisql.SetPagePromotedParams{ID: id, MemberID: member, PromotedKey: &key})
}

// ---------------------------------------------------------------------
// Storia e registro
// ---------------------------------------------------------------------

// ---------------------------------------------------------------------
// Fonti aggiunte a mano
// ---------------------------------------------------------------------

// ---------------------------------------------------------------------
// Stato dell'aggiornamento
// ---------------------------------------------------------------------

// ---------------------------------------------------------------------
// Collegamenti agli elementi
// ---------------------------------------------------------------------

// ---------------------------------------------------------------------
// Contesto per l'assistente
// ---------------------------------------------------------------------

// ---------------------------------------------------------------------
// Esportazione e conservazione
// ---------------------------------------------------------------------
