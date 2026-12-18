package audit

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Entry è un evento del registro com'è restituito dalle funzioni di ricerca.
type Entry struct {
	Seq            int64          `json:"seq"`
	At             time.Time      `json:"at"`
	ActorAccountID *string        `json:"actor_account_id"`
	ActorMemberID  *string        `json:"actor_member_id"`
	Action         string         `json:"action"`
	EntityType     string         `json:"entity_type"`
	EntityID       *string        `json:"entity_id"`
	Payload        map[string]any `json:"payload"`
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
	var rows pgx.Rows
	var err error
	if f.Prefixes != nil {
		// Filtro per area (audit_search_area): gli stessi filtri più i prefissi delle azioni dell'area.
		rows, err = tx.Query(ctx, "select * from audit_search_area($1, $2, $3, $4, $5, $6, $7, $8, $9, null, null)",
			before, limit, f.Action, f.EntityType, f.Entity, f.Actor, f.From, f.To, f.Prefixes)
	} else {
		rows, err = tx.Query(ctx, "select * from audit_search($1, $2, $3, $4, $5, $6, $7, $8)",
			before, limit, f.Action, f.EntityType, f.Entity, f.Actor, f.From, f.To)
	}
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Entry])
}

// EventBySeq legge un evento dell'organizzazione attiva (audit_search_area filtra per tenant): un
// evento di un'altra organizzazione non si trova e si restituisce nil.
func EventBySeq(ctx context.Context, tx pgx.Tx, seq int64) (*Entry, error) {
	rows, err := tx.Query(ctx, "select * from audit_search_area($1, 1, null, null, null, null, null, null, null, null, null)", seq+1)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Entry])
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
	rows, err := tx.Query(ctx, "select * from audit_search_area(null, 500, $1, null, $2::uuid, null, null, null, null, null, null)", action, entityID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Entry])
}

// AreaEntries legge gli ultimi eventi dell'area (per prefissi di azione), ristretti agli id e alla chiave
// dell'oggetto quando sono indicati (nil non filtra).
func AreaEntries(ctx context.Context, tx pgx.Tx, limit int, prefixes []string, ids, key any) ([]Entry, error) {
	rows, err := tx.Query(ctx, "select * from audit_search_area(null, $1, null, null, null, null, null, null, $2, $3::uuid[], $4)",
		limit, prefixes, ids, key)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Entry])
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
	var c ChainStatus
	err := tx.QueryRow(ctx, "select entries, broken_seq, last_seq, last_hash from audit_chain_status()").
		Scan(&c.Entries, &c.BrokenSeq, &c.LastSeq, &c.LastHash)
	return c, err
}

// MemberNames dà il nome visibile dei membri indicati (id → nome).
func MemberNames(ctx context.Context, tx pgx.Tx, ids []string) (map[string]string, error) {
	out := map[string]string{}
	rows, err := tx.Query(ctx, "select id::text, display_name from members where id = any($1::uuid[])", ids)
	if err != nil {
		return nil, err
	}
	var id, name string
	_, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		out[id] = name
		return nil
	})
	return out, err
}

// ElementLabels dà chiave e titolo degli elementi indicati (id → chiave, titolo).
func ElementLabels(ctx context.Context, tx pgx.Tx, ids []string) (map[string][2]string, error) {
	out := map[string][2]string{}
	rows, err := tx.Query(ctx, "select id::text, coalesce(ref, ''), title from elements where id::text = any($1)", ids)
	if err != nil {
		return nil, err
	}
	var id, key, title string
	_, err = pgx.ForEachRow(rows, []any{&id, &key, &title}, func() error {
		out[id] = [2]string{key, title}
		return nil
	})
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
	out := map[string]EntityLabel{}
	const elementOf = `join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id`
	rows, err := tx.Query(ctx, `
		select e.id::text, e.ref, e.title from elements e
		  join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		  where e.id = any($1::uuid[]) and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		union all select st.id::text, e.ref, e.title from approval_steps st
		  join approval_requests x on x.tenant_id = st.tenant_id and x.id = st.request_id `+elementOf+`
		  where st.id = any($1::uuid[])
		union all select x.id::text, e.ref, e.title from approval_requests x `+elementOf+` where x.id = any($1::uuid[])
		union all select x.id::text, '', x.title from approval_requests x where x.id = any($1::uuid[]) and x.element_id is null and x.title <> ''
		union all select st.id::text, '', x.title from approval_steps st join approval_requests x on x.tenant_id = st.tenant_id and x.id = st.request_id
		  where st.id = any($1::uuid[]) and x.element_id is null and x.title <> ''
		union all select id::text, '', display_name from members where id = any($1::uuid[])
		union all select id::text, '', name from groups where id = any($1::uuid[])
		union all select id::text, coalesce(key, ''), name from roles where id = any($1::uuid[])
		union all select id::text, '', name from teams where id = any($1::uuid[])
		union all select id::text, key, name from process_definitions where id = any($1::uuid[])
		union all select id::text, key, name from spaces where id = any($1::uuid[])
		union all select id::text, coalesce(code, ''), name from org_units where id = any($1::uuid[])
		union all select id::text, '', title from config_proposals where id = any($1::uuid[])
		union all select id::text, key, name from kb_templates where id = any($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	var id, key, name string
	if _, err := pgx.ForEachRow(rows, []any{&id, &key, &name}, func() error {
		if _, ok := out[id]; !ok {
			out[id] = EntityLabel{Key: key, Name: name}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}
