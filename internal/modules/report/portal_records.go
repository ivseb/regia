package report

import (
	"encoding/json"

	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/platform/sqlval"
)

// Conversioni dalle righe delle query alle strutture che il portale restituisce.

func myRequestOf(r portalsql.MyRequestsRow) MyRequest {
	return MyRequest{ID: r.ID, Key: r.Key, Title: r.Title, TypeName: r.TypeName, Phase: r.Phase, Category: r.Category,
		Comments: int(r.Comments), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Returned: r.Returned, Asked: r.Asked, Role: sqlval.Deref(r.Role)}
}

// draftOf legge i dati della bozza (jsonb); le altre query di lettura della bozza hanno le stesse colonne e si convertono in questo tipo.
func draftOf(r portalsql.PortalDraftsRow) (Draft, error) {
	d := Draft{ID: r.ID, Entry: r.EntryKey, Type: r.TypeKey, Title: r.Title, Data: map[string]any{}, Step: r.Step, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	if len(r.Data) > 0 {
		if err := json.Unmarshal(r.Data, &d.Data); err != nil {
			return d, err
		}
	}
	return d, nil
}
