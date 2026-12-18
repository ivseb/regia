package engine

import (
	"context"
	"slices"
	"sort"
	"sync"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Lettura per tipo di elemento (rbac/reads.go, migrazione 0400).
//
// Un modulo può dichiarare che il suo tipo si legge con un permesso proprio (ProtectType): il registro
// dei rischi, gli incidenti, i fornitori ICT. Allora element.read non basta più. Lo legge chi ha quel
// permesso, chi amministra l'organizzazione e chi è coinvolto nel singolo elemento (elementInvolved):
// chi lo ha creato o segnalato, a chi è assegnato, i suoi stakeholder (titolare, responsabile,
// referente), chi lo deve o lo ha dovuto approvare e chi ne ha ricevuto un avviso. Così il titolare di
// un rischio lo valuta anche da semplice lettore, e chi segnala rivede ciò che ha segnalato.
//
// Il controllo vale per le persone (Actor.Person, impostato dall'API quando costruisce l'attore dalla
// sessione o dal token). Gli attori che i moduli si costruiscono per i loro calcoli (regole, fatti dei
// gate, lavori in background) leggono come prima: un passaggio di fase non deve dare un esito diverso
// secondo chi lo esegue. Dove un modulo restituisce questi dati a una persona, lo controlla il modulo
// (CanReadType, TypeReadSQL).
//
// Il filtro sta negli stessi punti della riservatezza: CanRead per il singolo elemento, visibleWhere
// per le ricerche del motore (viste, ricerca, ⌘K, collegamenti).

// Anche la creazione di un'organizzazione registra i tipi dei moduli. Più
// organizzazioni possono essere create mentre altre richieste leggono il registro.
var (
	typeReadsMu sync.RWMutex
	typeReads   = map[string]string{}
)

// ProtectType dichiara che gli elementi del tipo si leggono con il permesso indicato.
func ProtectType(typeKey, perm string) {
	typeReadsMu.Lock()
	defer typeReadsMu.Unlock()
	typeReads[typeKey] = perm
}

// ReadPermissionOf è il permesso di lettura del tipo ("" se basta element.read).
func ReadPermissionOf(typeKey string) string {
	typeReadsMu.RLock()
	defer typeReadsMu.RUnlock()
	return typeReads[typeKey]
}

// CanReadType dice se l'attore legge per permesso tutti gli elementi del tipo. Falso non vuol dire
// «nessuno»: restano quelli in cui è coinvolto.
func CanReadType(actor Actor, typeKey string) bool {
	return canReadWith(actor, ReadPermissionOf(typeKey))
}

func canReadWith(actor Actor, perm string) bool {
	return perm == "" || !actor.Person || actor.Has(perm) || actor.Has(permTenantAdminKey)
}

// HiddenTypes sono i tipi che l'attore non legge per permesso (in ordine, per le prove). Nil per chi
// li legge tutti e per gli attori interni.
func HiddenTypes(actor Actor) []string {
	if !actor.Person {
		return nil
	}
	typeReadsMu.RLock()
	defer typeReadsMu.RUnlock()
	var out []string
	for k, perm := range typeReads {
		if !canReadWith(actor, perm) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// TypeReadError: l'elemento esiste e l'attore legge gli elementi, ma non quelli di questo tipo. L'API lo
// dice (403, con il permesso che serve) invece di «inesistente»: chi arriva da un collegato in breve deve
// capire perché non si apre. Per chi tratta ErrNotFound come «non visibile» resta un ErrNotFound.
type TypeReadError struct {
	TypeKey string
	Perm    string
}

func (e *TypeReadError) Error() string {
	name := rbac.ReadName(e.Perm)
	if name == "" {
		name = e.Perm
	}
	return "lo vedi solo in breve: per aprirlo serve il permesso «" + name + "». Chiedilo a chi amministra l'organizzazione"
}

// Is: per errors.Is vale come ErrNotFound.
func (e *TypeReadError) Is(target error) bool { return target == ErrNotFound }

// readDenied è l'errore per chi non può leggere l'elemento: di norma ErrNotFound, che non ne rivela
// l'esistenza. Chi lo vedrebbe in breve tra i collegati di una scheda sa già che esiste: a lui si dice
// quale permesso serve per aprirlo.
func (s *Service) readDenied(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) error {
	if perm := ReadPermissionOf(el.TypeKey); perm != "" && actor.Person && actor.Has("element.read") {
		if brief, err := s.CanRead(ctx, tx, actor.Brief(), el.ID); err == nil && brief {
			return &TypeReadError{TypeKey: el.TypeKey, Perm: perm}
		}
	}
	return ErrNotFound
}

// Brief è l'attore senza la lettura per tipo: serve a mostrare «in breve» (chiave, titolo, stato) i
// collegati di una scheda che l'attore legge, anche quando non ne apre il dettaglio. La riservatezza e
// gli spazi riservati valgono come sempre.
func (a Actor) Brief() Actor {
	a.Person = false
	return a
}

// InvolvedSQL è la condizione «il membro è coinvolto nell'elemento» (funzione element_involved della
// migrazione 0400); element e member sono espressioni SQL di tipo uuid.
func InvolvedSQL(element, member string) string {
	return "element_involved(" + element + ", " + member + ")"
}

// TypeReadSQL è la condizione SQL «l'attore può leggere l'elemento con alias a» rispetto alla lettura
// per tipo. arg lega un valore e restituisce il segnaposto ($n). Vuota se l'attore legge tutto.
func TypeReadSQL(a string, actor Actor, arg func(any) string) string {
	hidden := HiddenTypes(actor)
	if len(hidden) == 0 {
		return ""
	}
	return "(not exists (select 1 from element_types tr where tr.tenant_id = " + a + ".tenant_id and tr.id = " + a +
		".type_id and tr.key = any(" + arg(hidden) + "::text[])) or " + InvolvedSQL(a+".id", arg(actor.MemberID)+"::uuid") + ")"
}

// typeReadOK applica la lettura per tipo a un solo elemento.
func (s *Service) typeReadOK(ctx context.Context, tx pgx.Tx, actor Actor, elementID string) (bool, error) {
	hidden := HiddenTypes(actor)
	if len(hidden) == 0 {
		return true, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `select coalesce((select t.key <> all($2::text[]) or element_involved(e.id, $3::uuid)
		from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id where e.id = $1), true)`,
		elementID, hidden, sqlval.Nullable(actor.MemberID)).Scan(&ok)
	return ok, err
}

// TypeRestricted dice se l'elemento esiste ma l'attore non lo legge solo per via del tipo: serve a
// mostrare un collegato «in breve» (chiave e titolo) dentro una scheda che l'attore legge.
func (s *Service) TypeRestricted(ctx context.Context, tx pgx.Tx, actor Actor, elementID string) (bool, error) {
	ok, err := s.typeReadOK(ctx, tx, actor, elementID)
	return !ok, err
}

// hiddenTypeIDs: gli id dei tipi nascosti all'attore, per le ricerche (una volta per ricerca).
func hiddenTypeIDs(ctx context.Context, tx pgx.Tx, actor Actor) ([]string, error) {
	hidden := HiddenTypes(actor)
	if len(hidden) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select id::text from element_types where key = any($1::text[])`, hidden)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// ProtectedTypes elenca i tipi con un permesso di lettura proprio (per le prove e la configurazione).
func ProtectedTypes() []string {
	typeReadsMu.RLock()
	defer typeReadsMu.RUnlock()
	out := make([]string, 0, len(typeReads))
	for k := range typeReads {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
