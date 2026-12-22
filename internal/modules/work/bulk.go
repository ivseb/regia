package work

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/internal/boardsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

import (
	"time"
)

// Comandi in blocco: la stessa azione su
// più elementi di lavoro, dalla board, dal backlog e dalle liste. Ogni elemento è una
// unità: se un comando è bloccato (gate del processo, ruoli, motivazione, campo non valido)
// quell'elemento resta com'era, con il motivo, e gli altri proseguono. Il tutto in una
// transazione, con audit, anteprima (dry_run, annullata a fine corsa) e annullamento
// dell'ultimo comando di ciascuno.

// Tipi di comando.
const (
	BulkPhase  = "phase"  // value = nome della fase
	BulkAssign = "assign" // value = id del membro ("" = nessuno)
	BulkField  = "field"  // field = chiave del campo, raw = valore (vuoto = svuota)
	BulkLabels = "labels" // add e remove
	BulkSprint = "sprint" // value = chiave dello sprint ("" o "backlog" = backlog)
	BulkDelete = "delete"
)

// BulkCommand è un comando. Label è il testo per il riepilogo (nome della persona, dello sprint…).
type BulkCommand struct {
	Kind    string   `json:"kind"`
	Value   string   `json:"value"`
	Field   string   `json:"field"`
	Raw     any      `json:"raw"`
	Add     []string `json:"add"`
	Remove  []string `json:"remove"`
	Comment string   `json:"comment"` // motivazione, per i passaggi che la chiedono
	Label   string   `json:"label"`
}

// BulkInput: elementi (id o chiavi) e comandi.
type BulkInput struct {
	IDs          []string      `json:"ids"`
	Commands     []BulkCommand `json:"commands"`
	DryRun       bool          `json:"dry_run"`
	AllOrNothing bool          `json:"all_or_nothing"` // un solo bloccato annulla tutto
	Text         string        `json:"text"`           // il comando scritto, per il riepilogo
}

// BulkItem è l'esito su un elemento.
type BulkItem struct {
	ID      string   `json:"id"`
	Key     string   `json:"key"`
	Title   string   `json:"title"`
	Status  string   `json:"status"` // ok | unchanged | blocked
	Changes []string `json:"changes,omitempty"`
	Reason  string   `json:"reason,omitempty"`
}

// BulkResult è l'esito del comando.
type BulkResult struct {
	DryRun    bool       `json:"dry_run"`
	Applied   int        `json:"applied"`
	Unchanged int        `json:"unchanged"`
	Blocked   int        `json:"blocked"`
	Items     []BulkItem `json:"items"`
	Summary   string     `json:"summary"`
	CommandID string     `json:"command_id,omitempty"`
}

type bulkChange struct {
	Element string `json:"element"`
	Key     string `json:"key"`
	Kind    string `json:"kind"`
	Field   string `json:"field,omitempty"`
	Before  any    `json:"before"`
	After   any    `json:"after"`
}

const maxBulk = 500

// kindOrder: l'ordine in cui si applicano i comandi di un elemento (prima chi assegna, poi
// i campi, per soddisfare i gate di una fase che chiede un assegnatario o un campo).
var kindOrder = map[string]int{BulkAssign: 0, BulkField: 1, BulkLabels: 2, BulkSprint: 3, BulkPhase: 4, BulkDelete: 5}

// Bulk esegue i comandi sugli elementi.
func (s *Service) Bulk(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BulkInput) (*BulkResult, error) {
	cmds, err := validateBulk(actor, in)
	if err != nil {
		return nil, err
	}

	// Un punto di salvataggio esterno: l'anteprima e «tutto o niente» lo annullano.
	outer, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	res := &BulkResult{DryRun: in.DryRun, Items: make([]BulkItem, 0, len(in.IDs))}
	var changes []bulkChange
	seen := map[string]bool{}
	for _, ref := range in.IDs {
		ref = strings.TrimSpace(ref)
		if ref == "" || seen[ref] {
			continue
		}
		seen[ref] = true
		item, ch := s.bulkOne(ctx, outer, actor, ref, cmds)
		switch item.Status {
		case "ok":
			res.Applied++
			changes = append(changes, ch...)
		case "unchanged":
			res.Unchanged++
		default:
			res.Blocked++
		}
		res.Items = append(res.Items, item)
	}
	res.Summary = bulkSummary(cmds, res.Applied)
	if in.DryRun || (in.AllOrNothing && res.Blocked > 0) {
		if err := outer.Rollback(ctx); err != nil {
			return nil, err
		}
		if in.AllOrNothing && res.Blocked > 0 && !in.DryRun {
			res.Applied = 0
			return res, engine.InvalidParams("validation.work.bulk_blocked", "commands", map[string]any{"count": res.Blocked}, "%d elementi bloccati: non è stato cambiato niente", res.Blocked)
		}
		return res, nil
	}
	if res.Applied == 0 {
		return res, outer.Commit(ctx)
	}
	id, err := bulkRecord(ctx, outer, actor, in, cmds, changes, res)
	if err != nil {
		return nil, err
	}
	res.CommandID = id
	return res, outer.Commit(ctx)
}

func bulkSummary(cmds []BulkCommand, n int) string {
	parts := make([]string, 0, len(cmds))
	for _, c := range cmds {
		parts = append(parts, describeBulk(c))
	}
	what := "elemento"
	if n != 1 {
		what = "elementi"
	}
	return fmt.Sprintf("%s su %d %s", strings.Join(parts, ", "), n, what)
}

func describeBulk(c BulkCommand) string {
	lab := firstNonEmpty(c.Label, c.Value)
	switch c.Kind {
	case BulkPhase:
		return "fase " + lab
	case BulkAssign:
		if strings.TrimSpace(c.Value) == "" {
			return "senza assegnatario"
		}
		return "assegna a " + lab
	case BulkField:
		if c.Raw == nil || fmt.Sprint(c.Raw) == "" {
			return "svuota " + firstNonEmpty(c.Label, c.Field)
		}
		return firstNonEmpty(c.Label, c.Field) + " " + fmt.Sprint(c.Raw)
	case BulkLabels:
		var p []string
		for _, a := range c.Add {
			p = append(p, "+"+a)
		}
		for _, r := range c.Remove {
			p = append(p, "-"+r)
		}
		return "etichette " + strings.Join(p, " ")
	case BulkSprint:
		if v := strings.TrimSpace(c.Value); v == "" || strings.EqualFold(v, "backlog") {
			return "sprint: backlog"
		}
		return "sprint " + lab
	case BulkDelete:
		return "elimina"
	}
	return c.Kind
}

// bulkOne applica i comandi a un elemento in un punto di salvataggio proprio.
func (s *Service) bulkOne(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, cmds []BulkCommand) (BulkItem, []bulkChange) {
	item := BulkItem{ID: ref, Key: ref, Status: "blocked"}
	el, actor, err := s.workItem(ctx, tx, actor, ref, assignable...)
	if err != nil {
		item.Reason = reasonOf(err)
		return item, nil
	}
	item.ID, item.Key, item.Title = el.ID, el.Key, el.Title
	sp, err := tx.Begin(ctx)
	if err != nil {
		item.Reason = reasonOf(err)
		return item, nil
	}
	var changes []bulkChange
	for _, c := range cmds {
		ch, desc, err := s.bulkApply(ctx, sp, actor, el, c)
		if err != nil {
			_ = sp.Rollback(ctx)
			item.Reason, item.Changes = reasonOf(err), nil
			return item, nil
		}
		if desc != "" {
			item.Changes = append(item.Changes, desc)
			changes = append(changes, ch...)
		}
		// Ricarica: ogni comando può avere cambiato versione e fase.
		if c.Kind != BulkDelete {
			if el, err = s.eng.Get(ctx, sp, actor, el.ID); err != nil {
				_ = sp.Rollback(ctx)
				item.Reason, item.Changes = reasonOf(err), nil
				return item, nil
			}
		}
	}
	if err := sp.Commit(ctx); err != nil {
		item.Reason = reasonOf(err)
		return item, nil
	}
	for i := range changes {
		changes[i].Key = item.Key
	}
	item.Status = "ok"
	if len(item.Changes) == 0 {
		item.Status = "unchanged"
	}
	return item, changes
}

// reasonOf traduce un errore in un motivo leggibile.
func reasonOf(err error) string {
	var ve *engine.ValidationError
	switch {
	case errors.As(err, &ve):
		return ve.Msg
	case errors.Is(err, engine.ErrForbidden):
		return "non hai il permesso di farlo su questo elemento"
	case errors.Is(err, engine.ErrNotFound):
		return "elemento non trovato"
	case errors.Is(err, engine.ErrConflict):
		return "modificato da qualcun altro nel frattempo"
	}
	return "errore imprevisto: " + err.Error()
}

// bulkApply esegue un comando su un elemento e restituisce ciò che è cambiato; desc vuota =
// niente da cambiare.
func (s *Service) bulkApply(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	switch c.Kind {
	case BulkPhase:
		return s.bulkPhase(ctx, tx, actor, el, c)
	case BulkAssign:
		return s.bulkAssign(ctx, tx, actor, el, c)
	case BulkField:
		return s.bulkField(ctx, tx, actor, el, c)
	case BulkLabels:
		return s.bulkLabels(ctx, tx, actor, el, c)
	case BulkSprint:
		return s.bulkSprint(ctx, tx, actor, el, c)
	case BulkDelete:
		return s.bulkDelete(ctx, tx, actor, el, c)
	}
	return nil, "", engine.InvalidValue("commands", "comando sconosciuto: %q", c.Kind)
}

func nameOrNobody(ctx context.Context, tx pgx.Tx, id string) string {
	if id == "" {
		return "nessuno"
	}
	n, _ := boardsql.New(tx).MemberName(ctx, id)
	return n
}

func shown(v any) string {
	switch x := v.(type) {
	case nil:
		return "svuotato"
	case string:
		return x
	case float64:
		return fmt.Sprint(x)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// normalizeJSON porta un valore alla forma che ha dopo il giro in JSON, per confrontarlo.
func normalizeJSON(v any) any {
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

func currentSprint(ctx context.Context, tx pgx.Tx, elementID string) (string, error) {
	id, err := boardsql.New(tx).PlannedSprintOf(ctx, boardsql.PlannedSprintOfParams{ElementID: elementID, RelationKey: RelPlannedIn})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	return id, nil
}

// bulkLabels aggiunge e toglie etichette (tag condivisi del tenant).
func (s *Service) bulkLabels(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	var added, removed []string
	for _, name := range c.Add {
		name = strings.TrimSpace(strings.TrimPrefix(name, "#"))
		if name == "" {
			continue
		}
		if len(name) > 50 {
			return nil, "", engine.TooLong("labels", 50, "etichetta troppo lunga (massimo 50 caratteri)")
		}
		id, err := tagID(ctx, tx, name, true)
		if err != nil {
			return nil, "", err
		}
		n, err := boardsql.New(tx).AddElementTag(ctx, boardsql.AddElementTagParams{ElementID: el.ID, TagID: id})
		if err != nil {
			return nil, "", err
		}
		if n > 0 {
			added = append(added, name)
		}
	}
	for _, name := range c.Remove {
		name = strings.TrimSpace(strings.TrimPrefix(name, "#"))
		id, err := tagID(ctx, tx, name, false)
		if err != nil {
			return nil, "", err
		}
		if id == "" {
			continue
		}
		n, err := boardsql.New(tx).RemoveElementTag(ctx, boardsql.RemoveElementTagParams{ElementID: el.ID, TagID: id})
		if err != nil {
			return nil, "", err
		}
		if n > 0 {
			removed = append(removed, name)
		}
	}
	if len(added) == 0 && len(removed) == 0 {
		return nil, "", nil
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "labels", added, removed); err != nil {
		return nil, "", err
	}
	var parts []string
	for _, a := range added {
		parts = append(parts, "+"+a)
	}
	for _, r := range removed {
		parts = append(parts, "-"+r)
	}
	return []bulkChange{{Element: el.ID, Kind: BulkLabels, Before: removed, After: added}}, "etichette " + strings.Join(parts, " "), nil
}

// tagID cerca (o crea) l'etichetta condivisa con quel nome.
func tagID(ctx context.Context, tx pgx.Tx, name string, create bool) (string, error) {
	q := boardsql.New(tx)
	id, err := q.SharedTagID(ctx, name)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if !create {
		return "", nil
	}
	nid := db.NewID()
	if err := q.InsertTag(ctx, boardsql.InsertTagParams{ID: nid, Name: name}); err != nil {
		return "", err
	}
	return nid, nil
}

// ---------------------------------------------------------------------------
// Annullamento

// LastBulk è l'ultimo comando in blocco dell'attore ancora annullabile.
type LastBulk struct {
	ID        string `json:"id"`
	Summary   string `json:"summary"`
	CreatedAt string `json:"created_at"`
	Elements  int    `json:"elements"`
}

// LastBulk restituisce l'ultimo comando annullabile (non annullato, di meno di un giorno).
func (s *Service) LastBulk(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*LastBulk, error) {
	q := boardsql.New(tx)
	last, err := q.LastBulkCommand(ctx, actor.MemberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	l, at := LastBulk{ID: last.ID, Summary: last.Summary}, last.CreatedAt
	undone, err := q.BulkCommandUndoneAt(ctx, l.ID)
	if err != nil {
		return nil, err
	}
	if undone != nil || time.Since(at) > 24*time.Hour {
		return nil, nil
	}
	var ch []bulkChange
	_ = json.Unmarshal(last.Changes, &ch)
	els := map[string]bool{}
	for _, c := range ch {
		els[c.Element] = true
	}
	l.Elements, l.CreatedAt = len(els), at.Format(time.RFC3339)
	return &l, nil
}

// UndoResult è l'esito dell'annullamento.
type UndoResult struct {
	Summary  string     `json:"summary"`
	Restored int        `json:"restored"`
	Skipped  []BulkItem `json:"skipped"`
}

// UndoBulk annulla l'ultimo comando dell'attore. Ciò che è cambiato nel frattempo (un
// altro ha toccato lo stesso valore) non si tocca e si elenca fra i saltati.
func (s *Service) UndoBulk(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*UndoResult, error) {
	last, err := s.LastBulk(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	if last == nil {
		return nil, engine.InvalidCode("validation.work.undo_nothing", "command", "non c'è un comando da annullare")
	}
	raw, err := boardsql.New(tx).BulkCommandChanges(ctx, last.ID)
	if err != nil {
		return nil, err
	}
	var changes []bulkChange
	if err := json.Unmarshal(raw, &changes); err != nil {
		return nil, err
	}
	res := &UndoResult{Summary: last.Summary, Skipped: []BulkItem{}}
	for i := len(changes) - 1; i >= 0; i-- {
		ch := changes[i]
		sp, err := tx.Begin(ctx)
		if err != nil {
			return nil, err
		}
		reason, err := s.undoOne(ctx, sp, actor, ch)
		if err != nil || reason != "" {
			_ = sp.Rollback(ctx)
			if err != nil {
				reason = reasonOf(err)
			}
			res.Skipped = append(res.Skipped, BulkItem{ID: ch.Element, Key: ch.Key, Status: "blocked", Reason: reason})
			continue
		}
		if err := sp.Commit(ctx); err != nil {
			return nil, err
		}
		res.Restored++
	}
	if err := boardsql.New(tx).MarkBulkUndone(ctx, last.ID); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "work.bulk.undo", EntityType: "bulk_command", EntityID: last.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		bulkUndoAuditDTO{Restored: res.Restored, Skipped: len(res.Skipped)}); err != nil {
		return nil, err
	}
	return res, nil
}

// undoOne riporta un valore com'era; un motivo non vuoto = saltato.
func (s *Service) undoOne(ctx context.Context, tx pgx.Tx, actor engine.Actor, ch bulkChange) (string, error) {
	if ch.Kind == BulkDelete {
		n, err := boardsql.New(tx).RestoreElement(ctx, boardsql.RestoreElementParams{ID: ch.Element, UpdatedBy: sqlval.OptionalString(actor.MemberID)})
		if err != nil {
			return "", err
		}
		if n == 0 {
			return "già ripristinato", nil
		}
		return "", nil
	}
	el, actor, err := s.workItem(ctx, tx, actor, ch.Element, assignable...)
	if err != nil {
		return "", err
	}
	switch ch.Kind {
	case BulkAssign:
		if sqlval.Deref(el.AssigneeID) != toStr(ch.After) {
			return "l'assegnatario è cambiato nel frattempo", nil
		}
		return "", s.setAssignee(ctx, tx, actor, el, toStr(ch.Before), 0)
	case BulkPhase:
		if !strings.EqualFold(el.State, toStr(ch.After)) {
			return "la fase è cambiata nel frattempo", nil
		}
		_, err := s.eng.Transition(ctx, tx, actor, el.ID, toStr(ch.Before), "Annullato il comando in blocco", engine.TransitionOpts{})
		return "", err
	case BulkField:
		if !reflect.DeepEqual(normalizeJSON(el.Fields[ch.Field]), normalizeJSON(ch.After)) {
			return "il campo è cambiato nel frattempo", nil
		}
		_, err := s.eng.Update(ctx, tx, actor, el.ID, engine.UpdateInput{Version: el.Version, Fields: map[string]any{ch.Field: ch.Before}})
		return "", err
	case BulkSprint:
		cur, err := currentSprint(ctx, tx, el.ID)
		if err != nil {
			return "", err
		}
		if cur != toStr(ch.After) {
			return "lo sprint è cambiato nel frattempo", nil
		}
		return "", s.planIn(ctx, tx, actor, el, toStr(ch.Before))
	case BulkLabels:
		_, _, err := s.bulkLabels(ctx, tx, actor, el, BulkCommand{Kind: BulkLabels, Add: toStrs(ch.Before), Remove: toStrs(ch.After)})
		return "", err
	}
	return "comando sconosciuto", nil
}

func toStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func toStrs(v any) []string {
	arr, _ := v.([]any)
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Contesto per la barra dei comandi

// BulkContext sono i valori che la barra dei comandi propone: persone, fasi, sprint, campi, etichette.
type BulkContext struct {
	Members []CtxMember `json:"members"`
	Phases  []string    `json:"phases"`
	Sprints []CtxSprint `json:"sprints"`
	Fields  []CtxField  `json:"fields"`
	Labels  []string    `json:"labels"`
}

type CtxMember struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type CtxSprint struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	State string `json:"state"`
}

type CtxField struct {
	Key      string              `json:"key"`
	Name     string              `json:"name"`
	DataType string              `json:"data_type"`
	Multi    bool                `json:"multi"`
	Options  []engine.OptionView `json:"options,omitempty"`
}

// BulkContext raccoglie i valori ammessi (di uno spazio, se indicato per gli sprint).
//
// requests = true dà il contesto per le richieste (fasi e campi del tipo richiesta, nessuno sprint): serve alla
// selezione multipla della lista richieste.
func (s *Service) BulkContext(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceKey string, requests bool) (*BulkContext, error) {
	// Persone, fasi, campi e sprint ammessi: configurazione, che serve anche a chi lavora su alcune unità.
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	out := &BulkContext{Members: []CtxMember{}, Phases: []string{}, Sprints: []CtxSprint{}, Fields: []CtxField{}, Labels: []string{}}
	q := boardsql.New(tx)
	people, err := q.ActiveMembers(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range people {
		out.Members = append(out.Members, CtxMember(p))
	}
	seen := map[string]bool{}
	fieldIdx := map[string]int{}
	types := []string{RequestType}
	if !requests {
		var err error
		if types, err = workItemTypes(ctx, tx, true); err != nil {
			return nil, err
		}
	}
	for _, tk := range types {
		t, err := engine.LoadType(ctx, tx, tk)
		if err != nil {
			continue
		}
		for _, st := range t.States {
			if !seen[strings.ToLower(st.Name)] {
				seen[strings.ToLower(st.Name)] = true
				out.Phases = append(out.Phases, st.Name)
			}
		}
		fs, err := s.eng.TypeFields(ctx, tx, tk)
		if err != nil {
			return nil, err
		}
		for _, f := range fs {
			if f.Archived || slices.Contains([]string{"text", "element", "group"}, f.DataType) {
				continue
			}
			if _, ok := fieldIdx[f.Key]; ok {
				continue
			}
			fieldIdx[f.Key] = len(out.Fields)
			out.Fields = append(out.Fields, CtxField{Key: f.Key, Name: f.Name, DataType: f.DataType, Multi: f.Multi, Options: f.Options})
		}
	}
	var space *string
	if spaceKey != "" {
		upper := strings.ToUpper(spaceKey)
		space = &upper
	}
	// Le richieste non stanno negli sprint: con requests la lista resta vuota.
	choices, err := q.OpenSprintChoices(ctx, boardsql.OpenSprintChoicesParams{SpaceKey: space, Requests: requests})
	if err != nil {
		return nil, err
	}
	for _, c := range choices {
		out.Sprints = append(out.Sprints, CtxSprint(c))
	}
	if out.Labels, err = q.SharedTagNames(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

// validateBulk controlla permessi e comandi e li restituisce nell'ordine di applicazione.
func validateBulk(actor engine.Actor, in BulkInput) ([]BulkCommand, error) {
	if !actor.HasSomewhere("element.write") {
		// Il referente del team lavora sugli elementi del proprio spazio anche con il ruolo di
		// lettura (canWork, controllato elemento per elemento da workItem); eliminare resta a chi
		// può modificare gli elementi.
		if !actor.HasSomewhere("element.read") || slices.ContainsFunc(in.Commands, func(c BulkCommand) bool { return c.Kind == BulkDelete }) {
			return nil, engine.ErrForbidden
		}
	}
	if len(in.IDs) == 0 {
		return nil, engine.Required("ids", "scegli almeno un elemento")
	}
	if len(in.IDs) > maxBulk {
		return nil, engine.InvalidParams("validation.work.bulk_too_many", "ids", map[string]any{"max": maxBulk}, "al massimo %d elementi per volta", maxBulk)
	}
	if len(in.Commands) == 0 {
		return nil, engine.Required("commands", "scrivi almeno un comando")
	}
	cmds := slices.Clone(in.Commands)
	for _, c := range cmds {
		if _, ok := kindOrder[c.Kind]; !ok {
			return nil, engine.InvalidValue("commands", "comando sconosciuto: %q", c.Kind)
		}
		if c.Kind == BulkDelete && len(cmds) > 1 {
			return nil, engine.InvalidCode("validation.work.bulk_delete_alone", "commands", "«elimina» va da solo: non si combina con altri comandi")
		}
		if c.Kind == BulkField && strings.TrimSpace(c.Field) == "" {
			return nil, engine.Required("commands", "indica il campo da impostare")
		}
		if c.Kind == BulkPhase && strings.TrimSpace(c.Value) == "" {
			return nil, engine.Required("commands", "indica la fase")
		}
	}
	sort.SliceStable(cmds, func(i, j int) bool { return kindOrder[cmds[i].Kind] < kindOrder[cmds[j].Kind] })
	return cmds, nil
}

// bulkRecord registra il comando di gruppo (per poterlo annullare) e la traccia nel registro; in caso d'errore annulla il punto di salvataggio.
func bulkRecord(ctx context.Context, outer pgx.Tx, actor engine.Actor, in BulkInput, cmds []BulkCommand, changes []bulkChange, res *BulkResult) (string, error) {
	id := db.NewID()
	rawCmds, _ := json.Marshal(cmds)
	rawChanges, _ := json.Marshal(changes)
	summary := bulkSummary(cmds, res.Applied)
	if err := boardsql.New(outer).InsertBulkCommand(ctx, boardsql.InsertBulkCommandParams{ID: id, MemberID: actor.MemberID, Summary: summary,
		Commands: rawCmds, Changes: rawChanges}); err != nil {
		_ = outer.Rollback(ctx)
		return "", err
	}
	if err := audit.AppendPayload(ctx, outer, audit.Event{Action: "work.bulk", EntityType: "bulk_command", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		bulkAuditDTO{Summary: summary, Text: in.Text, Applied: res.Applied, Blocked: res.Blocked, Unchanged: res.Unchanged}); err != nil {
		_ = outer.Rollback(ctx)
		return "", err
	}
	return id, nil
}

// bulkPhase passa l'elemento alla fase indicata.
func (s *Service) bulkPhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	to := strings.TrimSpace(c.Value)
	if strings.EqualFold(el.State, to) {
		return nil, "", nil
	}
	t, err := engine.LoadType(ctx, tx, el.TypeKey)
	if err != nil {
		return nil, "", err
	}
	name := ""
	for _, st := range t.States {
		if strings.EqualFold(st.Name, to) {
			name = st.Name
		}
	}
	if name == "" {
		return nil, "", engine.InvalidParams("validation.work.type_lacks_phase", "phase", map[string]any{"type": strings.ToLower(el.TypeName), "phase": to}, "un elemento %s non ha la fase «%s»", strings.ToLower(el.TypeName), to)
	}
	before := el.State
	if _, err := s.eng.Transition(ctx, tx, actor, el.ID, name, c.Comment, engine.TransitionOpts{}); err != nil {
		return nil, "", err
	}
	return []bulkChange{{Element: el.ID, Kind: BulkPhase, Before: before, After: name}}, "fase " + before + " → " + name, nil
}

// bulkAssign cambia l'assegnatario.
func (s *Service) bulkAssign(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	member := strings.TrimSpace(c.Value)
	if sqlval.Deref(el.AssigneeID) == member {
		return nil, "", nil
	}
	before := sqlval.Deref(el.AssigneeID)
	if err := s.setAssignee(ctx, tx, actor, el, member, 0); err != nil {
		return nil, "", err
	}
	return []bulkChange{{Element: el.ID, Kind: BulkAssign, Before: before, After: member}}, "assegnato a " + firstNonEmpty(c.Label, nameOrNobody(ctx, tx, member)), nil
}

// bulkField imposta un campo scelto dall'utente.
func (s *Service) bulkField(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	key := strings.TrimSpace(c.Field)
	before := el.Fields[key]
	// Il campo è scelto dall'utente: la mappa dei campi personalizzati è dinamica.
	fresh, err := s.eng.Update(ctx, tx, actor, el.ID, engine.UpdateInput{Version: el.Version, Fields: map[string]any{key: c.Raw}, Manual: true})
	if err != nil {
		return nil, "", err
	}
	after := fresh.Fields[key]
	if reflect.DeepEqual(normalizeJSON(before), normalizeJSON(after)) {
		return nil, "", nil
	}
	return []bulkChange{{Element: el.ID, Kind: BulkField, Field: key, Before: before, After: after}},
		firstNonEmpty(c.Label, key) + " " + shown(after), nil
}

// bulkSprint sposta l'elemento in uno sprint o nel backlog.
func (s *Service) bulkSprint(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	if ok, err := matchesTypes(ctx, tx, el.TypeID, el.TypeKey, []string{anyItem}); err != nil {
		return nil, "", err
	} else if !ok {
		return nil, "", engine.InvalidCode("validation.work.bulk_sprint_types", "sprint", "solo gli elementi di lavoro (non epic né sprint) si pianificano in uno sprint")
	}
	target := strings.TrimSpace(c.Value)
	if strings.EqualFold(target, "backlog") {
		target = ""
	}
	before, err := currentSprint(ctx, tx, el.ID)
	if err != nil {
		return nil, "", err
	}
	if err := s.planIn(ctx, tx, actor, el, target); err != nil {
		return nil, "", err
	}
	after, err := currentSprint(ctx, tx, el.ID)
	if err != nil {
		return nil, "", err
	}
	if before == after {
		return nil, "", nil
	}
	desc := "nel backlog"
	if after != "" {
		desc = "sprint " + firstNonEmpty(c.Label, c.Value)
	}
	return []bulkChange{{Element: el.ID, Kind: BulkSprint, Before: before, After: after}}, desc, nil
}

// bulkDelete elimina l'elemento se non ha figli né ore registrate.
func (s *Service) bulkDelete(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c BulkCommand) ([]bulkChange, string, error) {
	if !engine.WritesOn(actor, el.UnitID, el.SharedWrite) {
		return nil, "", engine.ErrForbidden
	}
	if el.TypeKey == RequestType {
		return nil, "", engine.InvalidCode("validation.work.bulk_delete_requests", "delete", "le richieste non si eliminano in blocco")
	}
	q := boardsql.New(tx)
	facts, err := q.BulkDeleteFacts(ctx, el.ID)
	if err != nil {
		return nil, "", err
	}
	if facts.Children > 0 {
		return nil, "", engine.InvalidParams("validation.work.bulk_delete_children", "delete", map[string]any{"count": int(facts.Children)}, "ha %d elementi figli: eliminali o spostali prima", facts.Children)
	}
	if facts.Logs > 0 {
		return nil, "", engine.InvalidCode("validation.work.bulk_delete_logged", "delete", "ha ore registrate: i costi non si perdono, annullalo invece di eliminarlo")
	}
	if err := q.SoftDeleteElement(ctx, boardsql.SoftDeleteElementParams{ID: el.ID, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, "", err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "element.delete", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, keyDTO{Key: el.Key}); err != nil {
		return nil, "", err
	}
	return []bulkChange{{Element: el.ID, Kind: BulkDelete}}, "eliminato", nil
}
