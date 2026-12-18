package engine

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Configurazione dei blocchi per fase di un tipo (fields_blocks.go): la pagina dei campi e la scheda
// del processo mostrano, per ogni campo personalizzato e ogni dato del modulo, il «modificabile fino a».
// Lo cambia chi gestisce i campi o il processo del tipo (CanConfigure sul processo: amministratori,
// process.admin, responsabili delegati). La proposta dei blocchi consigliati arriva qui alle
// organizzazioni che esistevano prima dei blocchi: la accetta o la scarta chi può configurarli.

// TypeLockItem è il «modificabile fino a» di un campo o di un dato del tipo.
type TypeLockItem struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Kind: field (campo personalizzato) o data (dato del modulo).
	Kind  string `json:"kind"`
	Until string `json:"until"`
	// Default: il blocco consigliato dal processo di partenza (solo per i dati del modulo).
	Default   string `json:"default,omitempty"`
	Requester bool   `json:"requester,omitempty"`
	// Problem: la fase non è più nel percorso principale: il blocco non si applica.
	Problem string `json:"problem,omitempty"`
}

// TypeLocks è la configurazione dei blocchi di un tipo.
type TypeLocks struct {
	Type NamedKey `json:"type"`
	// Phases: le fasi del percorso principale, nell'ordine (quelle che si possono scegliere).
	Phases  []string       `json:"phases"`
	Mode    string         `json:"mode"`
	CanEdit bool           `json:"can_edit"`
	Items   []TypeLockItem `json:"items"`
	// Proposal: i blocchi consigliati non ancora in vigore, da accettare o scartare (vuoto = nessuna proposta).
	Proposal []TypeLockItem `json:"proposal"`
}

// canConfigureLocks: chi gestisce i campi, o chi configura un processo del tipo.
func canConfigureLocks(ctx context.Context, tx pgx.Tx, a Actor, typeID string) (bool, error) {
	if requireFieldsAdmin(a) == nil {
		return true, nil
	}
	if ok, err := CanConfigure(ctx, tx, a, AreaProcesses, "", ""); err != nil || ok {
		return ok, err
	}
	rows, err := tx.Query(ctx, `select key from process_definitions where type_id = $1`, typeID)
	if err != nil {
		return false, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, err
	}
	for _, k := range keys {
		if ok, err := canProcessKey(ctx, tx, a, k); err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// TypeLocksOf restituisce la configurazione dei blocchi del tipo a chi può vederla: chi la può cambiare
// e chi ha una delega nell'area dei processi.
func (s *Service) TypeLocksOf(ctx context.Context, tx pgx.Tx, actor Actor, typeKey string) (*TypeLocks, error) {
	t, err := LoadType(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	can, err := canConfigureLocks(ctx, tx, actor, t.ID)
	if err != nil {
		return nil, err
	}
	if !can {
		if err := RequireAnyConfigureArea(ctx, tx, actor, AreaProcesses); err != nil {
			return nil, err
		}
	}
	out := &TypeLocks{Type: NamedKey{Key: t.Key, Name: t.Name}, Phases: []string{}, Items: []TypeLockItem{}, Proposal: []TypeLockItem{}, CanEdit: can}
	for _, st := range t.States {
		if !st.OffPath {
			out.Phases = append(out.Phases, st.Name)
		}
	}
	problem := func(until string) string {
		if until != "" && len(t.States) > 0 && mainPathIndex(t.States, until) < 0 {
			return "la fase «" + until + "» non è nel percorso principale del processo corrente: il blocco non si applica"
		}
		return ""
	}
	defs, err := loadTypeFields(ctx, tx, t.ID)
	if err != nil {
		return nil, err
	}
	for _, d := range defs {
		if d.Archived {
			continue
		}
		out.Items = append(out.Items, TypeLockItem{Key: d.Key, Name: d.Name, Kind: "field", Until: d.EditableUntil, Problem: problem(d.EditableUntil)})
	}
	if out.Mode, err = lockMode(ctx, tx, t.ID); err != nil {
		return nil, err
	}
	locks, err := dataLocks(ctx, tx, t.ID, t.Key)
	if err != nil {
		return nil, err
	}
	for _, d := range LockableOf(t.Key) {
		until := locks[d.Key]
		def := d.DefaultUntil(t.States)
		out.Items = append(out.Items, TypeLockItem{Key: d.Key, Name: d.Name, Kind: "data", Until: until, Default: def,
			Requester: d.Requester, Problem: problem(until)})
		if out.Mode == LockModeProposed && def != "" && mainPathIndex(t.States, def) >= 0 {
			out.Proposal = append(out.Proposal, TypeLockItem{Key: d.Key, Name: d.Name, Kind: "data", Until: def, Default: def, Requester: d.Requester})
		}
	}
	if !can {
		out.Proposal = []TypeLockItem{} // la proposta la vede chi la può accettare
	}
	return out, nil
}

// SetTypeLock cambia il «modificabile fino a» di un campo personalizzato o di un dato del modulo
// ("" = sempre modificabile).
func (s *Service) SetTypeLock(ctx context.Context, tx pgx.Tx, actor Actor, typeKey, key, until string) (*TypeLocks, error) {
	t, err := LoadType(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	if ok, err := canConfigureLocks(ctx, tx, actor, t.ID); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrForbidden
	}
	if until, err = validLockPhase(t, "until", until); err != nil {
		return nil, err
	}
	key = strings.TrimSpace(key)
	kind := "data"
	var before string
	var fieldID string
	err = tx.QueryRow(ctx, `select f.id::text, tf.editable_until from type_fields tf join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
		where tf.type_id = $1 and tf.space_id is null and f.key = $2`, t.ID, key).Scan(&fieldID, &before)
	switch {
	case err == nil:
		kind = "field"
		if _, err := tx.Exec(ctx, `update type_fields set editable_until = $3 where type_id = $1 and field_id = $2 and space_id is null`, t.ID, fieldID, until); err != nil {
			return nil, err
		}
	case errors.Is(err, pgx.ErrNoRows):
		if _, ok := lockableData(t.Key, key); !ok {
			return nil, NotFound("key", "field", "campo inesistente per questo tipo")
		}
		locks, err := dataLocks(ctx, tx, t.ID, t.Key)
		if err != nil {
			return nil, err
		}
		before = locks[key]
		if err := materializeLocks(ctx, tx, actor, t, locks); err != nil {
			return nil, err
		}
		if until == "" {
			_, err = tx.Exec(ctx, `delete from type_data_locks where type_id = $1 and data_key = $2`, t.ID, key)
		} else {
			_, err = tx.Exec(ctx, `insert into type_data_locks (tenant_id, type_id, data_key, editable_until, updated_by) values (app_tenant(), $1, $2, $3, $4)
				on conflict (tenant_id, type_id, data_key) do update set editable_until = excluded.editable_until, updated_at = now(), updated_by = excluded.updated_by`,
				t.ID, key, until, sqlval.Nullable(actor.MemberID))
		}
		if err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "field.lock", EntityType: "element_type", EntityID: t.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"type": t.Key, "key": key, "kind": kind, "from": before, "until": until}}); err != nil {
		return nil, err
	}
	return s.TypeLocksOf(ctx, tx, actor, t.Key)
}

// materializeLocks scrive come righe i blocchi in vigore e segna il tipo «configured»: da qui valgono
// solo le righe (anche quando i predefiniti del modulo cambiano).
func materializeLocks(ctx context.Context, tx pgx.Tx, actor Actor, t *TypeInfo, locks map[string]string) error {
	mode, err := lockMode(ctx, tx, t.ID)
	if err != nil || mode == LockModeConfigured {
		return err
	}
	keys := make([]string, 0, len(locks))
	for k := range locks {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if _, err := tx.Exec(ctx, `insert into type_data_locks (tenant_id, type_id, data_key, editable_until, updated_by) values (app_tenant(), $1, $2, $3, $4)
			on conflict do nothing`, t.ID, k, locks[k], sqlval.Nullable(actor.MemberID)); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `insert into type_lock_settings (tenant_id, type_id, mode, decided_at, decided_by) values (app_tenant(), $1, 'configured', now(), $2)
		on conflict (tenant_id, type_id) do update set mode = 'configured', decided_at = now(), decided_by = excluded.decided_by`, t.ID, sqlval.Nullable(actor.MemberID))
	return err
}

// DecideLockProposal accetta (i blocchi consigliati entrano in vigore) o scarta la proposta dei blocchi
// del tipo. Solo chi può configurare i blocchi, e solo se la proposta c'è.
func (s *Service) DecideLockProposal(ctx context.Context, tx pgx.Tx, actor Actor, typeKey string, accept bool) (*TypeLocks, error) {
	cur, err := s.TypeLocksOf(ctx, tx, actor, typeKey)
	if err != nil {
		return nil, err
	}
	if !cur.CanEdit {
		return nil, ErrForbidden
	}
	if cur.Mode != LockModeProposed {
		return nil, InvalidCode("validation.field_lock_no_proposal", "type", "non c'è una proposta di blocchi da decidere per questo tipo")
	}
	t, err := LoadType(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	applied := map[string]string{}
	if accept {
		for _, p := range cur.Proposal {
			applied[p.Key] = p.Until
		}
		if err := materializeLocks(ctx, tx, actor, t, applied); err != nil {
			return nil, err
		}
	} else if _, err := tx.Exec(ctx, `update type_lock_settings set mode = 'dismissed', decided_at = now(), decided_by = $2 where type_id = $1`,
		t.ID, sqlval.Nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "field.lock_proposal", EntityType: "element_type", EntityID: t.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"type": t.Key, "accepted": accept, "locks": applied}}); err != nil {
		return nil, err
	}
	return s.TypeLocksOf(ctx, tx, actor, t.Key)
}

// LockProposalFor dice se chi guarda l'elemento ha da decidere la proposta dei blocchi del suo tipo
// (per l'avviso nella scheda). nil se non c'è o se non la può decidere.
func (s *Service) LockProposalFor(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) ([]TypeLockItem, error) {
	mode, err := lockMode(ctx, tx, el.TypeID)
	if err != nil || mode != LockModeProposed {
		return nil, err
	}
	if ok, err := canConfigureLocks(ctx, tx, actor, el.TypeID); err != nil || !ok {
		return nil, err
	}
	tl, err := s.TypeLocksOf(ctx, tx, actor, el.TypeKey)
	if err != nil || len(tl.Proposal) == 0 {
		return nil, err
	}
	return tl.Proposal, nil
}
