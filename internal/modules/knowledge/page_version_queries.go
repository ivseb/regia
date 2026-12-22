package knowledge

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/knowledge/internal/knowledgesql"
)

// PageVersion è lo stato di versione di una pagina: quella corrente, quella approvata (se c'è) e se è controllata.
type PageVersion struct {
	Current    int  `json:"current"`
	Approved   *int `json:"approved"`
	Controlled bool `json:"controlled"`
}

// PageVersions legge lo stato di versione delle pagine indicate, per identificativo dell'elemento.
func PageVersions(ctx context.Context, tx pgx.Tx, elementIDs []string) (map[string]PageVersion, error) {
	rows, err := knowledgesql.New(tx).PageVersions(ctx, elementIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]PageVersion, len(rows))
	for _, r := range rows {
		v := PageVersion{Current: int(r.Version), Controlled: r.Controlled}
		if r.ApprovedVersion != nil {
			approved := int(*r.ApprovedVersion)
			v.Approved = &approved
		}
		out[r.ElementID] = v
	}
	return out, nil
}

// ProjectRoleHolder è chi ha un ruolo su un elemento: il nome del ruolo e della persona, del gruppo o dell'unità.
type ProjectRoleHolder struct{ Role, Who string }

// RoleHoldersOf elenca chi ha un ruolo sull'elemento, per ruolo e poi per nome.
func RoleHoldersOf(ctx context.Context, tx pgx.Tx, elementID string) ([]ProjectRoleHolder, error) {
	rows, err := knowledgesql.New(tx).RoleHoldersOf(ctx, elementID)
	if err != nil {
		return nil, err
	}
	var out []ProjectRoleHolder
	for _, r := range rows {
		out = append(out, ProjectRoleHolder{Role: r.Role, Who: r.Who})
	}
	return out, nil
}
