package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/collab"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Commenti in linea: si seleziona una frase della pagina e si apre un thread. Il thread
// resta ancorato alla frase citata (anchor.go); a ogni salvataggio la posizione si ricalcola
// e, se la frase non c'è più, il thread diventa orfano ma resta visibile. Ogni thread ha
// risposte con menzioni e uno stato (aperto, risolto) che si può riaprire. Autori e
// menzionati ricevono la notifica.

const (
	permCommentWrite = "comment.write"
	// maxThreadsPerPage limita i thread di una pagina (i risolti contano).
	maxThreadsPerPage = 300
	maxThreadBody     = 5000
)

// ThreadComment è un commento di un thread.
type ThreadComment struct {
	ID        string           `json:"id"`
	AuthorID  *string          `json:"author_id"`
	Author    string           `json:"author"`
	Body      string           `json:"body"`
	Mentions  []collab.Mention `json:"mentions"`
	CreatedAt time.Time        `json:"created_at"`
	EditedAt  *time.Time       `json:"edited_at"`
	CanDelete bool             `json:"can_delete"`
}

// Thread è una discussione ancorata a una frase.
type Thread struct {
	ID         string          `json:"id"`
	Quote      string          `json:"quote"`
	Prefix     string          `json:"prefix"`
	Suffix     string          `json:"suffix"`
	Pos        *int            `json:"pos"`
	Nth        int             `json:"nth"`
	Orphan     bool            `json:"orphan"`
	Status     string          `json:"status"`  // open | resolved
	Version    int             `json:"version"` // versione della pagina in cui l'ancora è stata calcolata
	ResolvedBy string          `json:"resolved_by"`
	ResolvedAt *time.Time      `json:"resolved_at"`
	CreatedBy  string          `json:"created_by"`
	CreatedAt  time.Time       `json:"created_at"`
	Comments   []ThreadComment `json:"comments"`
}

// ThreadList sono i thread della pagina e ciò che l'attore può farci.
type ThreadList struct {
	Items       []Thread `json:"items"`
	CanComment  bool     `json:"can_comment"`
	CanResolve  bool     `json:"can_resolve"`
	PageVersion int      `json:"page_version"`
}

// Threads elenca i thread della pagina con i loro commenti: prima gli aperti.
func (s *Service) Threads(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ThreadList, error) {
	el, sp, k, err := s.loadPage(ctx, tx, actor, ref, false)
	if err != nil {
		return nil, err
	}
	return s.threadList(ctx, tx, actor, el.ID, sp, k)
}

func (s *Service) threadList(ctx context.Context, tx pgx.Tx, actor engine.Actor, pageID string, sp *Space, k *kbRow) (*ThreadList, error) {
	out := &ThreadList{Items: []Thread{}, PageVersion: k.version,
		CanComment: actor.Has(permCommentWrite), CanResolve: actor.Has(permCommentWrite) || sp.Rights.Write}
	q := knowledgesql.New(tx)
	rows, err := q.ListThreads(ctx, knowledgesql.ListThreadsParams{PageID: pageID, MaxRows: maxThreadsPerPage})
	if err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for _, r := range rows {
		idx[r.ID] = len(out.Items)
		out.Items = append(out.Items, Thread{ID: r.ID, Quote: r.Quote, Prefix: r.Prefix, Suffix: r.Suffix, Pos: optInt(r.Pos), Nth: int(r.Nth),
			Orphan: r.Orphan, Status: r.Status, Version: int(r.AnchoredVersion), ResolvedBy: r.ResolvedBy, ResolvedAt: r.ResolvedAt,
			CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, Comments: []ThreadComment{}})
	}
	if len(idx) == 0 {
		return out, nil
	}
	comments, err := q.ListThreadComments(ctx, pageID)
	if err != nil {
		return nil, err
	}
	for _, r := range comments {
		c := ThreadComment{ID: r.ID, AuthorID: r.AuthorID, Author: r.Author, Body: r.Body, CreatedAt: r.CreatedAt, EditedAt: r.EditedAt,
			Mentions: []collab.Mention{}}
		// Le menzioni sono un elenco salvato come JSON: una riga illeggibile le lascia vuote.
		_ = json.Unmarshal(r.Mentions, &c.Mentions)
		own := c.AuthorID != nil && *c.AuthorID == actor.MemberID
		c.CanDelete = own || actor.Has("*") || sp.Rights.Manage
		if i, ok := idx[r.ThreadID]; ok {
			out.Items[i].Comments = append(out.Items[i].Comments, c)
		}
	}
	// Un thread senza commenti (tutti eliminati) non si mostra.
	kept := out.Items[:0]
	for _, t := range out.Items {
		if len(t.Comments) > 0 {
			kept = append(kept, t)
		}
	}
	out.Items = kept
	return out, nil
}

// ThreadInput apre un thread su una frase.
type ThreadInput struct {
	Quote  string `json:"quote"`
	Prefix string `json:"prefix"`
	Suffix string `json:"suffix"`
	Nth    int    `json:"nth"`
	Body   string `json:"body"`
}

func cleanThreadBody(body string) (string, error) {
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if body == "" {
		return "", engine.Required("body", "il commento è vuoto")
	}
	if !utf8.ValidString(body) || utf8.RuneCountInString(body) > maxThreadBody {
		return "", engine.InvalidValue("body", "commento non valido o troppo lungo (massimo %d caratteri)", maxThreadBody)
	}
	return body, nil
}

// CreateThread apre un thread sulla frase citata. Il server verifica la frase nel testo
// corrente: se la trova, calcola posizione e contesto; se non può verificarla (selezione che
// attraversa elementi particolari) la ancora solo con il testo e lascia la ricerca al browser.
func (s *Service) CreateThread(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ThreadInput) (*ThreadList, error) {
	if !actor.Has(permCommentWrite) {
		return nil, engine.ErrForbidden
	}
	el, sp, k, err := s.loadPage(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	quote := normQuote(in.Quote)
	if quote == "" || utf8.RuneCountInString(quote) > maxQuoteRunes || !utf8.ValidString(quote) {
		return nil, engine.InvalidParams("validation.knowledge.quote_too_long", "quote", map[string]any{"max": maxQuoteRunes}, "seleziona una frase di al massimo %d caratteri", maxQuoteRunes)
	}
	body, err := cleanThreadBody(in.Body)
	if err != nil {
		return nil, err
	}
	q := knowledgesql.New(tx)
	n, err := q.CountThreads(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	if n >= maxThreadsPerPage {
		return nil, engine.InvalidParams("validation.knowledge.threads_limit", "quote", map[string]any{"max": maxThreadsPerPage}, "la pagina ha già %d discussioni: risolvile o eliminane qualcuna", maxThreadsPerPage)
	}
	raw, err := q.PageBody(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	text := AnchorText(readBody(raw).MD)
	prefix := lastRunes(normSpace(in.Prefix), contextRunes)
	suffix := clip.Runes(normSpace(in.Suffix), contextRunes)
	var pos *int
	nth := max(in.Nth, 0)
	if loc, ok := Locate(text, Anchor{Quote: quote, Prefix: prefix, Suffix: suffix, Pos: -1, Nth: nth}); ok {
		pos, nth, prefix, suffix = &loc.Pos, loc.Nth, loc.Prefix, loc.Suffix
	}
	mentions, err := collab.ResolveMentions(ctx, tx, body)
	if err != nil {
		return nil, err
	}
	nthParam, err := sqlval.Int32(nth)
	if err != nil {
		return nil, err
	}
	id := db.NewID()
	if err := q.InsertThread(ctx, knowledgesql.InsertThreadParams{ID: id, PageID: el.ID, Quote: quote, Prefix: prefix, Suffix: suffix, Pos: optInt32(pos),
		Nth: nthParam, AnchoredVersion: int32(k.version), CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	cid := db.NewID()
	if err := insertThreadComment(ctx, tx, cid, id, actor, body, mentions); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.thread.create", EntityType: TypePage, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, threadAudit{id, len(mentions)}); err != nil {
		return nil, err
	}
	payload := inlineNotice{"inline_comment", id, collab.Excerpt(body, 160), collab.Excerpt(quote, 100), true}
	ids := mentionIDs(mentions)
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindMention, ElementID: el.ID, ActorID: actor.MemberID, Members: ids}, payload); err != nil {
		return nil, err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindComment, ElementID: el.ID, ActorID: actor.MemberID,
		Followers: true, Exclude: ids}, payload); err != nil {
		return nil, err
	}
	return s.threadList(ctx, tx, actor, el.ID, sp, k)
}

// threadAudit è il dettaglio nel registro di apertura e risposta.
type threadAudit struct {
	ThreadID string `json:"thread_id"`
	Mentions int    `json:"mentions"`
}

// inlineNotice è il contenuto della notifica di un commento o di una risposta in linea.
type inlineNotice struct {
	Event    string `json:"event"`
	ThreadID string `json:"thread_id"`
	Excerpt  string `json:"excerpt"`
	Quote    string `json:"quote"`
	Inline   bool   `json:"inline"`
}

// inlineStateNotice è il contenuto della notifica di un thread risolto o riaperto.
type inlineStateNotice struct {
	Event    string `json:"event"`
	ThreadID string `json:"thread_id"`
	Quote    string `json:"quote"`
	Inline   bool   `json:"inline"`
}

func mentionIDs(ms []collab.Mention) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return out
}

func insertThreadComment(ctx context.Context, tx pgx.Tx, id, threadID string, actor engine.Actor, body string, mentions []collab.Mention) error {
	raw, _ := json.Marshal(mentions)
	return knowledgesql.New(tx).InsertThreadComment(ctx, knowledgesql.InsertThreadCommentParams{ID: id, ThreadID: threadID,
		AuthorID: sqlval.OptionalString(actor.MemberID), Body: body, Mentions: raw})
}

// threadOf carica e blocca il thread, verificando che la pagina sia leggibile.
type threadRow struct {
	id, pageID, quote, status, createdBy string
}

func (s *Service) threadOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, threadID string) (*threadRow, *engine.Element, *Space, *kbRow, error) {
	if !uuidRe.MatchString(threadID) {
		return nil, nil, nil, nil, engine.ErrNotFound
	}
	row, err := knowledgesql.New(tx).LockThread(ctx, threadID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil, nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, nil, nil, nil, err
	}
	t := threadRow{id: row.ID, pageID: row.PageID, quote: row.Quote, status: row.Status, createdBy: row.CreatedBy}
	el, sp, k, err := s.loadPage(ctx, tx, actor, t.pageID, false)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return &t, el, sp, k, nil
}

// ReplyThread aggiunge una risposta al thread: la ricevono gli altri autori del thread; i
// menzionati hanno la loro notifica.
func (s *Service) ReplyThread(ctx context.Context, tx pgx.Tx, actor engine.Actor, threadID, body string) (*ThreadList, error) {
	if !actor.Has(permCommentWrite) {
		return nil, engine.ErrForbidden
	}
	t, el, sp, k, err := s.threadOf(ctx, tx, actor, threadID)
	if err != nil {
		return nil, err
	}
	if body, err = cleanThreadBody(body); err != nil {
		return nil, err
	}
	mentions, err := collab.ResolveMentions(ctx, tx, body)
	if err != nil {
		return nil, err
	}
	q := knowledgesql.New(tx)
	authors, err := q.ThreadAuthors(ctx, t.id)
	if err != nil {
		return nil, err
	}
	if t.createdBy != "" {
		authors = append(authors, t.createdBy)
	}
	if err := insertThreadComment(ctx, tx, db.NewID(), t.id, actor, body, mentions); err != nil {
		return nil, err
	}
	// Una risposta a un thread risolto lo riapre: la discussione è di nuovo viva.
	if t.status == "resolved" {
		if err := q.ReopenThread(ctx, t.id); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.thread.reply", EntityType: TypePage, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, threadAudit{t.id, len(mentions)}); err != nil {
		return nil, err
	}
	payload := inlineNotice{"inline_reply", t.id, collab.Excerpt(body, 160), collab.Excerpt(t.quote, 100), true}
	ids := mentionIDs(mentions)
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindMention, ElementID: el.ID, ActorID: actor.MemberID, Members: ids}, payload); err != nil {
		return nil, err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindComment, ElementID: el.ID, ActorID: actor.MemberID,
		Members: authors, Exclude: ids}, payload); err != nil {
		return nil, err
	}
	return s.threadList(ctx, tx, actor, el.ID, sp, k)
}

// SetThreadStatus risolve o riapre il thread; chi l'ha aperto lo viene a sapere.
func (s *Service) SetThreadStatus(ctx context.Context, tx pgx.Tx, actor engine.Actor, threadID string, resolve bool) (*ThreadList, error) {
	t, el, sp, k, err := s.threadOf(ctx, tx, actor, threadID)
	if err != nil {
		return nil, err
	}
	if !actor.Has(permCommentWrite) && !sp.Rights.Write {
		return nil, engine.ErrForbidden
	}
	want := "open"
	if resolve {
		want = "resolved"
	}
	if t.status != want {
		q := knowledgesql.New(tx)
		if resolve {
			err = q.ResolveThread(ctx, knowledgesql.ResolveThreadParams{ID: t.id, ResolvedBy: sqlval.OptionalString(actor.MemberID)})
		} else {
			err = q.ReopenThread(ctx, t.id)
		}
		if err != nil {
			return nil, err
		}
		action, event := "page.thread.reopen", "inline_reopened"
		if resolve {
			action, event = "page.thread.resolve", "inline_resolved"
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: TypePage, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
			ThreadID string `json:"thread_id"`
		}{t.id}); err != nil {
			return nil, err
		}
		if t.createdBy != "" {
			if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindComment, ElementID: el.ID, ActorID: actor.MemberID,
				Members: []string{t.createdBy}}, inlineStateNotice{event, t.id, collab.Excerpt(t.quote, 100), true}); err != nil {
				return nil, err
			}
		}
	}
	return s.threadList(ctx, tx, actor, el.ID, sp, k)
}

// DeleteThreadComment elimina (logicamente) un commento: il proprio, o di chiunque per
// chi amministra lo spazio. Senza più commenti il thread sparisce.
func (s *Service) DeleteThreadComment(ctx context.Context, tx pgx.Tx, actor engine.Actor, threadID, commentID string) (*ThreadList, error) {
	t, el, sp, k, err := s.threadOf(ctx, tx, actor, threadID)
	if err != nil {
		return nil, err
	}
	if !uuidRe.MatchString(commentID) {
		return nil, engine.ErrNotFound
	}
	q := knowledgesql.New(tx)
	author, err := q.LockThreadComment(ctx, knowledgesql.LockThreadCommentParams{ID: commentID, ThreadID: t.id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !(author != "" && author == actor.MemberID) && !actor.Has("*") && !sp.Rights.Manage {
		return nil, engine.ErrForbidden
	}
	if err := q.DeleteThreadComment(ctx, commentID); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.thread.delete_comment", EntityType: TypePage, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		ThreadID  string `json:"thread_id"`
		CommentID string `json:"comment_id"`
	}{t.id, commentID}); err != nil {
		return nil, err
	}
	return s.threadList(ctx, tx, actor, el.ID, sp, k)
}

// reanchor ricalcola le ancore dei thread dopo un nuovo testo: ogni frase ritrovata segue la
// sua nuova posizione, quella che non c'è più rende il thread orfano (e lo riporta in vita se
// la frase torna, per esempio con un ripristino).
func reanchor(ctx context.Context, tx pgx.Tx, pageID, md string, version int) error {
	q := knowledgesql.New(tx)
	list, err := q.AnchoredThreads(ctx, pageID)
	if err != nil || len(list) == 0 {
		return err
	}
	text := AnchorText(md)
	for _, r := range list {
		pos, nth := int(*r.Pos), int(r.Nth)
		loc, ok := Locate(text, Anchor{Quote: r.Quote, Prefix: r.Prefix, Suffix: r.Suffix, Pos: pos, Nth: nth})
		if !ok {
			if !r.Orphan {
				if err := q.MarkThreadOrphan(ctx, r.ID); err != nil {
					return err
				}
			}
			continue
		}
		if r.Orphan || loc.Pos != pos || loc.Nth != nth || loc.Prefix != r.Prefix || loc.Suffix != r.Suffix {
			if err := q.ReanchorThread(ctx, knowledgesql.ReanchorThreadParams{ID: r.ID, Pos: int32(loc.Pos), Nth: int32(loc.Nth), Prefix: loc.Prefix,
				Suffix: loc.Suffix, AnchoredVersion: int32(version)}); err != nil {
				return err
			}
		}
	}
	return nil
}
