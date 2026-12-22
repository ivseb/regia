package assignments

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/assignments/internal/assignmentssql"
	"regia/internal/platform/sqlval"
)

// Impact dice, prima di salvare, cosa cambia con l'incarico: quanti oggetti stanno nell'ambito, quanti di questi
// la persona potrà leggere o modificare e oggi no, e quante persone riguarda un incarico dato a un gruppo o a
// un'unità. I conteggi seguono la visibilità di chi assegna: non rivelano oggetti che non vede.
type Impact struct {
	Elements int `json:"elements"`
	NewRead  int `json:"new_read"`
	NewWrite int `json:"new_write"`
	People   int `json:"people"`
}

func impactOf(ctx context.Context, tx pgx.Tx, unitID string, in Input) (Impact, error) {
	q := assignmentssql.New(tx)
	member := sqlval.OptionalString(in.MemberID)
	scope, err := q.ImpactScope(ctx, assignmentssql.ImpactScopeParams{UnitID: unitID, OnlyThisUnit: in.OnlyThisUnit, RoleID: in.RoleID, MemberID: member})
	if err != nil {
		return Impact{}, err
	}
	out := Impact{Elements: int(scope.Elements), NewRead: int(scope.NewRead), NewWrite: int(scope.NewWrite)}
	people, err := q.ImpactPeople(ctx, assignmentssql.ImpactPeopleParams{MemberID: member, GroupID: sqlval.OptionalString(in.GroupID),
		HolderUnitID: sqlval.OptionalString(in.HolderUnitID), IncludeSub: in.HolderIncludeSub})
	out.People = int(people)
	return out, err
}
