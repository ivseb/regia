package assignments

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/assignments/internal/assignmentssql"
	"regia/internal/platform/sqlval"
)

// Impact dice, prima di salvare, cosa cambia con l'incarico: quanti oggetti stanno nell'ambito, quanti di questi
// rientrano per la prima volta nel perimetro di almeno un titolare e quante persone riguarda un gruppo o
// un'unità. I conteggi seguono la visibilità di chi assegna: non rivelano oggetti che non vede.
type Impact struct {
	Elements int `json:"elements"`
	NewRead  int `json:"new_read"`
	NewWrite int `json:"new_write"`
	People   int `json:"people"`
}

func impactOf(ctx context.Context, tx pgx.Tx, unitID string, in Input) (Impact, error) {
	row, err := assignmentssql.New(tx).Impact(ctx, assignmentssql.ImpactParams{UnitID: unitID, OnlyThisUnit: in.OnlyThisUnit, RoleID: in.RoleID,
		MemberID: sqlval.OptionalString(in.MemberID), GroupID: sqlval.OptionalString(in.GroupID),
		HolderUnitID: sqlval.OptionalString(in.HolderUnitID), IncludeSub: in.HolderIncludeSub})
	return Impact{Elements: int(row.Elements), NewRead: int(row.NewRead), NewWrite: int(row.NewWrite), People: int(row.People)}, err
}
