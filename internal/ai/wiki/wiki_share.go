package wiki

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/wiki/internal/wikisql"
)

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
