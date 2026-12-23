package fields

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/fieldsql"
	"regia/internal/engine/visibility"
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
	// CorrectBy: i ruoli che lo correggono sul posto quando è bloccato (vuoto = si torna indietro di fase).
	CorrectBy []string `json:"correct_by,omitempty"`
	// Problem: la fase non è più nel percorso principale: il blocco non si applica.
	Problem string `json:"problem,omitempty"`
}

// TypeLocks è la configurazione dei blocchi di un tipo.
type TypeLocks struct {
	Type visibility.NamedKey `json:"type"`
	// Phases: le fasi del percorso principale, nell'ordine (quelle che si possono scegliere).
	Phases  []string       `json:"phases"`
	Mode    string         `json:"mode"`
	CanEdit bool           `json:"can_edit"`
	Items   []TypeLockItem `json:"items"`
	// Responsible: i ruoli di chi risponde dell'elemento, da proporre per le correzioni.
	Responsible []string `json:"responsible"`
	// Proposal: i blocchi consigliati non ancora in vigore, da accettare o scartare (vuoto = nessuna proposta).
	Proposal []TypeLockItem `json:"proposal"`
}

// RequireAdmin ammette chi configura i campi.
func RequireAdmin(a core.Actor) error { return requireFieldsAdmin(a) }

// RequireLocks ammette chi può cambiare fino a quando si modificano i dati del tipo.
func RequireLocks(ctx context.Context, tx pgx.Tx, a core.Actor, typeKey string) error {
	t, err := core.LoadType(ctx, tx, typeKey)
	if err != nil {
		return err
	}
	if ok, err := canConfigureLocks(ctx, tx, a, t.ID); err != nil {
		return err
	} else if !ok {
		return core.ErrForbidden
	}
	return nil
}

// canConfigureLocks: chi gestisce i campi, o chi configura un processo del tipo.
func canConfigureLocks(ctx context.Context, tx pgx.Tx, a core.Actor, typeID string) (bool, error) {
	if requireFieldsAdmin(a) == nil {
		return true, nil
	}
	if ok, err := config.CanConfigure(ctx, tx, a, config.AreaProcesses, "", ""); err != nil || ok {
		return ok, err
	}
	keys, err := fieldsql.New(tx).ProcessKeysOfType(ctx, typeID)
	if err != nil {
		return false, err
	}
	for _, k := range keys {
		if ok, err := config.CanProcessKey(ctx, tx, a, k); err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// TypeLocksOf restituisce la configurazione dei blocchi del tipo a chi può vederla: chi la può cambiare
// e chi ha una delega nell'area dei processi.
func (s *Service) TypeLocksOf(ctx context.Context, tx pgx.Tx, actor core.Actor, typeKey string) (*TypeLocks, error) {
	t, err := core.LoadType(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	can, err := canConfigureLocks(ctx, tx, actor, t.ID)
	if err != nil {
		return nil, err
	}
	if !can {
		if err := config.RequireAnyConfigureArea(ctx, tx, actor, config.AreaProcesses); err != nil {
			return nil, err
		}
	}
	out := &TypeLocks{Type: visibility.NamedKey{Key: t.Key, Name: t.Name}, Phases: []string{}, Items: []TypeLockItem{}, Proposal: []TypeLockItem{}, CanEdit: can,
		Responsible: append([]string{}, visibility.CorrectionRoles[t.Key]...)}
	for _, st := range t.States {
		if !st.OffPath {
			out.Phases = append(out.Phases, st.Name)
		}
	}
	problem := func(until string) string {
		if until != "" && len(t.States) > 0 && MainPathIndex(t.States, until) < 0 {
			return "la fase «" + until + "» non è nel percorso principale del processo corrente: il blocco non si applica"
		}
		return ""
	}
	defs, err := LoadTypeFields(ctx, tx, t.ID)
	if err != nil {
		return nil, err
	}
	corr, err := lockCorrections(ctx, tx, t.ID)
	if err != nil {
		return nil, err
	}
	for _, d := range defs {
		if d.Archived {
			continue
		}
		out.Items = append(out.Items, TypeLockItem{Key: d.Key, Name: d.Name, Kind: "field", Until: d.EditableUntil, CorrectBy: corr[d.Key],
			Problem: problem(d.EditableUntil)})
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
			Requester: d.Requester, CorrectBy: corr[d.Key], Problem: problem(until)})
		if out.Mode == LockModeProposed && def != "" && MainPathIndex(t.States, def) >= 0 {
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
func (s *Service) SetTypeLock(ctx context.Context, tx pgx.Tx, actor core.Actor, typeKey, key, until string) (*TypeLocks, error) {
	t, err := core.LoadType(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	if ok, err := canConfigureLocks(ctx, tx, actor, t.ID); err != nil {
		return nil, err
	} else if !ok {
		return nil, core.ErrForbidden
	}
	if until, err = validLockPhase(t, "until", until); err != nil {
		return nil, err
	}
	key = strings.TrimSpace(key)
	kind := "data"
	q := fieldsql.New(tx)
	field, err := q.TypeFieldByKey(ctx, fieldsql.TypeFieldByKeyParams{TypeID: t.ID, Key: key})
	before := field.EditableUntil
	switch {
	case err == nil:
		kind = "field"
		if err := q.SetTypeFieldLock(ctx, fieldsql.SetTypeFieldLockParams{TypeID: t.ID, FieldID: field.ID, Until: until}); err != nil {
			return nil, err
		}
	case errors.Is(err, pgx.ErrNoRows):
		if _, ok := lockableData(t.Key, key); !ok {
			return nil, core.NotFound("key", "field", "campo inesistente per questo tipo")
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
			err = q.DeleteTypeDataLock(ctx, fieldsql.DeleteTypeDataLockParams{TypeID: t.ID, DataKey: key})
		} else {
			err = q.UpsertTypeDataLock(ctx, fieldsql.UpsertTypeDataLockParams{TypeID: t.ID, DataKey: key, Until: until,
				UpdatedBy: sqlval.OptionalString(actor.MemberID)})
		}
		if err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	if err := AuditType(ctx, tx, actor, "field.lock", t.ID, LockAudit{Type: t.Key, Key: key, Kind: kind, From: before, Until: until}); err != nil {
		return nil, err
	}
	return s.TypeLocksOf(ctx, tx, actor, t.Key)
}

// materializeLocks scrive come righe i blocchi in vigore e segna il tipo «configured»: da qui valgono
// solo le righe (anche quando i predefiniti del modulo cambiano).
func materializeLocks(ctx context.Context, tx pgx.Tx, actor core.Actor, t *core.TypeInfo, locks map[string]string) error {
	mode, err := lockMode(ctx, tx, t.ID)
	if err != nil || mode == LockModeConfigured {
		return err
	}
	keys := make([]string, 0, len(locks))
	for k := range locks {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	q := fieldsql.New(tx)
	for _, k := range keys {
		if err := q.InsertTypeDataLockIfMissing(ctx, fieldsql.InsertTypeDataLockIfMissingParams{TypeID: t.ID, DataKey: k, Until: locks[k],
			UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return err
		}
	}
	return q.MarkTypeLocksConfigured(ctx, fieldsql.MarkTypeLocksConfiguredParams{TypeID: t.ID, DecidedBy: sqlval.OptionalString(actor.MemberID)})
}

// DecideLockProposal accetta (i blocchi consigliati entrano in vigore) o scarta la proposta dei blocchi
// del tipo. Solo chi può configurare i blocchi, e solo se la proposta c'è.
func (s *Service) DecideLockProposal(ctx context.Context, tx pgx.Tx, actor core.Actor, typeKey string, accept bool) (*TypeLocks, error) {
	cur, err := s.TypeLocksOf(ctx, tx, actor, typeKey)
	if err != nil {
		return nil, err
	}
	if !cur.CanEdit {
		return nil, core.ErrForbidden
	}
	if cur.Mode != LockModeProposed {
		return nil, core.InvalidCode("validation.field_lock_no_proposal", "type", "non c'è una proposta di blocchi da decidere per questo tipo")
	}
	t, err := core.LoadType(ctx, tx, typeKey)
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
	} else if err := fieldsql.New(tx).DismissTypeLockProposal(ctx, fieldsql.DismissTypeLockProposalParams{TypeID: t.ID,
		DecidedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := AuditType(ctx, tx, actor, "field.lock_proposal", t.ID, LockProposalAudit{Type: t.Key, Accepted: accept, Locks: applied}); err != nil {
		return nil, err
	}
	return s.TypeLocksOf(ctx, tx, actor, t.Key)
}

// LockProposalFor dice se chi guarda l'elemento ha da decidere la proposta dei blocchi del suo tipo
// (per l'avviso nella scheda). nil se non c'è o se non la può decidere.
func (s *Service) LockProposalFor(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) ([]TypeLockItem, error) {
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
