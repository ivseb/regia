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
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/wiki/internal/wikisql"
	"regia/internal/engine"
	"regia/internal/modules/knowledge"
	"regia/internal/platform/sqlval"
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

// Share è una persona o un gruppo con cui la pagina è condivisa (in sola lettura).
type Share struct {
	ID string `json:"id"`
	// Kind: «member» o «group».
	Kind      string    `json:"kind"`
	TargetID  string    `json:"target_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// MaxShares è il numero massimo di persone e gruppi scelti per una pagina.
const MaxShares = 100

// Shares sono le persone e i gruppi con cui la persona ha condiviso una sua pagina.
func Shares(ctx context.Context, tx pgx.Tx, member, id string) ([]Share, error) {
	if !uuidRe.MatchString(id) {
		return nil, ErrNotFound
	}
	rows, err := wikisql.New(tx).PageShares(ctx, wikisql.PageSharesParams{PageID: id, Member: member})
	if err != nil {
		return nil, err
	}
	return convertAll(rows, func(r wikisql.PageSharesRow) Share { return Share(r) }), nil
}

// AddShares condivide una pagina della persona con le persone e i gruppi scelti (chi c'è già
// resta). Non si condivide con sé stessi, con chi non è attivo né con i richiedenti del portale.
func AddShares(ctx context.Context, tx pgx.Tx, member, id string, members, groups []string) error {
	p, err := own(ctx, tx, member, id)
	if err != nil {
		return err
	}
	if p.Deleted {
		return ErrNotFound
	}
	q := wikisql.New(tx)
	if len(members)+len(groups) == 0 {
		return invalid("members", "wiki.share_empty", "scegli almeno una persona o un gruppo")
	}
	for _, m := range members {
		if err := checkShareMember(ctx, q, member, m); err != nil {
			return err
		}
	}
	for _, g := range groups {
		if err := checkShareGroup(ctx, q, g); err != nil {
			return err
		}
	}
	for _, m := range members {
		if err := q.ShareWithMember(ctx, wikisql.ShareWithMemberParams{PageID: p.ID, OwnerID: member, MemberID: &m}); err != nil {
			return err
		}
	}
	for _, g := range groups {
		if err := q.ShareWithGroup(ctx, wikisql.ShareWithGroupParams{PageID: p.ID, OwnerID: member, GroupID: &g}); err != nil {
			return err
		}
	}
	n, err := q.CountPageShares(ctx, p.ID)
	if err != nil {
		return err
	}
	if n > MaxShares {
		return invalid("members", "wiki.share_too_many", "al massimo 100 persone e gruppi per pagina: usa un gruppo")
	}
	return nil
}

// checkShareMember verifica che la persona con cui si condivide esista, sia attiva, non sia chi condivide e non sia un richiedente del portale.
func checkShareMember(ctx context.Context, q *wikisql.Queries, owner, m string) error {
	if !uuidRe.MatchString(m) {
		return invalid("members", "wiki.share_member_invalid", "persona inesistente o non attiva")
	}
	if m == owner {
		return invalid("members", "wiki.share_self", "la pagina è già tua: scegli altre persone")
	}
	who, err := q.MemberKindAndStatus(ctx, m)
	kind, status := who.MemberType, who.Status
	if errors.Is(err, pgx.ErrNoRows) || err == nil && status != "active" {
		return invalid("members", "wiki.share_member_invalid", "persona inesistente o non attiva")
	}
	if err != nil {
		return err
	}
	if kind == "requester" {
		return invalid("members", "wiki.share_requester", "i richiedenti del portale non leggono la wiki: scegli chi lavora nell'organizzazione")
	}
	return nil
}

// checkShareGroup verifica che il gruppo con cui si condivide esista.
func checkShareGroup(ctx context.Context, q *wikisql.Queries, g string) error {
	var ok bool
	if uuidRe.MatchString(g) {
		var err error
		if ok, err = q.GroupExists(ctx, g); err != nil {
			return err
		}
	}
	if !ok {
		return invalid("groups", "wiki.share_group_invalid", "gruppo inesistente")
	}
	return nil
}

// RemoveShare toglie l'accesso a una persona o a un gruppo.
func RemoveShare(ctx context.Context, tx pgx.Tx, member, id, shareID string) error {
	if _, err := own(ctx, tx, member, id); err != nil {
		return err
	}
	if !uuidRe.MatchString(shareID) {
		return ErrNotFound
	}
	n, err := wikisql.New(tx).RemovePageShare(ctx, wikisql.RemovePageShareParams{ID: shareID, PageID: id, Member: member})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetPromoted ricorda la pagina Knowledge creata dalla pagina.
func SetPromoted(ctx context.Context, tx pgx.Tx, member, id, key string) error {
	return wikisql.New(tx).SetPagePromoted(ctx, wikisql.SetPagePromotedParams{ID: id, MemberID: member, PromotedKey: &key})
}

// ---------------------------------------------------------------------
// Storia e registro
// ---------------------------------------------------------------------

// revisions converte le righe lette nelle revisioni da mostrare.
func revisions[R wikisql.PageHistoryRow | wikisql.MemberLogRow | wikisql.PageRevisionRow](rows []R) []Revision {
	return convertAll(rows, func(r R) Revision { return Revision(r) })
}

// History è la storia di una pagina della persona, la più recente prima.
func History(ctx context.Context, tx pgx.Tx, member, id string) ([]Revision, error) {
	if !uuidRe.MatchString(id) {
		return nil, ErrNotFound
	}
	rows, err := wikisql.New(tx).PageHistory(ctx, wikisql.PageHistoryParams{PageID: id, Member: member})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return revisions(rows), nil
}

// Log è il registro delle modifiche della wiki della persona, le più recenti prima.
func Log(ctx context.Context, tx pgx.Tx, member string, limit int) ([]Revision, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := wikisql.New(tx).MemberLog(ctx, wikisql.MemberLogParams{Member: member, MaxRows: int64(limit)})
	if err != nil {
		return nil, err
	}
	return revisions(rows), nil
}

// Change è una revisione con il confronto rispetto alla precedente.
type Change struct {
	Revision Revision             `json:"revision"`
	Body     string               `json:"body"`
	Lines    []knowledge.DiffLine `json:"lines"`
	Stats    knowledge.DiffStats  `json:"stats"`
	// TitleFrom: il titolo prima della modifica, se è cambiato.
	TitleFrom string `json:"title_from,omitempty"`
}

// Diff confronta una versione con la precedente.
func Diff(ctx context.Context, tx pgx.Tx, member, id string, version int) (*Change, error) {
	if !uuidRe.MatchString(id) {
		return nil, ErrNotFound
	}
	q := wikisql.New(tx)
	rows, err := q.PageRevision(ctx, wikisql.PageRevisionParams{PageID: id, Member: member, Version: version})
	if err != nil {
		return nil, err
	}
	revs := revisions(rows)
	if len(revs) == 0 {
		return nil, ErrNotFound
	}
	cur, err := q.RevisionBody(ctx, wikisql.RevisionBodyParams{PageID: id, Version: version})
	if err != nil {
		return nil, err
	}
	body, deleted := cur.Body, cur.Deleted
	prev, err := q.RevisionSnapshot(ctx, wikisql.RevisionSnapshotParams{PageID: id, Version: version - 1})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	prevTitle, prevBody, prevDeleted := prev.Title, prev.Body, prev.Deleted
	from, to := prevBody, body
	if prevDeleted {
		from = ""
	}
	if deleted {
		to = ""
	}
	c := &Change{Revision: revs[0], Body: body}
	c.Lines, c.Stats = knowledge.Diff(from, to)
	if prevTitle != "" && prevTitle != revs[0].Title {
		c.TitleFrom = prevTitle
	}
	return c, nil
}

// ---------------------------------------------------------------------
// Fonti aggiunte a mano
// ---------------------------------------------------------------------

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

// ---------------------------------------------------------------------
// Stato dell'aggiornamento
// ---------------------------------------------------------------------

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

// ---------------------------------------------------------------------
// Collegamenti agli elementi
// ---------------------------------------------------------------------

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

// ---------------------------------------------------------------------
// Contesto per l'assistente
// ---------------------------------------------------------------------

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

// ---------------------------------------------------------------------
// Esportazione e conservazione
// ---------------------------------------------------------------------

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
