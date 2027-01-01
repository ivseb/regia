// Package handover è il passaggio di consegne prima della sospensione di una persona: elenca ciò che
// resterebbe senza responsabile (ruoli sugli elementi, controlli, passi di approvazione, organi, team, spazi,
// unità, team valutatori, deleghe della configurazione, sostituzioni) e il lavoro aperto assegnato a lei (attività e altri
// elementi, condizioni, vulnerabilità, test, richieste di audit), e passa a un'altra persona ciò che si può riassegnare.
package handover

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/handover/internal/handoversql"
	"regia/internal/platform/sqlval"
)

// Tipi di voce del passaggio di consegne.
const (
	KindRole       = "role"
	KindControl    = "control"
	KindApproval   = "approval"
	KindBody       = "body" // presidente, segretario o membro di un organo di governo (sedute e voti)
	KindTeam       = "team"
	KindSpace      = "space"
	KindUnit       = "unit"
	KindAssignment = "assignment" // incarico su un'unità (ruolo sul suo lavoro)
	KindConfig     = "config"
	KindDelegation = "delegation"
	// Il lavoro aperto assegnato alla persona.
	KindWork         = "work" // elementi di cui è l'assegnataria
	KindCondition    = "condition"
	KindFinding      = "finding"
	KindTest         = "test"
	KindAuditRequest = "audit_request"
)

// Kinds: le voci nell'ordine in cui si mostrano.
var Kinds = []string{KindRole, KindControl, KindApproval, KindBody, KindTeam, KindSpace, KindUnit, KindAssignment, KindConfig, KindDelegation,
	KindWork, KindCondition, KindFinding, KindTest, KindAuditRequest}

// Item è una cosa che resta alla persona.
type Item struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`    // elemento, passo, team, spazio, unità, delega...
	Key   string `json:"key"`   // chiave dell'elemento o dello spazio (per i link)
	Title string `json:"title"` // nome da mostrare
	// Ruolo sull'elemento (kind=role): chiave e nome, se è a titolare unico e quanti altri lo hanno.
	Role     string `json:"role,omitempty"`
	RoleName string `json:"role_name,omitempty"`
	Single   bool   `json:"single,omitempty"`
	Others   int    `json:"others,omitempty"`
	// Detail: tipo dell'elemento, passo dell'approvazione, area della delega, chi è sostituito; per gli organi
	// il ruolo (chair, secretary, member, member_nonvoting).
	Detail string `json:"detail,omitempty"`
}

// List è l'elenco completo delle consegne di una persona.
type List struct {
	Member string `json:"member"`
	Items  []Item `json:"items"`
}

// Load elenca ciò che resta alla persona: i ruoli sugli elementi aperti (non chiusi, non eliminati, non bozze)
// e, per ogni altro tipo, la query dedicata.
func Load(ctx context.Context, tx pgx.Tx, memberID string) (*List, error) {
	if !engine.IsUUID(memberID) {
		return nil, engine.ErrNotFound
	}
	q := handoversql.New(tx)
	name, err := q.MemberName(ctx, memberID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	h := &List{Member: name, Items: []Item{}}
	caps, err := engine.RoleCapsOf(ctx, tx)
	if err != nil {
		return nil, err
	}
	roles, err := q.RoleItems(ctx, memberID)
	if err != nil {
		return nil, err
	}
	for _, r := range roles {
		role := sqlval.Deref(r.Role)
		h.Items = append(h.Items, Item{Kind: KindRole, ID: r.ID, Key: r.Key, Title: r.Title, Detail: r.Detail, Role: role,
			RoleName: r.RoleName, Others: int(r.Others), Single: caps[role].Single})
	}
	for _, k := range Kinds[1:] {
		items, err := loadKind(ctx, q, k, memberID)
		if err != nil {
			return nil, err
		}
		h.Items = append(h.Items, items...)
	}
	return h, nil
}

// itemOf compone una voce dalle quattro colonne comuni a tutti i tipi.
func itemOf(kind, id, key, title, detail string) Item {
	return Item{Kind: kind, ID: id, Key: key, Title: title, Detail: detail}
}

// loadKind legge le voci di un tipo; ogni tipo ha la sua query, con le stesse quattro colonne (id, chiave, titolo, dettaglio).
func loadKind(ctx context.Context, q *handoversql.Queries, kind, memberID string) ([]Item, error) {
	var out []Item
	switch kind {
	case KindWork, KindCondition, KindFinding, KindTest, KindAuditRequest:
		return loadOpenWork(ctx, q, kind, memberID)
	case KindControl:
		rows, err := q.ControlItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, r.Key, r.Title, r.Detail))
		}
		return out, err
	case KindApproval:
		rows, err := q.ApprovalItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, r.Key, r.Title, r.Detail))
		}
		return out, err
	case KindBody:
		rows, err := q.BodyItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, r.Key, r.Title, r.Detail))
		}
		return out, err
	case KindTeam:
		rows, err := q.TeamItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, r.Key, r.Title, r.Detail))
		}
		return out, err
	case KindSpace:
		rows, err := q.SpaceItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, r.Key, r.Title, r.Detail))
		}
		return out, err
	case KindUnit:
		rows, err := q.UnitItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, r.Key, r.Title, r.Detail))
		}
		return out, err
	case KindAssignment:
		rows, err := q.AssignmentItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, r.Key, r.Title, r.Detail))
		}
		return out, err
	case KindConfig:
		rows, err := q.ConfigItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, sqlval.Deref(r.Key), r.Title, sqlval.Deref(r.Detail)))
		}
		return out, err
	case KindDelegation:
		rows, err := q.DelegationItems(ctx, memberID)
		for _, r := range rows {
			out = append(out, itemOf(kind, r.ID, r.Key, r.Title, r.Detail))
		}
		return out, err
	}
	return nil, nil
}
