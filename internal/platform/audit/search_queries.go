package audit

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/platform/audit/internal/auditsql"
	"regia/internal/platform/sqlval"
)

// Entry è un evento del registro com'è restituito dalle funzioni di ricerca.
type Entry struct {
	Seq            int64     `json:"seq"`
	At             time.Time `json:"at"`
	ActorAccountID *string   `json:"actor_account_id"`
	ActorMemberID  *string   `json:"actor_member_id"`
	Action         string    `json:"action"`
	EntityType     string    `json:"entity_type"`
	EntityID       *string   `json:"entity_id"`
	// Payload è libero: ogni azione registra i suoi campi.
	Payload map[string]any `json:"payload"`
}

// SearchFilter raccoglie i filtri del registro: azione (anche per prefisso), tipo ed id dell'entità,
// chi ha agito, intervallo di date; i valori nil non filtrano.
type SearchFilter struct {
	Action, EntityType, Entity, Actor any
	From, To                          any
	// Prefixes: i prefissi di azione dell'area chiesta, nil senza area.
	Prefixes []string
}

// Search legge una pagina del registro del tenant corrente, dal più recente, prima dell'evento before.
func Search(ctx context.Context, tx pgx.Tx, before *int64, limit int, f SearchFilter) ([]Entry, error) {
	pageLimit, err := sqlval.Int32(limit)
	if err != nil {
		return nil, err
	}
	q := auditsql.New(tx)
	action, entityType, entity, actor, err := filterStrings(f)
	if err != nil {
		return nil, err
	}
	from, to, err := filterTimes(f)
	if err != nil {
		return nil, err
	}
	if f.Prefixes != nil {
		// Filtro per area (audit_search_area): gli stessi filtri più i prefissi delle azioni dell'area.
		rows, err := q.SearchAreaEvents(ctx, auditsql.SearchAreaEventsParams{Before: before, PageLimit: pageLimit, Action: action,
			EntityType: entityType, Entity: entity, Actor: actor, FromAt: from, ToAt: to, Prefixes: f.Prefixes})
		if err != nil {
			return nil, err
		}
		return areaEntries(rows)
	}
	rows, err := q.SearchEvents(ctx, auditsql.SearchEventsParams{Before: before, PageLimit: pageLimit, Action: action,
		EntityType: entityType, Entity: entity, Actor: actor, FromAt: from, ToAt: to})
	if err != nil {
		return nil, err
	}
	return entries(rows)
}

// EventBySeq legge un evento dell'organizzazione attiva (audit_search_area filtra per tenant): un
// evento di un'altra organizzazione non si trova e si restituisce nil.
func EventBySeq(ctx context.Context, tx pgx.Tx, seq int64) (*Entry, error) {
	before := seq + 1
	rows, err := auditsql.New(tx).SearchAreaEvents(ctx, auditsql.SearchAreaEventsParams{Before: &before, PageLimit: 1})
	if err != nil {
		return nil, err
	}
	list, err := areaEntries(rows)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 || list[0].Seq != seq {
		return nil, nil
	}
	return &list[0], nil
}

// EventsOfEntity legge fino a 500 eventi con la stessa azione e la stessa entità, dal più recente.
func EventsOfEntity(ctx context.Context, tx pgx.Tx, action string, entityID *string) ([]Entry, error) {
	rows, err := auditsql.New(tx).SearchAreaEvents(ctx, auditsql.SearchAreaEventsParams{PageLimit: 500, Action: &action, Entity: entityID})
	if err != nil {
		return nil, err
	}
	return areaEntries(rows)
}

// AreaEntries legge gli ultimi eventi dell'area (per prefissi di azione), ristretti agli id e alla chiave
// dell'oggetto quando sono indicati (nil non filtra).
func AreaEntries(ctx context.Context, tx pgx.Tx, limit int, prefixes []string, ids, key any) ([]Entry, error) {
	pageLimit, err := sqlval.Int32(limit)
	if err != nil {
		return nil, err
	}
	entities, err := anyStrings(ids)
	if err != nil {
		return nil, err
	}
	objectKey, err := anyString(key)
	if err != nil {
		return nil, err
	}
	rows, err := auditsql.New(tx).SearchAreaEvents(ctx, auditsql.SearchAreaEventsParams{PageLimit: pageLimit,
		Prefixes: prefixes, Entities: entities, ObjectKey: objectKey})
	if err != nil {
		return nil, err
	}
	return areaEntries(rows)
}

// ChainStatus è l'esito del ricalcolo della catena di hash del tenant.
type ChainStatus struct {
	Entries   int64
	BrokenSeq *int64
	LastSeq   *int64
	LastHash  *string
}

// VerifyChain ricalcola la catena di hash del tenant corrente.
func VerifyChain(ctx context.Context, tx pgx.Tx) (ChainStatus, error) {
	r, err := auditsql.New(tx).ChainStatus(ctx)
	if err != nil {
		return ChainStatus{}, err
	}
	return ChainStatus{Entries: derefInt64(r.Entries), BrokenSeq: r.BrokenSeq, LastSeq: r.LastSeq, LastHash: r.LastHash}, nil
}

// MemberNames dà il nome visibile dei membri indicati (id → nome).
func MemberNames(ctx context.Context, tx pgx.Tx, ids []string) (map[string]string, error) {
	out := map[string]string{}
	rows, err := auditsql.New(tx).MemberNames(ctx, ids)
	for _, r := range rows {
		out[r.ID] = r.DisplayName
	}
	return out, err
}

// ElementLabels dà chiave e titolo degli elementi indicati (id → chiave, titolo).
func ElementLabels(ctx context.Context, tx pgx.Tx, ids []string) (map[string][2]string, error) {
	out := map[string][2]string{}
	rows, err := auditsql.New(tx).ElementLabels(ctx, ids)
	for _, r := range rows {
		out[r.ID] = [2]string{r.Ref, r.Title}
	}
	return out, err
}

// EntityLabel è la chiave leggibile e il nome di un oggetto citato nel registro.
type EntityLabel struct {
	Key  string `json:"key,omitempty"`
	Name string `json:"name"`
}

// EntityLabels dà chiave e nome degli oggetti citati dagli id, di qualunque tipo (elementi, approvazioni,
// persone, gruppi, ruoli, team, processi, spazi, unità, proposte, modelli di documento). Gli elementi
// riservati che chi guarda non può vedere restano fuori; per un id presente in più tipi vale il primo.
func EntityLabels(ctx context.Context, tx pgx.Tx, ids []string) (map[string]EntityLabel, error) {
	rows, err := auditsql.New(tx).EntityLabels(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := map[string]EntityLabel{}
	for _, r := range rows {
		if _, ok := out[r.ID]; !ok {
			out[r.ID] = EntityLabel{Key: r.Ref, Name: r.Name}
		}
	}
	return out, nil
}
