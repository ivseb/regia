package core

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/sqlval"
)

// Workflow è la macchina a stati di un tipo. Ha due origini:
//   - una versione pubblicata di un processo configurabile (process_versions.definition),
//     con fasi, gate e regole: è il caso normale;
//   - un workflow semplice (workflows.definition) per i tipi senza processo.
//
// Gli stati sono opzioni dell'insieme di stati del tipo, riferiti per nome.
type Workflow struct {
	// Phases: fasi del processo, nell'ordine dello stage-gate. Vuoto nei workflow semplici.
	Phases      []Phase      `json:"phases,omitempty"`
	Initial     string       `json:"initial"`
	Transitions []Transition `json:"transitions"`
	Gates       []Gate       `json:"gates,omitempty"`
	Rules       []Rule       `json:"rules,omitempty"`

	conds map[string]Condition // condizioni già analizzate, per testo
}

// Phase è una fase del processo.
type Phase struct {
	Name        string `json:"name"`
	Category    string `json:"category"` // todo | in_progress | done | cancelled
	Color       string `json:"color,omitempty"`
	Description string `json:"description,omitempty"`
	// OffPath: fuori dal percorso principale (sospensioni, esiti negativi); non è un segmento dello stage-gate.
	OffPath bool `json:"off_path,omitempty"`
	// Meaning: significato della fase (vocabolario in meaning.go). Vuoto = non dichiarato: si ricava dal nome.
	Meaning string `json:"meaning,omitempty"`
	// Labels: nome della fase per lingua (lingua → nome). Solo etichetta di visualizzazione: il codice, le
	// condizioni e i processi citano sempre Name.
	Labels map[string]string `json:"labels,omitempty"`
	// MaxDays: per quanti giorni lavorativi un elemento resta al massimo in questa fase; 0 = nessun limite. Superarlo non
	// blocca niente: si avvisano i ruoli di LateRoles e chi segue l'andamento lo vede.
	MaxDays   int      `json:"max_days,omitempty"`
	LateRoles []string `json:"late_roles,omitempty"`
}

// Transition è un passaggio di stato del flusso di un tipo: da quali stati, verso quale, chi può farlo e che cosa deve valere (condizione When, cancelli, controlli, approvazione).
type Transition struct {
	From  []string `json:"from"` // "*" = qualunque stato non terminale
	To    string   `json:"to"`
	Label string   `json:"label,omitempty"`
	// Roles: ruoli stakeholder sull'elemento autorizzati (es. "sponsor", "demand_manager").
	// Vuoto = chiunque abbia element.write.
	Roles []string `json:"roles,omitempty"`
	// System: solo il motore può eseguirla (es. esito di un'approvazione).
	System bool `json:"system,omitempty"`
	// When: condizione perché il passaggio esista (es. percorso rapido sotto una soglia).
	When string `json:"when,omitempty"`
	// Gates: chiavi dei gate da superare prima del cambio.
	Gates []string `json:"gates,omitempty"`
	// Requires: controlli scritti nel codice dei moduli (solo workflow semplici; nei processi si usano i gate).
	Requires []string `json:"requires,omitempty"`
	// Approval: entrando nello stato di arrivo si apre una richiesta di approvazione.
	Approval        string `json:"approval,omitempty"`
	CommentRequired bool   `json:"comment_required,omitempty"`
	// Confirm: il passaggio è importante e l'interfaccia chiede conferma con una frase su cosa succede
	// (go_back.go): start (avvia il lavoro o la spesa), close, cancel, reject; none = mai. Vuoto = lo
	// ricava il motore dalla fase di arrivo (annullamento, o chiusura senza uscita).
	Confirm string `json:"confirm,omitempty"`
	// Back: si torna alla fase da cui l'elemento era entrato in quella attuale (es. «Riprendi» da
	// Sospesa); To è la fase di riserva, se la storia non la dice o la fase non c'è più.
	Back bool `json:"back,omitempty"`
}

// Gate è una condizione per un passaggio: o una condizione sui fatti, o un controllo
// registrato da un modulo (Check) per i casi che la condizione non esprime.
type Gate struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Condition string `json:"condition,omitempty"`
	Check     string `json:"check,omitempty"`
	Message   string `json:"message,omitempty"`
	// Remedy: dove si rimedia se il controllo non passa (remedy.go); vuoto = lo ricava il motore.
	Remedy *Remedy `json:"remedy,omitempty"`
	// Warn: il controllo non blocca, chiede conferma (remedy.go): il passaggio resta possibile.
	Warn bool `json:"warn,omitempty"`
	// Roles: chi se ne occupa, tra i ruoli sull'elemento. Non cambia il controllo: dice a chi legge e a chi sollecita
	// chi deve muoversi; vuoto = chi può fare il passaggio.
	Roles []string `json:"roles,omitempty"`
}

// Rule reagisce a un evento del processo: "create", "enter:<fase>", "exit:<fase>".
type Rule struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	On      string   `json:"on"`
	When    string   `json:"when,omitempty"`
	Actions []Action `json:"actions"`
}

// Action è un effetto di una regola. Il motore conosce assign_role (assegna un ruolo
// sull'elemento a un gruppo o a un membro); gli altri tipi li registrano i moduli con
// Service.Action (es. open_review del modulo delle valutazioni).
type Action struct {
	Kind    string `json:"kind"`
	Role    string `json:"role,omitempty"`
	Group   string `json:"group,omitempty"`  // nome del gruppo
	Member  string `json:"member,omitempty"` // id del membro
	Replace bool   `json:"replace,omitempty"`
	// Ref: chiave dell'oggetto configurato su cui agisce un'azione dei moduli
	// (per open_review la chiave del tipo di valutazione).
	Ref string `json:"ref,omitempty"`
	// When: condizione propria dell'azione, valutata dal modulo sui suoi oggetti
	// (per open_review con ambito impatto: sui fatti di ciascun impatto).
	When string `json:"when,omitempty"`
	// Params: parametri aggiuntivi delle azioni dei moduli.
	Params map[string]string `json:"params,omitempty"`
}

// Cond restituisce la condizione analizzata (le versioni pubblicate sono già validate).
func (w *Workflow) Cond(src string) Condition {
	if c, ok := w.conds[src]; ok {
		return c
	}
	c, err := ParseCondition(src)
	if err != nil {
		// Non dovrebbe accadere: la pubblicazione rifiuta le condizioni non valide.
		// Per prudenza una condizione illeggibile non è mai vera.
		return Condition{src: src, alts: [][]clause{{{key: "\x00", values: []matcher{{op: "present"}}}}}}
	}
	return c
}

// Compile analizza una volta le condizioni del processo, così la valutazione non le rilegge.
func (w *Workflow) Compile() {
	w.conds = map[string]Condition{}
	add := func(s string) {
		if s == "" {
			return
		}
		if c, err := ParseCondition(s); err == nil {
			w.conds[s] = c
		}
	}
	for _, t := range w.Transitions {
		add(t.When)
	}
	for _, g := range w.Gates {
		add(g.Condition)
	}
	for _, r := range w.Rules {
		add(r.When)
		for _, a := range r.Actions {
			add(a.When)
		}
	}
}

// Gate cerca un cancello per chiave.
func (w *Workflow) Gate(key string) (Gate, bool) {
	for _, g := range w.Gates {
		if g.Key == key {
			return g, true
		}
	}
	return Gate{}, false
}

// State è un'opzione dell'insieme di stati.
type State struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"` // todo | in_progress | done | cancelled
	Color    string `json:"color,omitempty"`
	OffPath  bool   `json:"off_path,omitempty"`
	// Meaning: significato della fase, sempre già risolto (dichiarato oppure ricavato dal nome).
	Meaning string `json:"meaning,omitempty"`
	// Labels: nome per lingua (solo visualizzazione).
	Labels map[string]string `json:"labels,omitempty"`
}

// ProcessRef identifica la versione di processo in uso.
type ProcessRef struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	Name      string `json:"name"`
	VersionID string `json:"version_id"`
	Version   int    `json:"version"`
}

// TypeInfo è un tipo di elemento con stati e workflow già caricati. Per i tipi con
// processo, States e Workflow sono quelli della versione corrente del processo
// principale (priorità più alta); i singoli elementi possono stare su altre versioni.
type TypeInfo struct {
	ID       string      `json:"id"`
	Key      string      `json:"key"`
	Name     string      `json:"name"`
	Module   string      `json:"module"`
	States   []State     `json:"states"`
	Process  *ProcessRef `json:"process,omitempty"`
	Workflow *Workflow   `json:"-"`
	// RefPrefix: prefisso fisso della chiave (WP, IMP...; keys.go); vuoto = chiave dello spazio.
	RefPrefix string `json:"ref_prefix,omitempty"`

	Options []State `json:"-"` // tutte le opzioni dell'insieme di stati
}

// FindState cerca uno stato per nome, senza badare alle maiuscole.
func FindState(states []State, name string) (State, bool) {
	for _, s := range states {
		if strings.EqualFold(s.Name, name) {
			return s, true
		}
	}
	return State{}, false
}

// FindStateByID cerca uno stato per identificativo.
func FindStateByID(states []State, id string) (State, bool) {
	for _, s := range states {
		if s.ID == id {
			return s, true
		}
	}
	return State{}, false
}

// State cerca uno stato del tipo per nome.
func (t *TypeInfo) State(name string) (State, bool) { return FindState(t.States, name) }

// StartsFrom dice se la transizione parte dallo stato indicato.
func (t Transition) StartsFrom(from State) bool {
	terminal := from.Category == "done" || from.Category == "cancelled"
	if strings.EqualFold(t.To, from.Name) {
		return false
	}
	for _, f := range t.From {
		if strings.EqualFold(f, from.Name) {
			return true
		}
	}
	return slices.Contains(t.From, "*") && !terminal
}

// PhaseStates collega le fasi della versione alle opzioni dell'insieme di stati.
// Una fase senza opzione (non dovrebbe succedere: la pubblicazione le crea) viene saltata.
func PhaseStates(w *Workflow, options []State) []State {
	if len(w.Phases) == 0 {
		return resolveStates(options)
	}
	// Un significato dichiarato da una fase non si ricava più dal nome di un'altra: se «In portafoglio» si
	// dichiara «approvata», una fase rimasta col nome «Pianificazione» non lo è.
	declared := map[string]bool{}
	for _, p := range w.Phases {
		if m := strings.TrimSpace(p.Meaning); m != "" && !p.OffPath {
			declared[m] = true
		}
	}
	out := make([]State, 0, len(w.Phases))
	for _, p := range w.Phases {
		if o, ok := FindState(options, p.Name); ok {
			labels := o.Labels
			if len(p.Labels) > 0 {
				labels = p.Labels
			}
			m := ResolveMeaning(p.Meaning, o.Name)
			if strings.TrimSpace(p.Meaning) == "" && declared[m] {
				m = ""
			}
			out = append(out, State{ID: o.ID, Name: o.Name, Category: p.Category, Color: p.Color, OffPath: p.OffPath, Meaning: m, Labels: labels})
		}
	}
	return out
}

// LoadType carica un tipo per chiave con il suo insieme di stati e il workflow corrente.
func LoadType(ctx context.Context, tx pgx.Tx, key string) (*TypeInfo, error) {
	return loadType(ctx, tx, processsql.LoadElementTypeParams{Key: &key})
}

// LoadTypeByID carica un tipo per identificativo, come LoadType.
func LoadTypeByID(ctx context.Context, tx pgx.Tx, id string) (*TypeInfo, error) {
	return loadType(ctx, tx, processsql.LoadElementTypeParams{ID: &id})
}

func loadType(ctx context.Context, tx pgx.Tx, arg processsql.LoadElementTypeParams) (*TypeInfo, error) {
	q := processsql.New(tx)
	row, err := q.LoadElementType(ctx, arg)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound("tipo", "type", "tipo di elemento inesistente")
	}
	if err != nil {
		return nil, err
	}
	t := &TypeInfo{ID: row.ID, Key: row.Key, Name: row.Name, Module: row.Module, RefPrefix: row.RefPrefix}
	pr := ProcessRef{Key: row.ProcessKey, Name: row.ProcessName, VersionID: row.ProcessVersionID, Version: int(row.ProcessNumber)}
	if row.StateSetID != nil {
		opts, err := q.StateOptionsOfSet(ctx, *row.StateSetID)
		if err != nil {
			return nil, err
		}
		for _, o := range opts {
			t.Options = append(t.Options, State{ID: o.ID, Name: o.Name, Category: o.Category, Color: o.Color,
				OffPath: o.OffPath, Labels: ParseLabels(o.Labels)})
		}
	}
	switch {
	case row.ProcessID != "":
		pr.ID = row.ProcessID
		t.Process = &pr
		if t.Workflow, err = LoadVersion(ctx, tx, pr.VersionID); err != nil {
			return nil, err
		}
	case len(row.WorkflowDefinition) > 0:
		t.Workflow = &Workflow{}
		if err := json.Unmarshal(row.WorkflowDefinition, t.Workflow); err != nil {
			return nil, err
		}
		t.Workflow.Compile()
	default:
		t.Workflow = &Workflow{}
	}
	t.States = PhaseStates(t.Workflow, t.Options)
	return t, nil
}

// Le versioni pubblicate sono immutabili: si tengono in memoria una volta lette.
// L'id è un UUIDv7 unico tra tutti i tenant e si ottiene solo da una query già
// filtrata dalla RLS, quindi la cache non attraversa i confini del tenant.
var versionCache sync.Map // id → *Workflow

// LoadVersion carica una versione pubblicata del processo, dalla memoria se già letta.
func LoadVersion(ctx context.Context, tx pgx.Tx, id string) (*Workflow, error) {
	if w, ok := versionCache.Load(id); ok {
		return w.(*Workflow), nil
	}
	// Una proposta simula la pubblicazione e poi annulla le scritture.
	// Solo una lettura senza scritture può garantire che la pubblicazione sia definitiva.
	v, err := processsql.New(tx).VersionDefinition(ctx, id)
	if err != nil {
		return nil, err
	}
	def, cacheable := v.Definition, v.Cacheable != nil && *v.Cacheable
	w := &Workflow{}
	if err := json.Unmarshal(def, w); err != nil {
		return nil, err
	}
	w.Compile()
	if cacheable {
		versionCache.Store(id, w)
	}
	return w, nil
}

// Flow è il workflow effettivo di un elemento: la sua versione di processo, oppure
// quello corrente del tipo.
type Flow struct {
	t      *TypeInfo
	W      *Workflow
	States []State
}

// FlowOf restituisce il workflow effettivo di un elemento: la versione di processo a cui è legato o,
// senza, quella corrente del tipo.
func (s *Service) FlowOf(ctx context.Context, tx pgx.Tx, el *Element) (*Flow, error) {
	t, err := LoadTypeByID(ctx, tx, el.TypeID)
	if err != nil {
		return nil, err
	}
	f := &Flow{t: t, W: t.Workflow, States: t.States}
	if el.ProcessVersionID != nil && (t.Process == nil || t.Process.VersionID != *el.ProcessVersionID) {
		if f.W, err = LoadVersion(ctx, tx, *el.ProcessVersionID); err != nil {
			return nil, err
		}
		f.States = PhaseStates(f.W, t.Options)
	}
	return f, nil
}

// EntryPhaseWithAction restituisce la fase del processo dell'elemento la cui regola
// «enter:<fase>» esegue l'azione indicata (tipo e, se non vuoto, riferimento). Serve ai moduli
// che devono sapere quale fase corrisponde a un evento (per esempio la risoluzione di un
// incidente) senza dipendere dal nome che il tenant ha dato alla fase. Vuoto se non c'è.
func (s *Service) EntryPhaseWithAction(ctx context.Context, tx pgx.Tx, el *Element, kind, ref string) (string, error) {
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return "", err
	}
	for _, r := range fl.W.Rules {
		phase, ok := strings.CutPrefix(r.On, "enter:")
		if !ok {
			continue
		}
		for _, a := range r.Actions {
			if a.Kind == kind && (ref == "" || a.Ref == ref) {
				return phase, nil
			}
		}
	}
	return "", nil
}

// AtOrBeyondPhase dice se l'elemento è nella fase indicata o in una successiva del percorso,
// oppure in una fase finale (completato o annullato).
func (s *Service) AtOrBeyondPhase(ctx context.Context, tx pgx.Tx, el *Element, name string) (bool, error) {
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return false, err
	}
	cur, target := -1, -1
	for i, st := range fl.States {
		if st.ID == sqlval.Deref(el.StateID) {
			cur = i
			if st.Category == "done" || st.Category == "cancelled" {
				return true, nil
			}
		}
		if strings.EqualFold(st.Name, name) {
			target = i
		}
	}
	return cur >= 0 && target >= 0 && cur >= target, nil
}
