package core

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"

	"github.com/jackc/pgx/v5"
)

// Actor è chi compie l'operazione, già autenticato e con il tenant verificato.
type Actor struct {
	AccountID   string
	MemberID    string
	Permissions []string
	IP          netip.Addr
	// Person: l'attore è la persona che ha fatto la richiesta (sessione o token), non un attore che un
	// modulo si costruisce per i suoi calcoli. Per lei vale la lettura per tipo (type_reads.go).
	Person bool
	// Units: per ogni permesso dato da incarichi su unità, le unità coperte (sotto-unità comprese).
	Units map[string][]string
	// Reach: le stesse unità con le loro antenate, per gli elementi condivisi con un'unità.
	Reach map[string][]string
	// OnlyApplication: la richiesta usa la chiave di una pipeline, che scrive solo per questa applicazione.
	OnlyApplication string
}

// HasOn dice se l'attore ha il permesso sull'organizzazione o sull'unità indicata.
func (a Actor) HasOn(p, unitID string) bool {
	return a.Has(p) || (unitID != "" && slices.Contains(a.Units[p], unitID))
}

// HasSomewhere dice se l'attore ha il permesso sull'organizzazione o su almeno un'unità. Va usato
// solo davanti a letture di elementi, che la RLS restringe al perimetro (policy unit_perimeter).
func (a Actor) HasSomewhere(p string) bool {
	return a.Has(p) || len(a.Units[p]) > 0
}

// Has dice se l'attore ha il permesso ("*" li concede tutti).
func (a Actor) Has(p string) bool {
	return slices.Contains(a.Permissions, "*") || slices.Contains(a.Permissions, p)
}

// Errori che l'API traduce in risposte HTTP.
var (
	ErrNotFound  = errors.New("elemento non trovato")
	ErrForbidden = errors.New("operazione non consentita")
	ErrConflict  = errors.New("l'elemento è stato modificato da qualcun altro: ricarica e riprova")
)

// ValidationError è un errore dell'input, da mostrare all'utente così com'è.
type ValidationError struct {
	Field string
	Msg   string
	// Code è un identificativo stabile quando il messaggio ha una traduzione propria nel client
	// (errors.<code>); vuoto = «validation», che mostra il detail del server.
	Code string
	// Params sono i valori variabili del messaggio tradotto (massimo, intervallo, tipo di
	// oggetto…): escono nel campo `params` del Problem.
	Params map[string]any
}

// Error premette al messaggio il nome del campo, se c'è.
func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Msg
	}
	return e.Field + ": " + e.Msg
}

// Invalid crea un errore di validazione sul campo indicato.
func Invalid(field, format string, args ...any) error {
	return &ValidationError{Field: field, Msg: fmt.Sprintf(format, args...)}
}

// InvalidCode è Invalid con un code specifico (validation.name_required…): il client lo traduce.
// I codici stanno in ValidationCodes, e ognuno ha una voce in web/src/i18n/{it,en}/errors.ts.
func InvalidCode(code, field, format string, args ...any) error {
	return &ValidationError{Field: field, Msg: fmt.Sprintf(format, args...), Code: code}
}

// ValidationCodes sono i code specifici degli errori di validazione (per il controllo dei cataloghi).
var ValidationCodes = []string{
	"validation.date_invalid", "validation.duplicate", "validation.invalid_value", "validation.member_not_found", "validation.name_required", "validation.no_draft",
	"validation.not_found", "validation.not_negative", "validation.note_too_long", "validation.org_unit_not_found",
	"validation.out_of_range", "validation.percent_range", "validation.reason_required", "validation.required",
	"validation.role_not_found", "validation.team_not_found", "validation.title_required", "validation.too_long",
}

// GuardFunc verifica una precondizione di una transizione (es. "stima presente").
type GuardFunc func(ctx context.Context, tx pgx.Tx, el *Element) error

// TransitionEvent descrive un cambio di stato appena avvenuto.
type TransitionEvent struct {
	Element    *Element
	From       string
	To         string
	Transition Transition
	Actor      Actor
	Comment    string
	System     bool
	// Overridden: chi amministra ha scavalcato d'ufficio i controlli non superati (ufficio.go); i
	// controlli dei moduli dopo il passaggio non li ripetono.
	Overridden bool
}

// PhasesRenamedFunc aggiorna i nomi di fase di un tipo salvati da un modulo.
type PhasesRenamedFunc func(ctx context.Context, tx pgx.Tx, typeKey string, phases map[string]string) error

// OnPhasesRenamed registra l'aggiornamento dei nomi di fase salvati da un modulo.
func (s *Service) OnPhasesRenamed(fn PhasesRenamedFunc) {
	s.Hooks.PhasesRenamed = append(s.Hooks.PhasesRenamed, fn)
}

// Hooks sono i punti di estensione per i moduli.
type Hooks struct {
	Guards          map[string]GuardFunc
	Facts           map[string][]FactsSource // per chiave del tipo; più moduli possono contribuire
	ModuleFacts     map[string][]FactsSource // per modulo: valgono per i tipi del modulo senza fatti propri (anche creati dopo)
	AfterTransition []func(ctx context.Context, tx pgx.Tx, ev TransitionEvent) error
	// Corrected: come AfterTransition, per «Correggi la fase»: solo ciò che va rimesso a posto quando l'elemento riprende.
	Corrected []func(ctx context.Context, tx pgx.Tx, ev TransitionEvent) error
	Actions   map[string]ActionDef // azioni delle regole registrate dai moduli
	// Warnings: avvisi dei moduli sui passaggi delle persone (transition_notices.go).
	Warnings []TransitionWarningFunc
	// GateItems: chi sa dire cosa blocca un cancello e chi deve agire (gate_approvers.go).
	GateItems []GateItemsFunc
	// FieldsChanged: reazioni dei moduli ai campi cambiati (fields_changed.go).
	FieldsChanged []FieldsChangedFunc
	// ApplicationChanged: reazioni alla modifica dei dati dell'applicazione (application_data.go).
	ApplicationChanged []ApplicationChangedFunc
	// VariantChanged: reazioni dei moduli allo spostamento su un'altra variante di processo (variant.go).
	VariantChanged []VariantChangedFunc
	// Linked: come si trovano gli elementi collegati a quelli di un tipo (linked.go).
	Linked map[string][]LinkedFunc
	// ActionModules e FactModules: da quale modulo dipendono le azioni e i dati (modules.go).
	ActionModules map[string][]string
	FactModules   map[string][]FactOwner
	ElementLinks  []ElementLink // element_links.go
	// PhasesRenamed: i moduli che salvano nomi di fase nelle loro impostazioni li aggiornano (nome di prima in minuscolo → di dopo).
	PhasesRenamed []PhasesRenamedFunc
	// ReviewSettings: chi tiene i tipi di valutazione, che cambiano insieme al percorso (review_settings.go).
	ReviewSettings ReviewSettingsFuncs
}

// ActionFunc esegue un'azione di una regola registrata da un modulo, nella transazione
// dell'evento. La nota restituita finisce nella storia dell'elemento.
type ActionFunc func(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, a Action) (note string, err error)

// ErrNoEffect: un'azione dei moduli non aveva niente da fare (es. valutazione già aperta);
// la regola prosegue senza lasciare una voce nella storia.
var ErrNoEffect = errors.New("azione senza effetto")

// ActionCheck controlla un'azione prima della pubblicazione del processo: parametri e
// riferimenti ai dati del tenant. Restituisce i problemi trovati (vuoto = valida).
type ActionCheck func(ctx context.Context, tx pgx.Tx, a Action) ([]string, error)

// ActionDef è l'azione registrata da un modulo: come si esegue e, se c'è, come si controlla.
type ActionDef struct {
	Run   ActionFunc
	Check ActionCheck
}

// Action registra un tipo di azione delle regole di processo (es. "open_review").
// check è facoltativo: senza, l'azione si valida solo per il tipo.
func (s *Service) Action(kind string, fn ActionFunc, check ...ActionCheck) {
	d := ActionDef{Run: fn}
	if len(check) > 0 {
		d.Check = check[0]
	}
	s.Hooks.Actions[kind] = d
}

// ActionKinds elenca i tipi di azione disponibili (per l'editor delle regole).
func (s *Service) ActionKinds() []string {
	out := []string{"assign_role"}
	for k := range s.Hooks.Actions {
		out = append(out, k)
	}
	for k := range AutomationKinds {
		out = append(out, k)
	}
	slices.Sort(out[1:])
	return out
}

// Service è il motore degli elementi: li legge e li scrive con i controlli di visibilità e permesso, fa avanzare i processi e ospita ciò che i moduli vi registrano (guardie, fatti, azioni, campi di ricerca). Ogni metodo lavora dentro la transazione che passa il chiamante.
type Service struct {
	Preview map[string]PreviewLoader
	// ModuleQueryFields: campi del linguaggio di query offerti dai moduli (query_fields.go).
	ModuleQueryFields []QueryField
	Hooks             Hooks
	// Events: reazioni dei moduli agli eventi di altri moduli (events.go).
	Events map[string][]func(ctx context.Context, tx pgx.Tx, id string) error
	Editor editorRegistry // descrizioni per l'editor dei processi (process_editor.go)
	// ContentLocks: quando il contenuto di un elemento non si cambia più a mano, per tipo (frozen_content.go).
	ContentLocks map[string][]ContentLockFunc
}

// Guard registra un controllo usabile nel campo "requires" delle transizioni.
func (s *Service) Guard(name string, fn GuardFunc) { s.Hooks.Guards[name] = fn }

// OnTransition registra una reazione eseguita nella stessa transazione del cambio di stato.
func (s *Service) OnTransition(fn func(ctx context.Context, tx pgx.Tx, ev TransitionEvent) error) {
	s.Hooks.AfterTransition = append(s.Hooks.AfterTransition, fn)
}

// OnCorrected registra una reazione a «Correggi la fase». Le reazioni di OnTransition lì non scattano, perché l'elemento non
// entra di nuovo nella fase: serve a chi, all'annullamento, aveva tolto qualcosa che va ridato.
func (s *Service) OnCorrected(fn func(ctx context.Context, tx pgx.Tx, ev TransitionEvent) error) {
	s.Hooks.Corrected = append(s.Hooks.Corrected, fn)
}
