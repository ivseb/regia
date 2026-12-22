package admin

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
)

// ObjectAccessMember è una persona della pagina «chi accede a questo oggetto».
type ObjectAccessMember struct {
	ID, Name, MemberType, Account string
	Active                        bool
}

// ObjectAccessMembers elenca una pagina di persone, tutte o quella indicata, filtrate per nome o email;
// Active dice se hanno un accesso valido oggi.
func ObjectAccessMembers(ctx context.Context, tx pgx.Tx, member, filter string, offset, limit int) ([]ObjectAccessMember, error) {
	rows, err := membersql.New(tx).ObjectAccessMembers(ctx, membersql.ObjectAccessMembersParams{
		Member: member, Filter: filter, RowOffset: int64(offset), RowLimit: int64(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]ObjectAccessMember, len(rows))
	for i, r := range rows {
		out[i] = ObjectAccessMember{ID: r.ID, Name: r.DisplayName, MemberType: r.MemberType, Account: r.Account, Active: r.Active}
	}
	return out, nil
}

// ActAsMember fa valere nella transazione le regole di visibilità del membro indicato.
func ActAsMember(ctx context.Context, tx pgx.Tx, memberID string) error {
	return membersql.New(tx).ActAsMember(ctx, memberID)
}

// ObjectAccessSources elenca le fonti (ruolo, gruppo) da cui il membro ha accesso all'oggetto: solo quelle
// pertinenti all'oggetto, al suo spazio e ai permessi di lettura e modifica.
func ObjectAccessSources(ctx context.Context, tx pgx.Tx, memberID, spaceID, elementID, readPermission string, restricted bool) ([]string, error) {
	return membersql.New(tx).ObjectAccessSources(ctx, membersql.ObjectAccessSourcesParams{
		MemberID: memberID, SpaceID: spaceID, ElementID: elementID, ReadPermission: readPermission, Restricted: restricted})
}
