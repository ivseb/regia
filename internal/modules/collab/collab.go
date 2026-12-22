// Package collab gestisce la collaborazione sugli elementi: commenti in markdown leggero
// con menzioni, allegati su disco e osservatori. Le notifiche le genera
// il pacchetto notify, nella stessa transazione.
//
// Permessi: chi legge l'elemento ne legge commenti e allegati; per scrivere serve
// comment.write (per gli allegati anche element.write); ognuno modifica ed elimina i
// propri commenti e allegati, l'amministratore del tenant può eliminare anche quelli altrui.
package collab

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/collab/internal/collabsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

const (
	permCommentWrite = "comment.write"
	permElementWrite = "element.write"
	maxCommentRunes  = 20000
)

// Service gestisce commenti, menzioni e allegati degli elementi. Gli allegati
// richiedono Files; senza, le operazioni sui file non sono disponibili.
type Service struct {
	eng       *engine.Service
	Files     *FileStore // nil = allegati non disponibili
	MaxUpload int64      // byte
}

// New costruisce il servizio; files può essere nil e maxUpload è in byte.
func New(eng *engine.Service, files *FileStore, maxUpload int64) *Service {
	return &Service{eng: eng, Files: files, MaxUpload: maxUpload}
}

// Mention è una persona citata con @nome.
type Mention struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Comment è un commento da mostrare.
type Comment struct {
	ID          string       `json:"id"`
	ElementID   string       `json:"element_id"`
	AuthorID    *string      `json:"author_id"`
	AuthorName  string       `json:"author_name"`
	Body        string       `json:"body"` // markdown leggero, reso in sicurezza dal client
	Mentions    []Mention    `json:"mentions"`
	CreatedAt   time.Time    `json:"created_at"`
	EditedAt    *time.Time   `json:"edited_at"`
	CanEdit     bool         `json:"can_edit"`
	CanDelete   bool         `json:"can_delete"`
	Attachments []Attachment `json:"attachments"`
	// unitID: unità responsabile dell'elemento commentato, per il permesso di commento dato sull'unità.
	unitID *string
}

// canComment: il permesso di commento sull'organizzazione o sull'unità dell'elemento, come per la modifica.
func canComment(actor engine.Actor, unitID *string) bool {
	return actor.HasOn(permCommentWrite, sqlval.Deref(unitID))
}

type commentBody struct {
	Format   string    `json:"format"`
	Mentions []Mention `json:"mentions"`
}

// Comments elenca i commenti dell'elemento, dal più vecchio, con i loro allegati.
func (s *Service) Comments(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]Comment, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	rows, err := collabsql.New(tx).CommentsOfElement(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out := []Comment{}
	idx := map[string]int{}
	for _, r := range rows {
		c := Comment{ID: r.ID, ElementID: r.ElementID, AuthorID: r.AuthorID, AuthorName: r.AuthorName, Body: r.BodyText, CreatedAt: r.CreatedAt, EditedAt: r.EditedAt}
		c.Mentions = mentionsOf(r.Body)
		own := c.AuthorID != nil && *c.AuthorID == actor.MemberID
		c.CanEdit = (own || engine.ActsAsAdmin(actor)) && canComment(actor, el.UnitID)
		c.CanDelete = own || actor.Has("*")
		c.Attachments = []Attachment{}
		idx[c.ID] = len(out)
		out = append(out, c)
	}
	atts, err := s.listAttachments(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	for _, a := range atts {
		if a.CommentID != nil {
			if i, ok := idx[*a.CommentID]; ok {
				out[i].Attachments = append(out[i].Attachments, a)
			}
		}
	}
	return out, nil
}

// mentionsOf legge le menzioni dal contenuto del commento; un contenuto illeggibile vale nessuna menzione.
func mentionsOf(raw []byte) []Mention {
	var b commentBody
	_ = json.Unmarshal(raw, &b)
	if b.Mentions == nil {
		return []Mention{}
	}
	return b.Mentions
}

// commentJSON è il contenuto salvato di un commento.
func commentJSON(mentions []Mention) ([]byte, error) {
	return json.Marshal(commentBody{Format: "markdown", Mentions: mentions})
}

func cleanBody(body string) (string, error) {
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if body == "" {
		return "", engine.Required("body", "il commento è vuoto")
	}
	if utf8.RuneCountInString(body) > maxCommentRunes {
		return "", engine.TooLong("body", maxCommentRunes, "commento troppo lungo (massimo %d caratteri)", maxCommentRunes)
	}
	if !utf8.ValidString(body) {
		return "", engine.InvalidValue("body", "testo non valido")
	}
	return body, nil
}

// AddComment aggiunge un commento: storia, audit, notifiche ai menzionati e agli osservatori.
func (s *Service) AddComment(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, body string) (*Comment, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if !canComment(actor, el.UnitID) {
		return nil, engine.ErrForbidden
	}
	if body, err = cleanBody(body); err != nil {
		return nil, err
	}
	mentions, err := ResolveMentions(ctx, tx, body)
	if err != nil {
		return nil, err
	}
	id := db.NewID()
	content, err := commentJSON(mentions)
	if err != nil {
		return nil, err
	}
	if err := collabsql.New(tx).InsertComment(ctx, collabsql.InsertCommentParams{ID: id, ElementID: el.ID, AuthorID: actor.MemberID, Body: content, BodyText: body}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "comment", "added", commentActivity{CommentID: id}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "comment.create", EntityType: "comment", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		commentAudit{ElementID: el.ID, Mentions: len(mentions)}); err != nil {
		return nil, err
	}
	ids := mentionIDs(mentions)
	payload := commentNotice{CommentID: id, Excerpt: Excerpt(body, 160)}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindMention, ElementID: el.ID, ActorID: actor.MemberID,
		Members: ids}, payload); err != nil {
		return nil, err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindComment, ElementID: el.ID, ActorID: actor.MemberID,
		Followers: true, Exclude: ids}, payload); err != nil {
		return nil, err
	}
	return s.comment(ctx, tx, actor, id)
}

// EditComment modifica il proprio commento (o, d'ufficio, quello di un altro chi amministra); i nuovi
// menzionati ricevono la notifica.
func (s *Service) EditComment(ctx context.Context, tx pgx.Tx, actor engine.Actor, commentID, body string) (*Comment, error) {
	c, err := s.lockComment(ctx, tx, actor, commentID)
	if err != nil {
		return nil, err
	}
	if !canComment(actor, c.unitID) {
		return nil, engine.ErrForbidden
	}
	own := c.AuthorID != nil && *c.AuthorID == actor.MemberID
	if !own && !engine.ActsAsAdmin(actor) {
		return nil, engine.ErrForbidden
	}
	if body, err = cleanBody(body); err != nil {
		return nil, err
	}
	if body == c.Body {
		return s.comment(ctx, tx, actor, c.ID)
	}
	// Chi amministra l'organizzazione corregge d'ufficio il commento di un altro, con la motivazione;
	// l'autore lo sa (engine/by_admin.go).
	if !own {
		var author []string
		who := "l'autore del commento"
		if c.AuthorID != nil {
			author = []string{*c.AuthorID}
			who = "l'autore del commento, " + c.AuthorName
		}
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "comment.edit", ElementID: c.ElementID, InPlaceOf: who,
			// Extra è contenuto libero della traccia d'ufficio del nucleo.
			Members: author, NeedReason: true, Extra: map[string]any{"comment_id": c.ID}}); err != nil {
			return nil, err
		}
	}
	mentions, err := ResolveMentions(ctx, tx, body)
	if err != nil {
		return nil, err
	}
	content, err := commentJSON(mentions)
	if err != nil {
		return nil, err
	}
	if err := collabsql.New(tx).UpdateComment(ctx, collabsql.UpdateCommentParams{ID: c.ID, Body: content, BodyText: body}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, c.ElementID, actor.MemberID, "comment", "edited", commentActivity{CommentID: c.ID}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "comment.update", EntityType: "comment", EntityID: c.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		commentAudit{ElementID: c.ElementID, Mentions: len(mentions)}); err != nil {
		return nil, err
	}
	old := map[string]bool{}
	for _, m := range c.Mentions {
		old[m.ID] = true
	}
	var added []string
	for _, m := range mentions {
		if !old[m.ID] {
			added = append(added, m.ID)
		}
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindMention, ElementID: c.ElementID, ActorID: actor.MemberID,
		Members: added}, commentNotice{CommentID: c.ID, Excerpt: Excerpt(body, 160)}); err != nil {
		return nil, err
	}
	return s.comment(ctx, tx, actor, c.ID)
}

// DeleteComment elimina (logicamente) il commento e i suoi allegati.
func (s *Service) DeleteComment(ctx context.Context, tx pgx.Tx, actor engine.Actor, commentID string) error {
	c, err := s.lockComment(ctx, tx, actor, commentID)
	if err != nil {
		return err
	}
	if !c.CanDelete {
		return engine.ErrForbidden
	}
	q := collabsql.New(tx)
	if err := q.DeleteComment(ctx, c.ID); err != nil {
		return err
	}
	if err := q.RemoveCommentAttachments(ctx, c.ID); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, c.ElementID, actor.MemberID, "comment", "deleted", commentActivity{CommentID: c.ID}, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "comment.delete", EntityType: "comment", EntityID: c.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		commentDeleteAudit{ElementID: c.ElementID})
}

// lockComment carica e blocca il commento, verificando che l'elemento sia leggibile.
func (s *Service) lockComment(ctx context.Context, tx pgx.Tx, actor engine.Actor, commentID string) (*Comment, error) {
	if !isUUID(commentID) {
		return nil, engine.ErrNotFound
	}
	elementID, err := collabsql.New(tx).LockComment(ctx, commentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, err := s.eng.Get(ctx, tx, actor, elementID); err != nil {
		return nil, err
	}
	return s.comment(ctx, tx, actor, commentID)
}

func (s *Service) comment(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Comment, error) {
	r, err := collabsql.New(tx).CommentByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c := Comment{ID: r.ID, ElementID: r.ElementID, AuthorID: r.AuthorID, AuthorName: r.AuthorName, Body: r.BodyText, CreatedAt: r.CreatedAt,
		EditedAt: r.EditedAt, unitID: r.UnitID, Mentions: mentionsOf(r.Body)}
	own := c.AuthorID != nil && *c.AuthorID == actor.MemberID
	c.CanEdit = (own || engine.ActsAsAdmin(actor)) && canComment(actor, c.unitID)
	c.CanDelete = own || actor.Has("*")
	c.Attachments = []Attachment{}
	atts, err := s.attachmentsOfComment(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	c.Attachments = atts
	return &c, nil
}

// mentionRe trova "@" seguito da un massimo di quattro parole (i nomi hanno spazi:
// "@Sara Villa"). Il carattere prima di @ non deve essere una lettera (email, handle).
var mentionRe = regexp.MustCompile(`(?:^|[^\p{L}\p{N}_@.])@(\p{L}[\p{L}\p{M}\p{N}'’\-]*(?:[ \t]+\p{L}[\p{L}\p{M}\p{N}'’\-]*){0,3})`)

// ResolveMentions riconosce le menzioni: per ogni @ vince il nome di membro attivo più
// lungo che corrisponde alle parole seguenti (senza distinguere maiuscole).
func ResolveMentions(ctx context.Context, tx pgx.Tx, body string) ([]Mention, error) {
	matches := mentionRe.FindAllStringSubmatch(body, 50)
	if len(matches) == 0 {
		return []Mention{}, nil
	}
	var occ [][]string
	seen := map[string]bool{}
	var cands []string
	for _, m := range matches {
		words := strings.Fields(m[1])
		var prefixes []string
		for i := len(words); i >= 1; i-- {
			p := strings.ToLower(strings.Join(words[:i], " "))
			prefixes = append(prefixes, p)
			if !seen[p] {
				seen[p] = true
				cands = append(cands, p)
			}
		}
		occ = append(occ, prefixes)
	}
	rows, err := collabsql.New(tx).MembersNamed(ctx, cands)
	if err != nil {
		return nil, err
	}
	byName := map[string]Mention{}
	for _, r := range rows {
		if _, dup := byName[r.LowerName]; !dup { // omonimi: vince il primo, in ordine stabile
			byName[r.LowerName] = Mention{ID: r.ID, Name: r.DisplayName}
		}
	}
	out := []Mention{}
	got := map[string]bool{}
	for _, prefixes := range occ {
		for _, p := range prefixes { // dal più lungo
			if mm, ok := byName[p]; ok {
				if !got[mm.ID] {
					got[mm.ID] = true
					out = append(out, mm)
				}
				break
			}
		}
	}
	return out, nil
}

func mentionIDs(ms []Mention) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return out
}

var mdMarks = strings.NewReplacer("**", "", "__", "", "`", "", "*", "", "#", "", ">", "")
var linkRe = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

// Excerpt è un estratto in testo semplice per notifiche ed email.
func Excerpt(body string, n int) string {
	t := linkRe.ReplaceAllString(body, "$1")
	t = mdMarks.Replace(t)
	t = strings.Join(strings.Fields(t), " ")
	if r := []rune(t); len(r) > n {
		return strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return t
}

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func isUUID(s string) bool { return uuidRe.MatchString(s) }
