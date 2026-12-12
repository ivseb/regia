package engine

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
)

// Blocchi per fase dei campi (migrazione 0181).
//
// Ogni campo ha un «modificabile fino a»: una fase del percorso principale, accanto all'«obbligatorio da».
// Quando l'elemento è oltre quella fase il campo è bloccato: il server rifiuta la modifica con un errore
// che dice perché e che cosa fare (validation.field_locked, con il rimedio «correct_phase»: riportare
// l'elemento in quella fase con «Correggi la fase», correggi.go; poi ripassa dalle fasi successive, per
// esempio dall'approvazione). Non c'è scavalcamento: anche l'amministratore torna indietro.
//
// Due famiglie di campi:
//   - i campi personalizzati: type_fields.editable_until;
//   - i dati dei moduli (stima, obbligo normativo, driver… della richiesta): li registra il modulo con
//     Lockable, insieme al blocco consigliato (Default); type_data_locks tiene quelli configurati.
//
// I predefiniti (type_lock_settings): senza riga valgono quelli del modulo (organizzazioni nuove); con
// «proposed» o «dismissed» non valgono, e «proposed» li propone a chi amministra il processo (LockProposal);
// con «configured» valgono solo le righe di type_data_locks.
//
// La posizione dell'elemento è la sua fase nel percorso principale; in una fase fuori percorso (Sospesa,
// Respinta…) vale l'ultima fase del percorso in cui è stato. Le modifiche delle regole del processo
// (set_field) non sono bloccate: è il processo stesso che scrive.

// LockableData è un dato di un modulo che si può bloccare per fase.
type LockableData struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Default: la fase fino a cui il dato si modifica nel processo di partenza ("" = nessun blocco consigliato).
	Default string `json:"default,omitempty"`
	// DefaultMeaning: se c'è, il blocco consigliato è la fase con questo significato (significato.go) e
	// Default resta il ripiego quando il processo non ne ha una.
	DefaultMeaning string `json:"default_meaning,omitempty"`
	// Requester: il blocco riguarda solo chi ha aperto l'elemento e lo modifica senza element.write
	// («dopo l'invio il richiedente non modifica più, tranne quando la richiesta gli viene rimandata»).
	Requester bool `json:"requester,omitempty"`
}

// DefaultUntil è la fase del blocco consigliato nel processo con quelle fasi: quella col significato
// indicato se c'è, altrimenti il nome di ripiego.
func (d LockableData) DefaultUntil(states []State) string {
	if d.DefaultMeaning != "" {
		if st, ok := StateByMeaning(states, d.DefaultMeaning); ok {
			return st.Name
		}
	}
	return d.Default
}

// RequesterLockKey è il dato «modifiche di chi ha aperto l'elemento».
const RequesterLockKey = "richiedente"

var lockRegistry = struct {
	sync.RWMutex
	m map[string][]LockableData
}{m: map[string][]LockableData{}}

// Lockable registra i dati del modulo che si possono bloccare per fase, per un tipo di elemento.
// Un dato con la stessa chiave sostituisce il precedente.
func (s *Service) Lockable(typeKey string, items ...LockableData) {
	lockRegistry.Lock()
	defer lockRegistry.Unlock()
	cur := lockRegistry.m[typeKey]
	for _, it := range items {
		cur = slices.DeleteFunc(cur, func(x LockableData) bool { return x.Key == it.Key })
		cur = append(cur, it)
	}
	lockRegistry.m[typeKey] = cur
}

// LockableOf elenca i dati bloccabili del tipo.
func LockableOf(typeKey string) []LockableData {
	lockRegistry.RLock()
	defer lockRegistry.RUnlock()
	return slices.Clone(lockRegistry.m[typeKey])
}

func lockableData(typeKey, key string) (LockableData, bool) {
	for _, d := range LockableOf(typeKey) {
		if d.Key == key {
			return d, true
		}
	}
	return LockableData{}, false
}

// Modi di type_lock_settings.
const (
	LockModeDefault    = ""
	LockModeProposed   = "proposed"
	LockModeDismissed  = "dismissed"
	LockModeConfigured = "configured"
)

// lockMode legge come valgono i predefiniti per il tipo ("" = nessuna riga: valgono quelli del modulo).
func lockMode(ctx context.Context, tx pgx.Tx, typeID string) (string, error) {
	var mode string
	err := tx.QueryRow(ctx, `select mode from type_lock_settings where type_id = $1`, typeID).Scan(&mode)
	if errors.Is(err, pgx.ErrNoRows) {
		return LockModeDefault, nil
	}
	return mode, err
}

// dataLocks restituisce i blocchi in vigore sui dati del modulo: chiave → fase fino a cui si modifica.
func dataLocks(ctx context.Context, tx pgx.Tx, typeID, typeKey string) (map[string]string, error) {
	mode, err := lockMode(ctx, tx, typeID)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	if mode == LockModeDefault {
		var states []State
		for _, d := range LockableOf(typeKey) {
			if d.DefaultMeaning != "" && states == nil {
				t, err := loadTypeByID(ctx, tx, typeID)
				if err != nil {
					return nil, err
				}
				states = t.States
			}
			if u := d.DefaultUntil(states); u != "" {
				out[d.Key] = u
			}
		}
		return out, nil
	}
	rows, err := tx.Query(ctx, `select data_key, editable_until from type_data_locks where type_id = $1`, typeID)
	if err != nil {
		return nil, err
	}
	var k, u string
	_, err = pgx.ForEachRow(rows, []any{&k, &u}, func() error {
		out[k] = u
		return nil
	})
	return out, err
}

// FieldLock è un blocco in vigore su un campo dell'elemento.
type FieldLock struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Phase: la fase in cui si trova l'elemento; Until: la fase fino a cui il campo si modifica, cioè
	// quella in cui riportarlo con «Correggi la fase».
	Phase string `json:"phase"`
	Until string `json:"until"`
	// Requester: il blocco vale solo per chi ha aperto l'elemento (non si rimedia con «Correggi la fase»).
	Requester bool `json:"requester,omitempty"`
	// Field: è un campo personalizzato (altrimenti un dato del modulo).
	Field bool `json:"field,omitempty"`
	// ByAdmin: chi guarda amministra l'organizzazione e lo modifica lo stesso, d'ufficio (LockedByAdmin).
	ByAdmin bool `json:"by_admin,omitempty"`
}

// lockPos è dove si trova l'elemento rispetto al percorso principale.
type lockPos struct {
	states []State
	pos    int    // posizione nel percorso principale (-1 = sconosciuta: niente blocchi)
	phase  string // la fase attuale, per il messaggio
}

// lockPosition calcola la posizione dell'elemento. Fuori percorso vale l'ultima fase del percorso in
// cui è stato (dalla storia dei passaggi).
func (s *Service) lockPosition(ctx context.Context, tx pgx.Tx, el *Element) (*lockPos, error) {
	p := &lockPos{pos: -1, phase: el.State}
	if el.StateID == nil || el.State == "" {
		return p, nil
	}
	fl, err := s.flowOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	p.states = fl.states
	if i := mainPathIndex(fl.states, el.State); i >= 0 {
		p.pos = i
		return p, nil
	}
	rows, err := tx.Query(ctx, `select added->>'name' from activities
		where element_id = $1 and kind = 'state' and added->>'name' is not null order by created_at desc, id desc limit 200`, el.ID)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		if i := mainPathIndex(fl.states, n); i >= 0 {
			p.pos = i
			break
		}
	}
	return p, nil
}

// lockedAfter dice se, nella posizione indicata, un campo modificabile fino a «until» è bloccato.
// Una fase che non è nel percorso principale non blocca (come «obbligatorio da»).
func (p *lockPos) lockedAfter(until string) bool {
	if until == "" || p.pos < 0 {
		return false
	}
	u := mainPathIndex(p.states, until)
	return u >= 0 && p.pos > u
}

// canonicalPhase restituisce la fase con le maiuscole del processo.
func (p *lockPos) canonicalPhase(name string) string {
	if st, ok := findState(p.states, name); ok {
		return st.Name
	}
	return name
}

// ElementLocks elenca i blocchi in vigore sull'elemento (campi personalizzati e dati dei moduli), per
// chiave. Lo usano le viste per mostrare il campo in sola lettura con il lucchetto e il motivo.
func (s *Service) ElementLocks(ctx context.Context, tx pgx.Tx, el *Element) (map[string]FieldLock, error) {
	out := map[string]FieldLock{}
	p, err := s.lockPosition(ctx, tx, el)
	if err != nil || p.pos < 0 {
		return out, err
	}
	defs, err := loadTypeFields(ctx, tx, el.TypeID)
	if err != nil {
		return nil, err
	}
	for _, d := range defs {
		if p.lockedAfter(d.EditableUntil) {
			out[d.Key] = FieldLock{Key: d.Key, Name: d.Name, Phase: p.phase, Until: p.canonicalPhase(d.EditableUntil), Field: true}
		}
	}
	locks, err := dataLocks(ctx, tx, el.TypeID, el.TypeKey)
	if err != nil {
		return nil, err
	}
	for k, until := range locks {
		ld, ok := lockableData(el.TypeKey, k)
		if !ok || !p.lockedAfter(until) {
			continue
		}
		if _, taken := out[k]; taken {
			continue // un campo personalizzato con la stessa chiave ha la precedenza
		}
		out[k] = FieldLock{Key: k, Name: ld.Name, Phase: p.phase, Until: p.canonicalPhase(until), Requester: ld.Requester}
	}
	return out, nil
}

// LockError è l'errore di un campo bloccato: dice perché e che cosa fare.
func LockError(el *Element, l FieldLock) error {
	if l.Requester {
		return InvalidParams("validation.field_locked_requester", l.Key, map[string]any{"phase": l.Phase, "until": l.Until, "key": el.Key},
			"%s è già in «%s»: chi l'ha aperta la modifica solo quando gli viene rimandata in «%s»", el.Key, l.Phase, l.Until)
	}
	return InvalidParams("validation.field_locked", l.Key,
		map[string]any{"field": l.Name, "phase": l.Phase, "until": l.Until, "key": el.Key, "remedy": "correct_phase"},
		"«%s» è bloccato: %s è in «%s» e il dato si modifica fino a «%s». Per cambiarlo riporta %s in «%s» con «Correggi la fase»: poi ripassa dalle fasi successive",
		l.Name, el.Key, l.Phase, l.Until, el.Key, l.Until)
}

// CheckDataLocks rifiuta la modifica dei dati del modulo indicati (chiavi registrate con Lockable) se
// uno è bloccato nella fase dell'elemento. Chi amministra passa d'ufficio (LockedByAdmin, nei chiamanti). Chi chiama passa
// solo i dati che cambiano davvero.
func (s *Service) CheckDataLocks(ctx context.Context, tx pgx.Tx, el *Element, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	locks, err := dataLocks(ctx, tx, el.TypeID, el.TypeKey)
	if err != nil || len(locks) == 0 {
		return err
	}
	var p *lockPos
	for _, k := range keys {
		until, ok := locks[k]
		if !ok || k == RequesterLockKey {
			continue
		}
		if p == nil {
			if p, err = s.lockPosition(ctx, tx, el); err != nil {
				return err
			}
		}
		if p.lockedAfter(until) {
			ld, _ := lockableData(el.TypeKey, k)
			name := ld.Name
			if name == "" {
				name = k
			}
			return LockError(el, FieldLock{Key: k, Name: name, Phase: p.phase, Until: p.canonicalPhase(until)})
		}
	}
	return nil
}

// CheckRequesterLock rifiuta la modifica di chi ha aperto l'elemento e lo modifica senza element.write,
// quando il tipo ha il blocco «richiedente» e l'elemento è oltre quella fase.
func (s *Service) CheckRequesterLock(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) error {
	if actor.Has("element.write") || actor.MemberID == "" || el.ReporterID == nil || *el.ReporterID != actor.MemberID {
		return nil
	}
	ld, ok := lockableData(el.TypeKey, RequesterLockKey)
	if !ok {
		return nil
	}
	locks, err := dataLocks(ctx, tx, el.TypeID, el.TypeKey)
	if err != nil {
		return err
	}
	until, ok := locks[RequesterLockKey]
	if !ok {
		return nil
	}
	p, err := s.lockPosition(ctx, tx, el)
	if err != nil {
		return err
	}
	if !p.lockedAfter(until) {
		return nil
	}
	return LockError(el, FieldLock{Key: RequesterLockKey, Name: ld.Name, Phase: p.phase, Until: p.canonicalPhase(until), Requester: true})
}

// checkFieldLocks: i campi personalizzati che cambiano davvero e sono bloccati nella fase dell'elemento.
func (s *Service) checkFieldLocks(ctx context.Context, tx pgx.Tx, el *Element, defs []FieldDef, changed []string) error {
	var p *lockPos
	for _, k := range changed {
		i := slices.IndexFunc(defs, func(d FieldDef) bool { return d.Key == k })
		if i < 0 || defs[i].EditableUntil == "" {
			continue
		}
		if p == nil {
			var err error
			if p, err = s.lockPosition(ctx, tx, el); err != nil {
				return err
			}
		}
		if p.lockedAfter(defs[i].EditableUntil) {
			return LockError(el, FieldLock{Key: k, Name: defs[i].Name, Phase: p.phase, Until: p.canonicalPhase(defs[i].EditableUntil), Field: true})
		}
	}
	return nil
}

// validLockPhase controlla la fase di un «modificabile fino a» sul percorso del tipo e la restituisce con
// le maiuscole del processo ("" resta "": nessun blocco).
func validLockPhase(t *TypeInfo, field, phase string) (string, error) {
	phase = strings.TrimSpace(phase)
	if phase == "" {
		return "", nil
	}
	if mainPathIndex(t.States, phase) < 0 {
		var names []string
		for _, st := range t.States {
			if !st.OffPath {
				names = append(names, st.Name)
			}
		}
		if len(names) == 0 {
			return "", invalid(field, "il tipo %s non ha fasi", t.Name)
		}
		return "", NotFound(field, "", "fase %q inesistente nel percorso del tipo (%s)", phase, strings.Join(names, ", "))
	}
	st, _ := findState(t.States, phase)
	return st.Name, nil
}

// LockedByAdmin lascia passare chi amministra l'organizzazione oltre un campo bloccato per fase (err è
// l'errore di LockError): la modifica è d'ufficio e la storia lo segna una volta per campo (ufficio.go).
// Per gli altri restituisce err così com'è. readOnly: la transazione non scrive (un controllo preventivo).
func LockedByAdmin(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, err error, readOnly bool) error {
	var ve *ValidationError
	if err == nil || !ActsAsAdmin(actor) || !errors.As(err, &ve) || ve.Code != "validation.field_locked" {
		return err
	}
	if readOnly {
		return nil
	}
	return RecordByAdmin(ctx, tx, actor, ByAdmin{Action: "field.locked." + ve.Field, ElementID: el.ID, Once: true,
		Extra: map[string]any{"field": ve.Field, "phase": ve.Params["phase"], "until": ve.Params["until"]}})
}
