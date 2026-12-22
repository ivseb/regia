package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/controlsql"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Azioni delle automazioni (docs/development/automations.md). Sono del motore, come assign_role:
// non dipendono da un modulo. Agiscono con l'autorità della versione pubblicata del processo
// (chi pubblica ha process.admin), non con i permessi di chi causa l'evento; nelle esecuzioni
// a tempo l'attore è «Automazione» (nessun membro).
const (
	ActionSetField     = "set_field"
	ActionNotify       = "notify"
	ActionComment      = "add_comment"
	ActionCreateLinked = "create_linked"
	ActionWebhook      = "webhook"
	ActionSetPhase     = "set_phase"
)

var AutomationKinds = map[string]bool{ActionSetField: true, ActionNotify: true, ActionComment: true, ActionCreateLinked: true, ActionWebhook: true, ActionSetPhase: true, ActionSetLinkedPhase: true}

// AutomationSchemas descrivono le azioni all'editor (che le mostra con i suoi testi tradotti).
var AutomationSchemas = []ActionSchema{
	{Kind: ActionSetField, Name: "Imposta un campo", Description: "Imposta un campo dell'elemento: un valore (anche da modello), oggi ± N giorni, oppure lo svuota.",
		Fields: []ActionField{
			{Key: "field", Name: "Campo (chiave, o «titolo»)", Kind: "text", Required: true},
			{Key: "mode", Name: "Come", Kind: "text", Help: "value (predefinito), today, clear"},
			{Key: "value", Name: "Valore o modello", Kind: "text"},
			{Key: "days", Name: "Giorni da oggi", Kind: "text"},
		}},
	{Kind: ActionNotify, Name: "Manda una notifica", Description: "Notifica un membro, un gruppo, chi ha un ruolo sull'elemento o chi lo segue, con un testo da modello.",
		Fields: []ActionField{
			{Key: "message", Name: "Testo (modello)", Kind: "text", Required: true},
			{Key: "member", Name: "Membro", Kind: "member"},
			{Key: "group", Name: "Gruppo", Kind: "group"},
			{Key: "role", Name: "Ruolo sull'elemento", Kind: "role"},
			{Key: "followers", Name: "Chi segue l'elemento", Kind: "bool"},
		}},
	{Kind: ActionComment, Name: "Aggiungi un commento", Description: "Aggiunge un commento all'elemento, con un testo da modello.",
		Fields: []ActionField{{Key: "text", Name: "Testo (modello)", Kind: "text", Required: true}}},
	{Kind: ActionCreateLinked, Name: "Crea un elemento collegato", Description: "Crea un elemento di un tipo, con il titolo da modello, collegato a questo con una relazione.",
		Fields: []ActionField{
			{Key: "type", Name: "Tipo (chiave)", Kind: "text", Required: true},
			{Key: "title", Name: "Titolo (modello)", Kind: "text", Required: true},
			{Key: "relation", Name: "Relazione (chiave)", Kind: "text", Required: true},
			{Key: "direction", Name: "Verso", Kind: "text", Help: "out: questo → nuovo (predefinito); in: nuovo → questo"},
			{Key: "space", Name: "Spazio (chiave)", Kind: "text", Help: "Vuoto = lo spazio dell'elemento."},
		}},
	{Kind: ActionWebhook, Name: "Invia un webhook", Description: "Invia l'evento automation.rule a uno dei webhook configurati dall'amministratore.",
		Fields: []ActionField{{Key: "webhook", Name: "Webhook (nome)", Kind: "text", Required: true}}},
	{Kind: ActionSetPhase, Name: "Cambia fase", Description: "Porta l'elemento in una fase con un passaggio ammesso dal processo, rispettando gate, campi obbligatori e motivazione.",
		Fields: []ActionField{
			{Key: "phase", Name: "Fase di arrivo", Kind: "text", Required: true},
			{Key: "comment", Name: "Motivazione (modello)", Kind: "text", Help: "Serve se il passaggio chiede una motivazione."},
		}},
	linkedPhaseSchema,
}

// SystemReader legge ogni elemento del tenant (escluse le bozze personali): lo usano il
// motore e i lavoratori per rileggere un elemento dopo un'azione di sistema.
var SystemReader = Actor{MemberID: "00000000-0000-0000-0000-000000000000", Permissions: []string{"*"}}

func (s *Service) runAutomation(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, a Action) (string, error) {
	run, _ := RunOf(ctx)
	if run == nil {
		run = &RuleRun{}
	}
	f := run.Facts
	if f == nil {
		var err error
		if f, err = s.ElementFacts(ctx, tx, el); err != nil {
			return "", err
		}
	}
	switch a.Kind {
	case ActionSetField:
		return s.actSetField(ctx, tx, actor, el, a, f, run)
	case ActionNotify:
		return s.actNotify(ctx, tx, actor, el, a, f, run)
	case ActionComment:
		return s.actComment(ctx, tx, actor, el, a, f, run)
	case ActionCreateLinked:
		return s.actCreateLinked(ctx, tx, actor, el, a, f, run)
	case ActionWebhook:
		return s.actWebhook(ctx, tx, actor, el, a, f, run)
	case ActionSetPhase:
		return s.actSetPhase(ctx, tx, actor, el, a, f, run)
	case ActionSetLinkedPhase:
		return s.actSetLinkedPhase(ctx, tx, actor, el, a, f, run)
	}
	return "azione " + a.Kind + " non disponibile", nil
}

// --- Imposta un campo ---

func (s *Service) actSetField(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, a Action, f Facts, run *RuleRun) (string, error) {
	key := a.Params["field"]
	mode := a.Params["mode"]
	if key == "titolo" {
		t := strings.TrimSpace(Render(a.Params["value"], el, f, run))
		if t == "" || t == el.Title {
			return "", ErrNoEffect
		}
		if _, err := s.ApplyUpdate(ctx, tx, actor, el.ID, UpdateInput{Title: &t}, true); err != nil {
			return "", err
		}
		return "titolo: " + t, nil
	}
	defs, err := LoadTypeFields(ctx, tx, el.TypeID)
	if err != nil {
		return "", err
	}
	var def *FieldDef
	for i := range defs {
		if defs[i].Key == key {
			def = &defs[i]
		}
	}
	if def == nil {
		return "", Invalid(key, "il campo %q non è del tipo %s", key, el.TypeName)
	}
	var v any
	switch mode {
	case "clear":
		v = nil
	case "today":
		days, _ := strconv.Atoi(strings.TrimSpace(a.Params["days"]))
		day, err := time.Parse(time.DateOnly, todayOf(run))
		if err != nil {
			return "", err
		}
		day = day.AddDate(0, 0, days)
		if def.DataType == "datetime" {
			v = day.Format(time.RFC3339)
		} else {
			v = day.Format(time.DateOnly)
		}
	default:
		v, err = fieldInput(*def, Render(a.Params["value"], el, f, run))
		if err != nil {
			return "", err
		}
	}
	if v == nil && IsEmptyValue(el.Fields[key]) {
		return "", ErrNoEffect
	}
	after, err := s.ApplyUpdate(ctx, tx, actor, el.ID, UpdateInput{Fields: map[string]any{key: v}}, true)
	if err != nil {
		return "", err
	}
	if SameValue(el.Fields[key], after.Fields[key]) {
		return "", ErrNoEffect
	}
	el.Fields, el.Version = after.Fields, after.Version
	if v == nil {
		return def.Name + ": vuoto", nil
	}
	return fmt.Sprintf("%s: %v", def.Name, v), nil
}

// fieldInput converte il testo del modello nel valore che il campo accetta.
func fieldInput(d FieldDef, text string) (any, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil
	}
	one := func(s string) (any, error) {
		switch d.DataType {
		case "boolean":
			switch strings.ToLower(s) {
			case "sì", "si", "vero", "true", "yes", "1":
				return true, nil
			case "no", "falso", "false", "0":
				return false, nil
			}
			return nil, Required(d.Key, "serve sì o no")
		case "integer", "decimal":
			n, err := Number(s)
			if err != nil {
				return nil, Required(d.Key, "serve un numero")
			}
			return n, nil
		}
		return s, nil
	}
	if !d.Multi {
		return one(text)
	}
	var out []any
	for _, p := range strings.Split(text, ",") {
		if p = strings.TrimSpace(p); p != "" {
			v, err := one(p)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
	}
	return out, nil
}

func todayOf(run *RuleRun) string {
	if run != nil && run.Today != "" {
		return run.Today
	}
	return time.Now().In(defaultLocation()).Format(time.DateOnly)
}

// --- Notifica ---

func (s *Service) actNotify(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, a Action, f Facts, run *RuleRun) (string, error) {
	n := notify.Notice{Kind: notify.KindAutomation, ElementID: el.ID, ActorID: actor.MemberID, Followers: a.Params["followers"] == "true"}
	if a.Member != "" {
		n.Members = append(n.Members, a.Member)
	}
	if a.Group != "" {
		id, err := controlsql.New(tx).GroupIDByName(ctx, a.Group)
		if errors.Is(err, pgx.ErrNoRows) {
			return "gruppo " + a.Group + " non trovato", nil
		}
		if err != nil {
			return "", err
		}
		n.Groups = append(n.Groups, id)
	}
	if a.Role != "" {
		holders, err := controlsql.New(tx).ElementRoleHolders(ctx, controlsql.ElementRoleHoldersParams{ElementID: el.ID, Role: a.Role})
		if err != nil {
			return "", err
		}
		for _, h := range holders {
			if h.MemberID != nil {
				n.Members = append(n.Members, *h.MemberID)
			}
			if h.GroupID != nil {
				n.Groups = append(n.Groups, *h.GroupID)
			}
		}
	}
	msg := strings.TrimSpace(Render(a.Params["message"], el, f, run))
	if r := []rune(msg); len(r) > 1000 {
		msg = string(r[:1000])
	}
	to, err := notify.EmitPayload(ctx, tx, n, RuleNotifyNotice{Rule: run.Rule.Name, Message: msg})
	if err != nil {
		return "", err
	}
	if len(to) == 0 {
		return "nessun destinatario", nil
	}
	return fmt.Sprintf("notifica a %d persone", len(to)), nil
}

// --- Commento ---

func (s *Service) actComment(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, a Action, f Facts, run *RuleRun) (string, error) {
	body := strings.TrimSpace(Render(a.Params["text"], el, f, run))
	if body == "" {
		return "", ErrNoEffect
	}
	if r := []rune(body); len(r) > 20000 {
		body = string(r[:20000])
	}
	id := db.NewID()
	commentBody, err := json.Marshal(RuleCommentBody{Format: "markdown", Mentions: []string{}, Rule: run.Rule.Key})
	if err != nil {
		return "", err
	}
	if err := controlsql.New(tx).InsertAutomationComment(ctx, controlsql.InsertAutomationCommentParams{
		ID: id, ElementID: el.ID, AuthorID: sqlval.OptionalString(actor.MemberID), Body: commentBody, BodyText: body}); err != nil {
		return "", err
	}
	if err := AddActivity(ctx, tx, el.ID, actor.MemberID, "comment", "added", RuleCommentAdded{CommentID: id}, nil); err != nil {
		return "", err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "comment.create", EntityType: "comment", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		RuleCommentAudit{RuleRunRecord: run.Record(), ElementID: el.ID}); err != nil {
		return "", err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindComment, ElementID: el.ID, ActorID: actor.MemberID,
		Followers: true}, RuleCommentNotice{CommentID: id, Excerpt: excerpt(body, 160)}); err != nil {
		return "", err
	}
	return "commento aggiunto", nil
}

func excerpt(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n-1]) + "…"
}

// --- Elemento collegato ---

func (s *Service) actCreateLinked(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, a Action, f Facts, run *RuleRun) (string, error) {
	q := controlsql.New(tx)
	relID, err := q.RelationTypeID(ctx, a.Params["relation"])
	if errors.Is(err, pgx.ErrNoRows) {
		return "", Invalid("relation", "relazione %q inesistente", a.Params["relation"])
	}
	if err != nil {
		return "", err
	}
	// Solo i tipi senza tabella di estensione: gli altri (richieste, rischi, incidenti…) hanno
	// dati del modulo che nascono con la loro pagina, non da una regola.
	plain, err := q.PlainElementTypeExists(ctx, a.Params["type"])
	if err != nil {
		return "", err
	}
	if !plain {
		return "", Invalid("type", "il tipo %q ha dati propri del modulo: una regola non lo crea", a.Params["type"])
	}
	space := a.Params["space"]
	if space == "" {
		space = el.SpaceKey
	}
	title := strings.TrimSpace(Render(a.Params["title"], el, f, run))
	created, err := s.Create(ctx, tx, actor, CreateInput{SpaceKey: space, TypeKey: a.Params["type"], Title: title})
	if err != nil {
		return "", err
	}
	src, tgt := el.ID, created.ID
	if a.Params["direction"] == "in" {
		src, tgt = tgt, src
	}
	if err := q.InsertRelationIfMissing(ctx, controlsql.InsertRelationIfMissingParams{
		TypeID: relID, SourceID: src, TargetID: tgt, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return "", err
	}
	key := a.Params["relation"]
	if err := AddActivity(ctx, tx, src, actor.MemberID, "relation", key, RelationTargetAdded{Target: tgt}, nil); err != nil {
		return "", err
	}
	if err := AddActivity(ctx, tx, tgt, actor.MemberID, "relation", key+".inverse", RelationSourceAdded{Source: src}, nil); err != nil {
		return "", err
	}
	return "creato " + created.Key, nil
}

// --- Webhook ---

// WebhookEvent è l'evento che un'azione di regola invia al webhook scelto (fuori dal catalogo
// degli eventi a cui ci si iscrive: lo riceve solo il webhook indicato nella regola).
const WebhookEvent = "automation.rule"

func (s *Service) actWebhook(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, a Action, f Facts, run *RuleRun) (string, error) {
	q := controlsql.New(tx)
	id, err := q.ActiveWebhookID(ctx, a.Params["webhook"])
	if errors.Is(err, pgx.ErrNoRows) {
		return "webhook " + a.Params["webhook"] + " non trovato o non attivo", nil
	}
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(RuleWebhookEnvelope{Event: WebhookEvent, ElementID: el.ID, WebhookID: id,
		Added: run.Record(), At: time.Now().UTC(), ActorID: actor.MemberID})
	if err != nil {
		return "", err
	}
	if err := q.InsertWebhookOutbox(ctx, payload); err != nil {
		return "", err
	}
	return "webhook " + a.Params["webhook"], nil
}

// --- Cambia fase ---

// actSetPhase porta l'elemento nella fase scelta come farebbe una persona: serve un passaggio
// del processo dalla fase attuale (non di sistema, con la sua condizione vera), i gate devono
// passare, i campi obbligatori della fase di arrivo devono esserci e, se il passaggio la chiede,
// serve la motivazione. Non servono i ruoli del passaggio: la regola agisce con l'autorità della
// versione pubblicata. Se qualcosa manca, l'errore diventa «non applicata: …» (runRuleAction).
// Le regole di uscita e di entrata della nuova fase scattano come sempre, nei limiti della
// catena (automation.go): un solo passo, e mai la regola stessa.
func (s *Service) actSetPhase(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, a Action, f Facts, run *RuleRun) (string, error) {
	to := strings.TrimSpace(a.Params["phase"])
	current, err := controlsql.New(tx).ElementStateName(ctx, el.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	if strings.EqualFold(current, to) {
		return "", ErrNoEffect // già nella fase: niente da fare
	}
	comment := strings.TrimSpace(Render(a.Params["comment"], el, f, run))
	if r := []rune(comment); len(r) > 2000 {
		comment = string(r[:2000])
	}
	after, err := s.Transition(ctx, tx, actor, el.ID, to, comment, TransitionOpts{Rule: true})
	if err != nil {
		return "", err
	}
	el.Version = after.Version
	return "fase: " + current + " → " + to, nil
}

// --- Validazione alla pubblicazione ---

// CheckAutomation controlla i parametri di un'azione delle automazioni rispetto al tipo del processo.
func (s *Service) CheckAutomation(ctx context.Context, tx pgx.Tx, typeID string, a Action) ([]string, error) {
	var out []string
	switch a.Kind {
	case ActionSetField:
		return s.checkSetField(ctx, tx, typeID, a)
	case ActionNotify:
		if a.Member == "" && a.Group == "" && a.Role == "" && a.Params["followers"] != "true" {
			out = append(out, "manca il destinatario")
		}
	case ActionCreateLinked:
		return checkCreateLinked(ctx, tx, a)
	case ActionSetLinkedPhase:
		out = append(out, checkLinkedPhase(a)...)
	case ActionWebhook:
		ok, err := controlsql.New(tx).WebhookNameExists(ctx, a.Params["webhook"])
		if err != nil {
			return nil, err
		}
		if !ok {
			out = append(out, fmt.Sprintf("webhook %q inesistente", a.Params["webhook"]))
		}
	}
	return out, nil
}

// checkSetField controlla l'azione «imposta campo»: campo del tipo, modo, giorni e valore.
func (s *Service) checkSetField(ctx context.Context, tx pgx.Tx, typeID string, a Action) ([]string, error) {
	var out []string
	key := a.Params["field"]
	if key != "titolo" && typeID != "" {
		ok, err := controlsql.New(tx).TypeHasField(ctx, controlsql.TypeHasFieldParams{TypeID: typeID, Key: key})
		if err != nil {
			return nil, err
		}
		if !ok {
			out = append(out, fmt.Sprintf("il campo %q non è del tipo", key))
		}
	}
	switch a.Params["mode"] {
	case "", "value", "clear":
	case "today":
		if d := strings.TrimSpace(a.Params["days"]); d != "" {
			if _, err := strconv.Atoi(d); err != nil {
				out = append(out, "giorni non validi")
			}
		}
	default:
		out = append(out, fmt.Sprintf("modo %q non valido (value, today, clear)", a.Params["mode"]))
	}
	if (a.Params["mode"] == "" || a.Params["mode"] == "value") && strings.TrimSpace(a.Params["value"]) == "" {
		out = append(out, "manca il valore (per svuotare il campo scegli «svuota»)")
	}
	return out, nil
}

// checkCreateLinked controlla l'azione «crea collegato»: tipo, relazione, verso e spazio.
func checkCreateLinked(ctx context.Context, tx pgx.Tx, a Action) ([]string, error) {
	var out []string
	checks, err := controlsql.New(tx).LinkedTypeChecks(ctx, controlsql.LinkedTypeChecksParams{TypeKey: a.Params["type"], RelationKey: a.Params["relation"]})
	if err != nil {
		return nil, err
	}
	typeOK, plain, relOK := checks.TypeOk, checks.Plain, checks.RelationOk
	if !typeOK {
		out = append(out, fmt.Sprintf("tipo %q inesistente", a.Params["type"]))
	} else if !plain {
		out = append(out, fmt.Sprintf("il tipo %q ha dati propri del modulo: si crea solo dalla sua pagina", a.Params["type"]))
	}
	if !relOK {
		out = append(out, fmt.Sprintf("relazione %q inesistente", a.Params["relation"]))
	}
	if d := a.Params["direction"]; d != "" && d != "out" && d != "in" {
		out = append(out, "verso non valido (out, in)")
	}
	if sp := a.Params["space"]; sp != "" {
		ok, err := controlsql.New(tx).ActiveSpaceExists(ctx, sp)
		if err != nil {
			return nil, err
		}
		if !ok {
			out = append(out, fmt.Sprintf("spazio %q inesistente", sp))
		}
	}
	return out, nil
}

// --- Fuso orario ---

// defaultLocation è il fuso predefinito dei tenant (le date senza ora valgono a mezzanotte qui).
func defaultLocation() *time.Location {
	if l, err := time.LoadLocation("Europe/Rome"); err == nil {
		return l
	}
	return time.UTC
}

// TenantLocation è il fuso del tenant della transazione (tenants.default_timezone).
func TenantLocation(ctx context.Context, tx pgx.Tx) *time.Location {
	if tz, err := controlsql.New(tx).TenantTimezone(ctx); err == nil && tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			return l
		}
	}
	return defaultLocation()
}
