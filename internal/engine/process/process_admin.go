package process

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/element"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// BundleFormat identifica il formato di export e import dei processi.
const BundleFormat = "regia.process/v1"

// VersionInfo descrive una versione di un processo.
type VersionInfo struct {
	ID          string     `json:"id"`
	Number      int        `json:"number"`
	Status      string     `json:"status"`
	Notes       string     `json:"notes"`
	CreatedAt   time.Time  `json:"created_at"`
	CreatedBy   *string    `json:"created_by"`
	PublishedAt *time.Time `json:"published_at"`
	PublishedBy *string    `json:"published_by"`
	Elements    int        `json:"elements"`
	// Vigore (migrazione 0069): da quando vale per le richieste nuove, fine facoltativa, deprecazione,
	// regola di transizione e stato derivato (draft | scheduled | in_force | deprecated | concluded | withdrawn).
	EffectiveFrom *time.Time      `json:"effective_from"`
	EffectiveTo   *time.Time      `json:"effective_to"`
	DeprecatedAt  *time.Time      `json:"deprecated_at"`
	Transition    json.RawMessage `json:"transition,omitempty"`
	Lifecycle     string          `json:"lifecycle"`
}

// ProcessInfo è un processo con le sue versioni.
type ProcessInfo struct {
	ID          string        `json:"id"`
	Key         string        `json:"key"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	TypeKey     string        `json:"type"`
	TypeName    string        `json:"type_name"`
	Priority    int           `json:"priority"`
	AppliesWhen string        `json:"applies_when"`
	Archived    bool          `json:"archived"`
	UpdatedAt   time.Time     `json:"updated_at"`
	Versions    []VersionInfo `json:"versions"`
	// CanEdit: l'attore può modificare e pubblicare questo processo (chi ha una delega su un
	// altro processo lo vede nell'elenco ma non lo apre).
	CanEdit bool `json:"can_edit"`
	// Phases: le fasi del percorso in vigore, in ordine (solo nell'elenco).
	Phases []string `json:"phases,omitempty"`
	// Current e Draft: definizioni della versione corrente e della bozza, se esistono (solo nel dettaglio).
	Current       *core.Workflow `json:"current,omitempty"`
	Draft         *core.Workflow `json:"draft,omitempty"`
	DraftProblems []core.Problem `json:"draft_problems,omitempty"`
	// DraftChanges: dati, blocchi e legami che entrano in vigore con la bozza (version_changes.go).
	DraftChanges *VersionChanges `json:"draft_changes,omitempty"`
	// Warnings: avvisi sull'applicabilità (solo nel dettaglio), per esempio un pareggio di priorità.
	Warnings []string `json:"warnings,omitempty"`
}

// ListProcesses elenca i processi del tenant con le versioni. Chi ha una delega su qualche
// processo li vede tutti; can_edit dice quali può modificare.
func (s *Service) ListProcesses(ctx context.Context, tx pgx.Tx, actor core.Actor) ([]ProcessInfo, error) {
	scope, err := config.RequireAnyConfigure(ctx, tx, actor, config.AreaProcesses)
	if err != nil {
		return nil, err
	}
	rows, err := processsql.New(tx).ListProcessDefinitions(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]ProcessInfo, len(rows))
	for i, r := range rows {
		list[i] = ProcessInfo{ID: r.ID, Key: r.Key, Name: r.Name, Description: r.Description, TypeKey: r.TypeKey, TypeName: r.TypeName,
			Priority: int(r.Priority), AppliesWhen: r.AppliesWhen, Archived: r.Archived, UpdatedAt: r.UpdatedAt, Phases: r.Phases}
	}
	for i := range list {
		list[i].CanEdit = scope.Can(config.AreaProcesses, config.KindProcess, list[i].Key)
		if list[i].Versions, err = versions(ctx, tx, list[i].ID); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func versions(ctx context.Context, tx pgx.Tx, processID string) ([]VersionInfo, error) {
	rows, err := processsql.New(tx).ListProcessVersions(ctx, processID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]VersionInfo, len(rows))
	for i, r := range rows {
		v := VersionInfo{ID: r.ID, Number: int(r.Number), Status: r.Status, Notes: r.Notes, CreatedAt: r.CreatedAt, CreatedBy: r.CreatedBy,
			PublishedAt: r.PublishedAt, PublishedBy: r.PublishedBy, Elements: int(r.Elements),
			EffectiveFrom: r.EffectiveFrom, EffectiveTo: r.EffectiveTo, DeprecatedAt: r.DeprecatedAt, Transition: r.Transition}
		v.Lifecycle = Lifecycle(v.Status, v.EffectiveFrom, v.EffectiveTo, v.DeprecatedAt, now)
		out[i] = v
	}
	return out, nil
}

// GetProcess restituisce il processo con la definizione corrente e la bozza.
func (s *Service) GetProcess(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string) (*ProcessInfo, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, typeID, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	row, err := processsql.New(tx).GetProcessDefinition(ctx, id)
	if err != nil {
		return nil, err
	}
	p := &ProcessInfo{ID: row.ID, Key: row.Key, Name: row.Name, Description: row.Description, TypeKey: row.TypeKey, TypeName: row.TypeName,
		Priority: int(row.Priority), AppliesWhen: row.AppliesWhen, Archived: row.Archived, UpdatedAt: row.UpdatedAt}
	p.CanEdit = true // l'accesso al dettaglio è già il permesso di modificarlo
	if p.Versions, err = versions(ctx, tx, id); err != nil {
		return nil, err
	}
	if !p.Archived {
		if p.Warnings, err = priorityWarnings(ctx, tx, typeID, id, p.Priority, p.AppliesWhen); err != nil {
			return nil, err
		}
	}
	for _, v := range p.Versions {
		switch v.Status {
		case "published":
			if p.Current, err = core.LoadVersion(ctx, tx, v.ID); err != nil {
				return nil, err
			}
		case "draft":
			if p.Draft, err = core.LoadVersion(ctx, tx, v.ID); err != nil {
				return nil, err
			}
			p.DraftProblems = Validate(p.Draft)
			changes, err := draftChanges(ctx, tx, v.ID)
			if err != nil {
				return nil, err
			}
			if !changes.empty() {
				p.DraftChanges = &changes
			}
			refs, err := s.validateRefs(ctx, tx, p.Draft, typeID, changes)
			if err != nil {
				return nil, err
			}
			p.DraftProblems = append(p.DraftProblems, refs...)
		}
	}
	return p, nil
}

// VersionDefinition restituisce la definizione di una versione per numero.
func (s *Service) VersionDefinition(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, number int) (*core.Workflow, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, _, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	vid, err := versionIDByNumber(ctx, processsql.New(tx), id, number)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, core.ErrNotFound
		}
		return nil, err
	}
	return core.LoadVersion(ctx, tx, vid)
}

// ProcessInput crea o modifica le impostazioni di un processo.
type ProcessInput struct {
	Key         string  `json:"key"`
	Name        *string `json:"name"`
	Description *string `json:"description"`
	TypeKey     string  `json:"type"`
	Priority    *int    `json:"priority"`
	AppliesWhen *string `json:"applies_when"`
	Archived    *bool   `json:"archived"`
	// CopyFrom: chiave di un processo esistente da cui copiare la versione corrente come prima bozza.
	CopyFrom string `json:"copy_from"`
}

// validateNewProcess controlla chiave, nome, tipo e condizione di un processo nuovo.
func validateNewProcess(ctx context.Context, tx pgx.Tx, in ProcessInput) (string, *core.TypeInfo, error) {
	if !gateKeyRe.MatchString(in.Key) {
		return "", nil, core.InvalidValue("key", "chiave non valida (minuscole, cifre e _, inizia con una lettera)")
	}
	name := ""
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
	}
	if name == "" {
		return "", nil, core.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	t, err := core.LoadType(ctx, tx, in.TypeKey)
	if err != nil {
		return "", nil, err
	}
	exists, err := processsql.New(tx).ProcessKeyExists(ctx, in.Key)
	if err != nil {
		return "", nil, err
	}
	if exists {
		return "", nil, core.Duplicate("key", "esiste già un processo con chiave %q", in.Key)
	}
	if in.AppliesWhen != nil && *in.AppliesWhen != "" {
		if _, err := core.ParseCondition(*in.AppliesWhen); err != nil {
			return "", nil, core.InvalidValue("applies_when", "condizione non valida: %v", err)
		}
	}
	return name, t, nil
}

// processDefinitionFor sceglie la definizione di partenza: quella data, la copia di un altro processo o quella base del tipo.
func processDefinitionFor(ctx context.Context, tx pgx.Tx, in ProcessInput, def *core.Workflow, t *core.TypeInfo) (*core.Workflow, error) {
	if def == nil && in.CopyFrom != "" {
		src, _, err := automation.ResolveProcess(ctx, tx, in.CopyFrom)
		if err != nil {
			return nil, core.NotFound("copy_from", "process", "processo %q inesistente", in.CopyFrom)
		}
		published, err := processsql.New(tx).PublishedVersionOfProcess(ctx, src)
		if err != nil {
			return nil, core.Invalid("copy_from", "il processo %q non ha una versione pubblicata", in.CopyFrom)
		}
		if def, err = core.LoadVersion(ctx, tx, published.ID); err != nil {
			return nil, err
		}
	}
	if def == nil {
		def = starterDefinition(t)
	}
	return def, nil
}

// CreateProcess crea un processo con una prima bozza (vuota o copiata).
func (s *Service) CreateProcess(ctx context.Context, tx pgx.Tx, actor core.Actor, in ProcessInput, def *core.Workflow) (*ProcessInfo, error) {
	if err := automation.RequireProcessArea(ctx, tx, actor); err != nil {
		return nil, err
	}
	name, t, err := validateNewProcess(ctx, tx, in)
	if err != nil {
		return nil, err
	}
	if def, err = processDefinitionFor(ctx, tx, in, def, t); err != nil {
		return nil, err
	}
	id := db.NewID()
	desc, when := "", ""
	if in.Description != nil {
		desc = *in.Description
	}
	if in.AppliesWhen != nil {
		when = strings.TrimSpace(*in.AppliesWhen)
	}
	priority, err := s.newProcessPriority(ctx, tx, t.ID, when, in.Priority)
	if err != nil {
		return nil, err
	}
	if err := processsql.New(tx).InsertProcessDefinition(ctx, processsql.InsertProcessDefinitionParams{ID: id, Key: in.Key, Name: name,
		Description: desc, TypeID: t.ID, Priority: priority, AppliesWhen: when, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := saveDraft(ctx, tx, actor, id, def, "Prima bozza"); err != nil {
		return nil, err
	}
	if err := AuditProcess(ctx, tx, actor, "process.create", id, map[string]any{"key": in.Key, "type": t.Key}); err != nil {
		return nil, err
	}
	return s.GetProcess(ctx, tx, actor, id)
}

// starterDefinition è la bozza minima per un tipo senza processo: le fasi del suo workflow.
func starterDefinition(t *core.TypeInfo) *core.Workflow {
	w := &core.Workflow{}
	if t.Workflow != nil {
		b, _ := json.Marshal(t.Workflow)
		_ = json.Unmarshal(b, w)
	}
	if len(w.Phases) == 0 {
		for _, st := range t.Options {
			w.Phases = append(w.Phases, core.Phase{Name: st.Name, Category: st.Category})
		}
	}
	if w.Initial == "" && len(w.Phases) > 0 {
		w.Initial = w.Phases[0].Name
	}
	if w.Transitions == nil {
		w.Transitions = []core.Transition{}
	}
	return w
}

// UpdateProcess modifica nome, descrizione, priorità, applicabilità o archiviazione.
func (s *Service) UpdateProcess(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, in ProcessInput) (*ProcessInfo, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, _, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, core.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	if in.AppliesWhen != nil && *in.AppliesWhen != "" {
		if _, err := core.ParseCondition(*in.AppliesWhen); err != nil {
			return nil, core.InvalidValue("applies_when", "condizione non valida: %v", err)
		}
	}
	// Senza condizione il processo vale per tutti gli elementi del tipo: la priorità è l'unica cosa che
	// decide chi vince contro gli altri processi, quindi va detta (non si lascia quella di prima per caso).
	if in.AppliesWhen != nil && strings.TrimSpace(*in.AppliesWhen) == "" && in.Priority == nil {
		return nil, core.InvalidCode("validation.process.priority_required", "priority", "la priorità è obbligatoria quando il processo non ha una condizione: vale per tutti gli elementi del tipo")
	}
	if in.Priority != nil && *in.Priority < 0 {
		return nil, core.InvalidCode("validation.process.priority_negative", "priority", "la priorità è un numero intero, zero o positivo")
	}
	priority, err := element.OptionalInt32(in.Priority)
	if err != nil {
		return nil, err
	}
	if err := processsql.New(tx).UpdateProcessDefinition(ctx, processsql.UpdateProcessDefinitionParams{ID: id, Name: in.Name,
		Description: in.Description, Priority: priority, AppliesWhen: in.AppliesWhen, Archived: in.Archived}); err != nil {
		return nil, err
	}
	if err := AuditProcess(ctx, tx, actor, "process.update", id, map[string]any{"input": in}); err != nil {
		return nil, err
	}
	return s.GetProcess(ctx, tx, actor, id)
}

// SaveDraft salva la bozza (anche con errori, che si vedono nei problemi: chi configura
// non perde il lavoro). La pubblicazione rifiuta le bozze con errori.
func (s *Service) SaveDraft(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, raw []byte, notes string) (*ProcessInfo, error) {
	return s.SaveDraftWith(ctx, tx, actor, ref, raw, notes, nil)
}

// SaveDraftWith salva la bozza e, se indicate, le modifiche che entreranno in vigore con lei. Senza,
// quelle già salvate restano: chi modifica solo il percorso non cancella il lavoro sui dati.
func (s *Service) SaveDraftWith(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, raw []byte, notes string, changes *VersionChanges) (*ProcessInfo, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, typeID, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	w, err := DecodeDefinition(raw)
	if err != nil {
		return nil, err
	}
	if changes != nil {
		if err := s.checkRenames(ctx, tx, typeID, w, changes.phases()); err != nil {
			return nil, err
		}
	}
	if err := saveDraft(ctx, tx, actor, id, w, notes); err != nil {
		return nil, err
	}
	if changes != nil {
		if err := s.saveDraftChanges(ctx, tx, actor, id, typeID, *changes); err != nil {
			return nil, err
		}
	}
	if err := AuditProcess(ctx, tx, actor, "process.draft.save", id, nil); err != nil {
		return nil, err
	}
	return s.GetProcess(ctx, tx, actor, id)
}

func (s *Service) saveDraftChanges(ctx context.Context, tx pgx.Tx, actor core.Actor, processID, typeID string, c VersionChanges) error {
	t, err := core.LoadTypeByID(ctx, tx, typeID)
	if err != nil {
		return err
	}
	if err := s.requireChanges(ctx, tx, actor, t.Key, c); err != nil {
		return err
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return processsql.New(tx).SetDraftChanges(ctx, processsql.SetDraftChangesParams{ProcessID: processID, Changes: raw})
}

func saveDraft(ctx context.Context, tx pgx.Tx, actor core.Actor, processID string, w *core.Workflow, notes string) error {
	def, err := json.Marshal(w)
	if err != nil {
		return err
	}
	q := processsql.New(tx)
	updated, err := q.UpdateDraftDefinition(ctx, processsql.UpdateDraftDefinitionParams{ProcessID: processID, Definition: def,
		Notes: notes, CreatedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return err
	}
	if updated == 0 {
		err = q.InsertDraftVersion(ctx, processsql.InsertDraftVersionParams{ID: db.NewID(), ProcessID: processID, Definition: def,
			Notes: notes, CreatedBy: sqlval.OptionalString(actor.MemberID)})
	}
	if err == nil {
		err = q.TouchProcessDefinition(ctx, processID)
	}
	return err
}

// DiscardDraft cancella la bozza.
func (s *Service) DiscardDraft(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string) error {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return err
	}
	id, _, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return err
	}
	deleted, err := processsql.New(tx).DeleteDraftVersion(ctx, id)
	if err != nil {
		return err
	}
	if deleted == 0 {
		return core.Invalid("draft", "non c'è nessuna bozza")
	}
	return AuditProcess(ctx, tx, actor, "process.draft.discard", id, nil)
}

// ConditionCheck è l'esito di CheckCondition: se la condizione è valida, le chiavi dei fatti che usa e, con un elemento, il risultato sui suoi fatti.
type ConditionCheck struct {
	OK     bool       `json:"ok"`
	Error  string     `json:"error,omitempty"`
	Keys   []string   `json:"keys"`
	Result *bool      `json:"result,omitempty"`
	Facts  core.Facts `json:"facts,omitempty"`
}

// CheckCondition analizza una condizione. Con elementRef la valuta anche sui fatti di quell'elemento (letto con i permessi dell'attore); un errore di sintassi non è un errore Go ma va in ConditionCheck.Error.
func (s *Service) CheckCondition(ctx context.Context, tx pgx.Tx, actor core.Actor, src, elementRef string) (*ConditionCheck, error) {
	out := &ConditionCheck{Keys: []string{}}
	c, err := core.ParseCondition(src)
	if err != nil {
		out.Error = err.Error()
	} else {
		out.OK = true
		out.Keys = append(out.Keys, c.Keys()...)
	}
	if elementRef == "" {
		return out, nil
	}
	el, err := s.Get(ctx, tx, actor, elementRef)
	if err != nil {
		return nil, err
	}
	if out.Facts, err = s.ElementFacts(ctx, tx, el); err != nil {
		return nil, err
	}
	if out.OK {
		r := c.Eval(out.Facts)
		out.Result = &r
	}
	return out, nil
}

// defaultPriority sceglie la priorità di un processo nuovo senza pareggiare con gli altri del
// tipo (numero più basso = prima). Con una condizione passa davanti agli altri, perché è un caso
// particolare; senza condizione vale per tutto e va dopo, così non prende gli elementi che hanno
// già un processo più specifico. Il primo processo di un tipo ha 100.
func defaultPriority(ctx context.Context, tx pgx.Tx, typeID, when string) (int, error) {
	r, err := processsql.New(tx).ProcessPriorityRange(ctx, typeID)
	if err != nil {
		return 0, err
	}
	switch {
	case r.Total == 0:
		return 100, nil
	case when != "":
		return max(int(r.Lowest)-10, 1), nil
	default:
		return int(r.Highest) + 10, nil
	}
}

// priorityWarnings segnala i processi dello stesso tipo con la stessa priorità: a parità, se
// valgono entrambi per un elemento, decide l'ordine alfabetico delle chiavi, che non è una scelta
// di nessuno («bug_critico» prenderebbe tutti i bug prima del processo standard).
func priorityWarnings(ctx context.Context, tx pgx.Tx, typeID, selfID string, priority int, when string) ([]string, error) {
	rows, err := processsql.New(tx).ProcessPriorityPeers(ctx, processsql.ProcessPriorityPeersParams{TypeID: typeID, SelfID: selfID, Priority: int32(priority)})
	if err != nil {
		return nil, err
	}
	type other struct{ name, when string }
	list := make([]other, len(rows))
	for i, r := range rows {
		list[i] = other{r.Name, r.AppliesWhen}
	}
	var out []string
	for _, o := range list {
		switch {
		case strings.TrimSpace(o.when) == strings.TrimSpace(when):
			out = append(out, fmt.Sprintf("Stessa priorità (%d) e stessa condizione di «%s»: per gli elementi a cui valgono entrambi decide l'ordine alfabetico delle chiavi. Dai a uno dei due un numero diverso (più basso = prima) o una condizione diversa.", priority, o.name))
		default:
			out = append(out, fmt.Sprintf("Stessa priorità (%d) di «%s»: se le due condizioni valgono insieme, decide l'ordine alfabetico delle chiavi. Meglio un numero diverso (più basso = prima).", priority, o.name))
		}
	}
	return out, nil
}
